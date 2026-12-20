package io.goi;

import android.app.Activity;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Insets;
import android.graphics.Paint;
import android.graphics.Rect;
import android.os.Build;
import android.os.Bundle;
import android.text.InputType;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.WindowInsets;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;
import android.view.inputmethod.InputMethodManager;
import java.nio.charset.StandardCharsets;

public final class GoiActivity extends Activity {
    private static native void runApp(String files, String cache);
    private static native void waitRedraw();
    private static native void initEmoji();
    private static native int draw(Bitmap bitmap, float density, boolean fresh, boolean focused);
    private static native void event(int kind, int id, float x, float y, byte[] text);

    // One Go application per process. A recreated Activity can reattach
    // without restarting main or retaining a reference to the old View.
    private static volatile Surface current;
    private static boolean running;
    private Surface surface;
    static {
        System.loadLibrary("goi");
        initEmoji();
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
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            getWindow().getDecorView().setOnApplyWindowInsetsListener((view, insets) -> {
                Insets i = insets.getInsets(WindowInsets.Type.systemBars() |
                    WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                view.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        setContentView(surface);
        surface.requestFocus();
        if (!running) {
            running = true;
            startApp(getFilesDir().getAbsolutePath(), getCacheDir().getAbsolutePath());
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
        surface.invalidate();
    }

    @Override protected void onPause() {
        surface.paused = true;
        event(4, 0, 0, 0, null);
        super.onPause();
    }

    @Override public void onBackPressed() {
        event(5, 0, 0, 0, null);
        surface.invalidate();
    }

    @Override protected void onDestroy() {
        if (current == surface) {
            current = null;
            if (isFinishing()) event(6, 0, 0, 0, null);
        }
        super.onDestroy();
    }

    private static final class Surface extends View {
        Bitmap bitmap;
        boolean paused, editing, multiline;
        final Runnable hold = () -> {
            event(9, 0, 0, 0, null);
            postInvalidateOnAnimation();
        };
        Surface(Activity activity) {
            super(activity);
            setFocusableInTouchMode(true);
        }

        @Override public void onWindowFocusChanged(boolean focused) {
            super.onWindowFocusChanged(focused);
            if (!focused) event(4, 0, 0, 0, null);
            invalidate();
        }

        @Override protected void onDraw(Canvas canvas) {
            int w = getWidth(), h = getHeight();
            if (paused || w <= 0 || h <= 0) return;
            boolean fresh = bitmap == null || bitmap.getWidth() != w || bitmap.getHeight() != h;
            if (fresh) bitmap = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
            int flags = GoiActivity.draw(bitmap, getResources().getDisplayMetrics().density, fresh, hasWindowFocus());
            if (flags < 0) throw new IllegalStateException("Goi: invalid bitmap");
            canvas.drawBitmap(bitmap, 0, 0, null);
            if ((flags & 1) != 0) postInvalidateOnAnimation();
            boolean wantsEditor = (flags & 2) != 0;
            boolean wantsLines = (flags & 4) != 0;
            boolean restart = wantsEditor != editing || wantsLines != multiline;
            if (restart || (flags & 8) != 0) {
                editing = wantsEditor;
                multiline = wantsLines;
                post(() -> {
                    InputMethodManager ime = getContext().getSystemService(InputMethodManager.class);
                    if (restart) ime.restartInput(this);
                    if (editing) ime.showSoftInput(this, 0);
                    else ime.hideSoftInputFromWindow(getWindowToken(), 0);
                });
            }
        }

        @Override public boolean onTouchEvent(MotionEvent e) {
            int a = e.getActionMasked(), index = e.getActionIndex();
            if (a != MotionEvent.ACTION_MOVE) removeCallbacks(hold);
            if (a == MotionEvent.ACTION_DOWN) postDelayed(hold, ViewConfiguration.getLongPressTimeout());
            float d = getResources().getDisplayMetrics().density;
            if (a == MotionEvent.ACTION_POINTER_DOWN) a = MotionEvent.ACTION_DOWN;
            if (a == MotionEvent.ACTION_POINTER_UP) a = MotionEvent.ACTION_UP;
            for (int i = 0; i < e.getPointerCount(); i++) {
                if (a == MotionEvent.ACTION_MOVE || i == index)
                    event(a, e.getPointerId(i), e.getX(i)/d, e.getY(i)/d, null);
            }
            postInvalidateOnAnimation();
            return true;
        }

        @Override public boolean onCheckIsTextEditor() { return editing; }
        private void text(CharSequence text) {
            event(7, 0, 0, 0, text.toString().getBytes(StandardCharsets.UTF_8));
            postInvalidateOnAnimation();
        }
        @Override public boolean onKeyDown(int code, KeyEvent key) {
            if (code == KeyEvent.KEYCODE_BACK || key.isSystem()) return super.onKeyDown(code, key);
            int ch = key.getUnicodeChar();
            if (ch >= 32 && Character.isValidCodePoint(ch) && editing) text(new String(Character.toChars(ch)));
            else event(8, code, 0, 0, null);
            postInvalidateOnAnimation();
            return true;
        }
        @Override public InputConnection onCreateInputConnection(EditorInfo info) {
            if (!editing) return null;
            info.inputType = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;
            if (multiline) info.inputType |= InputType.TYPE_TEXT_FLAG_MULTI_LINE;
            info.imeOptions = EditorInfo.IME_FLAG_NO_EXTRACT_UI |
                (multiline ? EditorInfo.IME_FLAG_NO_ENTER_ACTION | EditorInfo.IME_ACTION_NONE : EditorInfo.IME_ACTION_DONE);
            return new BaseInputConnection(this, false) {
                @Override public boolean commitText(CharSequence value, int cursor) {
                    text(value);
                    return true;
                }
                @Override public boolean deleteSurroundingText(int before, int after) {
                    for (int i = 0; i < before; i++) event(8, KeyEvent.KEYCODE_DEL, 0, 0, null);
                    for (int i = 0; i < after; i++) event(8, KeyEvent.KEYCODE_FORWARD_DEL, 0, 0, null);
                    postInvalidateOnAnimation();
                    return true;
                }
                @Override public boolean performEditorAction(int action) {
                    event(8, KeyEvent.KEYCODE_ENTER, 0, 0, null);
                    postInvalidateOnAnimation();
                    return true;
                }
            };
        }
    }
}
