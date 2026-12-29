#!/bin/bash
# Builds the Android app as it is given out: app/android-test/build_app.sh <folder> [architectures]. It needs a JDK 17 or
# newer and the Android SDK (ANDROID_HOME). It is signed with your key if GALAXIA_KEYSTORE says where that is
# (docs/app-android.md), and otherwise with the one everybody has, to try it.
set -euo pipefail
mkdir -p "$1"
output="$(cd "$1" && pwd)"
architectures="${2:-armeabi-v7a,arm64-v8a}"
cd "$(dirname "$0")/.."
[ -d node_modules ] || npm ci --no-audit --no-fund
CI=1 npx expo prebuild --platform android --no-install --clean
cd android
# The tests of the connection to the field run on this computer, before anything is packed.
./gradlew :field-link:testDebugUnitTest :app:assembleRelease "-PreactNativeArchitectures=$architectures" --console=plain \
	> "$output/gradle.log" 2>&1 || { grep -vE "^(w:|> Task)" "$output/gradle.log" | tail -60; exit 1; }
cp app/build/outputs/apk/release/app-release.apk "$output/galaxia-android.apk"
ls -l "$output/galaxia-android.apk"
sha256sum "$output/galaxia-android.apk"
