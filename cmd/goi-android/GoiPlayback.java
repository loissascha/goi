package io.goi;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.media.session.MediaSession;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;

// One user-started media session owns the foreground notification. Never
// reconstruct playback from an Intent or keep an Activity in the service.
public final class GoiPlayback extends Service {
    private static final String CHANNEL = "goi.playback";
    private static final int NOTICE = 1;
    private static MediaSession owner;
    private static int generation;
    private static boolean playing;
    private static GoiPlayback service;
    private PowerManager.WakeLock wake;

    static synchronized boolean start(Context app, MediaSession session) {
        if (owner != null) return owner == session;
        Intent intent = new Intent(app, GoiPlayback.class);
        try {
            if (Build.VERSION.SDK_INT >= 26) {
                if (app.startForegroundService(intent) == null) return false;
            } else if (app.startService(intent) == null) return false;
        } catch (IllegalStateException | SecurityException denied) {
            return false;
        }
        generation++;
        owner = session;
        playing = true;
        return true;
    }

    static synchronized boolean owns(MediaSession session) {
        return session != null && owner == session;
    }

    static synchronized void update(MediaSession session, boolean active) {
        if (!owns(session) || playing == active) return;
        playing = active;
        if (service != null) service.refresh();
    }

    static synchronized void finish(Context app, MediaSession session) {
        if (!owns(session)) return;
        owner = null;
        if (service != null) {
            service.releaseWake();
            service.stopForeground(STOP_FOREGROUND_REMOVE);
            service = null;
        }
        app.stopService(new Intent(app, GoiPlayback.class));
    }

    private PendingIntent action(String name) {
        Intent intent = new Intent(this, GoiPlayback.class).setAction(name)
                .putExtra("generation", generation);
        return PendingIntent.getService(this, generation, intent, PendingIntent.FLAG_IMMUTABLE);
    }

    private void releaseWake() {
        if (wake != null && wake.isHeld()) wake.release();
    }

    private void refresh() {
        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= 26) {
            getSystemService(NotificationManager.class).createNotificationChannel(
                new NotificationChannel(CHANNEL, "Playback", NotificationManager.IMPORTANCE_LOW));
            b = new Notification.Builder(this, CHANNEL);
        } else b = new Notification.Builder(this);
        Intent open = new Intent(this, GoiActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        b.setContentTitle(getApplicationInfo().loadLabel(getPackageManager()))
            .setContentText(playing ? "Playing" : "Paused")
            .setContentIntent(PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_IMMUTABLE))
            .setSmallIcon(android.R.drawable.ic_media_play).setOnlyAlertOnce(true).setOngoing(true)
            .setStyle(new Notification.MediaStyle().setMediaSession(owner.getSessionToken())
                    .setShowActionsInCompactView(0, 1))
            .addAction(playing ? android.R.drawable.ic_media_pause : android.R.drawable.ic_media_play,
                    playing ? "Pause" : "Play", action(playing ? "pause" : "play"))
            .addAction(android.R.drawable.ic_delete, "Stop", action("stop"));
        startForeground(NOTICE, b.build());
        if (wake == null) wake = getSystemService(PowerManager.class)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "goi:playback");
        if (playing && !wake.isHeld()) wake.acquire();
        if (!playing) releaseWake();
    }

    @Override public int onStartCommand(Intent intent, int flags, int startId) {
        synchronized (GoiPlayback.class) {
            if (owner == null) {
                stopSelf(startId);
                return START_NOT_STICKY;
            }
            service = this;
            refresh();
            if (intent != null && intent.getIntExtra("generation", -1) == generation) {
                android.media.session.MediaController.TransportControls controls =
                        owner.getController().getTransportControls();
                if ("stop".equals(intent.getAction())) controls.stop();
                else if ("pause".equals(intent.getAction())) controls.pause();
                else if ("play".equals(intent.getAction())) controls.play();
            }
        }
        return START_NOT_STICKY;
    }

    @Override public void onDestroy() {
        synchronized (GoiPlayback.class) {
            releaseWake();
            if (service == this) {
                service = null;
                if (owner != null) owner.getController().getTransportControls().stop();
                owner = null;
            }
        }
        super.onDestroy();
    }

    @Override public IBinder onBind(Intent intent) { return null; }
}
