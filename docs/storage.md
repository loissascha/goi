# Saving application data

The optional `github.com/loissascha/goi/storage` package stores bytes by key. It works independently of a window. Use a stable application ID such as `io.example.notes` and choose a lifetime:

| Store | Browser | Desktop |
|---|---|---|
| `storage.Persistent(id)` | IndexedDB, shared by tabs on the same origin | Files under `os.UserConfigDir()/goi/storage` |
| `storage.Session(id)` | `sessionStorage`, scoped to the current tab and origin, survives reload | Process memory |

On [Android](android.md), the Goi Activity sets the configuration directory to the app's private files directory before `main`. Persistent data survives a normal update with the same application ID and signing key. Clearing app data or uninstalling removes it. Session data lasts only as long as the process.

On [iOS](ios.md#rotation-home-and-restart), persistent data survives relaunch. Session drafts stay in memory while the process lives. Save recovery copies before switching apps because iOS can terminate a background process.

For documents users should see in Files, use [Android Open, Save as and Share](android.md#open-save-and-share-documents) or [iOS Files and sharing](ios.md#files-network-and-media). On iOS, imports are temporary copies. Read them promptly and save any data you need to keep.

These APIs require Goi v1.7.0 or newer. A web app can also use `syscall/js` directly in a `_js.go` file to reach IndexedDB, `localStorage`, `sessionStorage` or `document.cookie`. Cookies travel with matching HTTP requests. For login sessions, have the server set a `Secure`, `HttpOnly` cookie with an appropriate `SameSite` policy. Browser scripts cannot read `HttpOnly` cookies.

## Save and restore

Run persistent operations before `goi.Run` or on a worker. For example, import `context`, `errors` and `github.com/loissascha/goi/storage`:

```go
var prefs = storage.Persistent("io.example.notes")

func loadTheme(ctx context.Context) (string, error) {
    data, err := prefs.Get(ctx, "theme")
    if errors.Is(err, storage.ErrNotFound) {
        return "system", nil
    }
    return string(data), err
}

func saveTheme(ctx context.Context, theme string) error {
    return prefs.Put(ctx, "theme", []byte(theme))
}

func resetTheme(ctx context.Context) error {
    return prefs.Delete(ctx, "theme")
}
```

IDs and keys must each be 1–100 bytes of valid UTF-8. Keys are opaque strings. Values can contain arbitrary bytes, including an empty value. Deleting a missing key succeeds. `Get` returns a copy. Wait for `Put` to return before modifying the input slice. Use `encoding/json` for structured data and validate the decoded values.

In a frame, snapshot the state before handing it to a worker. Return errors over a channel and use `ui.Waker()` to request a frame for on-demand apps. Serialize saves of the same key to keep newer edits from being overwritten. Save during use: closing a tab can interrupt pending work. Cancellation is best effort; a database open or a filesystem call already in progress may finish first. Browser writes wait for transaction completion.

## Try the examples

Run `go run ./cmd/goi-web -serve ./examples/todo`. Add a task, wait for **Tasks saved**, then type a draft without submitting. Reload the tab: both should return. Open the same URL in a fresh, independent tab: only submitted tasks should return. A duplicated tab may inherit a copy of the session. On desktop, tasks persist between launches and the draft lives only in the running process.

In `examples/inspector`, drag a divider and choose **Save layout**. Reload to restore both pane ratios. To reset the saved ratios, choose **Reset layout** and then **Save layout**.

## Data lifetime and privacy

- Browser storage is scoped by scheme, hostname and port. `localhost` and `127.0.0.1` have different stores. Paths under one origin share storage. An application ID prevents accidental collisions; scripts on that origin can still read the data.
- Browser policy, private browsing, quota limits, eviction or clearing site data can prevent or remove saves. Show errors and provide [file export](web.md#files-and-browser-services) for valuable documents. Avoid overwriting existing data after a failed load.
- Keep session values small. Browser session operations are synchronous and use base64 for binary data. Persistent values use IndexedDB byte arrays. Neither store synchronizes with a server, encrypts data or provides a backup.
