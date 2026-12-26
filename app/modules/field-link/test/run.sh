#!/bin/bash
# Tries the app's HTTPS on a Mac against a Galaxia of this checkout: app/modules/field-link/test/run.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
folder="$(mktemp -d)"
cd "$here/../../../.."
go build -o "$folder/galaxia-fms" .
swiftc -O "$here/../ios/PinnedLink.swift" "$here/main.swift" -o "$folder/try"
# Its own home, so that its certificate does not stay in yours.
HOME="$folder" "$folder/galaxia-fms" -dev -no-window -port 18090 -db "$folder/event.db" > "$folder/fms.log" 2>&1 &
trap 'kill $(jobs -p) 2> /dev/null || true' EXIT
python3 -m http.server 18091 --bind 127.0.0.1 --directory "$here" > /dev/null 2>&1 &
python3 -c 'import socket, time
server = socket.create_server(("127.0.0.1", 18092))
time.sleep(600)' &
for _ in $(seq 100); do
	curl -skf https://127.0.0.1:18090/api/v1/field > /dev/null && break
	sleep 0.2
done
hash="$(openssl x509 -in "$folder/Library/Application Support/galaxia/private/"https-*.key -outform der | openssl dgst -sha256 -binary |
	base64 | tr '+/' '-_' | tr -d '=')"
"$folder/try" 127.0.0.1:18090 "$hash" 127.0.0.1:18091 127.0.0.1:18092
