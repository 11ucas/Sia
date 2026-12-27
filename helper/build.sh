#!/usr/bin/env bash
# Build sia-helper.jar (classes.dex inside a jar) for app_process.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-/Users/lume/android-sdk}}"
PLATFORM="${SIA_ANDROID_PLATFORM:-android-35}"
BUILD_TOOLS="${SIA_BUILD_TOOLS:-35.0.1}"
ANDROID_JAR="$SDK/platforms/$PLATFORM/android.jar"
D8="$SDK/build-tools/$BUILD_TOOLS/d8"

if [[ ! -f "$ANDROID_JAR" ]]; then
  echo "missing $ANDROID_JAR; set ANDROID_HOME" >&2
  exit 1
fi
if [[ ! -x "$D8" ]]; then
  echo "missing $D8; set ANDROID_HOME" >&2
  exit 1
fi

OUT="$ROOT/build"
rm -rf "$OUT"
mkdir -p "$OUT/classes" "$OUT/dex"

SOURCES=()
while IFS= read -r f; do
  SOURCES+=("$f")
done < <(find "$ROOT/src/main/java" -name '*.java' | sort)

if [[ ${#SOURCES[@]} -eq 0 ]]; then
  echo "no Java sources" >&2
  exit 1
fi

# --release 11 keeps lambdas; android.jar supplies Android APIs. d8 then emits dex.
javac -encoding UTF-8 --release 11 -classpath "$ANDROID_JAR" -d "$OUT/classes" "${SOURCES[@]}"

"$D8" --min-api 30 --output "$OUT/dex" $(find "$OUT/classes" -name '*.class')

(
  cd "$OUT/dex"
  jar cf "$ROOT/sia-helper.jar" classes.dex
)

echo "wrote $ROOT/sia-helper.jar"
ls -l "$ROOT/sia-helper.jar"
unzip -l "$ROOT/sia-helper.jar"
