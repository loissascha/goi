#!/bin/sh
# Run from the repository root. No device, network server or production key needed.
set -eu
: "${BUNDLETOOL_JAR:?set BUNDLETOOL_JAR to the standalone bundletool JAR}"
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:?set ANDROID_HOME}}
tools="$sdk/build-tools/${ANDROID_BUILD_TOOLS:-36.0.0}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GOI_ANDROID_STORE_PASS=disposable
unset GOI_ANDROID_KEY_PASS
key="$tmp/check.p12"
keytool -genkeypair -keystore "$key" -alias upload -storetype PKCS12 \
    -storepass:env GOI_ANDROID_STORE_PASS -keyalg RSA -validity 10000 -dname 'CN=Goi Release Check'
go build -o "$tmp/builder" ./cmd/goi-android
build() {
    "$tmp/builder" -id io.goi.releasecheck -name "Release Check" -tv \
        -internet -allow-cleartext -release -keystore "$key" -key-alias upload \
        -format "$1" -version-code "$2" -version-name "1.$2" -o "$tmp/app.$1" ./examples/todo
}
build apk 1
"$tools/aapt" dump badging "$tmp/app.apk" >"$tmp/badging"
grep "versionCode='1' versionName='1.1'" "$tmp/badging"
grep "targetSdkVersion:'36'" "$tmp/badging"
grep 'leanback-launchable-activity' "$tmp/badging"
if grep -q application-debuggable "$tmp/badging"; then
    echo "Unexpected debuggable APK" >&2
    exit 1
fi
build aab 2
bundle() { java -jar "$BUNDLETOOL_JAR" "$@"; }
bundle dump config --bundle="$tmp/app.aab" | grep PAGE_ALIGNMENT_16K
bundle dump manifest --bundle="$tmp/app.aab" >"$tmp/manifest"
grep -q 'android:debuggable="false"' "$tmp/manifest"
grep -q 'android:versionCode="2"' "$tmp/manifest"
bundle build-apks --bundle="$tmp/app.aab" --output="$tmp/app.apks" \
    --ks="$key" --ks-key-alias=upload --ks-pass=pass:disposable --key-pass=pass:disposable
(cd "$tmp" && jar xf app.apks)
for abi in arm64_v8a armeabi_v7a x86_64; do
    test -f "$tmp/splits/base-$abi.apk"
done
for apk in "$tmp"/splits/*.apk; do
    "$tools/zipalign" -c -P 16 4 "$apk"
done
echo "Release APK, bundle and aligned splits verified"
