#!/bin/sh
# Makes a Raspberry Pi with a USB camera send pictures of the field, from now on and after every restart:
#   sudo sh install.sh [receiving computer's address] [camera's name]
set -eu
to=${1:-10.0.100.20}
name=${2:-pi}
[ "$(id -u)" = 0 ] || { echo "Run it with sudo: sudo sh install.sh"; exit 1; }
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
	apt-get install -y ffmpeg
fi

systemctl stop galaxia-camera 2>/dev/null || true
install -m 755 "$program" /usr/local/bin/galaxia-camera
cat > /etc/systemd/system/galaxia-camera.service <<UNIT
[Unit]
Description=Galaxia field camera
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/galaxia-camera send -to $to -name $name
DynamicUser=yes
SupplementaryGroups=video
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now galaxia-camera
sleep 6
journalctl -u galaxia-camera -n 8 --no-pager -o cat
echo "Done. To stop it: sudo systemctl disable --now galaxia-camera"
