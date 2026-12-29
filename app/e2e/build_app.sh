#!/bin/bash
# Builds the Galaxia app for the simulator, as it is shipped (no development server): app/e2e/build_app.sh <folder>.
set -euo pipefail
mkdir -p "$1"
output="$(cd "$1" && pwd)"
cd "$(dirname "$0")/.."
npm ci --no-audit --no-fund
CI=1 npx expo prebuild --platform ios --no-install
(cd ios && pod install)
workspace="$(basename ios/*.xcworkspace)"
# Signed for this Mac only, which needs no Apple account. Without any signature the app gets no Keychain.
xcodebuild -workspace "ios/$workspace" -scheme "${workspace%.xcworkspace}" -configuration Release \
	-destination 'generic/platform=iOS Simulator' -derivedDataPath "$output/derived" \
	ARCHS=arm64 COMPILER_INDEX_STORE_ENABLE=NO build > "$output/xcodebuild.log" 2>&1 ||
	{ grep -E "error:|BUILD FAILED" "$output/xcodebuild.log" | sort -u | head -40; tail -30 "$output/xcodebuild.log"; exit 1; }
rm -rf "$output/Galaxia.app"
cp -R "$output"/derived/Build/Products/Release-iphonesimulator/*.app "$output/Galaxia.app"
rm -rf "$output/derived"
du -sh "$output/Galaxia.app"
