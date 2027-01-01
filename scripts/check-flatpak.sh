#!/bin/sh
# Run from a Linux desktop with Freedesktop Platform 25.08 installed.
set -eu
root=$(pwd -P)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/goi-flatpak.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
id=org.example.GoiCheck$$
go build -o "$tmp/goi" ./cmd/goi
"$tmp/goi" new --local "$root" --id "$id" "$tmp/project"
cd "$tmp/project"
export FLATPAK_USER_DIR="$tmp/installation" XDG_DATA_HOME="$tmp/data"
for n in 1 2; do
    "$tmp/goi" package linux --format flatpak --build "$n"
    flatpak install --user --noninteractive --no-deps --bundle dist/linux/*-"$n"-*.flatpak
    commit=$(flatpak info --user --show-commit "$id")
    test "$commit" != "${old:-}"
    old=$commit
    timeout 25 flatpak run --user "$id" -smoke
    if test -n "${DISPLAY:-}"; then
        timeout 25 flatpak run --user --nosocket=wayland --socket=x11 "$id" -smoke
    fi
done
flatpak uninstall --user --noninteractive "$id"
test ! -e "$FLATPAK_USER_DIR/app/$id"
