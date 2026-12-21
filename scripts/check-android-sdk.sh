#!/bin/sh
# Run from the repository root against a booted x86_64 emulator.
set -eu
serial=${1:?usage: sh scripts/check-android-sdk.sh emulator-5554}
case "$serial" in
    emulator-*) ;;
    *) echo "Expected an emulator serial" >&2; exit 1 ;;
esac
device() { adb -s "$serial" "$@"; }
api=$(device shell getprop ro.build.version.sdk | tr -d '\r')
case "$api" in
    24) ;;
    *) [ "$api" -ge 30 ] || { echo "Use API 24 or 30+" >&2; exit 1; } ;;
esac
device shell getprop ro.product.cpu.abilist | grep -q x86_64
tmp=$(mktemp -d)
id=io.goi.sdkcheck.p$$
trap 'rm -rf "$tmp"' EXIT
if device shell pm path "$id" | grep -q '^package:'; then
    echo "$id is already installed" >&2
    exit 1
fi
trap 'device uninstall "$id" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT

check() {
    level=$1
    shift
    go run ./cmd/goi-android -abi x86_64 -id "$id" -o "$tmp/app.apk" "$@" ./examples/todo
    if [ "$level" -gt "$api" ]; then
        if device install -r "$tmp/app.apk" >"$tmp/install" 2>&1; then
            echo "API $api accepted minimum $level" >&2
            exit 1
        fi
        cat "$tmp/install"
        grep -q INSTALL_FAILED_OLDER_SDK "$tmp/install"
        return
    fi
    device install -r "$tmp/app.apk"
    device shell dumpsys package "$id" | grep "minSdk=$level targetSdk=35"
    device shell am start -W -S -n "$id/io.goi.GoiActivity" | grep 'Status: ok'
    # Allow startup failures after Activity creation to surface.
    sleep 2
    device shell dumpsys activity activities | grep -F "$id/io.goi.GoiActivity" | grep -i resumed
}

check 24
check 30 -min-sdk 30
