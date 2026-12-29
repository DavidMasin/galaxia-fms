#!/bin/bash
# Starts an Android emulator without a window, installs the app and walks through it (run.py):
# app/android-test/emulator.sh <folder with galaxia-android.apk and the field's programs> <folder for results> [parts…]
# API is the Android version to try, and SLOW how many times longer to wait on a computer without KVM.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
build="$1" results="$2"
shift 2
api="${API:-34}"
image="system-images;android-$api;default;x86_64"
tools="$ANDROID_HOME/cmdline-tools/latest/bin"
export PATH="$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$tools:$PATH"
mkdir -p "$results"
[ -d "$ANDROID_HOME/system-images/android-$api/default/x86_64" ] ||
	{ yes || true; } | sdkmanager "$image" "platform-tools" "emulator" > "$results/sdk.log"
export ANDROID_AVD_HOME="${ANDROID_AVD_HOME:-$HOME/.android/avd}"
mkdir -p "$ANDROID_AVD_HOME"
name="galaxia-$api"
[ -d "$ANDROID_AVD_HOME/$name.avd" ] || echo no | avdmanager create avd -n "$name" -k "$image" -d pixel_5
accel=on
[ -w /dev/kvm ] || accel=off
emulator -avd "$name" -no-window -no-audio -no-boot-anim -no-snapshot -no-metrics -accel "$accel" \
	-gpu swiftshader_indirect -memory 3072 > "$results/emulator.log" 2>&1 &
trap 'adb emu kill > /dev/null 2>&1 || true' EXIT
timeout $((300 * ${SLOW:-1})) adb wait-for-device shell 'while [ "$(getprop sys.boot_completed)" != 1 ]; do sleep 2; done'
adb shell 'settings put global window_animation_scale 0; settings put global transition_animation_scale 0
	settings put global animator_duration_scale 0; settings put secure show_ime_with_hard_keyboard 1; input keyevent 82'
adb install -r "$build/galaxia-android.apk"
python3 -u "$here/run.py" --programs "$build" --output "$results" --slow "${SLOW:-1}" ${1:+--parts "$@"}
