# Track 3 review and release checks

[CLI guide](cli.md) · [Roadmap](development-tracks.md#track-3--cli-distribution-and-release-confidence) · [Measurements](performance.md#cli-and-packaging)

## Five-minute review

1. Build `go build -o dist/goi ./cmd/goi` in the repository. Run `./dist/goi doctor linux --package ./examples/starterchecklist --check`. Check that missing optional tools have useful instructions.
2. From `examples/starterchecklist`, run `../../dist/goi run`. Check items and press **Start over**. Close it, then run `../../dist/goi package`. The [manifest](../examples/starterchecklist/goi.toml) selects Linux tar and DEB, Windows ZIP and a web PWA.
3. On Linux, run `../../dist/goi package linux --format all --fetch-runtime`. Launch `dist/linux/*.AppImage` in a fresh output directory. Try the extracted fallback too. Check the launcher name and icon when installing the Flatpak on a test account.
4. Run `../../dist/goi serve web --format pwa`. Load `http://127.0.0.1:8080/`, wait for the worker to activate, switch the browser offline and reload. Restore networking, stop the server, then try `../../dist/goi playground` and `../../dist/goi theme`.
5. From the repository root run `go run ./examples/hardware`. Test the [fourteen screens](../examples/hardware/README.md), restart after writing the storage probe and export the report. Record OS version, device and driver separately. Use dummy files, text and credentials.

## Support and evidence

2027-01-01, Linux amd64, Go 1.27.5. “Built” means that an artifact was produced; only the runs listed below were exercised. New packaging adapters remain experimental until verified on target systems.

| Target | Automated or local evidence | Remaining release check |
|---|---|---|
| Core desktop | Default, SDL3, cgo-free Wayland, X11 and combined test suites, backend dependency checks, vet, targeted race tests, headless typography pixels. Wayland and SDL3 software canvas launched for four frames. | Repeat with production renderers, input methods, actual assistive technology and multi-monitor setups. |
| Linux amd64 | Generated starter and a temporary copy of Localstream built all five formats. Localstream tests passed against this checkout. `desktop-file-validate` and offline AppStream validation passed on the generated starter. Moved AppDir, extracted tar, FUSE and extracted AppImage ran. Debian and Fedora also ran extracted AppImage `-help` without a checkout. | Check desktop menus, MIME launch, fonts, media codecs and missing optional services with the real app. Include all license notices. |
| DEB/RPM | Debian bookworm, Ubuntu 24.04, Fedora and openSUSE Tumbleweed containers installed 1.0.0-1, upgraded to -2, ran `-help`, removed the package and retained a config sentinel. Unsigned local RPMs used a container-only signature exception. | Test trusted signed repository installation and a GUI launch in a clean desktop VM. |
| Flatpak | Freedesktop 25.08. Private user installation, launch on the current desktop and with X11 forced, changed commit, relaunch and uninstall. Portal protocol tests use a fake service. | Test the generated manifest with `flatpak-builder` and SDK installed. Use **Files & sharing** to open/save outside the sandbox, cancel, deny and retry. Verify actual stored state after upgrading. |
| Linux arm64 | Cross-built all five formats. Checked AArch64 RPM metadata and AppImage ELF architecture. | Run on arm64 hardware. |
| Windows | amd64 and arm64 ZIP, amd64 NSIS installer built on Linux. | Run [Windows check](../scripts/check-windows.ps1) on an isolated runner. Check Explorer artwork, file association, UAC, per-monitor DPI, SmartScreen and Authenticode. |
| macOS / iOS | Cross-compiled Darwin commands and hardware app; exercised iOS argument validation. | Requires Apple hardware and Xcode. Inspect both architectures, entitlements, app and DMG tickets, Gatekeeper on a second Mac, archive privacy contents, signed IPA, App Store Connect and TestFlight upgrade. |
| Android | SDK 36 target, debug APK from a separate module. Temporary x86_64 API 37.1 emulator installed and launched minimum API 24 and 30 builds. Disposable upload key, TV APK/AAB, bundletool 1.18.3 and 16 KiB split alignment checks passed. | Play internal delivery, physical phone and TV, permission recovery, media and data retention with the production signing lineage. |
| Browser | Chromium Playwright: static and PWA, URL prefixes, hash routes, offline reload, replacing a waiting worker while preserving unrelated caches, WebGL and software paths. Unified and standalone Wasm and service worker compared byte-for-byte. | Mobile Safari and Chrome, Firefox, installed PWA updates and production HTTPS headers. |

Pici, Soundi and Phil were unavailable for consumer testing. No application workaround was removed. First desktop priority remains [clipboard exchange](editor-followups.md#next-priorities). Physical Windows audio, latency, unplug and restart remain [open](audio-followups.md).

## Repeatable checks

Run in a Linux checkout. `GOI_PACKAGING_LIVE=1` opens temporary windows. `GOI_PACKAGE_MATRIX=1` additionally needs the packagers from [the guide](cli.md#linux), a local runtime or `appimagetool`, and NSIS. `GOI_PUBLISHED=1` resolves the current public version (v1.14.5 in this run). The local `replace` test exercises unreleased code. After tagging, confirm the proxy resolves the intended release and install the new CLI at that exact tag.

```sh
go vet ./...
go test ./...
go test -tags sdl3 ./...
for tags in goiwayland goix11 goiwayland,goix11; do
  CGO_ENABLED=0 go test -tags "$tags" ./...
done
sh scripts/check-backends.sh
go test -race ./cmd/goi ./internal/...cli ./examples/hardware
go test -race -count=3 . ./desktop ./plot ./markdown ./lsp ./examples/hardware
GOI_PACKAGING_LIVE=1 sh scripts/check-packaging.sh
GOI_PUBLISHED=1 GOI_PACKAGING_LIVE=1 GOI_PACKAGE_MATRIX=1 sh scripts/check-goi.sh
sh scripts/check-flatpak.sh
node scripts/check-web.cjs
node scripts/check-router.cjs
```

For `sh scripts/check-upgrades.sh /path/to/dist/linux`, use the generated counter's amd64 DEB and RPM builds 1 and 2, Docker and disposable images. The script runs the installed binaries; only use trusted local builds. For Android use `sh scripts/check-android-release.sh` with `BUNDLETOOL_JAR`, and `sh scripts/check-android-sdk.sh emulator-5554` with a disposable emulator. Native audio and camera testing is opt-in. The [workflow](../.github/workflows/verify.yml) runs PR checks and adds scheduled, manual and tag jobs. It was linted locally; hosted runners and production signatures still need verification.

## Compatibility policy

* Preserve source compatibility for documented stable Go APIs within v1. Prefer additive changes and keyed option literals. Mark deprecations with a Go `Deprecated:` comment, replacement example and release note. Reserve removal or incompatible changes to stable APIs for a new major version.
* The CLI manifest, packaging adapters, browser, mobile, and explicitly experimental APIs may evolve in minor releases. Document migration steps and platform minimums. Keep existing `goi-*` entry points during the transition. Pin the builder and module together. `internal` packages are implementation details.
* Document visible changes to defaults, fonts, focus and sizing. Compare fixed-font headless images at 1×, 1.25× and 2× and inspect native fallback fonts. Record a reason for accepting any change. Compare timings, allocations and retained memory against the previous tag on matching hosts. Keep device measurements distinct from simulations.
* Before release, build the available consumer apps in copies with a local `replace`, then test the published tag without a replacement. Preserve IDs and signing identities across updates. Record version, backend, reproducer, install/upgrade outcome and remaining exceptions. Publish no credentials or private device data with reports.
