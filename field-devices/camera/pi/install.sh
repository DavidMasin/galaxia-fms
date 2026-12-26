#!/bin/sh
# Makes a Raspberry Pi send the pictures of all its cameras, from now on and after every restart:
#   sudo sh install.sh [the first camera's name] [the receiving computer's address]
# Without an address it finds the receiving computer by itself. Run it again to put a newer version on, and
#   sudo sh install.sh --back
# to have the version from before again. With --protect in front of the name, the card is protected as well, so that
# turning the Pi off at any moment does not damage it (see check.sh).
set -eu
[ "$(id -u)" = 0 ] || { echo "Run it with sudo: sudo sh install.sh"; exit 1; }
if [ "$(findmnt -no FSTYPE /)" = overlay ]; then
	echo "This Pi's card is protected, so nothing new stays on it. First: sudo galaxia-camera-check unprotect"
	echo "The Pi restarts; then run this again, with --protect in front of the name."
	exit 1
fi
before=/usr/local/share/galaxia-camera-before
if [ "${1:-}" = --back ]; then
	[ -f "$before/galaxia-camera" ] || { echo "There is no version from before."; exit 1; }
	systemctl disable --now galaxia-camera galaxia-camera-check.timer
	install -m 755 "$before/galaxia-camera" /usr/local/bin/galaxia-camera
	cp "$before/galaxia-camera.service" /etc/systemd/system/galaxia-camera.service
	systemctl daemon-reload
	systemctl enable --now galaxia-camera
	echo "The version from before runs again."
	exit 0
fi
protect=
if [ "${1:-}" = --protect ]; then
	protect=yes
	shift
fi
name=${1:-pi}
to=${2:-}
# Before, the address came first.
case $name in *.*) echo "The camera's name comes first now: sudo sh install.sh pi $name"; exit 1 ;; esac
cd "$(dirname "$0")"

# The system's programs decide, not the processor: Raspberry Pi OS can be 32-bit on a 64-bit board.
case $(dpkg --print-architecture) in
	arm64) program=galaxia-camera-arm64 ;;
	armhf) program=galaxia-camera-armhf ;;
	*) echo "This is for a Raspberry Pi (arm64 or armhf)"; exit 1 ;;
esac

if ! command -v ffmpeg >/dev/null; then
	echo "Installing ffmpeg (this needs the internet)..."
	apt-get update
	apt-get install -y --no-install-recommends ffmpeg
fi
if [ -n "$protect" ] && ! command -v overlayroot-chroot >/dev/null; then
	echo "Installing overlayroot (this needs the internet)..."
	apt-get update
	apt-get install -y --no-install-recommends overlayroot
fi

systemctl stop galaxia-camera 2>/dev/null || true
if [ -f /etc/systemd/system/galaxia-camera.service ] && [ -f /usr/local/bin/galaxia-camera ] &&
	! cmp -s "$program" /usr/local/bin/galaxia-camera; then
	mkdir -p "$before"
	cp /usr/local/bin/galaxia-camera /etc/systemd/system/galaxia-camera.service "$before/"
fi
install -m 755 "$program" /usr/local/bin/galaxia-camera.new
install -m 755 check.sh /usr/local/bin/galaxia-camera-check
cat > /etc/systemd/system/galaxia-camera.service <<UNIT
[Unit]
Description=Galaxia field cameras
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
# The options count only the first time; what is chosen later is in /var/lib/galaxia-camera.
ExecStart=/usr/local/bin/galaxia-camera run -cameras all -name $name -to "$to"
DynamicUser=yes
SupplementaryGroups=video
StateDirectory=galaxia-camera
Restart=always
RestartSec=5
# It has to say every two minutes that it is well.
WatchdogSec=120

[Install]
WantedBy=multi-user.target
UNIT
cat > /etc/systemd/system/galaxia-camera-started.service <<UNIT
[Unit]
Description=Write on the card how the Galaxia camera's last run ended

[Service]
Type=oneshot
ExecStart=/usr/local/bin/galaxia-camera-check start

[Install]
WantedBy=multi-user.target
UNIT
cat > /etc/systemd/system/galaxia-camera-check.service <<UNIT
[Unit]
Description=Look after the Galaxia camera's network

[Service]
Type=oneshot
ExecStart=/usr/local/bin/galaxia-camera-check
UNIT
cat > /etc/systemd/system/galaxia-camera-check.timer <<UNIT
[Unit]
Description=Look after the Galaxia camera's network every minute

[Timer]
OnBootSec=3min
OnUnitActiveSec=1min

[Install]
WantedBy=timers.target
UNIT
# These two are only for a protected card.
cat > /etc/systemd/system/galaxia-camera-load.service <<UNIT
[Unit]
Description=Take the Galaxia cameras' settings from the protected card
ConditionKernelCommandLine=overlayroot=tmpfs
RequiresMountsFor=/boot/firmware
Before=galaxia-camera.service galaxia-camera-started.service galaxia-camera-save.path

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/bin/galaxia-camera-check load

[Install]
WantedBy=multi-user.target
UNIT
cat > /etc/systemd/system/galaxia-camera-save.path <<UNIT
[Unit]
Description=Notice when the Galaxia cameras' settings change
ConditionKernelCommandLine=overlayroot=tmpfs

[Path]
PathChanged=/var/lib/private/galaxia-camera/settings.json

[Install]
WantedBy=multi-user.target
UNIT
cat > /etc/systemd/system/galaxia-camera-save.service <<UNIT
[Unit]
Description=Keep the Galaxia cameras' settings on the protected card

[Service]
Type=oneshot
ExecStart=/usr/local/bin/galaxia-camera-check save
UNIT
# The Pi's own watchdog turns it off and on when the whole system hangs. 15 seconds is the most it can do.
mkdir -p /etc/systemd/system.conf.d /etc/systemd/journald.conf.d
printf '[Manager]\nRuntimeWatchdogSec=15s\n' > /etc/systemd/system.conf.d/galaxia-camera.conf
# Without this the reason for a failure is gone after a restart.
printf '[Journal]\nStorage=persistent\nSystemMaxUse=50M\n' > /etc/systemd/journald.conf.d/galaxia-camera.conf
systemctl daemon-reload
systemctl restart systemd-journald || true
systemctl enable galaxia-camera galaxia-camera-started galaxia-camera-check.timer galaxia-camera-load galaxia-camera-save.path
# Last, as an unfinished installation is begun again only while this program is not there (see the card's user-data).
mv /usr/local/bin/galaxia-camera.new /usr/local/bin/galaxia-camera
systemctl start galaxia-camera galaxia-camera-check.timer
sleep 6
journalctl -u galaxia-camera -n 8 --no-pager -o cat || true
[ -z "$protect" ] || galaxia-camera-check protect
echo "Done. To stop it: sudo systemctl disable --now galaxia-camera"
