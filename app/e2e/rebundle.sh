#!/bin/bash
# Puts the app's JavaScript of today into a Galaxia.app that was built before: app/e2e/rebundle.sh <Galaxia.app>. It
# takes a minute where a whole build takes twenty. The native part must be the same, which the workflow's cache sees to.
set -euo pipefail
bundle="$(cd "$1" && pwd)"
cd "$(dirname "$0")/.."
npm ci --no-audit --no-fund
CI=1 npx expo export:embed --platform ios --dev false --bytecode --entry-file node_modules/expo-router/entry.js \
	--bundle-output "$bundle/main.jsbundle" --assets-dest "$bundle"
codesign --force --sign - --preserve-metadata=entitlements,identifier "$bundle"
