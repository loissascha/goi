#!/bin/sh
# Opt-in; requires one booted simulator. Only zero-valued PCM is submitted.
set -eu
id="io.goi.test.playback.p$$"
trap 'xcrun simctl uninstall booted "$id" >/dev/null' EXIT
go run ./cmd/goi-ios -run -background-playback -id "$id" ./cmd/goi-ios/testdata/playback
file="$(xcrun simctl get_app_container booted "$id" data)/tmp/playback-result"
for i in $(seq 1 20); do
    if test -s "$file"; then
        result=$(cat "$file")
        echo "$result"
        test "$result" = PASS
        exit
    fi
    sleep 1
done
echo "No playback result from simulator" >&2
exit 1
