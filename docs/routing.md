# Routing and Back navigation

Create one router per window and pass it in `Options.Router`. Leave the option nil to keep existing input and browser behavior. See the [complete example](../examples/router/main.go).

```go
nav := goi.NewRouter("/dashboard")
err := goi.Run(goi.Options{Router: nav, OnDemand: true}, func(u *goi.UI) {
    u.RouteLink("home", "Dashboard", "/dashboard")
    u.RouteLink("profile", "Profile", "/profile")
    if u.Button("back", "Back") {
        nav.Back()
    }
    switch nav.Path() {
    case "/dashboard":
        u.RouteLink("details", "Details", "/movies/42?tab=cast")
    case "/profile":
        u.Label("Profile")
    default:
        if p, ok := nav.Match("/movies/:id"); ok {
            u.Label("Movie " + p["id"] + " · " + nav.Query("tab"))
        } else {
            u.Label("Page not found")
        }
    }
})
```

Keep the router outside the frame callback. Use it on the window's UI goroutine. A sidebar, a phone tab bar and a TV grid can all call `nav.Push` with the same destinations. Only navigate on an action or a transition. Drawing the same page repeatedly needs no history writes.

For tab navigation, [derive the selected tab from the current route](widgets/tabs.md#using-tabs-with-a-router) each frame. This keeps the highlight in sync with nested URLs, reloads and browser history.

## Choosing an operation

- `Push("/profile")` adds a visit and drops forward history. `Replace("/dashboard")` removes the current visit from the Back path, useful after login. Replacing just the query preserves focus, scroll and visit data. Both return false for invalid, unchanged or vetoed destinations.
- `Path()` is the escaped application path. `Location()` includes the query. `Match` captures whole nonempty segments and decodes each once. Trailing slashes matter. `Query` returns the first decoded value. Build dynamic URLs with `url.PathEscape` and `url.Values.Encode`. Use absolute local paths, without a host, fragment, repeated slash or dot segments.
- `Changed()` is true on the initial frame and the first frame after a transition. A push or replacement changes the location immediately and schedules a redraw, including in on-demand mode. Use stable IDs or `u.Scope` when different pages have unrelated controls.
- `CanBack` and `CanForward` describe known visits in this app. Native `Back` and `Forward` are synchronous. Browser traversal is asynchronous: a true result means the request was issued. Wait for the next route change before navigating again. The browser may have additional history, especially after reload.
- Set `nav.Allow = func(from, to string) bool { return !dirty }` to block in-app changes. For an unsaved draft, remember `to`, return false, show a dialog and navigate after confirmation. Never navigate from the guard itself. Browser Back moves before the guard runs; Goi reverses a vetoed traversal between known entries. The guard cannot prevent a reload, closing a tab or leaving the site. Check access to every requested resource, including direct opens.

## Browser hosting

```sh
go run ./cmd/goi-web -serve -routes /app/ -pwa ./examples/router
```

Open [a movie directly](http://127.0.0.1:8080/app/movies/42?tab=cast). The router sees `/movies/42?tab=cast`. The mount path stays out of application code. A fresh visit to the empty mount uses the initial route. `RouteLink` supports Ctrl/Cmd-click, middle-click and a right-click menu for opening or copying links.

Use `-routes /` at the site root. The flag sets the HTML base for WASM, scripts and workers, enables HTML navigation fallback in `-serve`, and enables the offline application shell with `-pwa`. A production server must also serve `index.html` **at the requested URL** for application routes. Serve real files, API requests and media separately. Keep the WASM MIME type `application/wasm`. A redirect to `/` loses the requested page.

On a static host without rewrites, set `nav.Hash = true` before `Run` and omit `-routes`. URLs look like `/app/#/movies/42?tab=cast`. For an embedded app that should leave the URL alone, set `nav.Memory = true`. In URL modes the router owns browser history state. Keep credentials and signed media URLs out of routes.

## Native input and links

Android system Back, TV remote Back, iOS controller Back and desktop mouse Back dismiss active editing or overlays before stepping through history. At the root, Android resumes its usual fullscreen and close handling. iOS enables a left-edge swipe when there is a previous visit. Desktop also supports mouse Forward and Alt+Left/Right; Option+arrows retain word movement while editing on Apple platforms. `nav.Back()` itself requests a route change directly.

For custom mobile links, set `nav.LinkOrigin = "goiroutes://app"` and package with the same scheme:

```sh
go run ./cmd/goi-android -scheme goiroutes -tv -id io.goi.routes ./examples/router
go run ./cmd/goi-ios -scheme goiroutes ./examples/router
```

Open `goiroutes://app/movies/42?tab=cast` to push the movie on startup or while running. The mobile bridge keeps the latest activation until a frame is available. Custom schemes can be claimed by other apps. Verified HTTPS associations require the site's and platform's own configuration. Desktop launchers can pass a URL to `nav.OpenURL` after registering the scheme in the app installer. Try `go run ./examples/router 'goiroutes://app/profile'`. Unconfigured or mismatched origins are ignored.

## Restoring a visit

Goi remembers window scroll and focused widget ID for each visit while the router is running. For a nested grid, store its own selection and scroll state on the visit with `nav.SetState(&grid)` and read it with `nav.State()`. The initial value is nil. Keep large media buffers in an application cache. Refresh reconstructs the route from the URL; the application reloads data and restores playback progress.

Native history is in memory by default. To resume after restart, save the two results of `paths, index := nav.History()` in your application storage and call `nav.Restore(paths, index)` before opening the window. Restore validates the entire snapshot. Only paths and the current index are included. Browser history cannot be exported this way.

For tests, set `HeadlessOptions.Router` and use `Headless.Back()` to check host handling. Run `go test . -run '^TestRouter'` and, with Playwright and Chromium available, `node scripts/check-router.cjs` from the repository root.
