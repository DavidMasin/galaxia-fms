#!/usr/bin/env bash
# Builds galaxia-cameras-setup.exe, the one file that installs the camera programs on Windows, around the
# galaxia-cameras.<version>.zip of a release:
#   field-devices/camera/build_setup.sh <zip> <version> <out.exe>
# The same zip and version always give the same file.
set -euo pipefail
zip="$(realpath "${1:?which galaxia-cameras zip?}")"
version="${2:?which version, such as 1.5.0?}"
mkdir -p "$(dirname "${3:?which file to write?}")"
out="$(realpath -m "$3")"
cd "$(dirname "$0")/../.."
payload=cmd/galaxia-cameras-setup/payload/package.zip
trap 'rm -f "$payload"' EXIT
cp "$zip" "$payload"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false \
  -ldflags "-H=windowsgui -X main.version=${version#v}" -o "$out" ./cmd/galaxia-cameras-setup
