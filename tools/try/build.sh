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
cp -r tools/try/films "$home/"
cp -r LICENSE NOTICE.md README.md docs font games schedules static switch_config.txt templates "$home/"
rm -rf "$home/static/logs"
find "$home/static/img/avatars" -type f ! -name 0.png -delete 2>/dev/null || true
sed 's/\r*$/\r/' tools/try/START-HERE.txt > "$home/START-HERE.txt"
{ git log -1 --format='Built from %H of %ci'; cat tools/try/COMMITS.txt; } > "$home/COMMITS.txt"
(cd "$home" && sha256sum start-trying* galaxia-* pretend-robot*)
