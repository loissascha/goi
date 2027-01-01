package io.goi;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.res.Configuration;
import android.content.res.TypedArray;
import android.graphics.drawable.Drawable;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.Rect;
import android.view.accessibility.AccessibilityEvent;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityNodeProvider;
import android.view.accessibility.AccessibilityManager;
import android.util.SparseArray;
import org.json.JSONArray;
import org.json.JSONObject;
import android.os.Build;
import android.os.Bundle;
import android.media.AudioDeviceInfo;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import java.nio.ByteBuffer;
import android.text.InputType;
import android.text.Editable;
import android.text.Selection;
import android.view.ActionMode;
import android.view.InputDevice;
import android.view.Menu;
import android.view.MenuItem;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.VelocityTracker;
import android.widget.OverScroller;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.WindowInsets;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.ExtractedText;
import android.view.inputmethod.ExtractedTextRequest;
import android.view.inputmethod.InputConnection;
import android.view.inputmethod.InputMethodManager;
import java.nio.charset.StandardCharsets;

public final class GoiActivity extends Activity {
    private static final boolean MIC_ENABLED = false;
    private static native void runApp(String files, String cache);
    private static native void waitRedraw();
    private static native void initEmoji();
    private static native void initIcons();
    private static native void initClipboard();
    private static native void initMicrophone();
    private static native void initPlayback();
    private static native int draw(Bitmap bitmap, float density, boolean fresh, boolean focused, int[] handles);
    private static native boolean event(int kind, int id, float x, float y, byte[] text);
    private static native void deleteSurrounding(int before, int after, boolean codePoints);
    private static native String editorText(int[] selection);
    private static native byte[] accessibility(boolean force);
    private static native float accessibilityScale();
    private static native boolean accessibilityAction(byte[] key, int action);

    // One Go application per process. A recreated Activity can reattach
    // without restarting main or retaining a reference to the old View.
    private static volatile Surface current;
    static GoiActivity documentActivity(boolean allowPaused) {
        Surface view = current;
        return view == null || (!allowPaused && view.paused) ? null : (GoiActivity)view.getContext();
    }

    private static byte[] documents(byte[] request) throws Exception {
        return GoiDocuments.request(request);
    }

    @Override protected void onActivityResult(int request, int result, android.content.Intent data) {
        super.onActivityResult(request, result, data);
        GoiDocuments.result(request, result, data);
    }
    private static boolean running;
    private Surface surface;
    static {
        System.loadLibrary("goi");
        initEmoji();
        try { initIcons(); } catch (UnsatisfiedLinkError unused) {} // optional goi/icons
        initClipboard();
        // The sound package is optional, even in apps declaring RECORD_AUDIO.
        try { initPlayback(); } catch (UnsatisfiedLinkError unused) {}
        if (MIC_ENABLED) try { initMicrophone(); } catch (UnsatisfiedLinkError unused) {}
        Thread notifier = new Thread(() -> {
            for (;;) {
                waitRedraw();
                Surface view = current;
                if (view != null) view.postInvalidateOnAnimation();
            }
        }, "Goi redraw");
        notifier.setDaemon(true);
        notifier.start();
    }

    private static int playback(int op, int id, int rate, int channels, ByteBuffer buffer) {
        Surface view = current;
        if (op == 0) {
            synchronized (GoiAudio.class) {
                if (view == null || view != current || view.paused) return -100;
                return GoiAudio.open(view.getContext().getApplicationContext(), rate, channels, id != 0);
            }
        }
        return GoiAudio.update(op, id, rate, buffer);
    }

    private static final int MIC_REQUEST = 4207;
    private static final String MIC = android.Manifest.permission.RECORD_AUDIO;
    private static AudioRecord recorder;
    private static boolean requesting, denied;
    private static AudioDeviceInfo[] inputs(Surface view) {
        return view.getContext().getSystemService(AudioManager.class)
            .getDevices(AudioManager.GET_DEVICES_INPUTS);
    }

    private static String inputName(AudioDeviceInfo d) {
        String kind;
        switch (d.getType()) {
            case AudioDeviceInfo.TYPE_BUILTIN_MIC: kind = "Built-in mic"; break;
            case AudioDeviceInfo.TYPE_WIRED_HEADSET: kind = "Wired headset"; break;
            case AudioDeviceInfo.TYPE_BLUETOOTH_SCO: kind = "Bluetooth"; break;
            case AudioDeviceInfo.TYPE_USB_DEVICE:
            case AudioDeviceInfo.TYPE_USB_HEADSET: kind = "USB"; break;
            default: kind = "Input"; break;
        }
        return kind + " #" + d.getId() + " · " + d.getProductName();
    }

    // Called from Go workers. The direct buffer is valid only for this call.
    // Operations: 0 list, 1 open, 2 read, 3 release. There is one active input.
    private static synchronized int microphone(int op, int id, int rate, int channels, ByteBuffer buffer) {
        if (op == 3) {
            if (recorder != null) recorder.release();
            recorder = null;
            return 0;
        }
        Surface view = current;
        if (view == null) return -1;
        if (op == 0) {
            org.json.JSONArray list = new org.json.JSONArray();
            for (AudioDeviceInfo d : inputs(view)) {
                if (d.getType() == AudioDeviceInfo.TYPE_TELEPHONY) continue;
                list.put(new org.json.JSONArray().put(Integer.toString(d.getId())).put(inputName(d)));
            }
            byte[] data = list.toString().getBytes(StandardCharsets.UTF_8);
            buffer.put(data);
            return data.length;
        }
        if (op == 2) {
            if (recorder == null) return -100;
            return recorder.read(buffer, buffer.capacity(), AudioRecord.READ_NON_BLOCKING);
        }
        if (requesting) return 1;
        if (denied) { denied = false; return -2; }
        if (view.paused) return 2;
        Activity activity = (Activity)view.getContext();
        if (activity.checkSelfPermission(MIC) != android.content.pm.PackageManager.PERMISSION_GRANTED) {
            requesting = true;
            if (!view.post(() -> {
                synchronized (GoiActivity.class) {
                    if (current != view || view.paused) { requesting = false; denied = true; return; }
                    activity.requestPermissions(new String[]{MIC}, MIC_REQUEST);
                }
            })) { requesting = false; return -1; }
            return 1;
        }
        int mask = channels == 1 ? AudioFormat.CHANNEL_IN_MONO : AudioFormat.CHANNEL_IN_STEREO;
        int encoding = AudioFormat.ENCODING_PCM_16BIT;
        int min = AudioRecord.getMinBufferSize(rate, mask, encoding);
        if (min <= 0) return -3;
        recorder = new AudioRecord(MediaRecorder.AudioSource.MIC, rate, mask, encoding,
            Math.max(min, (rate / 10) * channels * 2));
        if (recorder.getState() != AudioRecord.STATE_INITIALIZED) return -3;
        if (id != 0) {
            AudioDeviceInfo selected = null;
            for (AudioDeviceInfo d : inputs(view)) if (d.getId() == id) selected = d;
            if (selected == null || !recorder.setPreferredDevice(selected)) return -4;
        }
        recorder.startRecording();
        return recorder.getRecordingState() == AudioRecord.RECORDSTATE_RECORDING ? 0 : -3;
    }

    @Override public void onRequestPermissionsResult(int code, String[] permissions, int[] results) {
        super.onRequestPermissionsResult(code, permissions, results);
        // CAMERA: GoiCamera.permission(this, code, results);
        if (code == MIC_REQUEST) synchronized (GoiActivity.class) {
            denied = results.length == 0 || results[0] != android.content.pm.PackageManager.PERMISSION_GRANTED;
            requesting = false;
        }
    }

    // Called from Go, including workers. Only read actual text on request;
    // never resolve a clipboard URI or inspect contents to populate the menu.
    private static byte[] clipboard(byte[] write) {
        Surface view = current;
        if (view == null || !view.foreground) return null;
        ClipboardManager manager = view.clipboard;
        if (write != null) {
            manager.setPrimaryClip(ClipData.newPlainText("", new String(write, StandardCharsets.UTF_8)));
            return new byte[0];
        }
        ClipData clip = manager.getPrimaryClip();
        if (clip == null || clip.getItemCount() == 0) return null;
        CharSequence value = clip.getItemAt(0).getText();
        return value == null ? null : value.toString().getBytes(StandardCharsets.UTF_8);
    }

    // Called by goi/icons on a cache miss. Never retain a View or Activity.
    private static int[] systemIcon(int kind, String value, int size) throws Exception {
        GoiActivity a = documentActivity(true);
        if (a == null) return null;
        android.content.pm.PackageManager pm = a.getPackageManager();
        android.graphics.drawable.Drawable drawable = null;
        switch (kind) {
            case 0:
                int id = android.R.drawable.class.getField(value).getInt(null);
                drawable = a.getDrawable(id);
                break;
            case 1:
                drawable = pm.getApplicationIcon(value);
                break;
            case 2:
                android.content.pm.ResolveInfo info = pm.resolveActivity(
                    new Intent(Intent.ACTION_VIEW).setType(value),
                    android.content.pm.PackageManager.MATCH_DEFAULT_ONLY);
                if (info != null && !"android".equals(info.activityInfo.packageName))
                    drawable = info.loadIcon(pm);
                break;
            case 3:
                android.net.Uri uri = android.net.Uri.parse(value);
                android.content.pm.ProviderInfo provider = pm.resolveContentProvider(uri.getAuthority(), 0);
                if (provider == null) return null;
                String column = android.provider.DocumentsContract.Document.COLUMN_ICON;
                try (android.database.Cursor c = a.getContentResolver().query(uri,
                        new String[]{column}, null, null, null)) {
                    if (c != null && c.moveToFirst() && !c.isNull(0))
                        drawable = pm.getDrawable(provider.packageName, c.getInt(0), provider.applicationInfo);
                }
                if (drawable == null) drawable = provider.loadIcon(pm);
                break;
        }
        if (drawable == null) return null;
        Bitmap bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888);
        int w = Math.max(1, drawable.getIntrinsicWidth()), h = Math.max(1, drawable.getIntrinsicHeight());
        int dx = (size - w * size / Math.max(w,h)) / 2, dy = (size - h * size / Math.max(w,h)) / 2;
        drawable.setBounds(dx, dy, size-dx, size-dy);
        drawable.draw(new Canvas(bitmap));
        int[] pixels = new int[size*size];
        bitmap.getPixels(pixels, 0, size, 0, 0, size, size);
        bitmap.recycle();
        return pixels;
    }

    // Called on a glyph cache miss. Use Android's installed emoji font.
    private static int[] emoji(int codePoint, int size) {
        String s = new String(Character.toChars(codePoint));
        Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        paint.setTextSize(size);
        if (!paint.hasGlyph(s)) return null;
        Rect bounds = new Rect();
        paint.getTextBounds(s, 0, s.length(), bounds);
        if (bounds.isEmpty()) return null;
        Bitmap bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888);
        Canvas canvas = new Canvas(bitmap);
        canvas.translate(size / 2f, size / 2f);
        float scale = (float)size / Math.max(bounds.width(), bounds.height());
        canvas.scale(scale, scale);
        canvas.drawText(s, -bounds.exactCenterX(), -bounds.exactCenterY(), paint);
        int[] pixels = new int[size * size];
        bitmap.getPixels(pixels, 0, size, 0, 0, size, size);
        bitmap.recycle();
        return pixels;
    }

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        surface = new Surface(this);
        current = surface;
        // Android 16 no longer calls onBackPressed for target SDK 36.
        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::onBackPressed);
        }
        // CAMERA: GoiCamera.attach(this);
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            getWindow().getDecorView().setOnApplyWindowInsetsListener((view, insets) -> {
                Insets i = insets.getInsets(WindowInsets.Type.systemBars() |
                    WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                view.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        android.widget.FrameLayout root = new android.widget.FrameLayout(this);
        // The transparent video cutout can be larger than the fitted TextureView.
        // Letterbox and pillarbox bars must not inherit the Activity theme.
        root.setBackgroundColor(0xff000000);
        root.addView(surface);
        setContentView(root);
        surface.requestFocus();
        if (state == null) openURL(getIntent());
        if (!running) {
            running = true;
            startApp(getFilesDir().getAbsolutePath(), getCacheDir().getAbsolutePath());
        }
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        openURL(intent);
    }

    private void openURL(Intent intent) {
        if (Intent.ACTION_VIEW.equals(intent.getAction()) && intent.getDataString() != null) {
            event(15, 0, 0, 0, intent.getDataString().getBytes(StandardCharsets.UTF_8));
            surface.invalidate();
        }
    }

    private static void startApp(String files, String cache) {
        new Thread(() -> {
            runApp(files, cache);
            new android.os.Handler(android.os.Looper.getMainLooper()).post(() -> {
                running = false;
                Surface view = current;
                if (view != null) ((Activity)view.getContext()).finish();
            });
        }, "Goi main").start();
    }

    @Override protected void onResume() {
        super.onResume();
        surface.paused = false;
        if (surface.browser != null) surface.browser.pause(false);
        // CAMERA: GoiCamera.resume(this);
        surface.invalidate();
    }

    @Override protected void onPause() {
        surface.paused = true;
        if (surface.browser != null) surface.browser.pause(true);
        surface.stopFling();
        if (surface.video != null) {
            surface.video.leaveActivity(isFinishing());
            surface.video = null;
            surface.bitmap = null;
        }
        // CAMERA: GoiCamera.pause(this);
        if (current == surface) microphone(3, 0, 0, 0, null);
        if (current == surface) GoiAudio.leaveActivity(isFinishing());
        surface.dismissEditing();
        event(4, 0, 0, 0, null);
        super.onPause();
    }

    @Override public boolean dispatchKeyEvent(KeyEvent key) {
        // Consume foreground media keys before Android forwards unhandled
        // keys to a session. Leave D-pad, system volume and text alone.
        if (surface != null && !surface.paused && surface.video != null &&
                surface.video.mediaKey(key)) return true;
        return super.dispatchKeyEvent(key);
    }

    @Override public void onBackPressed() {
        if (surface.menu != null) {
            surface.dismissEditing();
            surface.invalidate();
            return;
        }
        event(5, 0, 0, 0, null);
        surface.invalidate();
    }

    @Override protected void onDestroy() {
        if (surface.browser != null) surface.browser.close();
        if (isFinishing() && current == surface) GoiDocuments.cancelPending();
        // CAMERA: GoiCamera.detach(this);
        if (current == surface) {
            current = null;
            if (isFinishing()) event(6, 0, 0, 0, null);
        }
        super.onDestroy();
    }

    private static final class Surface extends View {
        private Reader reader;
        @Override public AccessibilityNodeProvider getAccessibilityNodeProvider() { return reader; }
        @Override public boolean dispatchHoverEvent(MotionEvent e) {
            if (reader != null && getContext().getSystemService(AccessibilityManager.class).isTouchExplorationEnabled()) {
                int hit = -1;
                if (e.getActionMasked() != MotionEvent.ACTION_HOVER_EXIT) {
                    for (int i = reader.order.size() - 1; i >= 0; --i) {
                        int id = reader.order.get(i);
                        if (reader.bounds(reader.nodes.get(id)).contains((int)e.getX(), (int)e.getY())) {
                            hit = id;
                            break;
                        }
                    }
                }
                if (hit != reader.hover) {
                    reader.notifyNode(hit, AccessibilityEvent.TYPE_VIEW_HOVER_ENTER);
                    reader.notifyNode(reader.hover, AccessibilityEvent.TYPE_VIEW_HOVER_EXIT);
                    reader.hover = hit;
                }
                return hit != -1;
            }
            return super.dispatchHoverEvent(e);
        }

        private final class Reader extends AccessibilityNodeProvider {
            SparseArray<JSONObject> nodes = new SparseArray<>();
            java.util.ArrayList<Integer> order = new java.util.ArrayList<>();
            java.util.HashMap<String,Integer> ids = new java.util.HashMap<>();
            int serial, focus = -1, hover = -1, keyboard = -1;
            float scale;

            void update(JSONObject snapshot, float density) {
                scale = density;
                java.util.HashMap<String,Integer> next = new java.util.HashMap<>();
                SparseArray<JSONObject> visible = new SparseArray<>();
                order.clear();
                int current = -1;
                JSONArray list = snapshot.optJSONArray("Nodes");
                for (int i = 0; list != null && i < list.length(); ++i) {
                    JSONObject node = list.optJSONObject(i);
                    if (node == null || node.optBoolean("Hidden")) continue;
                    String key = node.optString("ID");
                    Integer id = ids.get(key);
                    if (id == null) id = ++serial;
                    next.put(key, id);
                    visible.put(id, node);
                    order.add(id);
                    if (node.optBoolean("Focused")) current = id;
                }
                if (visible.get(focus) == null) {
                    notifyNode(focus, AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED);
                    focus = -1;
                }
                if (visible.get(hover) == null) hover = -1;
                ids = next;
                nodes = visible;
                if (keyboard != current) notifyNode(current, AccessibilityEvent.TYPE_VIEW_FOCUSED);
                keyboard = current;
                sendAccessibilityEvent(AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED);
            }
            Rect bounds(JSONObject n) {
                int x = n.optInt("X"), y = n.optInt("Y");
                return new Rect(Math.round(x*scale), Math.round(y*scale),
                    Math.round((x+n.optInt("Width"))*scale), Math.round((y+n.optInt("Height"))*scale));
            }
            void notifyNode(int id, int kind) {
                if (nodes.get(id) == null || getParent() == null) return;
                AccessibilityEvent event = AccessibilityEvent.obtain(kind);
                event.setSource(Surface.this, id);
                event.setPackageName(getContext().getPackageName());
                event.setClassName("android.view.View");
                getParent().requestSendAccessibilityEvent(Surface.this, event);
            }
            @Override public AccessibilityNodeInfo findFocus(int kind) {
                int id = kind == AccessibilityNodeInfo.FOCUS_ACCESSIBILITY ? focus : keyboard;
                return id == -1 ? null : createAccessibilityNodeInfo(id);
            }
            @Override public AccessibilityNodeInfo createAccessibilityNodeInfo(int id) {
                if (id == HOST_VIEW_ID) {
                    AccessibilityNodeInfo host = AccessibilityNodeInfo.obtain(Surface.this);
                    Surface.this.onInitializeAccessibilityNodeInfo(host);
                    for (int child : order) host.addChild(Surface.this, child);
                    return host;
                }
                JSONObject n = nodes.get(id);
                if (n == null) return null;
                AccessibilityNodeInfo info = AccessibilityNodeInfo.obtain(Surface.this, id);
                info.setParent(Surface.this);
                info.setPackageName(getContext().getPackageName());
                String role = n.optString("Role");
                String widget = "TextView";
                switch (role) {
                case "button": widget = "Button"; break;
                case "slider": widget = "SeekBar"; break;
                case "radio": widget = "RadioButton"; break;
                case "checkbox": widget = "CheckBox"; break;
                case "switch": widget = "Switch"; break;
                case "text": case "textarea": widget = "EditText"; break;
                }
                info.setClassName("android.widget."+widget);
                info.setContentDescription((n.optString("Name")+" "+n.optString("Description")).trim());
                info.setPassword(n.optBoolean("Password"));
                info.setMultiLine(role.equals("textarea"));
                if (role.equals("slider") && n.optDouble("Maximum") > n.optDouble("Minimum")) {
                    info.setRangeInfo(AccessibilityNodeInfo.RangeInfo.obtain(
                        AccessibilityNodeInfo.RangeInfo.RANGE_TYPE_FLOAT,
                        (float)n.optDouble("Minimum"), (float)n.optDouble("Maximum"), (float)n.optDouble("Current")));
                    info.setScrollable(true);
                }
                if (!info.isPassword()) info.setText(n.optString("Value"));
                info.setCheckable(role.equals("checkbox") || role.equals("switch") || role.equals("radio"));
                info.setChecked(n.optBoolean("Checked"));
                info.setEnabled(!n.optBoolean("Disabled"));
                info.setFocused(n.optBoolean("Focused"));
                info.setAccessibilityFocused(focus == id);
                info.addAction(focus == id ? AccessibilityNodeInfo.ACTION_CLEAR_ACCESSIBILITY_FOCUS :
                    AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS);
                JSONArray actions = n.optJSONArray("Actions");
                for (int i = 0; actions != null && i < actions.length(); ++i) {
                    switch (actions.optString(i)) {
                    case "focus": info.setFocusable(true); info.addAction(AccessibilityNodeInfo.ACTION_FOCUS); break;
                    case "activate": info.setClickable(true); info.addAction(AccessibilityNodeInfo.ACTION_CLICK); break;
                    case "increment": info.addAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD); break;
                    case "decrement": info.addAction(AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD); break;
                    }
                }
                Rect r = bounds(n);
                info.setBoundsInParent(r);
                int[] location = new int[2];
                getLocationOnScreen(location);
                r.offset(location[0], location[1]);
                info.setBoundsInScreen(r);
                info.setVisibleToUser(isShown());
                return info;
            }
            @Override public boolean performAction(int id, int action, android.os.Bundle args) {
                if (id == HOST_VIEW_ID) return Surface.this.performAccessibilityAction(action, args);
                JSONObject n = nodes.get(id);
                if (n == null) return false;
                int cmd;
                switch (action) {
                case AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS:
                    if (focus == id) return false;
                    notifyNode(focus, AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED);
                    focus = id;
                    notifyNode(id, AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUSED);
                    return true;
                case AccessibilityNodeInfo.ACTION_CLEAR_ACCESSIBILITY_FOCUS:
                    if (focus != id) return false;
                    focus = -1;
                    notifyNode(id, AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUS_CLEARED);
                    return true;
                case AccessibilityNodeInfo.ACTION_FOCUS: cmd = 0; break;
                case AccessibilityNodeInfo.ACTION_CLICK: cmd = 1; break;
                case AccessibilityNodeInfo.ACTION_SCROLL_FORWARD: cmd = 2; break;
                case AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD: cmd = 3; break;
                default: return false;
                }
                return accessibilityAction(n.optString("ID").getBytes(StandardCharsets.UTF_8), cmd);
            }
        }
        final ClipboardManager clipboard;
        volatile boolean foreground;
        boolean immersive;
        // Go supplies flags and two (x, top, height) triples in view pixels.
        static final int RANGE = 1, HAS_TEXT = 2, PASSWORD = 4, READ_ONLY = 8;
        final int[] handles = new int[7];
        final Drawable left, right, insertion;
        ActionMode menu;
        boolean showHandles, menuRequested, held, touching;
        final OverScroller scroller;
        final ViewConfiguration config;
        VelocityTracker velocity;
        int flingX, flingY;
        int dragging, menuFlags;
        float offsetX, offsetY;
        Bitmap bitmap;
        GoiVideo video;
        GoiBrowser browser;
        volatile boolean paused;
        boolean editing, multiline, password, nextField, movingField;
        final boolean television;
        boolean remoteEditor;
        EditorConnection connection;
        final Runnable hold = () -> {
            held = true;
            event(9, 0, 0, 0, null);
            postInvalidateOnAnimation();
        };
        Surface(Activity activity) {
            super(activity);
            scroller = new OverScroller(activity);
            config = ViewConfiguration.get(activity);
            television = (getResources().getConfiguration().uiMode & Configuration.UI_MODE_TYPE_MASK)
                == Configuration.UI_MODE_TYPE_TELEVISION;
            clipboard = activity.getSystemService(ClipboardManager.class);
            TypedArray a = activity.obtainStyledAttributes(new int[]{
                android.R.attr.textSelectHandleLeft, android.R.attr.textSelectHandleRight,
                android.R.attr.textSelectHandle});
            left = handle(a.getDrawable(0));
            right = handle(a.getDrawable(1));
            insertion = handle(a.getDrawable(2));
            a.recycle();
            setFocusableInTouchMode(true);
        }

        private Drawable handle(Drawable icon) {
            if (icon != null && icon.getIntrinsicWidth() > 0 && icon.getIntrinsicHeight() > 0)
                return icon.mutate();
            android.graphics.drawable.GradientDrawable dot = new android.graphics.drawable.GradientDrawable();
            int size = Math.round(20 * getResources().getDisplayMetrics().density);
            dot.setSize(size, size);
            dot.setShape(android.graphics.drawable.GradientDrawable.OVAL);
            dot.setColor(0xff80cbc4);
            return dot;
        }

        void finishMenu() {
            if (menu != null) menu.finish();
        }

        void dismissEditing() {
            removeCallbacks(hold);
            showHandles = menuRequested = held = touching = false;
            dragging = 0;
            finishMenu();
        }

        boolean command(int action) {
            if ((handles[0] & PASSWORD) != 0 && (action == 1 || action == 2)) return false;
            if ((handles[0] & READ_ONLY) != 0 && (action == 1 || action == 3)) return false;
            finishMenu();
            showHandles = menuRequested = action == 4;
            event(11, action, 0, 0, null);
            postInvalidateOnAnimation();
            return true;
        }

        final ActionMode.Callback2 actions = new ActionMode.Callback2() {
            @Override public boolean onCreateActionMode(ActionMode mode, Menu items) {
                menuFlags = handles[0];
                boolean writable = (menuFlags & READ_ONLY) == 0;
                if ((menuFlags & (RANGE | PASSWORD)) == RANGE) {
                    if (writable) add(items, 1, android.R.string.cut);
                    add(items, 2, android.R.string.copy);
                }
                if (writable && clipboard.hasPrimaryClip()) add(items, 3, android.R.string.paste);
                if ((menuFlags & HAS_TEXT) != 0) add(items, 4, android.R.string.selectAll);
                return items.size() != 0;
            }
            private void add(Menu items, int id, int label) {
                items.add(Menu.NONE, id, id, label).setShowAsAction(MenuItem.SHOW_AS_ACTION_IF_ROOM);
            }
            @Override public boolean onPrepareActionMode(ActionMode mode, Menu items) { return false; }
            @Override public boolean onActionItemClicked(ActionMode mode, MenuItem item) {
                return command(item.getItemId());
            }
            @Override public void onDestroyActionMode(ActionMode mode) {
                if (menu == mode) menu = null;
            }
            @Override public void onGetContentRect(ActionMode mode, View v, Rect rect) {
                rect.setEmpty();
                for (int i = 1; i <= 4; i += 3) {
                    if (handles[i+2] > 0) rect.union(handles[i], handles[i+1],
                        handles[i]+1, handles[i+1]+handles[i+2]);
                }
                // Near the top of the screen Android places the menu below
                // the text. Keep both drag targets clear in that case too.
                rect.union(left.getBounds());
                rect.union(right.getBounds());
                rect.union(insertion.getBounds());
            }
        };

        void updateMenu() {
            if (!showHandles || touching || !foreground || !isAttachedToWindow() ||
                    (handles[3] == 0 && handles[6] == 0)) {
                finishMenu();
                return;
            }
            if (menu != null && menuFlags != handles[0]) finishMenu();
            if (menu != null) menu.invalidateContentRect();
            else if (menuRequested) menu = startActionMode(actions, ActionMode.TYPE_FLOATING);
            menuRequested = false;
        }

        void paintHandle(Canvas canvas, Drawable icon, int i, float anchor) {
            icon.setBounds(0, 0, 0, 0);
            if (!showHandles || i < 0 || handles[i+2] <= 0) return;
            int w = icon.getIntrinsicWidth(), h = icon.getIntrinsicHeight();
            int x = handles[i] - Math.round(w * anchor), y = handles[i+1] + handles[i+2];
            x = Math.max(0, Math.min(getWidth()-w, x));
            y = Math.max(0, Math.min(getHeight()-h, y));
            icon.setBounds(x, y, x+w, y+h);
            icon.draw(canvas);
        }

        float distance(Drawable icon, MotionEvent e) {
            Rect r = icon.getBounds();
            if (r.isEmpty() || e.getY() < r.top) return Float.MAX_VALUE;
            return (float)Math.hypot(e.getX()-r.centerX(), e.getY()-r.centerY());
        }

        boolean dragHandle(MotionEvent e, float density) {
            int a = e.getActionMasked();
            if (a == MotionEvent.ACTION_DOWN && showHandles) {
                float l = distance(left,e), r = distance(right,e), c = distance(insertion,e);
                if (Math.min(c, Math.min(l,r)) > 22*density) return false;
                dragging = c < Math.min(l,r) ? 2 : l < r ? -1 : 1;
                int i = dragging == 1 ? 4 : 1;
                offsetX = handles[i] - e.getX();
                offsetY = handles[i+1] + handles[i+2]/2f - e.getY();
                finishMenu();
                touching = true;
            }
            if (dragging == 0) return false;
            if (a == MotionEvent.ACTION_MOVE || a == MotionEvent.ACTION_UP) {
                event(10, dragging, (e.getX()+offsetX)/density, (e.getY()+offsetY)/density, null);
            }
            if (a == MotionEvent.ACTION_UP || a == MotionEvent.ACTION_CANCEL) {
                dragging = 0;
                touching = false;
                menuRequested = a == MotionEvent.ACTION_UP;
            }
            postInvalidateOnAnimation();
            return true;
        }

        @Override public void onWindowFocusChanged(boolean focused) {
            super.onWindowFocusChanged(focused);
            foreground = focused;
            if (!focused) {
                remoteEditor = false;
                dismissEditing();
                stopFling();
                event(4, 0, 0, 0, null);
            } else if (television) {
                event(12, 0, 0, 0, null);
            }
            invalidate();
        }

        @Override protected void onDraw(Canvas canvas) {
            int w = getWidth(), h = getHeight();
            if (paused || w <= 0 || h <= 0) return;
            boolean fresh = bitmap == null || bitmap.getWidth() != w || bitmap.getHeight() != h;
            if (fresh) bitmap = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
            float density = getResources().getDisplayMetrics().density;
            if (scroller.computeScrollOffset()) {
                int x = scroller.getCurrX(), y = scroller.getCurrY();
                event(14, 0, (x-flingX)/density, (y-flingY)/density, null);
                flingX = x;
                flingY = y;
                if (!scroller.isFinished()) postInvalidateOnAnimation();
            }
            int flags = GoiActivity.draw(bitmap, density, fresh, hasWindowFocus(), handles);
            if (getContext().getSystemService(AccessibilityManager.class).isEnabled()) {
                float scale = accessibilityScale();
                byte[] snapshot = accessibility(reader == null || scale != reader.scale);
                if (snapshot != null) {
                    try {
                        JSONObject data = new JSONObject(new String(snapshot, StandardCharsets.UTF_8));
                        if (reader == null) {
                            reader = new Reader();
                            setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_YES);
                        }
                        reader.update(data, scale);
                    } catch (org.json.JSONException invalid) {
                        android.util.Log.w("Goi", "Invalid accessibility data", invalid);
                    }
                }
            }
            if (flags < 0) throw new IllegalStateException("Goi: invalid bitmap");
            if (immersive != ((flags & 64) != 0)) {
                immersive = !immersive;
                post(() -> setSystemUiVisibility(immersive ?
                    SYSTEM_UI_FLAG_IMMERSIVE_STICKY | SYSTEM_UI_FLAG_FULLSCREEN |
                    SYSTEM_UI_FLAG_HIDE_NAVIGATION : SYSTEM_UI_FLAG_VISIBLE));
            }
            if ((flags & 32) != 0 || GoiVideo.hasDetached()) {
                if (video == null) video = GoiVideo.attach((android.widget.FrameLayout)getParent());
                video.update();
            }
            canvas.drawBitmap(bitmap, 0, 0, null);
            if ((flags & 8192) != 0) {
                if (browser == null) browser = new GoiBrowser((android.widget.FrameLayout)getParent());
                browser.update();
            }
            boolean range = (handles[0] & RANGE) != 0;
            if ((flags & 8) != 0 || range && held) showHandles = true;
            if (!touching && showHandles && (held || range && (flags & 8) != 0)) {
                menuRequested = true;
                held = false;
            }
            paintHandle(canvas, left, range ? 1 : -1, .75f);
            paintHandle(canvas, right, 4, .25f);
            paintHandle(canvas, insertion, range ? -1 : 1, .5f);
            if (menu != null || menuRequested) post(this::updateMenu);
            if ((flags & 1) != 0) postInvalidateOnAnimation();
            boolean wantsEditor = (flags & 2) != 0;
            boolean wantsLines = (flags & 4) != 0;
            boolean wantsPassword = (handles[0] & PASSWORD) != 0;
            boolean wantsNext = (flags & (1 << 15)) != 0;
            boolean restart = (flags & (1 << 16)) != 0 || movingField || wantsNext != nextField || wantsEditor != editing || wantsLines != multiline || wantsPassword != password;
            movingField = false;
            if (restart) connection = null;
            else if ((flags & 16) != 0 && connection != null) connection.refresh();
            if (connection != null && connection.monitorCaret &&
                    (connection.caretX != handles[1] || connection.caretY != handles[2] ||
                     connection.caretH != handles[3])) connection.updateCaret();
            if (restart || (flags & 8) != 0) {
                editing = wantsEditor;
                multiline = wantsLines;
                nextField = wantsNext;
                password = wantsPassword;
                post(() -> {
                    InputMethodManager ime = getContext().getSystemService(InputMethodManager.class);
                    if (restart) ime.restartInput(this);
                    if (editing) ime.showSoftInput(this, 0);
                    else ime.hideSoftInputFromWindow(getWindowToken(), 0);
                });
            }
        }

        void stopFling() {
            scroller.forceFinished(true);
            if (velocity != null) velocity.recycle();
            velocity = null;
        }

        private void fling(int id) {
            velocity.computeCurrentVelocity(1000, config.getScaledMaximumFlingVelocity());
            int vx = -Math.round(velocity.getXVelocity(id));
            int vy = -Math.round(velocity.getYVelocity(id));
            int min = config.getScaledMinimumFlingVelocity();
            if (Math.abs(vx) < min) vx = 0;
            if (Math.abs(vy) < min) vy = 0;
            if (vx == 0 && vy == 0) return;
            // Goi owns the scroll limits. Android supplies the displacement in pixels.
            flingX = flingY = 0;
            scroller.fling(0, 0, vx, vy, Integer.MIN_VALUE, Integer.MAX_VALUE,
                           Integer.MIN_VALUE, Integer.MAX_VALUE);
        }

        @Override public boolean onTouchEvent(MotionEvent e) {
            int a = e.getActionMasked(), index = e.getActionIndex();
            float d = getResources().getDisplayMetrics().density;
            if (a == MotionEvent.ACTION_DOWN || a == MotionEvent.ACTION_CANCEL) stopFling();
            if (dragHandle(e,d)) return true;
            if (a == MotionEvent.ACTION_DOWN) {
                if (browser != null && !isFocused()) requestFocus();
                velocity = VelocityTracker.obtain();
                remoteEditor = false;
                dismissEditing();
                touching = true;
            }
            if (velocity != null) velocity.addMovement(e);
            if (a == MotionEvent.ACTION_UP || a == MotionEvent.ACTION_CANCEL) touching = false;
            if (a != MotionEvent.ACTION_MOVE) removeCallbacks(hold);
            if (a == MotionEvent.ACTION_DOWN) postDelayed(hold, ViewConfiguration.getLongPressTimeout());
            if (a == MotionEvent.ACTION_POINTER_DOWN) a = MotionEvent.ACTION_DOWN;
            if (a == MotionEvent.ACTION_POINTER_UP) a = MotionEvent.ACTION_UP;
            for (int i = 0; i < e.getPointerCount(); i++) {
                if (a != MotionEvent.ACTION_MOVE && i != index) continue;
                int id = e.getPointerId(i);
                boolean release = e.getActionMasked() == MotionEvent.ACTION_UP;
                if (event(release ? 13 : a, id, e.getX(i)/d, e.getY(i)/d, null)
                        && release && velocity != null) fling(id);
            }
            if (e.getActionMasked() == MotionEvent.ACTION_UP && velocity != null) {
                velocity.recycle();
                velocity = null;
            }
            postInvalidateOnAnimation();
            return true;
        }

        @Override public boolean onCheckIsTextEditor() { return editing; }
        private void leaveEditor(boolean submit) {
            if (submit) event(8, KeyEvent.KEYCODE_ENTER, 0, 0, null);
            remoteEditor = false;
            event(12, 0, 0, 0, null);
            getContext().getSystemService(InputMethodManager.class).hideSoftInputFromWindow(getWindowToken(), 0);
            postInvalidateOnAnimation();
        }
        @Override public boolean onKeyPreIme(int code, KeyEvent key) {
            if (code == KeyEvent.KEYCODE_BACK && remoteEditor && editing) {
                if (key.getAction() == KeyEvent.ACTION_UP && !key.isCanceled()) leaveEditor(false);
                return true;
            }
            return super.onKeyPreIme(code, key);
        }
        private void text(CharSequence text) {
            dismissEditing();
            event(7, 0, 0, 0, text.toString().getBytes(StandardCharsets.UTF_8));
            postInvalidateOnAnimation();
        }
        @Override public boolean onKeyDown(int code, KeyEvent key) {
            if (code == KeyEvent.KEYCODE_BACK || key.isSystem()) return super.onKeyDown(code, key);
            boolean remote = television || key.isFromSource(InputDevice.SOURCE_DPAD)
                || key.isFromSource(InputDevice.SOURCE_GAMEPAD);
            boolean select = code == KeyEvent.KEYCODE_DPAD_CENTER || code == KeyEvent.KEYCODE_BUTTON_A
                || (remote && code == KeyEvent.KEYCODE_ENTER);
            if (select && key.getRepeatCount() != 0) return true;
            boolean direction = remote && code >= KeyEvent.KEYCODE_DPAD_UP && code <= KeyEvent.KEYCODE_DPAD_RIGHT;
            // The IME can consume Back without dispatching it to the Activity.
            // Once it hides, the next remote arrow should navigate, not edit.
            // Older TV keyboards consume their own navigation while visible.
            boolean browse = !editing || remoteEditor && (Build.VERSION.SDK_INT < 30
                ? direction : getRootWindowInsets() != null && !getRootWindowInsets().isVisible(WindowInsets.Type.ime()));
            if (browse && (select || direction)) {
                dismissEditing();
                remoteEditor = select;
                event(12, select ? KeyEvent.KEYCODE_DPAD_CENTER : code, 0, 0, null);
                postInvalidateOnAnimation();
                return true;
            }
            if (select && editing && remoteEditor && !multiline) {
                leaveEditor(true);
                return true;
            }
            if (select && editing) code = KeyEvent.KEYCODE_ENTER;
            if (key.isCtrlPressed() && (editing || (handles[0]&READ_ONLY)!=0)) {
                switch (code) {
                    case KeyEvent.KEYCODE_X: return command(1);
                    case KeyEvent.KEYCODE_C: return command(2);
                    case KeyEvent.KEYCODE_V: return command(3);
                    case KeyEvent.KEYCODE_A: return command(4);
                }
            }
            dismissEditing();
            int ch = key.getUnicodeChar();
            if (ch >= 32 && Character.isValidCodePoint(ch) && editing) text(new String(Character.toChars(ch)));
            else event(8, code, 0, 0, null);
            postInvalidateOnAnimation();
            return true;
        }
        @Override public InputConnection onCreateInputConnection(EditorInfo info) {
            if (!editing) return null;
            info.inputType = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;
            if (password) info.inputType |= InputType.TYPE_TEXT_VARIATION_PASSWORD;
            if (multiline) info.inputType |= InputType.TYPE_TEXT_FLAG_MULTI_LINE;
            boolean preview = television && !password && !multiline;
            info.imeOptions = (preview ? 0 : EditorInfo.IME_FLAG_NO_EXTRACT_UI) |
                (multiline ? EditorInfo.IME_FLAG_NO_ENTER_ACTION | EditorInfo.IME_ACTION_NONE :
                    nextField ? EditorInfo.IME_ACTION_NEXT : EditorInfo.IME_ACTION_DONE);
            connection = new EditorConnection(preview);
            if (preview) {
                connection.refresh();
                info.initialSelStart = Selection.getSelectionStart(connection.getEditable());
                info.initialSelEnd = Selection.getSelectionEnd(connection.getEditable());
            }
            return connection;
        }

        private final class EditorConnection extends BaseInputConnection {
            final boolean preview;
            String composing = "";
            boolean monitorCaret;
            int caretX, caretY, caretH;
            @Override public boolean requestCursorUpdates(int mode) {
                if (connection != this || !editing) return false;
                monitorCaret = (mode & InputConnection.CURSOR_UPDATE_MONITOR) != 0;
                if ((mode & InputConnection.CURSOR_UPDATE_IMMEDIATE) != 0) updateCaret();
                return true;
            }
            void updateCaret() {
                if (handles[3] <= 0 || connection != this) return;
                caretX = handles[1];
                caretY = handles[2];
                caretH = handles[3];
                int[] location = new int[2];
                getLocationOnScreen(location);
                android.graphics.Matrix matrix = new android.graphics.Matrix();
                matrix.setTranslate(location[0], location[1]);
                android.view.inputmethod.CursorAnchorInfo.Builder builder =
                    new android.view.inputmethod.CursorAnchorInfo.Builder();
                builder.setMatrix(matrix);
                float top = handles[2], bottom = top + handles[3];
                builder.setInsertionMarkerLocation(handles[1], top, bottom, bottom,
                    android.view.inputmethod.CursorAnchorInfo.FLAG_HAS_VISIBLE_REGION);
                getContext().getSystemService(InputMethodManager.class)
                    .updateCursorAnchorInfo(Surface.this, builder.build());
            }
            int monitor = -1;
            EditorConnection(boolean preview) {
                super(Surface.this, false);
                this.preview = preview;
            }
            // Go owns edits. Mirror the accepted value, including any numeric
            // validation, for IMEs which query the text before sending Delete.
            void refresh() {
                if (!preview) return;
                int[] pos = new int[2];
                String value = editorText(pos);
                Editable buffer = getEditable();
                buffer.replace(0, buffer.length(), value);
                Selection.setSelection(buffer, pos[0], pos[1]);
                InputMethodManager ime = getContext().getSystemService(InputMethodManager.class);
                ime.updateSelection(Surface.this, pos[0], pos[1], -1, -1);
                if (monitor >= 0) ime.updateExtractedText(Surface.this, monitor, extract());
            }
            private ExtractedText extract() {
                Editable buffer = getEditable();
                ExtractedText out = new ExtractedText();
                out.text = buffer.toString();
                out.selectionStart = Selection.getSelectionStart(buffer);
                out.selectionEnd = Selection.getSelectionEnd(buffer);
                out.partialStartOffset = -1;
                out.flags = ExtractedText.FLAG_SINGLE_LINE;
                return out;
            }
            @Override public ExtractedText getExtractedText(ExtractedTextRequest request, int flags) {
                if (!preview || connection != this) return null;
                if ((flags & GET_EXTRACTED_TEXT_MONITOR) != 0) monitor = request.token;
                return extract();
            }
            @Override public boolean performContextMenuAction(int id) {
                if (id == android.R.id.cut) return command(1);
                if (id == android.R.id.copy) return command(2);
                if (id == android.R.id.paste) return command(3);
                if (id == android.R.id.selectAll) return command(4);
                return false;
            }
            @Override public boolean commitText(CharSequence value, int cursor) {
                if (connection != this || !editing) return false;
                composing = "";
                text(value);
                return true;
            }
            @Override public boolean setComposingText(CharSequence value, int cursor) {
                if (connection != this || !editing) return false;
                composing = value.toString();
                int pos = cursor > 0 ? composing.length() + cursor - 1 : cursor;
                pos = Math.min(composing.length(), Math.max(0, pos));
                event(17, composing.codePointCount(0, pos), 0, 0,
                    composing.getBytes(StandardCharsets.UTF_8));
                postInvalidateOnAnimation();
                return true;
            }
            @Override public boolean finishComposingText() {
                if (connection != this || !editing) return false;
                return composing.isEmpty() || commitText(composing, 1);
            }
            @Override public boolean deleteSurroundingText(int before, int after) {
                return remove(before, after, false);
            }
            @Override public boolean deleteSurroundingTextInCodePoints(int before, int after) {
                return remove(before, after, true);
            }
            private boolean remove(int before, int after, boolean codePoints) {
                if (connection != this || before < 0 || after < 0 || !editing) return false;
                if (before == 0 && after == 0) return true;
                dismissEditing();
                // Clear-all can request Integer.MAX_VALUE characters on each side.
                deleteSurrounding(before, after, codePoints);
                postInvalidateOnAnimation();
                return true;
            }
            @Override public boolean performEditorAction(int action) {
                if (connection != this || movingField) return false;
                finishComposingText();
                dismissEditing();
                if (action == EditorInfo.IME_ACTION_NEXT && nextField) {
                    movingField = true;
                    event(16, 0, 0, 0, null);
                    postInvalidateOnAnimation();
                    return true;
                }
                if (remoteEditor && !multiline) {
                    leaveEditor(true);
                    return true;
                }
                event(8, KeyEvent.KEYCODE_ENTER, 0, 0, null);
                postInvalidateOnAnimation();
                return true;
            }
        }
    }
}
