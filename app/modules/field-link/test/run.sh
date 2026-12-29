#!/bin/bash
# Tries the app's HTTPS on a Mac against a Galaxia of this checkout: app/modules/field-link/test/run.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
folder="$(mktemp -d)"
cd "$here/../../../.."
go build -o "$folder/galaxia-fms" .
swiftc -O "$here"/../ios/{PinnedLink,AnswerReader,Nearby}.swift "$here"/{main,reader}.swift -o "$folder/try"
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
key="$(ls "$folder/Library/Application Support/galaxia/private/"https-*.key)"
# Two with the field's certificate too, which answer one request on each connection with the connection's number. At the
# second one the first drops the connection, and the other says nothing, like one that died without a word.
python3 -c 'import socket, ssl, sys, threading
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain(sys.argv[1])
def serve(plain, number, silent):
    with context.wrap_socket(plain, server_side=True) as phone:
        phone.recv(65536)
        phone.sendall(f"HTTP/1.1 200 OK\r\nContent-Length: {len(str(number))}\r\n\r\n{number}".encode())
        while phone.recv(65536) and silent:
            pass
def listen(port, silent):
    server = socket.create_server(("127.0.0.1", port))
    number = 0
    while True:
        plain, _ = server.accept()
        number += 1
        threading.Thread(target=serve, args=(plain, number, silent), daemon=True).start()
threading.Thread(target=listen, args=(18094, True), daemon=True).start()
listen(18093, False)' "$key" &
# As the field announces itself. Its own answer is not used here, as it does not answer the computer it runs on.
dns-sd -R "Field of this test" _galaxia-fms._tcp local 18090 > /dev/null &
hash="$(openssl x509 -in "$key" -outform der | openssl dgst -sha256 -binary |
	base64 | tr '+/' '-_' | tr -d '=')"
"$folder/try" 127.0.0.1:18090 "$hash" 127.0.0.1:18091 127.0.0.1:18092 127.0.0.1:18093 127.0.0.1:18094
