package io.goi;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioTrack;
import android.media.session.MediaSession;
import android.media.session.PlaybackState;
import android.os.Handler;
import android.os.Looper;
import android.util.SparseArray;
import java.nio.ByteBuffer;

// Each worker owns a track. Share focus until the last worker closes.
final class GoiAudio extends BroadcastReceiver implements AudioManager.OnAudioFocusChangeListener {
    private static final SparseArray<AudioTrack> tracks = new SparseArray<>();
    private static int nextID;
    private static GoiAudio focus;
    private static int backgroundID;
    private static MediaSession media;
    private static boolean paused;
    private final Context context;
    private final AudioManager manager;
    private boolean granted;

    private GoiAudio(Context context) {
        this.context = context;
        manager = context.getSystemService(AudioManager.class);
    }

    @Override public void onReceive(Context context, Intent intent) {
        // Stop before Android falls back from headphones to the loudspeaker.
        if (AudioManager.ACTION_AUDIO_BECOMING_NOISY.equals(intent.getAction())) {
            synchronized (GoiAudio.class) {
                if (focus == this) interrupt();
            }
        }
    }

    @Override public void onAudioFocusChange(int change) {
        synchronized (GoiAudio.class) {
            // A queued callback can outlive the session that requested focus.
            if (focus == this && granted && change < 0) interrupt();
        }
    }

    private boolean acquire() {
        if (!granted) {
            granted = manager.requestAudioFocus(this, AudioManager.STREAM_MUSIC,
                    AudioManager.AUDIOFOCUS_GAIN) == AudioManager.AUDIOFOCUS_REQUEST_GRANTED;
        }
        return granted;
    }

    private static void abandonIfIdle() {
        if (focus != null && focus.granted && (tracks.size() == 0 ||
                (tracks.size() == 1 && paused && tracks.get(backgroundID) != null))) {
            focus.granted = false;
            focus.manager.abandonAudioFocus(focus);
        }
        if (tracks.size() == 0 && focus != null) {
            GoiAudio old = focus;
            focus = null;
            old.context.unregisterReceiver(old);
        }
    }

    // Called with the class lock held across the Activity pause check.
    static int open(Context context, int rate, int channels, boolean background) {
        if (background && backgroundID != 0) return -4;
        int mask = channels == 1 ? AudioFormat.CHANNEL_OUT_MONO : AudioFormat.CHANNEL_OUT_STEREO;
        int encoding = AudioFormat.ENCODING_PCM_16BIT;
        int min = AudioTrack.getMinBufferSize(rate, mask, encoding);
        if (min <= 0) return -2;
        AudioTrack track = new AudioTrack(AudioManager.STREAM_MUSIC, rate, mask, encoding,
            Math.max(min, (rate / 20) * channels * 2), AudioTrack.MODE_STREAM);
        try {
            if (track.getState() != AudioTrack.STATE_INITIALIZED) return -2;
            if (focus == null) {
                GoiAudio session = new GoiAudio(context);
                context.registerReceiver(session, new IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY));
                focus = session;
            }
            if (!focus.acquire()) return -3;
            track.play();
            do { nextID = (nextID + 1) & Integer.MAX_VALUE; }
            while (nextID == 0 || tracks.get(nextID) != null);
            if (background && !startSession(context, nextID)) return -4;
            tracks.put(nextID, track);
            track = null;
            return nextID;
        } finally {
            if (track != null) track.release();
            abandonIfIdle();
        }
    }

    private static boolean startSession(Context context, int id) {
        MediaSession session = new MediaSession(context, "GoiAudio");
        session.setCallback(new MediaSession.Callback() {
            private void toggle(boolean pause) {
                synchronized (GoiAudio.class) {
                    if (media != session || paused == pause) return;
                    if (!pause && !focus.acquire()) return;
                    AudioTrack t = tracks.get(id);
                    if (pause) t.pause(); else t.play();
                    paused = pause;
                    if (pause) abandonIfIdle();
                    publish();
                }
            }
            @Override public void onPlay() { toggle(false); }
            @Override public void onPause() { toggle(true); }
            @Override public void onStop() {
                synchronized (GoiAudio.class) {
                    if (media == session) update(3, id, 0, null);
                }
            }
        }, new Handler(Looper.getMainLooper()));
        if (!GoiPlayback.start(context, session)) {
            session.release();
            return false;
        }
        backgroundID = id;
        media = session;
        paused = false;
        session.setActive(true);
        publish();
        return true;
    }

    private static void publish() {
        media.setPlaybackState(new PlaybackState.Builder()
                .setActions(PlaybackState.ACTION_PLAY | PlaybackState.ACTION_PAUSE |
                        PlaybackState.ACTION_PLAY_PAUSE | PlaybackState.ACTION_STOP)
                .setState(paused ? PlaybackState.STATE_PAUSED : PlaybackState.STATE_PLAYING,
                        PlaybackState.PLAYBACK_POSITION_UNKNOWN, paused ? 0 : 1).build());
        GoiPlayback.update(media, !paused);
    }

    // Never block a pause or another track waiting for the audio device.
    static synchronized int update(int op, int id, int target, ByteBuffer data) {
        AudioTrack track = tracks.get(id);
        if (track == null) return -100;
        if (id == backgroundID && paused && op != 3) return -101;
        switch (op) {
            case 1: return track.write(data, data.remaining(), AudioTrack.WRITE_NON_BLOCKING);
            // The unsigned frame counter wraps. Only compare within the final buffer.
            case 2: return track.getPlaybackHeadPosition() - target >= 0 ? 1 : 0;
            case 3:
                if (id == backgroundID) {
                    GoiPlayback.finish(focus.context, media);
                    media.release();
                    media = null;
                    backgroundID = 0;
                }
                tracks.remove(id);
                try { track.release(); } finally { abandonIfIdle(); }
                return 0;
            default: return -1;
        }
    }

    static synchronized void interrupt() {
        while (tracks.size() != 0) update(3, tracks.keyAt(tracks.size() - 1), 0, null);
    }

    static synchronized void leaveActivity(boolean finishing) {
        for (int i = tracks.size() - 1; i >= 0; i--) {
            int id = tracks.keyAt(i);
            if (finishing || id != backgroundID) update(3, id, 0, null);
        }
    }
}
