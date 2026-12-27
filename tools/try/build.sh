#!/usr/bin/env bash
# Builds the package to try from an unmerged commit. Only on a branch that is never merged.
#   tools/try/build.sh <version> <out>
# out/galaxia-try-at-home-NOT-MERGED/   everything for one PC with a simulated field
# out/for-the-field-NOT-MERGED/         the two setup programs
set -euo pipefail
version="$1"
mkdir -p "$2"; out="$(cd "$2" && pwd)"
cd "$(dirname "$0")/../.."
home="$out/galaxia-try-at-home-NOT-MERGED"; field="$out/for-the-field-NOT-MERGED"
rm -rf "$home" "$field"; mkdir -p "$home" "$field"

bash tools/installer/build.sh "$version" "$field"
rm "$field"/*.zip # Only the Update button of a real release uses these.

export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
build() { go build -trimpath -ldflags "${3:-}" -o "$home/$1.exe" "$2"; }
build galaxia-fms .
build galaxia-field ./cmd/galaxia-field -H=windowsgui
build galaxia-ds ./cmd/galaxia-ds -H=windowsgui
build galaxia-device-setup ./cmd/galaxia-device-setup
build galaxia-camera ./cmd/galaxia-camera
build galaxia-stream ./cmd/galaxia-stream
cp -r LICENSE NOTICE.md README.md docs font games schedules static switch_config.txt templates "$home/"
rm -rf "$home/static/logs"
find "$home/static/img/avatars" -type f ! -name 0.png -delete
cp tools/start-simulation.bat tools/simulation-address.ps1 "$home/"
sed 's/\r*$/\r/' tools/try/START-HERE.txt > "$home/START-HERE.txt"
cat > "$home/COMMITS.txt" < <(git log -1 --format='Built from %H of %ci'; cat tools/try/COMMITS.txt)

# The simulated cameras need ffmpeg. The same build as the OBS check uses.
zip="$(mktemp)"
curl -fsSL -o "$zip" https://github.com/GyanD/codexffmpeg/releases/download/8.1/ffmpeg-8.1-essentials_build.zip
echo "8748283d821613d930b0e7be685aaa9df4ca6f0ad4d0c42fd02622b3623463c6  $zip" | sha256sum -c -
unzip -q -j -o "$zip" '*/bin/ffmpeg.exe' -d "$home"
rm "$zip"
echo "ffmpeg.exe 8.1 is FFmpeg, under the GNU GPL version 3: https://ffmpeg.org, source at https://ffmpeg.org/releases/" > "$home/ffmpeg-licence.txt"
(cd "$out" && find . -name '*.exe' -exec sha256sum {} +)
