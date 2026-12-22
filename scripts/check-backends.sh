#!/bin/sh
# Check application dependencies without a display or cross SDK.
set -eu
export CGO_ENABLED=0 GOARCH=amd64
check() {
    os=$1 tags=$2 want=$3
    deps=$(GOOS="$os" go list -tags "$tags" -deps ./examples/showcase)
    got=$(echo "$deps" | sed -n 's|^github.com/loissascha/goi/internal/backend/||p' |
        grep -v '^linuxui$' | LC_ALL=C sort | paste -sd, -)
    if [ "$got" != "$want" ]; then
        echo "$os tags=[$tags]: expected $want, got $got" >&2
        exit 1
    fi
    case "$want" in
        gogpu|sdl3) ;;
        *)
            if echo "$deps" | grep -Ei '^github.com/(gogpu/|zyko0/go-sdl3|go-webgpu/|go-gl/glfw)'; then
                echo "$os tags=[$tags]: unexpected graphics dependency" >&2
                exit 1
            fi ;;
    esac
}

check linux '' wayland,x11
GOARCH=wasm check js '' web
GOARCH=arm64 check android '' mobile
CGO_ENABLED=1 GOARCH=arm64 check ios '' mobile
CGO_ENABLED=1 GOARCH=arm64 check ios gogpu gogpu
GOARCH=arm64 check android gogpu gogpu
check linux goiwayland,goix11 wayland,x11
check linux goiwayland wayland
check linux goix11 x11
check darwin '' cocoa
check darwin goicocoa cocoa
check windows '' win32
check windows goiwin32 win32
check windows goiwayland,goix11,goicocoa win32
check windows goiwin32,gogpu gogpu
check windows goiwin32,sdl3 sdl3
check linux goiwin32 wayland,x11
check darwin goiwin32 cocoa
for target in linux darwin windows; do
    check "$target" gogpu gogpu
    check "$target" sdl3 sdl3
    check "$target" sdl3,gogpu,goicocoa,goiwayland,goix11,goiwin32 sdl3
done
