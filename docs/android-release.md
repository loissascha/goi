# Android releases

[Build and install a debug APK](android.md) · [Shipping guide](shipping.md)

Use `-release` for a non-debuggable build with your own signing key. Without it the builder uses the cached debug key. Both builds target Android 16 (API 36) and default to a minimum of API 24. Install the [Android toolchain](android.md#setup) first. Use an NDK with 16 KB support (r28 or newer recommended).

## Choose a distribution format

| Destination | Artifact | Installation |
|---|---|---|
| Local development | Goi debug APK | [USB, direct install or emulator](android.md#usb-phone) |
| Direct distribution | Non-debuggable APK signed with the app's release key | Open the APK on the device or install with ADB |
| New Google Play app | Android App Bundle (`.aab`) signed with the upload key | Play App Signing signs device-specific APKs. Install from an internal test track before rollout. |

## Sign a release

Use the existing signing identity for updates. For a **new** app, create a key outside the repository and keep a secure backup. For example, with JDK 21:

```sh
keytool -genkeypair -keystore "$HOME/notes-upload.p12" -storetype PKCS12 \
  -alias upload -keyalg RSA -keysize 3072 -validity 10000
```

Provide the password through a CI secret or an interactive Bash prompt. The builder passes passwords to the signing tools through their environment. Set `GOI_ANDROID_KEY_PASS` only when the private key password differs from `GOI_ANDROID_STORE_PASS`. Never put passwords in command arguments, a Makefile or source control.

```bash
read -rs -p 'Keystore password: ' GOI_ANDROID_STORE_PASS
export GOI_ANDROID_STORE_PASS
export BUNDLETOOL_JAR="$HOME/tools/bundletool-all-1.18.3.jar"
go run github.com/loissascha/goi/cmd/goi-android \
  -release -format aab -id com.example.notes -name Notes \
  -version-code 12 -version-name 1.2.0 \
  -keystore "$HOME/notes-upload.p12" -key-alias upload \
  -tv -icon ./assets/icon.png -tv-banner ./assets/banner.png \
  -o dist/android/notes.aab ./cmd/gui
unset GOI_ANDROID_STORE_PASS GOI_ANDROID_KEY_PASS
```

Download the standalone JAR from [Google's bundletool releases](https://github.com/google/bundletool/releases) and verify its checksum. Tested with 1.18.3. `-bundletool /path/to/bundletool-all.jar` overrides `BUNDLETOOL_JAR`. The builder creates a base module, requests 16 KB alignment, signs the bundle with `jarsigner`, verifies the signature against the alias and runs `bundletool validate`. A self-signed upload certificate is normal.

For direct distribution, change the example to `-format apk -o dist/android/notes-release.apk` and use the **app signing key**. APKs need no bundletool. The builder aligns, signs and verifies the APK. Both formats check 64-bit ELF alignment and replace the output only after verification. Use separate output paths for debug and release builds. If Play holds a different app signing key, an APK signed with the upload key cannot update a Play install.

Omit `-tv` and `-tv-banner` for mobile only. TV releases default to `armeabi-v7a,arm64-v8a,x86_64`. TV bundles require both ARM variants. Supply branded artwork and verify the entire app with a remote, including sign-in and Back. [Opt in to Android TV](https://developer.android.com/training/tv/publishing/distribute) in Play Console and provide TV screenshots. For apps that need a server, give reviewers a working demo endpoint and test account. Prefer HTTPS; `-allow-cleartext` permits unencrypted traffic to every host.

## Check an App Bundle

An AAB cannot be installed with `adb install`. To exercise Play-style splits on a dedicated test emulator:

```sh
java -jar "$BUNDLETOOL_JAR" dump config --bundle=dist/android/notes.aab
java -jar "$BUNDLETOOL_JAR" build-apks --bundle=dist/android/notes.aab \
  --output=dist/android/notes.apks
java -jar "$BUNDLETOOL_JAR" install-apks --apks=dist/android/notes.apks --device-id=emulator-5554
```

Look for `PAGE_ALIGNMENT_16K`. By default bundletool uses a local debug key for these test APKs. Use an emulator without an existing production install. The [release smoke test](../scripts/check-android-release.sh) uses a disposable key for both formats. Play's internal track is still required to test the actual Play signing identity and delivery.

## Prepare a production build

1. Reserve a stable application ID under a domain you control. Keep development installs separate, for example `com.example.notes.debug` and `com.example.notes`. They have separate data. Choose IDs and signing arrangements before distributing the first build.
2. Configure a release manifest with debugging disabled, launcher icons, label, intended permissions and backup policy. Increase the integer `versionCode` for each update and set a user-facing `versionName`. Check [current Play target API requirements](https://developer.android.com/google/play/requirements/target-sdk) before choosing the target.
3. Verify [16 KB page size compatibility](https://developer.android.com/guide/practices/page-sizes) on a device or emulator with `adb shell getconf PAGE_SIZE` reporting `16384`. Goi strips native libraries; archive the source revision, dependencies and toolchain for crash investigation.
4. Follow [Android's signing guide](https://developer.android.com/studio/publish/app-signing). Protect keys and passwords outside source control, back up keys securely and document who can publish updates. For direct APKs, align before signing. For Play, configure Play App Signing and protect the upload key separately.

## Verify a final APK

These commands inspect an **already built, release-signed APK**. Adjust the tool version, file and expected application ID to your project.

```sh
tools="$ANDROID_HOME/build-tools/36.0.0"
apk=dist/android/notes-release.apk
"$tools/aapt" dump badging "$apk"
"$tools/zipalign" -c -P 16 4 "$apk"
"$tools/apksigner" verify --verbose --print-certs "$apk"
```

Check the ID, version, minimum and target SDK, supported ABIs and absence of `application-debuggable`. Compare the signer SHA-256 fingerprint with the expected release certificate: a debug signature can also pass signature verification.

On a test phone, try a clean install, then an update from the previous production version with saved data. For the update, keep the same ID and signing identity:

```sh
adb -d install -r "$apk"
adb -d shell am start -W -n com.example.notes/io.goi.GoiActivity
```

Repeat the [device checks](android.md#device-checks) on supported screen sizes and Android versions. Check cold start, rotation, keyboard, background/resume, data migration and crash logs. For Play, repeat with the Play-delivered build, review pre-launch reports and complete store listing, privacy and data safety requirements before rollout.
