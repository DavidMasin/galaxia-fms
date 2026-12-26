#!/bin/sh
# Installs the camera program on this computer, as on a Raspberry Pi, and the version from before again. It changes the
# system, so it is only for a machine that is thrown away afterwards, as the one of the automatic tests:
#   CI=true sudo -E sh test_install.sh
# The programs for the Pi (galaxia-camera-arm64) have to lie beside it.
set -eu
[ "${CI:-}" = true ] || { echo "Not here: this changes the system."; exit 1; }
cd "$(dirname "$0")"
work=$(mktemp -d)

fail() {
	echo "FAILED: $1"
	journalctl -u galaxia-camera -n 40 --no-pager -o cat || true
	exit 1
}

# within gives a command some seconds to come true.
within() {
	seconds=$1
	what=$2
	shift 2
	while ! "$@" >/dev/null 2>&1; do
		seconds=$((seconds - 1))
		[ "$seconds" -gt 0 ] || fail "$what"
		sleep 1
	done
	echo "ok: $what"
}

# A stand-in for the version from before there was this one.
cat > /usr/local/bin/galaxia-camera <<'OLD'
#!/bin/sh
exec sleep infinity
OLD
chmod 755 /usr/local/bin/galaxia-camera
cat > /etc/systemd/system/galaxia-camera.service <<'UNIT'
[Service]
ExecStart=/usr/local/bin/galaxia-camera -to 10.0.100.20
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl start galaxia-camera
cp /usr/local/bin/galaxia-camera /etc/systemd/system/galaxia-camera.service "$work/"

"./galaxia-camera-$(dpkg --print-architecture)" receive -folder "$work/pictures" -phone-port 0 > "$work/receiver.log" 2>&1 &
receiver=$!
trap 'kill $receiver' EXIT

is_new() { systemctl is-active -q galaxia-camera && cmp -s "galaxia-camera-$(dpkg --print-architecture)" /usr/local/bin/galaxia-camera; }
is_old() { systemctl is-active -q galaxia-camera && cmp -s "$work/galaxia-camera" /usr/local/bin/galaxia-camera; }
has_page() { curl -fs http://localhost:8793/ | grep -q "Cameras on this computer"; }
reports() { curl -fs http://localhost:8791/cameras.json | grep -q "\"name\":\"$(hostname)\""; }
another() { now=$(systemctl show -p MainPID --value galaxia-camera); [ "$now" != 0 ] && [ "$now" != "$main" ]; }

sh install.sh pi 127.0.0.1
within 10 "the new version runs" is_new
within 15 "its page answers" has_page
within 20 "the receiving computer knows this one" reports
systemctl is-enabled -q galaxia-camera galaxia-camera-started galaxia-camera-check.timer || fail "it starts by itself"
main=$(systemctl show -p MainPID --value galaxia-camera)
systemctl kill -s KILL galaxia-camera
within 20 "it runs again after it was killed" another
within 20 "its page answers again" has_page
/usr/local/bin/galaxia-camera-check || fail "the look after the network"

sh install.sh pi 127.0.0.1
within 10 "installed again, it still runs" is_new
sh install.sh --back
within 10 "the version from before runs again" is_old
cmp -s "$work/galaxia-camera.service" /etc/systemd/system/galaxia-camera.service || fail "its options are as before"
echo "All is well."
