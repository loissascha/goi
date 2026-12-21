package io.goi;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioTrack;
import android.util.SparseArray;
import java.nio.ByteBuffer;

// Each worker owns a track. Share focus until the last worker closes.
final class GoiAudio extends BroadcastReceiver implements AudioManager.OnAudioFocusChangeListener {
    private static final SparseArray<AudioTrack> tracks = new SparseArray<>();
    private static int nextID;
    private static GoiAudio focus;
    private final Context context;
    private final AudioManager manager;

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
            if (focus == this && change < 0) interrupt();
        }
    }

    private static void abandonIfIdle() {
        if (tracks.size() == 0 && focus != null) {
            GoiAudio old = focus;
            focus = null;
            old.context.unregisterReceiver(old);
            old.manager.abandonAudioFocus(old);
        }
    }

    // Called with the class lock held across the Activity pause check.
    static int open(Context context, int rate, int channels) {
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
                try {
                    // This overload also supports our API 24 and 25 targets.
                    if (session.manager.requestAudioFocus(session, AudioManager.STREAM_MUSIC,
                            AudioManager.AUDIOFOCUS_GAIN) != AudioManager.AUDIOFOCUS_REQUEST_GRANTED) return -3;
                    focus = session;
                } finally {
                    if (focus == null) context.unregisterReceiver(session);
                }
            }
            track.play();
            do { nextID = (nextID + 1) & Integer.MAX_VALUE; }
            while (nextID == 0 || tracks.get(nextID) != null);
            tracks.put(nextID, track);
            track = null;
            return nextID;
        } finally {
            if (track != null) track.release();
            abandonIfIdle();
        }
    }

    // Never block a pause or another track waiting for the audio device.
    static synchronized int update(int op, int id, int target, ByteBuffer data) {
        AudioTrack track = tracks.get(id);
        if (track == null) return -100;
        switch (op) {
            case 1: return track.write(data, data.remaining(), AudioTrack.WRITE_NON_BLOCKING);
            // The unsigned frame counter wraps. Only compare within the final buffer.
            case 2: return track.getPlaybackHeadPosition() - target >= 0 ? 1 : 0;
            case 3:
                tracks.remove(id);
                try { track.release(); } finally { abandonIfIdle(); }
                return 0;
            default: return -1;
        }
    }

    static synchronized void interrupt() {
        while (tracks.size() != 0) update(3, tracks.keyAt(tracks.size() - 1), 0, null);
    }
}
