# Android releases

[Build and install a debug APK](android.md) · [Shipping guide](shipping.md)

**`goi-android` currently builds debug APKs only.** The [manifest](../cmd/goi-android/AndroidManifest.xml) sets `android:debuggable="true"`, `versionCode="1"` and `versionName="1.0"`. The [builder](../cmd/goi-android/main.go) signs with an automatically generated debug key. Re-signing that file leaves its debug configuration intact. Keep it off production channels.

## Choose a distribution format

| Destination | Artifact | Installation |
|---|---|---|
| Local development | Goi debug APK | [USB, direct install or emulator](android.md#usb-phone) |
| Direct distribution | Non-debuggable APK signed with the app's release key | Open the APK on the device or install with ADB |
| New Google Play app | Android App Bundle (`.aab`) signed with the upload key | Play App Signing signs device-specific APKs. Install from an internal test track before rollout. |

Production APK and AAB generation require a separate release build pipeline today. An AAB cannot be installed with `adb install`. Use [bundletool](https://developer.android.com/tools/bundletool) for local bundle testing or use Play's internal track.

## Prepare a production build

1. Reserve a stable application ID under a domain you control. Keep development installs separate, for example `com.example.notes.debug` and `com.example.notes`. They have separate data. Choose IDs and signing arrangements before distributing the first build.
2. Configure a release manifest with debugging disabled, launcher icons, label, intended permissions and backup policy. Increase the integer `versionCode` for each update and set a user-facing `versionName`. Check [current Play target API requirements](https://developer.android.com/google/play/requirements/target-sdk) before choosing the target.
3. Include the Activity, JNI entry point and `libgoi.so` for each supported ABI. Verify [16 KB page size compatibility](https://developer.android.com/guide/practices/page-sizes) for native libraries and APK packaging. Retain matching symbols privately for crash investigation.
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
