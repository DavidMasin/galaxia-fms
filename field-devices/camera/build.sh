#!/usr/bin/env bash
# Builds the galaxia-cameras folder for the field's computers: the camera program for Windows and the Raspberry Pi,
# the stream program, ffmpeg, and the guides. A release holds it as galaxia-cameras.<version>.zip.
#   field-devices/camera/build.sh <out>
# The measured places of a field are not in it: they stay where the older folder has them.
set -euo pipefail
mkdir -p "$1"
out="$(cd "$1" && pwd)"
home="$out/galaxia-cameras"
cd "$(dirname "$0")/../.."
rm -rf "$home"
mkdir -p "$home/pi" "$home/docs/images"
export CGO_ENABLED=0
GOOS=windows GOARCH=amd64 go build -trimpath -o "$home/galaxia-camera.exe" ./cmd/galaxia-camera
GOOS=windows GOARCH=amd64 go build -trimpath -o "$home/galaxia-stream.exe" ./cmd/galaxia-stream
GOOS=linux GOARCH=arm64 go build -trimpath -o "$home/pi/galaxia-camera-arm64" ./cmd/galaxia-camera
GOOS=linux GOARCH=arm GOARM=6 go build -trimpath -o "$home/pi/galaxia-camera-armhf" ./cmd/galaxia-camera
# The same ffmpeg as the tests and the package to try use.
zip="$out/ffmpeg.zip"
curl -fsSL -o "$zip" https://github.com/GyanD/codexffmpeg/releases/download/8.1/ffmpeg-8.1-essentials_build.zip
echo "8748283d821613d930b0e7be685aaa9df4ca6f0ad4d0c42fd02622b3623463c6  $zip" | sha256sum -c -
unzip -qjo "$zip" '*/bin/ffmpeg.exe' '*/LICENSE' -d "$out/ffmpeg"
cp "$out/ffmpeg/ffmpeg.exe" "$home/"
cp "$out/ffmpeg/LICENSE" "$home/ffmpeg-licence.txt"
rm -rf "$zip" "$out/ffmpeg"
here=field-devices/camera
cp "$here"/*.bat "$here/README.md" "$home/"
cp -r "$here/images" "$home/"
cp "$here/pi/install.sh" "$here/pi/check.sh" "$home/pi/"
mkdir "$home/positions"
find "$here/positions" -maxdepth 1 -type f ! -name 'test_*' -exec cp {} "$home/positions/" \;
for guide in cameras live-stream doglog doglog-room blur all-cameras evening-strip log-files log-marks clips \
  recording-light compare-autonomous; do
  cp "docs/$guide.md" "$home/docs/"
  # The pictures that the guide shows, in the same folders.
  { grep -o -E 'images/[A-Za-z0-9._/-]+' "docs/$guide.md" || true; } | sort -u | while read -r picture; do
    [ -f "docs/$picture" ] || continue
    mkdir -p "$home/docs/$(dirname "$picture")"
    cp "docs/$picture" "$home/docs/$picture"
  done
done
(cd "$home" && sha256sum galaxia-camera.exe galaxia-stream.exe pi/galaxia-camera-*)
