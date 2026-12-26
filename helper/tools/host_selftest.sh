#!/usr/bin/env bash
# Host-side checks that do not need a device: protocol framing and self-signed cert.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/build/host"
rm -rf "$OUT"
mkdir -p "$OUT"
javac -encoding UTF-8 -d "$OUT" \
  "$ROOT/src/main/java/app/sia/helper/protocol/"*.java \
  "$ROOT/tools/HostSelfTest.java"
java -cp "$OUT" HostSelfTest
