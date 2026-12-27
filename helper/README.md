# Sia helper

Shell-identity dex/jar started with `app_process`. It listens on a LAN TLS
session port and speaks the SIA1 protocol in the project helper-protocol
design. This tree does not contain the Mac client or the Android guide app.

## Build

Needs JDK 11+ and an Android SDK with `platforms;android-35` and
`build-tools;35.0.1`:

```sh
export ANDROID_HOME=/path/to/android-sdk
./helper/build.sh
./helper/tools/host_selftest.sh
```

Artifact: `helper/sia-helper.jar` containing `classes.dex`. Entry class:
`app.sia.helper.Main`.

## Start (control plane)

The Mac writes a 32-byte token, then:

```sh
adb push helper/sia-helper.jar /data/local/tmp/sia-helper.jar
adb push sia-helper.token /data/local/tmp/sia-helper.token
adb shell rm -f /data/local/tmp/sia-helper.ready
adb shell CLASSPATH=/data/local/tmp/sia-helper.jar \
  app_process /system/bin app.sia.helper.Main \
  --jar=/data/local/tmp/sia-helper.jar \
  --token-file=/data/local/tmp/sia-helper.token \
  --ready-file=/data/local/tmp/sia-helper.ready \
  --bind=0.0.0.0 \
  --port=0
```

The helper reads and deletes the token file, binds TLS 1.3, and writes
`/data/local/tmp/sia-helper.ready` with `port` and `cert_sha256` (SHA-256 of
the certificate DER). The token is not placed on the `app_process` command
line.

## Session slice in this version

Implemented:

- TLS 1.3 listener, `HELLO` / `HELLO_ACK`, token check
- `LIST_APPS` / `APP_LIST` (launchable packages, label, system flag)
- `GET_APP_ICON` / `APP_ICON` (PNG launcher icon for one package)
- `OPEN_SESSION`: trusted virtual display when the platform allows it, start
  the chosen package on that display, H.264 (HEVC if requested and present)
  Surface encode, `VIDEO_CONFIG` / `VIDEO_FRAME`
- `DISPLAY_EVENT` reason `task_moved` when the package task leaves the
  virtual display. The helper does not block the phone from opening the app.
- `CLOSE_SESSION`, ping, best-effort IME policy, keep-active
- Basic `INPUT_TOUCH` / `INPUT_KEY` injection with `setDisplayId`

Not in this slice: audio, clipboard, resize rebuild, HEVC fallback polish,
multi-window product limits beyond a cap of 4.

## Payloads left open by the design稿

Big-endian, same as the rest of SIA1.

**APP_LIST:** `u16 count`, then for each app `u16 pkg_len`, pkg, `u16 label_len`,
label, `u8 flags` (bit0 = system app).

**GET_APP_ICON:** `u16 pkg_len`, pkg.

**APP_ICON:** `u16 pkg_len`, pkg, `u32 png_len`, png. `png_len` is 0 when the
icon cannot be read.

**SESSION_OPENED:** `u32 display_id`, `u16 width`, `u16 height`, `u16 dpi`.
`session_id` is in the frame header.

**SESSION_CLOSED:** `u8 reason`, `u16 msg_len`, msg.
Reasons: 1 client, 2 app exited, 3 grace timeout, 4 display removed.

**DISPLAY_EVENT:** `u8 reason`, `u8 rotation`, `u16 width`, `u16 height`,
`u16 dpi`, `u16 msg_len`, msg.
Reasons: 1 rotation, 2 density, 3 secure_blocked, 4 task_moved,
5 ime_policy_unsupported.

## Lab client

```sh
python3 helper/tools/session_client.py \
  --host 127.0.0.1 --port "$PORT" \
  --token-file /tmp/sia-helper.token \
  --cert-sha256 "$PIN" \
  --package com.android.settings
```

On an emulator the guest LAN address is usually unreachable from the host.
`adb forward tcp:$PORT tcp:$PORT` is local adb, not wireless pairing.
