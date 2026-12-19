# Start a desktop or web app

With Go 1.27.4 or newer, run either template from a Goi checkout. For a browser, choose one command and open [the local preview](http://127.0.0.1:8080/). Stop it with Ctrl+C before switching.

```sh
go run ./cmd/goi-web -serve ./examples/starterchecklist
go run ./cmd/goi-web -serve ./examples/startertext
```

For a desktop session:

```sh
go run ./examples/starterchecklist
go run ./examples/startertext
```

- **[Checklist](../examples/starterchecklist)**: tick two rows and check the progress bar, then choose **Start over**. Edit `tasks.txt` (one task per line) and rebuild. Go embeds the list, so the executable can start in any directory. The row IDs use positions because the list stays fixed while running.
- **[Text counter](../examples/startertext)**: type `one two`. Expect two words and seven characters, or six with **Exclude whitespace** checked. Words are whitespace-delimited; characters are Unicode code points. A combined emoji can count as several characters.

Both use `goi.Run` with on-demand drawing. State lives outside the frame callback and lasts until the window closes. Neither saves your work. The `-smoke` flag requests close during the first frame; remove that branch and the `flag` setup if you don't need it.

The text counter includes a [headless interaction test and reference screenshot](testing.md). Run `go test ./examples/startertext` without opening a window. Keep `testdata/counter.png` with the test when copying it.

## Copy into your own module

From the checkout root in a POSIX shell, choose a new directory outside the repository. Change `starterchecklist` to `startertext` for the counter.

```sh
(
  set -e
  root=$(pwd -P)
  app="$HOME/my-goi-app"
  mkdir "$app"
  cp -R examples/starterchecklist/. "$app/"
  cd "$app"
  export GOWORK=off
  go mod init example.com/myapp
  go mod edit -replace="github.com/loissascha/goi=$root"
  go mod tidy
  go run .  # For web, use: go run github.com/loissascha/goi/cmd/goi-web -serve .
)
```

The local replacement builds against this checkout. Before sharing your module, switch to a published version that provides the APIs you use. Browser builds require Goi v1.6.0 or newer. To try the latest release:

```sh
(
  set -e
  cd "$HOME/my-goi-app"
  export GOWORK=off
  go mod edit -dropreplace=github.com/loissascha/goi
  go get github.com/loissascha/goi@latest
  go mod tidy
  go build .
)
```

For a browser build, replace `go build .` above with `go run github.com/loissascha/goi/cmd/goi-web .` and [publish `dist/web/`](web.md#publish-to-a-static-host).

Check `go.mod` and commit it with `go.sum`. Change the module path, `Title` and `AppID` to your own values. See the [application guide](guide.md) for layout and state, [backends](backends.md) for runtime requirements and [shipping](shipping.md) for packaging.
