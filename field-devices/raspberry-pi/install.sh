#!/bin/sh
# Sets up this folder's Galaxia field device on a Raspberry Pi (Raspberry Pi OS Bookworm or newer) and starts it
# now and at every boot. Run it from this folder:  sh install.sh
# It also adds the field devices' Wi-Fi, so the Pi joins it when it is in range; it does not leave the network the
# Pi is on now.
set -e

WIFI_NAME="${WIFI_NAME:-galaxia-devices}"
WIFI_PASSWORD="${WIFI_PASSWORD:-galaxia-field}"
HERE="$(cd "$(dirname "$0")" && pwd)"
USER_NAME="$(id -un)"

echo "1/4 Python and GPIO packages"
sudo apt-get update -qq
sudo apt-get install -y -qq python3-venv python3-gpiozero python3-lgpio >/dev/null

echo "2/4 The Galaxia device library"
python3 -m venv --system-site-packages "$HERE/.venv"
if [ -f "$HERE/../../sdk/python/pyproject.toml" ]; then
  "$HERE/.venv/bin/pip" install -q "$HERE/../../sdk/python"
else
  "$HERE/.venv/bin/pip" install -q "galaxia-device @ git+https://github.com/Galaxia5987/galaxia-fms#subdirectory=sdk/python"
fi

echo "3/4 The field devices' Wi-Fi ($WIFI_NAME)"
if command -v nmcli >/dev/null; then
  sudo nmcli connection delete galaxia-devices >/dev/null 2>&1 || true
  sudo nmcli connection add type wifi con-name galaxia-devices ssid "$WIFI_NAME" \
    wifi-sec.key-mgmt wpa-psk wifi-sec.psk "$WIFI_PASSWORD" \
    connection.autoconnect yes connection.autoconnect-priority 10 >/dev/null
else
  echo "   NetworkManager is not here: join \"$WIFI_NAME\" yourself."
fi

echo "4/4 Start with the Pi"
sudo tee /etc/systemd/system/galaxia-device.service >/dev/null <<UNIT
[Unit]
Description=Galaxia field device
After=network-online.target
Wants=network-online.target

[Service]
User=$USER_NAME
WorkingDirectory=$HERE
ExecStart=$HERE/.venv/bin/python $HERE/galaxia_device.py
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
UNIT
sudo systemctl daemon-reload
sudo systemctl enable --now galaxia-device >/dev/null 2>&1
sudo systemctl restart galaxia-device

echo
echo "Done. The device is running; see what it says with:  journalctl -u galaxia-device -f"
echo "Approve it on the FMS: Setup > Devices."
