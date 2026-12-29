#!/bin/bash
# Tries the part of the app that listens on the field's Wi-Fi, as far as a Mac can: app/local-push/test/run.sh
# What the phone says is tried, on Linux too. The rest is compiled for an iPhone, as only a phone on such a Wi-Fi runs it.
set -euo pipefail
cd "$(dirname "$0")/../.."
folder="$(mktemp -d)"
swiftc local-push/NoticesNews.swift local-push/test/main.swift -o "$folder/try"
"$folder/try"
if [ "$(uname)" = Darwin ]; then
	phone=(-sdk "$(xcrun --sdk iphoneos --show-sdk-path)" -target arm64-apple-ios16.4 -swift-version 5 -typecheck)
	swiftc "${phone[@]}" -application-extension -module-name GalaxiaNotices \
		local-push/*.swift modules/field-link/ios/{PinnedLink,AnswerReader}.swift
	swiftc "${phone[@]}" -parse-as-library modules/local-push/ios/FieldWifi.swift
fi
