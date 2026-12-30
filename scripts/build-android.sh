#!/usr/bin/env bash
# Builds the unsigned Android app into dist/. Needs Go, Java 17 or later and
# the Android SDK (ANDROID_HOME). Extra arguments go to Gradle.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -f dist/geodice.html ] || ./scripts/build.sh wasm
mkdir -p android/app/src/main/assets
cp dist/geodice.html android/app/src/main/assets/
(cd android && ./gradlew --no-daemon -q lintRelease assembleRelease "$@")
cp android/app/build/outputs/apk/release/app-release-unsigned.apk dist/geodice-unsigned.apk
