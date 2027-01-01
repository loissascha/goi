package io.goi;

import android.app.Activity;
import android.content.pm.PackageManager;
import android.graphics.ImageFormat;
import android.hardware.camera2.*;
import android.hardware.camera2.params.StreamConfigurationMap;
import android.media.Image;
import android.media.ImageReader;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Size;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import org.json.JSONArray;
import org.json.JSONObject;

// Included only for -camera. Camera2 callbacks and image delivery run on a
// serial handler. Each session has a distinct token, including on reopen.
final class GoiCamera extends CameraDevice.StateCallback {
    private static native void init();
    private static native void failure(long token, int code);
    private static native void frame(long token, int width, int height, int rotation,
        ByteBuffer y, int ys, ByteBuffer u, ByteBuffer v, int cs, int step);
    private static final String CAMERA = android.Manifest.permission.CAMERA;
    private static final int REQUEST = 4208;
    private static Activity owner;
    private static boolean resumed, requesting;
    private static GoiCamera active;
    private static Handler handler;
    private final long token;
    private final String id;
    private final int width, height, sensor;
    private final boolean front;
    private CameraDevice device;
    private CameraCaptureSession session;
    private ImageReader reader;
    private boolean opening;

    static synchronized void attach(Activity activity) {
        if (handler == null) {
            try { init(); } catch (UnsatisfiedLinkError unused) { return; }
            HandlerThread thread = new HandlerThread("Goi camera");
            thread.start();
            handler = new Handler(thread.getLooper());
        }
        owner = activity;
    }

    static synchronized void resume(Activity a) {
        if (a != owner) return;
        resumed = true;
        if (active != null) active.start();
    }

    static synchronized void pause(Activity a) {
        if (a != owner) return;
        resumed = false;
        if (active != null && !requesting) active.end(-2);
    }

    static synchronized void detach(Activity a) {
        if (a != owner) return;
        if (active != null) active.end(-2);
        requesting = resumed = false;
        owner = null;
    }

    static synchronized void permission(Activity a, int code, int[] results) {
        if (a != owner || code != REQUEST) return;
        requesting = false;
        if (active == null) return;
        if (results.length == 0 || results[0] != PackageManager.PERMISSION_GRANTED) active.end(-3);
        else active.start();
    }

    private static Size[] sizes(CameraCharacteristics info) {
        StreamConfigurationMap map = info.get(CameraCharacteristics.SCALER_STREAM_CONFIGURATION_MAP);
        if (map == null) return new Size[0];
        Size[] list = map.getOutputSizes(ImageFormat.YUV_420_888);
        return list == null ? new Size[0] : list;
    }

    private static boolean valid(Size s) {
        return s.getWidth() <= 8192 && s.getHeight() <= 8192 &&
            (long)s.getWidth()*s.getHeight() <= 16777216;
    }

    // Called through JNI. Buffer storage belongs to Go for this call only.
    private static synchronized int command(int op, long token, String id, int w, int h,
                                            ByteBuffer out) throws Exception {
        if (op == 2) {
            if (active != null && active.token == token) active.end(0);
            return 0;
        }
        if (owner == null) return -1;
        CameraManager manager = owner.getSystemService(CameraManager.class);
        JSONArray list = new JSONArray();
        for (String key : manager.getCameraIdList()) {
            if (op == 1 && !id.isEmpty() && !key.equals(id)) continue;
            CameraCharacteristics info = manager.getCameraCharacteristics(key);
            Integer side = info.get(CameraCharacteristics.LENS_FACING);
            boolean front = side != null && side == CameraCharacteristics.LENS_FACING_FRONT;
            String label = front ? "Front camera" :
                side != null && side == CameraCharacteristics.LENS_FACING_BACK ? "Rear camera" : "External camera";
            JSONArray modes = new JSONArray();
            Size best = null;
            long score = Long.MAX_VALUE;
            for (Size s : sizes(info)) {
                if (!valid(s)) continue;
                long x = s.getWidth()-w, y = s.getHeight()-h;
                if (x*x+y*y < score) { best = s; score = x*x+y*y; }
                modes.put(new JSONObject().put("X",s.getWidth()).put("Y",s.getHeight()));
            }
            if (best == null) continue;
            if (op == 0) {
                list.put(new JSONObject().put("ID",key).put("Name",label).put("Sizes",modes));
            } else {
                if (active != null) return -4;
                Integer angle = info.get(CameraCharacteristics.SENSOR_ORIENTATION);
                active = new GoiCamera(token,key,best,front,angle == null ? 0 : angle);
                active.start();
                return 0;
            }
        }
        if (op == 1) return -5;
        byte[] data = list.toString().getBytes(StandardCharsets.UTF_8);
        out.put(data);
        return data.length;
    }

    private GoiCamera(long t, String key, Size s, boolean facing, int angle) {
        token = t;
        id = key;
        width = s.getWidth();
        height = s.getHeight();
        front = facing;
        sensor = angle;
    }

    private void start() {
        if (!resumed || opening || requesting) return;
        if (owner.checkSelfPermission(CAMERA) != PackageManager.PERMISSION_GRANTED) {
            requesting = true;
            owner.runOnUiThread(() -> {
                synchronized (GoiCamera.class) {
                    if (active != this || !resumed) { requesting = false; return; }
                    owner.requestPermissions(new String[]{CAMERA}, REQUEST);
                }
            });
            return;
        }
        opening = true;
        try {
            reader = ImageReader.newInstance(width,height,ImageFormat.YUV_420_888,3);
            reader.setOnImageAvailableListener(this::receive,handler);
            owner.getSystemService(CameraManager.class).openCamera(id,this,handler);
        } catch (Exception e) { end(-6); }
    }

    private void end(int code) {
        if (active != this) return;
        active = null;
        if (session != null) session.close();
        if (device != null) device.close();
        if (reader != null) reader.close();
        if (code != 0) failure(token,code);
    }

    @Override public void onOpened(CameraDevice d) {
        synchronized (GoiCamera.class) {
            if (active != this) { d.close(); return; }
            device = d;
            try {
                CaptureRequest.Builder request = d.createCaptureRequest(CameraDevice.TEMPLATE_PREVIEW);
                request.addTarget(reader.getSurface());
                d.createCaptureSession(Collections.singletonList(reader.getSurface()),
                    new CameraCaptureSession.StateCallback() {
                        @Override public void onConfigured(CameraCaptureSession s) {
                            synchronized (GoiCamera.class) {
                                if (active != GoiCamera.this) { s.close(); return; }
                                session = s;
                                try { s.setRepeatingRequest(request.build(),null,handler); }
                                catch (Exception e) { end(-7); }
                            }
                        }
                        @Override public void onConfigureFailed(CameraCaptureSession s) {
                            synchronized (GoiCamera.class) { end(-7); }
                        }
                    },handler);
            } catch (Exception e) { end(-7); }
        }
    }

    @Override public void onDisconnected(CameraDevice d) { onError(d,0); }
    @Override public void onError(CameraDevice d, int error) {
        synchronized (GoiCamera.class) { d.close(); end(-8); }
    }

    private void receive(ImageReader r) {
        synchronized (GoiCamera.class) {
            if (active != this) return;
            try (Image image = r.acquireLatestImage()) {
                if (image == null) return;
                Image.Plane[] p = image.getPlanes();
                int display = owner.getWindowManager().getDefaultDisplay().getRotation()*90;
                int rotation = (sensor + (front ? display : -display) + 360)%360;
                frame(token,image.getWidth(),image.getHeight(),rotation,
                    p[0].getBuffer().slice(),p[0].getRowStride(),
                    p[1].getBuffer().slice(),p[2].getBuffer().slice(),
                    p[1].getRowStride(),p[1].getPixelStride());
            } catch (RuntimeException e) { end(-9); }
        }
    }
}
