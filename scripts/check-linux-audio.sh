#!/bin/sh
# Run against a private Pulse socket with no hardware discovery or real output.
set -eu
if [ "${1:-}" != --private ]; then
    exec dbus-run-session -- sh "$0" --private
fi

for cmd in pipewire wireplumber pipewire-pulse pactl go; do
    command -v "$cmd" >/dev/null
done
dir=$(mktemp -d "${TMPDIR:-/tmp}/goi-audio.XXXXXXXX")
pids=
cleanup() {
    for pid in $pids; do kill "$pid" 2>/dev/null || true; done
    wait || true
    rm -rf "$dir"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
export XDG_RUNTIME_DIR="$dir" PIPEWIRE_RUNTIME_DIR="$dir"
export XDG_CONFIG_HOME="$dir" XDG_STATE_HOME="$dir"
export PULSE_SERVER="unix:$dir/pulse/native" PULSE_SINK=goitest PULSE_SOURCE=goitest.monitor
unset PIPEWIRE_REMOTE
pipewire >"$dir/pipewire.log" 2>&1 &
pids=$!
wait_socket() {
    n=0
    until [ -S "$1" ]; do
        n=$((n + 1))
        if [ "$n" -gt 100 ]; then cat "$dir"/*.log >&2; exit 1; fi
        sleep .05
    done
}
wait_socket "$dir/pipewire-0"
wireplumber -p policy >"$dir/policy.log" 2>&1 &
pids="$! $pids"
pipewire-pulse >"$dir/pulse.log" 2>&1 &
pids="$! $pids"
wait_socket "$dir/pulse/native"
pactl load-module module-null-sink sink_name=goitest channels=2 rate=48000 >/dev/null
pactl set-default-sink goitest
pactl set-default-source goitest.monitor
pactl list short sinks
GOI_TEST_INPUT=goitest.monitor GOI_TEST_SOUND=1 go test -count=1 -v ./sound \
    -run '^Test(InputDevice|Device|StreamDevice|PCMDeviceOffset)$'
GOI_TEST_VIDEO_PULSE=1 go test -timeout 25s -count=1 -v ./video -run '^TestLinuxVideoLoopback$'
