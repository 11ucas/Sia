# Sia Mac client

macOS 13+ MyGo client. First launch shows the Sia logo and a pairing guide QR
(`SIA1:PAIR;…`), not the system `WIFI:T:ADB` wireless-debugging code.
After the phone is connected, the window is a two-pane layout: app icons
on the left, tabs on the right. Double-click an app to open a tab. Drag a
tab out of the window to keep that app in its own window.
After the phone shows a 6-digit pairing code, enter it here. Pairing,
connect, push, and shell use the `adb` binary shipped inside `Sia.app`.
The user does not need to install platform-tools or set `PATH`,
`ANDROID_HOME`, or `ANDROID_SDK_ROOT`. If that binary is missing, the
window says the app package is incomplete.

## Bundled adb

- Version: Android SDK Platform-Tools **37.0.3** (`adb` 1.0.41,
  `37.0.3-16887417`)
- Source: official Google macOS package
  `https://dl.google.com/android/repository/platform-tools_r37.0.3-darwin.zip`
  (also served as `platform-tools-latest-darwin.zip` at download time)
- SHA-256 of the zip:
  `df21339b9371fef9b19264404338dc686f59a88a1dce634b963da344909001d6`
- Signature: Developer ID Application: Google LLC (`EQHXZ8M8AV`)
- Layout: universal `adb` plus `lib64/libc++.dylib` in
  `mac/resources/darwin/`, copied to `Sia.app/Contents/Resources/`

Refresh the binary with `mac/scripts/fetch-platform-tools.sh`.

```sh
cd mac
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo build
open "build/darwin-arm64/Sia.app"
build/darwin-arm64/Sia.app/Contents/Resources/adb version
```

The existing hardware-decode spike stays in `mac/spike/`.
