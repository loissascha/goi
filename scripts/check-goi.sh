#!/bin/sh
# Run from a Linux checkout. Only write under an isolated temporary directory.
set -eu
root=$(pwd -P)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goi-consumer.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
export GOWORK=off CGO_ENABLED=0
go build -o "$tmp/goi" ./cmd/goi
go build -o "$tmp/goi-web" ./cmd/goi-web
export PATH="$tmp:$PATH"
goi new --id org.example.GoiCheck --name "Goi Check" --local "$root" "$tmp/project"
cd "$tmp/project"
goi test
goi doctor linux --check
goi build macos --arch arm64
goi package windows --arch amd64 --format zip
goi package web --format pwa -- -routes /check/
goi-web -pwa -routes /check/ -name "Goi Check" -icon icon.png -o "$tmp/legacy" .
cmp dist/web/app.wasm "$tmp/legacy/app.wasm"
cmp dist/web/sw.js "$tmp/legacy/sw.js"
goi package linux --format tar,deb,appdir,manifest
cd dist/linux
name=goicheck-1.0.0-1-$(go env GOARCH)
mkdir unpack
tar -xzf "$name.tar.gz" -C unpack
test -x unpack/bin/goicheck
cmp unpack/bin/goicheck "$name.AppDir/usr/bin/goicheck"
test -s "$name.flatpak-src/org.example.GoiCheck.json"
if command -v desktop-file-validate >/dev/null; then
    desktop-file-validate "$name.AppDir/org.example.GoiCheck.desktop"
fi
if command -v appstreamcli >/dev/null; then
    appstreamcli validate --no-net unpack/share/metainfo/*.xml
fi
if command -v dpkg-deb >/dev/null; then
    test "$(dpkg-deb --field "$name.deb" Version)" = 1.0.0-1
fi
if [ "${GOI_PACKAGING_LIVE:-0}" = 1 ]; then
    mv "$name.AppDir" "Moved folder"
    timeout 20 "Moved folder/AppRun" -smoke
    timeout 20 unpack/bin/goicheck -smoke
fi
cd "$tmp/project"
if [ "${GOI_PACKAGE_MATRIX:-0}" = 1 ]; then
    goi package linux --format all --build 2
    goi package windows --format installer
    rpm -qpl dist/linux/*.rpm
    if [ "${GOI_PACKAGING_LIVE:-0}" = 1 ]; then
        timeout 20 dist/linux/*.AppImage --appimage-extract-and-run -smoke
    fi
fi
if [ "${GOI_PUBLISHED:-0}" = 1 ]; then
    mkdir "$tmp/released"
    cd "$tmp/released"
    go mod init example.com/released
    cp ../project/main.go .
    go get github.com/loissascha/goi@latest
    go mod tidy
    goi test
    goi build linux
fi
