package io.goi;

import android.app.Activity;
import android.content.ClipData;
import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract.Document;
import android.provider.OpenableColumns;
import android.webkit.MimeTypeMap;
import java.io.File;
import java.io.FileNotFoundException;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.FutureTask;
import java.util.concurrent.ConcurrentHashMap;
import org.json.JSONArray;
import org.json.JSONObject;

// The provider is private. Only a recipient with an explicit read grant
// can open a shared copy. No external storage permission is required.
public final class GoiDocuments extends ContentProvider {
    private static volatile Context app;
    private static final ConcurrentHashMap<Integer, ParcelFileDescriptor> files = new ConcurrentHashMap<>();
    private static int pending; // main thread only
    private static final int BASE = 10000;
    private static native void complete(int id, byte[] result);

    @Override public boolean onCreate() {
        app = getContext();
        return true;
    }

    private static String mime(String extension) {
        return MimeTypeMap.getSingleton().getMimeTypeFromExtension(extension.toLowerCase(Locale.ROOT));
    }

    private static String type(String name) {
        int dot = name.lastIndexOf('.');
        String value = dot < 0 ? null : mime(name.substring(dot + 1));
        return value == null ? "application/octet-stream" : value;
    }

    private static void filter(Intent i, JSONArray extensions) throws Exception {
        i.setType("*/*");
        if (extensions == null) return;
        LinkedHashSet<String> types = new LinkedHashSet<>();
        for (int n = 0; n < extensions.length(); n++) {
            String value = mime(extensions.getString(n));
            if (value == null) return; // custom formats must remain selectable
            types.add(value);
        }
        if (types.size() == 1) i.setType(types.iterator().next());
        else if (!types.isEmpty()) i.putExtra(Intent.EXTRA_MIME_TYPES, types.toArray(new String[0]));
    }

    private static boolean launch(JSONObject r) throws Exception {
        int id = r.getInt("ID");
        String op = r.getString("Op"), name = r.getString("Name");
        Activity activity = GoiActivity.documentActivity(op.equals("cancel"));
        if (op.equals("cancel")) {
            if (pending == id) {
                pending = 0;
                if (activity != null) activity.finishActivity(BASE + id);
            }
            return true;
        }
        if (activity == null || activity.isFinishing() || pending != 0) return false;
        if (op.equals("share")) {
            Uri uri = new Uri.Builder().scheme("content").authority(app.getPackageName() + ".goi.share")
                .appendPath(r.getString("Token")).appendPath(name).build();
            Intent send = new Intent(Intent.ACTION_SEND).setType(type(name))
                .putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            send.setClipData(ClipData.newRawUri(name, uri));
            activity.startActivity(Intent.createChooser(send, null));
            return true;
        }
        boolean save = !name.isEmpty();
        Intent pick = new Intent(save ? Intent.ACTION_CREATE_DOCUMENT : Intent.ACTION_OPEN_DOCUMENT);
        pick.addCategory(Intent.CATEGORY_OPENABLE);
        if (save) pick.setType(type(name)).putExtra(Intent.EXTRA_TITLE, name);
        else {
            filter(pick, r.optJSONArray("Extensions"));
            pick.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, r.getBoolean("Multiple"));
        }
        activity.startActivityForResult(pick, BASE + id);
        pending = id;
        return true;
    }

    private static boolean valid(Uri uri) {
        return uri != null && "content".equals(uri.getScheme()) && uri.getAuthority() != null
            && !uri.getAuthority().equals(app.getPackageName() + ".goi.share");
    }

    static void cancelPending() {
        if (pending != 0) result(BASE + pending, Activity.RESULT_CANCELED, null);
    }

    static void result(int request, int code, Intent intent) {
        if (pending == 0 || request != BASE + pending) return;
        int id = pending;
        pending = 0;
        JSONArray out = new JSONArray();
        if (code == Activity.RESULT_OK && intent != null) {
            ClipData clip = intent.getClipData();
            int count = clip == null ? 1 : clip.getItemCount();
            for (int i = 0; i < count; i++) {
                Uri uri = clip == null ? intent.getData() : clip.getItemAt(i).getUri();
                if (!valid(uri)) { complete(id, null); return; }
                out.put(uri.toString());
            }
        } else if (code != Activity.RESULT_CANCELED) {
            complete(id, null);
            return;
        }
        complete(id, out.toString().getBytes(StandardCharsets.UTF_8));
    }

    private static JSONObject stat(Uri uri) throws Exception {
        String name = "document";
        long bytes = -1, modified = 0;
        try (Cursor c = app.getContentResolver().query(uri, null, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                int n = c.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                int s = c.getColumnIndex(OpenableColumns.SIZE);
                int m = c.getColumnIndex(Document.COLUMN_LAST_MODIFIED);
                if (n >= 0 && !c.isNull(n)) name = c.getString(n);
                if (s >= 0 && !c.isNull(s)) bytes = c.getLong(s);
                if (m >= 0 && !c.isNull(m)) modified = c.getLong(m);
            }
        }
        return new JSONObject().put("Display", name).put("Bytes", bytes).put("Modified", modified);
    }

    // Called by Go workers. Keep potentially slow provider queries and opens
    // off the UI thread. Only metadata and descriptor numbers cross JNI.
    static byte[] request(byte[] data) throws Exception {
        JSONObject r = new JSONObject(new String(data, StandardCharsets.UTF_8));
        String op = r.getString("Op");
        if (op.equals("pick") || op.equals("share") || op.equals("cancel")) {
            FutureTask<Boolean> task = new FutureTask<>(() -> launch(r));
            if (Looper.myLooper() == Looper.getMainLooper()) task.run();
            else if (!new Handler(Looper.getMainLooper()).post(task)) return null;
            return task.get() ? new byte[0] : null;
        }
        // Keep the original descriptor until Go closes its duplicate. Detaching
        // would discard reliable-pipe errors and provider close notifications.
        if (op.equals("close") || op.equals("abort")) {
            try (ParcelFileDescriptor file = files.remove(r.getInt("ID"))) {
                if (file == null) return null;
                if (op.equals("abort")) file.closeWithError("Document transfer failed");
                else file.checkError();
            }
            return new byte[0];
        }
        Uri uri = Uri.parse(r.getString("URI"));
        if (!valid(uri)) return null;
        if (op.equals("stat")) return stat(uri).toString().getBytes(StandardCharsets.UTF_8);
        if (!op.equals("read") && !op.equals("write")) return null;
        String mode = op.equals("read") ? "r" : "wt";
        ParcelFileDescriptor file = app.getContentResolver().openFileDescriptor(uri, mode);
        if (file == null) return null;
        int fd = file.getFd();
        files.put(fd, file);
        return Integer.toString(fd).getBytes(StandardCharsets.UTF_8);
    }

    // The display name is never part of a filesystem path.
    private static File shared(Uri uri) {
        List<String> parts = uri.getPathSegments();
        if (parts.size() != 2 || !parts.get(0).matches("[A-Z2-7]+")) return null;
        File file = new File(new File(app.getCacheDir(), "goi-share"), parts.get(0));
        return file.isFile() ? file : null;
    }

    @Override public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        File file = shared(uri);
        if (!"r".equals(mode) || file == null) throw new FileNotFoundException();
        return ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override public String getType(Uri uri) {
        return shared(uri) == null ? null : type(uri.getLastPathSegment());
    }

    @Override public Cursor query(Uri uri, String[] columns, String selection, String[] args, String order) {
        File file = shared(uri);
        if (file == null) return null;
        if (columns == null) columns = new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
        MatrixCursor c = new MatrixCursor(columns);
        MatrixCursor.RowBuilder row = c.newRow();
        for (String column : columns) {
            if (OpenableColumns.DISPLAY_NAME.equals(column)) row.add(uri.getLastPathSegment());
            else if (OpenableColumns.SIZE.equals(column)) row.add(file.length());
            else row.add(null);
        }
        return c;
    }

    @Override public Uri insert(Uri uri, ContentValues v) { throw new UnsupportedOperationException(); }
    @Override public int update(Uri uri, ContentValues v, String s, String[] a) { throw new UnsupportedOperationException(); }
    @Override public int delete(Uri uri, String s, String[] a) { throw new UnsupportedOperationException(); }
}
