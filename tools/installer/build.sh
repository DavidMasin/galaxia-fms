#!/usr/bin/env bash
# Builds what people install from, for one version:
#
#   tools/installer/build.sh 1.2.0 out [windows]
#
# In out: galaxia-field-pc.v1.2.0.zip and galaxia-ds-pc.v1.2.0.zip, which the Update button downloads, and
# galaxia-field-setup.exe and galaxia-ds-setup.exe, the setup programs, which hold the same packages.
# Extra linker flags for a test build go in GALAXIA_LDFLAGS. "linux" as the third argument builds the same for trying
# it on Linux, where the setup program makes no shortcuts and no start at sign-in.
set -euo pipefail
version="${1:?which version, such as 1.2.0?}"
mkdir -p "${2:?which folder to write to?}"
out="$(cd "$2" && pwd)"
os="${3:-windows}"
cd "$(dirname "$0")/../.."
work="$(mktemp -d)"
payload=cmd/galaxia-setup/payload/package.zip
trap 'rm -rf "$work" "$payload"' EXIT

# Programs without a key refuse every update, so installing them would strand the computer on this version.
if [ -z "${GALAXIA_LDFLAGS:-}" ] && ! grep -Eq '^[A-Za-z0-9+/]{43}=' update/signing_keys.txt; then
  echo "update/signing_keys.txt has no key yet: make one with galaxia-sign (docs/installing.md, Signing a release)" >&2
  exit 1
fi

ext="" window=""
if [ "$os" = windows ]; then ext=".exe" window="-H=windowsgui"; fi
flags="${GALAXIA_LDFLAGS:-}"
build() { # file, package, linker flags
  GOOS="$os" GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$flags ${3:-}" -o "$1$ext" "$2"
}
rm -f "$payload"
mkdir -p "$work/field/icons" "$work/ds/icons"
build "$work/galaxia-setup" ./cmd/galaxia-setup "$window"
build "$work/field/galaxia-fms" .
build "$work/field/galaxia-field" ./cmd/galaxia-field "$window"
build "$work/field/galaxia-device-setup" ./cmd/galaxia-device-setup
# For driving from home. Whoever needs it starts it by hand, and it opens the firewall for the robot itself.
build "$work/field/galaxia-relay" ./cmd/galaxia-relay
build "$work/ds/galaxia-ds" ./cmd/galaxia-ds "$window"
build "$work/ds/galaxia-guard" ./cmd/galaxia-guard # With its console, for its commands.
cp "$work/ds/galaxia-guard$ext" "$work/field/"
# The field app gives it to new computers, and the driver station app puts it on its own.
build "$work/ds/galaxia-join" ./cmd/galaxia-join "$window"
cp "$work/ds/galaxia-join$ext" "$work/field/"
# And for the programmers' Macs and Linux laptops, which get it from the field app too.
for kind in darwin-arm64 darwin-amd64 linux-amd64 linux-arm64; do
  GOOS="${kind%-*}" GOARCH="${kind#*-}" CGO_ENABLED=0 go build -trimpath -ldflags "$flags -s -w" \
    -o "$work/field/galaxia-join-$kind" ./cmd/galaxia-join
done
cp -r LICENSE NOTICE.md README.md font schedules static switch_config.txt templates "$work/field/"
echo "$version" > "$work/field/VERSION"
mkdir -p "$work/field/docs"
cp docs/openapi.yaml "$work/field/docs/"
# What a run from this folder may have left there.
rm -rf "$work/field/static/logs"
find "$work/field/static/img/avatars" -type f ! -name 0.png -delete
cp LICENSE NOTICE.md "$work/ds/"
cp tools/winres/icons/field.ico tools/winres/icons/fms.ico "$work/field/icons/"
cp tools/winres/icons/ds.ico "$work/ds/icons/"
for kind in field ds; do
  cp "$work/galaxia-setup$ext" "$work/$kind/"
  package="$out/galaxia-$kind-pc.v$version.zip"
  go run ./tools/installer -kind "$kind-pc" -version "$version" -folder "$work/$kind" -out "$package"
  cp "$package" "$payload"
  build "$out/galaxia-$kind-setup" ./cmd/galaxia-setup "$window"
  rm "$payload"
done
