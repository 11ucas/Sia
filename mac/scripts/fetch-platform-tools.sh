#!/bin/sh
# Download the official Google macOS platform-tools zip, verify it, and
# install adb plus its companion libc++ into mac/resources/darwin/.
set -eu

VERSION=37.0.3
SHA256=df21339b9371fef9b19264404338dc686f59a88a1dce634b963da344909001d6
URL="https://dl.google.com/android/repository/platform-tools_r${VERSION}-darwin.zip"

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
DEST="$ROOT/resources/darwin"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

curl -fsSL -o "$TMP/platform-tools.zip" "$URL"
got=$(shasum -a 256 "$TMP/platform-tools.zip" | awk '{print $1}')
if [ "$got" != "$SHA256" ]; then
	echo "SHA-256 mismatch: got $got want $SHA256" >&2
	exit 1
fi

unzip -q "$TMP/platform-tools.zip" -d "$TMP"
BIN="$TMP/platform-tools/adb"
"$BIN" version >/dev/null

mkdir -p "$DEST/lib64"
cp "$BIN" "$DEST/adb"
cp "$TMP/platform-tools/lib64/libc++.dylib" "$DEST/lib64/libc++.dylib"
cp "$TMP/platform-tools/NOTICE.txt" "$DEST/platform-tools-NOTICE.txt"
cp "$TMP/platform-tools/source.properties" "$DEST/platform-tools-source.properties"
chmod 755 "$DEST/adb"
"$DEST/adb" version
