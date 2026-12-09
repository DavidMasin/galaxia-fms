#!/bin/bash
# Turns a Raspberry Pi 5 running the FIRST SystemCore image into a mock SystemCore that works with Galaxia FMS:
# the team address (10.TE.AM.2), the CAN HAT's buses and a CANivore, and a battery voltage for the Driver Station
# and the FMS. Run it on the Pi, from this folder:
#
#   sudo ./install.sh --team 5987
#
# It is safe to run again: it keeps the settings already in /etc/galaxia-systemcore.conf and only changes the
# ones named on the command line.
#
#   --team N              the team number (asked for the first time, kept afterwards)
#   --hat-oscillator HZ   the crystal on the CAN HAT, in hertz: 16000000 (the default), 12000000 or 8000000.
#                         Read it off the metal can beside each MCP2515 chip.
#   --no-hat              there is no CAN HAT: leave the boot configuration alone, use the CANivore
#   --voltage SOURCE      auto (the default), can, nt, fixed or off
#   --voltage-topics "A B"  robot program topics that hold the battery voltage
#   --iface NAME          the wired port to the robot radio (default: eth0)
#   --uninstall           take the kit off again
set -e

HERE="$(cd "$(dirname "$0")" && pwd)"
# A folder to install into instead of the real system, for the kit's tests.
ROOT="${GALAXIA_SC_ROOT:-}"
CONF="$ROOT/etc/galaxia-systemcore.conf"
SBIN="$ROOT/usr/local/sbin"
UNITS="$ROOT/etc/systemd/system"
SERVICES="can-bringup.service galaxia-sc-net.service galaxia-sc-voltage.service"

new_team="" new_voltage="" new_topics="" new_iface="" hat=yes hat_oscillator=16000000 uninstall=no
while [ $# -gt 0 ]; do
  case "$1" in
    --team) new_team="$2"; shift 2 ;;
    --hat-oscillator) hat_oscillator="$2"; shift 2 ;;
    --no-hat) hat=no; shift ;;
    --voltage) new_voltage="$2"; shift 2 ;;
    --voltage-topics) new_topics="$2"; shift 2 ;;
    --iface) new_iface="$2"; shift 2 ;;
    --uninstall) uninstall=yes; shift ;;
    -h | --help) sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "Unknown option $1. Try --help." >&2; exit 2 ;;
  esac
done

systemd() { # Only on the real system.
  [ -n "$ROOT" ] || systemctl "$@"
}

if [ -z "$ROOT" ] && [ "$(id -u)" != 0 ]; then
  echo "Run it as root:  sudo ./install.sh $*" >&2
  exit 1
fi

boot_config() {
  local path
  for path in "$ROOT/boot/firmware/config.txt" "$ROOT/boot/config.txt"; do
    if [ -f "$path" ]; then
      echo "$path"
      return 0
    fi
  done
  return 1
}

if [ "$uninstall" = yes ]; then
  echo "Taking the mock SystemCore kit off"
  for service in $SERVICES; do
    systemd disable --now "$service" 2>/dev/null || true
    rm -f "$UNITS/$service"
  done
  rm -f "$SBIN/galaxia-sc" "$SBIN/galaxia-sc-can" "$SBIN/galaxia-sc-net" "$SBIN/galaxia-sc-agent"
  systemd daemon-reload
  echo "Left in place: $CONF, and the CAN HAT lines in the boot configuration."
  echo "Without can-bringup.service the robot program will not start until something else makes can_s0 to can_s4."
  exit 0
fi

case "$hat_oscillator" in
  8000000 | 12000000 | 16000000 | 20000000 | 40000000) ;;
  *) echo "--hat-oscillator is the crystal's frequency in hertz, such as 16000000." >&2; exit 2 ;;
esac
case "$new_voltage" in
  "" | auto | can | nt | fixed | off) ;;
  *) echo "--voltage is auto, can, nt, fixed or off." >&2; exit 2 ;;
esac

if [ -z "$ROOT" ] && [ "$(uname -m)" != aarch64 ]; then
  echo "This is for a Raspberry Pi 5 (aarch64), and this computer is $(uname -m)." >&2
  exit 1
fi

echo "1/5 Settings ($CONF)"
mkdir -p "$(dirname "$CONF")" "$SBIN" "$UNITS"
[ -f "$CONF" ] || install -m 0644 "$HERE/galaxia-systemcore.conf" "$CONF"
set_value() { # name, value: replaces the line, or adds it
  local value="$2"
  case "$value" in *" "*) value="\"$value\"" ;; esac
  if grep -q "^$1=" "$CONF"; then
    sed -i "s|^$1=.*|$1=$value|" "$CONF"
  else
    echo "$1=$value" >>"$CONF"
  fi
}
current_team="$(sed -n 's/^TEAM=//p' "$CONF" | tr -d '"' | tail -n 1)"
if [ -z "$new_team" ] && { [ -z "$current_team" ] || [ "$current_team" = 0 ]; }; then
  if [ -t 0 ]; then
    read -r -p "    Team number: " new_team
  else
    echo "    No team number yet: give one with --team." >&2
    exit 2
  fi
fi
if [ -n "$new_team" ]; then
  case "$new_team" in
    *[!0-9]*) echo "    The team number is digits only." >&2; exit 2 ;;
  esac
  if [ "$((10#$new_team))" -lt 1 ] || [ "$((10#$new_team))" -gt 25599 ]; then
    echo "    A team number is between 1 and 25599." >&2
    exit 2
  fi
  set_value TEAM "$((10#$new_team))"
fi
[ -n "$new_voltage" ] && set_value VOLTAGE_SOURCE "$new_voltage"
[ -n "$new_topics" ] && set_value VOLTAGE_TOPICS "$new_topics"
[ -n "$new_iface" ] && set_value ROBOT_IFACE "$new_iface"
[ "$hat" = no ] && set_value CAN_FORCE_VIRTUAL 1
echo "    team $(sed -n 's/^TEAM=//p' "$CONF" | tail -n 1)"

echo "2/5 Programs ($SBIN)"
install -m 0755 "$HERE/sbin/galaxia-sc" "$HERE/sbin/galaxia-sc-can" "$HERE/sbin/galaxia-sc-net" "$SBIN/"
if [ -f "$HERE/bin/galaxia-sc-agent" ]; then
  # Stop it first: a running program's file cannot be written over.
  systemd stop galaxia-sc-voltage.service 2>/dev/null || true
  install -m 0755 "$HERE/bin/galaxia-sc-agent" "$SBIN/galaxia-sc-agent"
else
  echo "    WARNING: bin/galaxia-sc-agent is not in this folder, so no battery voltage will be reported."
  echo "    The kit in a Galaxia FMS release has it. From the source, build it on a computer with Go:"
  echo "      GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o mock-systemcore/bin/ ./cmd/galaxia-sc-agent"
fi

echo "3/5 CAN HAT in the boot configuration"
if [ "$hat" = no ]; then
  echo "    Skipped (--no-hat): every SystemCore bus is virtual, robot code uses the CANivore."
elif ! config="$(boot_config)"; then
  echo "    WARNING: no config.txt under /boot. Add the CAN HAT's overlays yourself (see the README)."
elif grep -q '^[[:space:]]*dtoverlay=mcp251' "$config"; then
  echo "    Already there, left as it is:"
  grep -E '^[[:space:]]*(dtoverlay=mcp251|dtparam=spi)' "$config" | sed 's/^/      /'
else
  cp "$config" "$config.before-galaxia"
  {
    echo
    echo "[all]"
    echo "# Galaxia mock SystemCore: the two MCP2515 controllers of the CAN HAT."
    echo "# The interrupt pins are the HAT's; the oscillator is the crystal beside each chip."
    grep -q '^[[:space:]]*dtparam=spi=on' "$config" || echo "dtparam=spi=on"
    echo "dtoverlay=mcp2515-can0,oscillator=$hat_oscillator,interrupt=25"
    echo "dtoverlay=mcp2515-can1,oscillator=$hat_oscillator,interrupt=23"
  } >>"$config"
  echo "    Added to $config (the old file is $config.before-galaxia):"
  tail -n 3 "$config" | sed 's/^/      /'
fi

echo "4/5 Services"
for service in $SERVICES; do
  install -m 0644 "$HERE/systemd/$service" "$UNITS/$service"
done
# The image loads robot_heartbeat here, before any CAN interface exists, where it fails. can-bringup.service
# loads it at the right moment.
rm -f "$ROOT/etc/modules-load.d/robot_heartbeat.conf"
systemd daemon-reload
# shellcheck disable=SC2086
systemd enable $SERVICES >/dev/null 2>&1 || systemd enable $SERVICES
# The address and the voltage take effect now. The CAN buses wait for the reboot, so a running robot program
# does not lose them under its feet.
# (Not during the Pi's first start from a prepared card, where nothing else runs yet: see firstboot.sh.)
[ -n "$GALAXIA_SC_NO_START" ] || systemd restart galaxia-sc-net.service galaxia-sc-voltage.service

echo "5/5 Done"
echo
if [ -z "$ROOT" ]; then
  echo "    Robot address: $("$SBIN/galaxia-sc-net" --print 2>/dev/null)"
fi
echo "    Now:  sudo reboot"
echo "    Then: galaxia-sc check"
