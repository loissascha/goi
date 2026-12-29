package io.goi;

import android.graphics.Bitmap;
import android.webkit.*;
import android.widget.FrameLayout;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.HashSet;
import org.json.*;

final class GoiBrowser {
    private static native byte[] frames(boolean reset);
    private static native void report(byte[] state);
    private final FrameLayout root;
    private final HashMap<Long, Page> pages = new HashMap<>();
    private boolean fresh = true, closed;

    GoiBrowser(FrameLayout root) { this.root = root; }

    final class Page extends WebViewClient {
        final long id;
        final FrameLayout mask;
        final WebView view;
        boolean loading, removed;
        String error = "";

        Page(long key) {
            id = key;
            mask = new FrameLayout(root.getContext());
            view = new WebView(root.getContext());
            WebSettings settings = view.getSettings();
            settings.setAllowFileAccess(false);
            settings.setAllowContentAccess(false);
            settings.setJavaScriptEnabled(true);
            settings.setDomStorageEnabled(true);
            view.setWebViewClient(this);
            view.setWebChromeClient(new WebChromeClient() {
                @Override public void onReceivedTitle(WebView v, String title) { publish(); }
            });
            mask.addView(view);
            root.addView(mask);
        }

        void publish() {
            if (removed) return;
            try {
                String url = view.getUrl();
                if (url != null && url.startsWith("data:")) url = "about:blank";
                JSONObject state = new JSONObject().put("ID", id).put("Title", view.getTitle())
                    .put("URL", url).put("Loading", loading).put("Error", error)
                    .put("CanGoBack", view.canGoBack()).put("CanGoForward", view.canGoForward());
                report(state.toString().getBytes(StandardCharsets.UTF_8));
            } catch (JSONException e) { throw new IllegalStateException(e); }
        }
        @Override public void onPageStarted(WebView v, String url, Bitmap icon) {
            loading = true; error = ""; publish();
        }
        @Override public void onPageFinished(WebView v, String url) {
            loading = false; publish();
        }
        @Override public void onReceivedError(WebView v, WebResourceRequest request, WebResourceError e) {
            if (request.isForMainFrame()) {
                loading = false; error = e.getDescription().toString(); publish();
            }
        }
        void update(JSONObject frame) throws JSONException {
            JSONArray b = frame.getJSONArray("Bounds");
            int x = b.getInt(4), y = b.getInt(5);
            mask.setVisibility(b.getInt(6) > 0 ? android.view.View.VISIBLE : android.view.View.INVISIBLE);
            FrameLayout.LayoutParams outer = new FrameLayout.LayoutParams(b.getInt(6), b.getInt(7));
            outer.leftMargin = x;
            outer.topMargin = y;
            mask.setLayoutParams(outer);
            FrameLayout.LayoutParams inner = new FrameLayout.LayoutParams(b.getInt(2), b.getInt(3));
            inner.leftMargin = b.getInt(0) - x;
            inner.topMargin = b.getInt(1) - y;
            view.setLayoutParams(inner);
            JSONArray commands = frame.optJSONArray("Commands");
            for (int i = 0; commands != null && i < commands.length(); i++) {
                JSONObject command = commands.getJSONObject(i);
                String data = command.getString("Data");
                switch (command.getString("Kind")) {
                    case "html": view.loadDataWithBaseURL(null, data, "text/html", "UTF-8", null); break;
                    case "url": view.loadUrl(data); break;
                    case "back": view.goBack(); break;
                    case "forward": view.goForward(); break;
                    case "stop": view.stopLoading(); loading = false; publish(); break;
                    case "reload": view.reload(); break;
                    case "eval": view.evaluateJavascript(data, null); break;
                }
            }
        }
        void close() {
            removed = true;
            root.removeView(mask);
            mask.removeView(view);
            view.destroy();
        }
    }

    void update() {
        byte[] data = frames(fresh);
        fresh = false;
        // onDraw must finish before changing the view hierarchy.
        root.post(() -> {
            if (closed || data.length == 0) return;
            try {
                JSONArray list = new JSONArray(new String(data, StandardCharsets.UTF_8));
                HashSet<Long> unused = new HashSet<>(pages.keySet());
                for (int i = 0; i < list.length(); i++) {
                    JSONObject frame = list.getJSONObject(i);
                    long key = frame.getLong("ID");
                    unused.remove(key);
                    if (!pages.containsKey(key)) pages.put(key, new Page(key));
                    pages.get(key).update(frame);
                }
                for (long key : unused) pages.remove(key).close();
            } catch (JSONException e) { throw new IllegalStateException(e); }
        });
    }
    void pause(boolean paused) {
        for (Page p : pages.values()) {
            if (paused) p.view.onPause(); else p.view.onResume();
        }
    }
    void close() {
        closed = true;
        for (Page p : pages.values()) p.close();
        pages.clear();
    }
}
