#!/bin/bash
# Builds the probe app for the simulator: probe/build.sh <folder>. No Xcode project, so nothing to keep up to date.
set -euo pipefail
source="$(cd "$(dirname "$0")" && pwd)"
app="$1/Probe.app"
mkdir -p "$app"
cp "$source/Info.plist" "$app/"
xcrun -sdk iphonesimulator swiftc -parse-as-library -O -target "$(uname -m)-apple-ios17.0-simulator" \
	"$source/Probe.swift" -o "$app/Probe"
codesign --force --sign - "$app"
echo "$app"
