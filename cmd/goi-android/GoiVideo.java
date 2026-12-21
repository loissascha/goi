package io.goi;

import android.graphics.Rect;
import android.graphics.SurfaceTexture;
import android.media.MediaPlayer;
import android.os.Build;
import android.view.Surface;
import android.view.TextureView;
import android.widget.FrameLayout;
import java.io.FileInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;

// UI-thread owner of the decoder. TextureView consumes frames directly;
// only control changes and occasional progress reports cross JNI.
final class GoiVideo implements TextureView.SurfaceTextureListener {
    private static native byte[] command(int[] out);
    private static native void status(int id, int flags, int position, int duration, int error);
    private final FrameLayout root;
    private final Rect box = new Rect(), clip = new Rect();
    private TextureView view;
    private MediaPlayer player;
    private int id, serial, target, requested, duration, width, height;
    private boolean ready, play, buffering, ended;
    private String source;

    GoiVideo(FrameLayout root) { this.root = root; }

    void update() {
        int[] c = new int[12];
        byte[] path = command(c);
        if (id != c[0]) close(false);
        if (c[0] == 0) return;
        id = c[0];
        play = c[1] != 0;
        target = c[2];
        requested = c[3];
        box.set(c[4], c[5], c[6], c[7]);
        clip.set(c[8], c[9], c[10], c[11]);
        if (view == null) {
            source = new String(path, StandardCharsets.UTF_8);
            view = new TextureView(root.getContext());
            view.setFocusable(false);
            view.setSurfaceTextureListener(this);
            root.post(() -> {
                if (view != null && view.getParent() == null) root.addView(view);
            });
        }
        fit();
        apply();
    }

    private void fit() {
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
    }

    @Override public void onSurfaceTextureAvailable(SurfaceTexture texture, int w, int h) {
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
                // Seek once even at zero to render a preview before Play.
                if (!play && duration > 0) serial = -1;
                apply();
            });
            p.setOnCompletionListener(m -> {
                if (player != m) return;
                ended = true;
                play = false;
                report();
            });
            p.setOnSeekCompleteListener(m -> { if (player == m) report(); });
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

    private void apply() {
        if (!ready) return;
        try {
            if (requested != serial) {
                serial = requested;
                ended = false;
                if (Build.VERSION.SDK_INT >= 26) player.seekTo(target, MediaPlayer.SEEK_CLOSEST);
                else player.seekTo(target);
            }
            if (play && !player.isPlaying()) player.start();
            if (!play && player.isPlaying()) player.pause();
            report();
        } catch (IllegalStateException e) {
            fail(-2);
        }
    }

    private final Runnable tick = this::report;
    private void report() {
        root.removeCallbacks(tick);
        if (!ready) return;
        int flags = 1 | (play ? 2 : 0) | (buffering ? 4 : 0) | (ended ? 8 : 0);
        status(id, flags, Math.max(0, player.getCurrentPosition()), duration, 0);
        if (play) root.postDelayed(tick, 250);
    }

    private void fail(int error) {
        status(id, 0, 0, 0, error);
        release();
    }

    private void release() {
        root.removeCallbacks(tick);
        if (player != null) player.release();
        player = null;
        ready = buffering = ended = false;
        serial = duration = width = height = 0;
    }

    void close(boolean interrupted) {
        if (interrupted && id != 0) {
            status(id, 16, ready ? Math.max(0, player.getCurrentPosition()) : -1, duration, 0);
        }
        release();
        if (view != null) {
            TextureView old = view;
            old.setSurfaceTextureListener(null);
            root.post(() -> root.removeView(old));
            view = null;
        }
        id = 0;
        source = null;
    }

    @Override public boolean onSurfaceTextureDestroyed(SurfaceTexture texture) {
        release();
        return true;
    }
    @Override public void onSurfaceTextureSizeChanged(SurfaceTexture texture, int w, int h) {}
    @Override public void onSurfaceTextureUpdated(SurfaceTexture texture) {}
}
