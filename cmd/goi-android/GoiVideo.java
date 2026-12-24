package io.goi;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.graphics.Rect;
import android.graphics.SurfaceTexture;
import android.media.AudioManager;
import android.media.MediaMetadata;
import android.media.MediaPlayer;
import android.media.session.MediaSession;
import android.media.session.PlaybackState;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.view.KeyEvent;
import android.view.Surface;
import android.view.TextureView;
import android.widget.FrameLayout;
import android.widget.TextView;
import android.view.Gravity;
import android.view.View;
import java.io.FileInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import org.json.JSONArray;

// UI-thread owner of the decoder. TextureView consumes frames directly;
// only control changes and occasional progress reports cross JNI.
final class GoiVideo implements TextureView.SurfaceTextureListener {
    private static native byte[] command(int[] out, boolean hidden);
    private static native byte[] subtitle(int id, int position, int[] delay);
    private static native void status(int id, int flags, int position, int duration, int error);
    private static native void transport(int id, int action, int milliseconds);
    private static native void audioTracks(int id, int selected, boolean failed, byte[] languages);
    private int audioID, appliedAudio = -1;
    // See video/transport.go.
    private static final int PLAY = 1, PAUSE = 2, TOGGLE = 3, SEEK = 4, SKIP = 5;
    private static final int STEP = 10000;
    private MediaSession session;
    private Focus focus;
    private boolean seeking;
    private static GoiVideo detached;
    private final Context app;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private FrameLayout root;
    private boolean background;
    private final Rect box = new Rect(), clip = new Rect();
    private TextureView view;
    private TextView caption;
    private boolean subtitles;
    private float volume, speed, appliedSpeed = 1;
    private final int[] delay = new int[1];
    private MediaPlayer player;
    private int id, serial, target, requested, duration, width, height;
    private boolean ready, play, buffering, ended;
    private String source;

    private GoiVideo(FrameLayout root) {
        this.root = root;
        app = root.getContext().getApplicationContext();
    }

    static boolean hasDetached() { return detached != null; }

    static GoiVideo attach(FrameLayout root) {
        if (detached == null) return new GoiVideo(root);
        GoiVideo video = detached;
        detached = null;
        video.handler.removeCallbacks(video.refresh);
        video.root = root;
        return video;
    }

    void leaveActivity(boolean finishing) {
        if (finishing || !ready || !play || !background || !GoiPlayback.owns(session)) {
            close(true);
            return;
        }
        player.setSurface(null);
        removeViews();
        root = null;
        detached = this;
        handler.removeCallbacks(tick);
        handler.post(refresh);
    }

    // Hidden Activities do not draw. Read transport state directly rather
    // than requesting layouts or retaining the old Activity and its views.
    private final Runnable refresh = this::refreshBackground;
    private void refreshBackground() {
        if (detached != this) return;
        int[] c = new int[17];
        command(c, true);
        if (c[0] != id || c[16] == 0 || !GoiPlayback.owns(session)) {
            close(true);
            return;
        }
        readControls(c);
        apply();
        if (detached == this) handler.postDelayed(refresh, play ? 250 : 500);
    }

    private void stopPlayback() {
        if (detached == this) close(true);
        else {
            GoiPlayback.finish(app, session);
            interrupt();
        }
    }

    boolean mediaKey(KeyEvent key) {
        if (session == null || key == null) return false;
        int action, delta = 0;
        switch (key.getKeyCode()) {
            case KeyEvent.KEYCODE_MEDIA_STOP:
                if (key.getAction() == KeyEvent.ACTION_DOWN && key.getRepeatCount() == 0) stopPlayback();
                return true;
            case KeyEvent.KEYCODE_MEDIA_PLAY: action = PLAY; break;
            case KeyEvent.KEYCODE_MEDIA_PAUSE: action = PAUSE; break;
            case KeyEvent.KEYCODE_HEADSETHOOK:
            case KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE: action = TOGGLE; break;
            case KeyEvent.KEYCODE_MEDIA_REWIND: action = SKIP; delta = -STEP; break;
            case KeyEvent.KEYCODE_MEDIA_FAST_FORWARD: action = SKIP; delta = STEP; break;
            default: return false;
        }
        if (key.getAction() == KeyEvent.ACTION_DOWN && !key.isCanceled() &&
                (key.getRepeatCount() == 0 || action == SKIP)) {
            transport(id, action, delta);
        }
        return true;
    }

    private void openSession() {
        MediaSession owner = new MediaSession(app, "GoiVideo");
        session = owner;
        owner.setFlags(MediaSession.FLAG_HANDLES_MEDIA_BUTTONS |
                       MediaSession.FLAG_HANDLES_TRANSPORT_CONTROLS);
        owner.setCallback(new MediaSession.Callback() {
            private void send(int action, int value) {
                if (session == owner) transport(id, action, value);
            }
            @Override public boolean onMediaButtonEvent(Intent intent) {
                return session == owner && mediaKey(intent.getParcelableExtra(Intent.EXTRA_KEY_EVENT));
            }
            @Override public void onPlay() { send(PLAY, 0); }
            @Override public void onPause() { send(PAUSE, 0); }
            @Override public void onStop() { if (session == owner) stopPlayback(); }
            @Override public void onRewind() { send(SKIP, -STEP); }
            @Override public void onFastForward() { send(SKIP, STEP); }
            @Override public void onSeekTo(long ms) {
                send(SEEK, (int)Math.max(0, Math.min(ms, duration)));
            }
        });
        // Never publish the media URL, local path or credentials.
        owner.setMetadata(new MediaMetadata.Builder()
                .putLong(MediaMetadata.METADATA_KEY_DURATION, duration).build());
        owner.setActive(true);
    }

    private void publish(int position) {
        long actions = PlaybackState.ACTION_PLAY | PlaybackState.ACTION_PAUSE |
                PlaybackState.ACTION_PLAY_PAUSE | PlaybackState.ACTION_STOP;
        if (duration > 0) actions |= PlaybackState.ACTION_SEEK_TO |
                PlaybackState.ACTION_FAST_FORWARD | PlaybackState.ACTION_REWIND;
        int state = ended ? PlaybackState.STATE_STOPPED : !play ? PlaybackState.STATE_PAUSED :
                buffering ? PlaybackState.STATE_BUFFERING : PlaybackState.STATE_PLAYING;
        session.setPlaybackState(new PlaybackState.Builder().setActions(actions)
                .setState(state, position, state == PlaybackState.STATE_PLAYING ? appliedSpeed : 0)
                .build());
        GoiPlayback.update(session, play);
    }

    // One listener per focus grant: late callbacks must not pause a new movie.
    private final class Focus extends BroadcastReceiver implements AudioManager.OnAudioFocusChangeListener {
        final AudioManager audio = app.getSystemService(AudioManager.class);

        boolean acquire() {
            if (audio.requestAudioFocus(this, AudioManager.STREAM_MUSIC,
                    AudioManager.AUDIOFOCUS_GAIN) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) return false;
            app.registerReceiver(this, new IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY));
            focus = this;
            return true;
        }
        @Override public void onAudioFocusChange(int change) {
            if (focus == this && change < 0) interrupt();
        }
        @Override public void onReceive(Context context, Intent intent) {
            if (focus == this && AudioManager.ACTION_AUDIO_BECOMING_NOISY.equals(intent.getAction())) interrupt();
        }
    }

    private void abandonFocus() {
        if (focus == null) return;
        Focus old = focus;
        focus = null;
        app.unregisterReceiver(old);
        old.audio.abandonAudioFocus(old);
    }

    private void interrupt() {
        play = false;
        if (player.isPlaying()) player.pause();
        abandonFocus();
        transport(id, PAUSE, 0);
        report();
    }

    private void readControls(int[] c) {
        play = c[1] != 0;
        target = c[2];
        requested = c[3];
        subtitles = c[12] != 0;
        volume = c[13] / 1000f;
        speed = c[14] / 1000f;
        audioID = c[15];
        background = c[16] != 0;
    }

    void update() {
        int[] c = new int[17];
        byte[] path = command(c, false);
        if (id != c[0]) close(false);
        if (c[0] == 0) return;
        id = c[0];
        readControls(c);
        box.set(c[4], c[5], c[6], c[7]);
        clip.set(c[8], c[9], c[10], c[11]);
        if (view == null) {
            source = new String(path, StandardCharsets.UTF_8);
            view = new TextureView(root.getContext());
            view.setFocusable(false);
            view.setSurfaceTextureListener(this);
            caption = new TextView(root.getContext());
            caption.setGravity(Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
            caption.setTextColor(0xffffffff);
            caption.setShadowLayer(5, 1, 2, 0xff000000);
            caption.setVisibility(View.INVISIBLE);
            root.post(() -> {
                if (view != null && view.getParent() == null) {
                    // Goi's transparent bitmap and input view stay on top.
                    root.addView(view, 0);
                    root.addView(caption, 1);
                }
            });
        }
        fit();
        apply();
    }

    private void fit() {
        if (view == null) return;
        int w = box.width(), h = box.height();
        if (width > 0 && height > 0) {
            float scale = Math.min((float)w / width, (float)h / height);
            w = Math.max(1, Math.round(width * scale));
            h = Math.max(1, Math.round(height * scale));
        }
        FrameLayout.LayoutParams lp = new FrameLayout.LayoutParams(w, h);
        lp.leftMargin = box.left + (box.width() - w) / 2;
        lp.topMargin = box.top + (box.height() - h) / 2;
        Rect visible = new Rect(clip);
        visible.offset(-lp.leftMargin, -lp.topMargin);
        view.setClipBounds(visible);
        view.setLayoutParams(lp);
        caption.setLayoutParams(new FrameLayout.LayoutParams(lp));
        caption.setClipBounds(visible);
        caption.setPadding(w / 20, 0, w / 20, Math.round(h * .06f));
        caption.setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,
            Math.max(14 * root.getResources().getDisplayMetrics().density, h * .052f));
    }

    @Override public void onSurfaceTextureAvailable(SurfaceTexture texture, int w, int h) {
        if (player != null) {
            Surface output = new Surface(texture);
            try {
                // Some decoders restart at a previous sync frame when the
                // video output returns. Save the audio clock before the swap.
                int position = seeking ? target : player.getCurrentPosition();
                player.setSurface(output);
                if (duration > 0 && !ended) seek(position);
            } catch (IllegalStateException e) {
                fail(-2);
            } finally { output.release(); }
            return;
        }
        MediaPlayer p = player = new MediaPlayer();
        Surface surface = new Surface(texture);
        try {
            p.setSurface(surface);
            p.setOnErrorListener((m, what, extra) -> {
                if (player == m) fail(extra != 0 ? extra : what);
                return true;
            });
            p.setOnVideoSizeChangedListener((m, x, y) -> {
                if (player != m) return;
                width = x;
                height = y;
                fit();
            });
            p.setOnPreparedListener(m -> {
                if (player != m) return;
                ready = true;
                duration = m.getDuration();
                openSession();
                // Seek once even at zero to render a preview before Play.
                if (!play && duration > 0) serial = -1;
                apply();
            });
            p.setOnCompletionListener(m -> {
                if (player != m) return;
                ended = true;
                play = false;
                abandonFocus();
                report();
                GoiPlayback.finish(app, session);
                if (detached == this) close(false);
            });
            p.setOnSeekCompleteListener(m -> {
                if (player == m) {
                    seeking = false;
                    report();
                }
            });
            p.setOnInfoListener((m, what, extra) -> {
                if (player != m) return false;
                if (what == MediaPlayer.MEDIA_INFO_BUFFERING_START) buffering = true;
                if (what == MediaPlayer.MEDIA_INFO_BUFFERING_END) buffering = false;
                report();
                return false;
            });
            if (source.startsWith("/")) {
                try (FileInputStream in = new FileInputStream(source)) {
                    p.setDataSource(in.getFD());
                }
            } else {
                p.setDataSource(source);
            }
            p.prepareAsync();
        } catch (IOException | RuntimeException e) {
            fail(-1);
        } finally {
            surface.release();
        }
    }

    // Audio option IDs count only audio tracks, not video or timed text.
    private void applyAudio() {
        if (appliedAudio == audioID) return;
        boolean discover = appliedAudio == -1;
        appliedAudio = audioID;
        if (audioID == 0 && !discover) return;
        JSONArray languages = new JSONArray();
        int selected = 0;
        boolean failed = false;
        try {
            MediaPlayer.TrackInfo[] tracks = player.getTrackInfo();
            int type = MediaPlayer.TrackInfo.MEDIA_TRACK_TYPE_AUDIO;
            int current = player.getSelectedTrack(type);
            int wanted = -1;
            for (int i = 0; i < tracks.length; i++) {
                if (tracks[i].getTrackType() != type) continue;
                languages.put(tracks[i].getLanguage());
                if (current == i) selected = languages.length();
                if (audioID == languages.length()) wanted = i;
            }
            if (audioID > 0 && audioID != selected) {
                if (wanted >= 0) player.selectTrack(wanted);
                if (wanted >= 0 && player.getSelectedTrack(type) == wanted) selected = audioID;
                else failed = true;
            }
        } catch (RuntimeException unavailable) {
            failed = true;
        }
        audioTracks(id, selected, failed, languages.toString().getBytes(StandardCharsets.UTF_8));
    }

    private void seek(int position) {
        target = position;
        seeking = true;
        if (Build.VERSION.SDK_INT >= 26) player.seekTo(position, MediaPlayer.SEEK_CLOSEST);
        else player.seekTo(position);
    }

    private void apply() {
        if (!ready) return;
        applyAudio();
        try {
            if (requested != serial) {
                serial = requested;
                ended = false;
                seek(target);
            }
            player.setVolume(volume, volume);
            if (!background) GoiPlayback.finish(app, session);
            else if (play && root != null && !GoiPlayback.start(app, session)) {
                fail(-3);
                return;
            }
            if (play && focus == null && !new Focus().acquire()) {
                interrupt();
                return;
            }
            // A nonzero PlaybackParams speed can start the decoder.
            if (play && speed != appliedSpeed) {
                try {
                    player.setPlaybackParams(player.getPlaybackParams().setSpeed(speed));
                    appliedSpeed = speed;
                } catch (IllegalArgumentException unsupported) {
                    // Some device decoders only support normal playback.
                }
            }
            if (play && !player.isPlaying()) player.start();
            if (!play && player.isPlaying()) player.pause();
            if (!play) abandonFocus();
            report();
        } catch (IllegalStateException e) {
            fail(-2);
        }
    }

    private final Runnable tick = this::report;
    private void report() {
        handler.removeCallbacks(tick);
        if (!ready) return;
        // MediaPlayer uses a raw Surface. Let the visible TextureView own
        // the window's screen-on request, including during seeks and stalls.
        if (view != null) view.setKeepScreenOn(play && !ended);
        int flags = 1 | (play ? 2 : 0) | (buffering ? 4 : 0) | (ended ? 8 : 0);
        int position = seeking ? target : Math.max(0, player.getCurrentPosition());
        publish(position);
        status(id, flags, position, duration, 0);
        if (caption == null) return;
        delay[0] = 0;
        String text = subtitles && !ended
            ? new String(subtitle(id, position, delay), StandardCharsets.UTF_8) : "";
        if (!text.contentEquals(caption.getText())) {
            caption.setText(text);
            caption.setVisibility(text.isEmpty() ? View.INVISIBLE : View.VISIBLE);
        }
        if (play) handler.postDelayed(tick, delay[0] > 0 ? Math.max(1, Math.round(delay[0] / appliedSpeed)) : 250);
    }

    private void fail(int error) {
        status(id, 0, 0, 0, error);
        release();
    }

    private void release() {
        if (view != null) view.setKeepScreenOn(false);
        handler.removeCallbacks(tick);
        handler.removeCallbacks(refresh);
        if (detached == this) detached = null;
        GoiPlayback.finish(app, session);
        abandonFocus();
        if (session != null) {
            session.setActive(false);
            session.release();
            session = null;
        }
        if (caption != null) {
            caption.setText("");
            caption.setVisibility(View.INVISIBLE);
        }
        if (player != null) player.release();
        player = null;
        appliedSpeed = 1;
        appliedAudio = -1;
        ready = buffering = ended = seeking = false;
        serial = duration = width = height = 0;
    }

    void close(boolean interrupted) {
        if (interrupted && id != 0) {
            status(id, 16, ready && !seeking ? Math.max(0, player.getCurrentPosition()) : -1, duration, 0);
        }
        release();
        removeViews();
        id = 0;
        source = null;
    }

    private void removeViews() {
        if (view != null) {
            FrameLayout parent = root;
            TextureView old = view;
            old.setKeepScreenOn(false);
            TextView oldCaption = caption;
            old.setSurfaceTextureListener(null);
            parent.post(() -> {
                parent.removeView(oldCaption);
                parent.removeView(old);
            });
            caption = null;
            view = null;
        }
    }

    @Override public boolean onSurfaceTextureDestroyed(SurfaceTexture texture) {
        release();
        return true;
    }
    @Override public void onSurfaceTextureSizeChanged(SurfaceTexture texture, int w, int h) {}
    @Override public void onSurfaceTextureUpdated(SurfaceTexture texture) {}
}
