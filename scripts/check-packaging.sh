#!/bin/sh
# Exercise consumer modules and Linux archive extraction without installing anything.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd -P)
export GOWORK=off GOFLAGS='' CGO_ENABLED=0
export GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)"
if [ "$GOOS" != linux ]; then
    echo "Run this check on Linux." >&2
    exit 1
fi
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goi-packaging.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

check() (
    app=$1 id=$2 title=$3
    echo "Checking $app: linux/$GOARCH, windows/amd64, darwin/arm64"
    cp -R "$root/examples/$app" "$tmp/$app"
    cd "$tmp/$app"
    go mod init "example.com/$app"
    go mod edit -replace="github.com/loissascha/goi=$root"
    go mod tidy
    go test -mod=readonly ./...

    mkdir -p stage/bin stage/share/applications unpacked
    go build -mod=readonly -trimpath -o "stage/bin/$app" .
    entry="share/applications/$id.desktop"
    cat > "stage/$entry" <<EOF
[Desktop Entry]
Type=Application
Name=$title
Exec=$app
Terminal=false
Categories=Utility;
EOF
    tar -czf linux.tar.gz -C stage bin share
    tar -xzf linux.tar.gz -C unpacked
    test -x "unpacked/bin/$app"
    cmp "stage/bin/$app" "unpacked/bin/$app"
    cmp "stage/$entry" "unpacked/$entry"
    if command -v desktop-file-validate >/dev/null; then
        desktop-file-validate "unpacked/$entry"
    fi
    if [ "${GOI_PACKAGING_LIVE:-0}" = 1 ]; then
        bin="$PWD/unpacked/bin"
        (cd unpacked && timeout 30 "$bin/$app" -smoke)
    fi
    GOOS=windows GOARCH=amd64 go build -mod=readonly -trimpath -ldflags=-H=windowsgui -o "$app.exe" .
    GOOS=darwin GOARCH=arm64 go build -mod=readonly -trimpath -o "$app-mac" .
)

check starterchecklist io.example.Checklist Checklist
check startertext io.example.TextCounter "Text counter"
echo "Packaging checks passed."
