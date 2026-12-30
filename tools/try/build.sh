#!/usr/bin/env bash
# Builds the package to try from an unmerged commit. Only on a branch that is never merged.
#   tools/try/build.sh <out>
# out/galaxia-try-NOT-MERGED/ is everything for one PC with a simulated field. It installs nothing.
set -euo pipefail
mkdir -p "$1"
home="$(cd "$1" && pwd)/galaxia-try-NOT-MERGED"
cd "$(dirname "$0")/../.."
rm -rf "$home"
mkdir -p "$home"
# TRY_OS=linux makes the same package for a look on Linux.
export GOOS=${TRY_OS:-windows} GOARCH=amd64 CGO_ENABLED=0
exe=.exe; [ "$GOOS" = windows ] || exe=
build() { go build -trimpath -ldflags "$([ "$GOOS" = windows ] && echo "${3:-}")" -o "$home/$1$exe" "$2"; }
build start-trying ./tools/try/start
build galaxia-fms .
build galaxia-field ./cmd/galaxia-field -H=windowsgui
build pretend-robot ./tools/pretend-robot
build galaxia-camera ./cmd/galaxia-camera
# galaxia-join.exe and galaxia-ds.exe stay out: joining a laptop would put a Windows service on the PC.
# The simulated cameras and the films need ffmpeg.
if [ "$GOOS" = windows ]; then
  zip="$1/ffmpeg.zip"
  curl -fsSL -o "$zip" https://github.com/GyanD/codexffmpeg/releases/download/8.1/ffmpeg-8.1-essentials_build.zip
  echo "8748283d821613d930b0e7be685aaa9df4ca6f0ad4d0c42fd02622b3623463c6  $zip" | sha256sum -c -
  unzip -qjo "$zip" '*/bin/ffmpeg.exe' '*/LICENSE' -d "$1/ffmpeg"
  cp "$1/ffmpeg/ffmpeg.exe" "$home/"
  cp "$1/ffmpeg/LICENSE" "$home/ffmpeg-LICENSE.txt"
fi
cp -r LICENSE NOTICE.md README.md docs font games schedules static switch_config.txt templates "$home/"
rm -rf "$home/static/logs"
find "$home/static/img/avatars" -type f ! -name 0.png -delete 2>/dev/null || true
sed 's/\r*$/\r/' tools/try/START-HERE.txt > "$home/START-HERE.txt"
{ git log -1 --format='Built from %H of %ci'; cat tools/try/COMMITS.txt; } > "$home/COMMITS.txt"
(cd "$home" && sha256sum start-trying* galaxia-* pretend-robot*)
