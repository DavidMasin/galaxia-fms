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
#   --rsl PIN             the GPIO number of the Robot Signal Light's pin (16 to begin with), or off
#   --uninstall           take the kit off again
set -e

HERE="$(cd "$(dirname "$0")" && pwd)"
# A folder to install into instead of the real system, for the kit's tests.
ROOT="${GALAXIA_SC_ROOT:-}"
CONF="$ROOT/etc/galaxia-systemcore.conf"
SBIN="$ROOT/usr/local/sbin"
UNITS="$ROOT/etc/systemd/system"
SERVICES="can-bringup.service galaxia-sc-access.service galaxia-sc-net.service galaxia-sc-internet.service \
  galaxia-sc-voltage.service galaxia-sc-rsl.service"

new_team="" new_voltage="" new_topics="" new_iface="" new_rsl="" hat=yes hat_oscillator=16000000 uninstall=no
while [ $# -gt 0 ]; do
  case "$1" in
    --team) new_team="$2"; shift 2 ;;
    --hat-oscillator) hat_oscillator="$2"; shift 2 ;;
    --no-hat) hat=no; shift ;;
    --voltage) new_voltage="$2"; shift 2 ;;
    --voltage-topics) new_topics="$2"; shift 2 ;;
    --iface) new_iface="$2"; shift 2 ;;
    --rsl) new_rsl="$2"; shift 2 ;;
    --uninstall) uninstall=yes; shift ;;
    -h | --help) sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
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

# Where the installer mounts the boot partition when the image does not (the SystemCore image).
BOOT_MOUNT=/run/galaxia-boot
trap 'umount "$BOOT_MOUNT" 2>/dev/null || true' EXIT

# Prints the path of the Pi's config.txt. GALAXIA_SC_BOOT names the boot partition's folder when the caller
# knows it (the first-start script does). Raspberry Pi OS mounts it under /boot. The SystemCore image mounts
# nothing: it has a boot partition for each of its two systems, and the right one is the one whose cmdline.txt
# names the root file system that is running.
boot_config() {
  local path root card number
  for path in "${GALAXIA_SC_BOOT:+$GALAXIA_SC_BOOT/config.txt}" "$ROOT/boot/firmware/config.txt" \
    "$ROOT/boot/config.txt"; do
    if [ -n "$path" ] && [ -f "$path" ]; then
      echo "$path"
      return 0
    fi
  done
  [ -z "$ROOT" ] || return 1
  root="$(findmnt -no SOURCE / 2>/dev/null)"
  card="${root%"${root##*[!0-9]}"}"
  [ -n "$card" ] && [ "$card" != "$root" ] || return 1
  mkdir -p "$BOOT_MOUNT"
  for number in 2 3 1; do
    mount "$card$number" "$BOOT_MOUNT" 2>/dev/null || continue
    if [ -f "$BOOT_MOUNT/config.txt" ] && grep -qs "root=$root\b" "$BOOT_MOUNT/cmdline.txt"; then
      echo "$BOOT_MOUNT/config.txt"
      return 0
    fi
    umount "$BOOT_MOUNT"
  done
  return 1
}

# The SystemCore image's own services that set up its five on-board CAN controllers. On a Pi those are not
# there: the first one fails on the virtual buses and tries again every few seconds, taking the HAT's buses down
# each time. can-bringup.service does that work here.
# Since 2027.1 limelight_canbusconfig sets a bus's speed when a program asks for it, and robot.service itself asks
# for limelight_canbusprocess, so taking them out of the start is not enough: each also gets a condition that is
# never met while the kit is here.
IMAGE_CAN_SERVICES="limelight_canbusprocess.service limelight_canbuswatchdog.service limelight_canbusconfig.service"
DISABLED="$ROOT/etc/galaxia-systemcore.disabled"
HAT_RECORD="$ROOT/etc/galaxia-systemcore.hat"
ROBOT_DROPIN="$UNITS/robot.service.d/galaxia.conf"
COMMAND="$ROOT/usr/bin/galaxia-sc"
CERTIFICATES="$ROOT/usr/local/share/galaxia-ca-certificates.crt"

if [ "$uninstall" = yes ]; then
  echo "Taking the mock SystemCore kit off"
  for service in $SERVICES; do
    systemd disable --now "$service" 2>/dev/null || true
    rm -f "$UNITS/$service"
  done
  rm -f "$SBIN/galaxia-sc" "$SBIN/galaxia-sc-can" "$SBIN/galaxia-sc-net" "$SBIN/galaxia-sc-agent"
  systemd stop galaxia-sc-remote.service 2>/dev/null || true
  rm -f "$SBIN/galaxia-sc-internet" "$SBIN/galaxia-sc-remote" "$SBIN/galaxia-sc-access" "$CERTIFICATES" "$COMMAND"
  rm -f "$UNITS/galaxia-sc-remote.service"
  rm -rf "$ROOT/usr/local/lib/galaxia-remote" "$ROOT/var/lib/galaxia-remote"
  for service in $IMAGE_CAN_SERVICES; do
    rm -f "$UNITS/$service.d/galaxia.conf"
    rmdir "$UNITS/$service.d" 2>/dev/null || true
  done
  rm -f "$ROBOT_DROPIN" "$HAT_RECORD" "$UNITS/galaxia-sc-firstcheck.service"
  systemd daemon-reload
  if [ -f "$DISABLED" ]; then
    # shellcheck disable=SC2046
    systemd enable $(cat "$DISABLED") 2>/dev/null || true
    echo "Switched the image's own CAN services back on: $(tr '\n' ' ' <"$DISABLED")"
    rm -f "$DISABLED"
  fi
  echo "Left in place: $CONF, and the boot configuration: the CAN HAT's lines, and the image's own CAN lines"
  echo "that were switched off (they start with #galaxia#; config.txt.before-galaxia is the file as it was)."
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
case "$new_rsl" in
  "" | off | [2-9] | 1[0-9] | 2[0-7]) ;;
  *) echo "--rsl is a GPIO number from 2 to 27, or off." >&2; exit 2 ;;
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
[ -n "$new_rsl" ] && set_value RSL_GPIO "$new_rsl"
[ "$hat" = no ] && set_value CAN_FORCE_VIRTUAL 1
echo "    team $(sed -n 's/^TEAM=//p' "$CONF" | tail -n 1)"

echo "2/5 Programs ($SBIN)"
install -m 0755 "$HERE/sbin/galaxia-sc" "$HERE/sbin/galaxia-sc-can" "$HERE/sbin/galaxia-sc-net" \
  "$HERE/sbin/galaxia-sc-internet" "$HERE/sbin/galaxia-sc-remote" "$HERE/sbin/galaxia-sc-access" "$SBIN/"
# The image's own user has no sbin folder on its path.
mkdir -p "$(dirname "$COMMAND")"
ln -sf /usr/local/sbin/galaxia-sc "$COMMAND"
# The image has no list of the certificate authorities websites are checked against.
mkdir -p "$(dirname "$CERTIFICATES")"
install -m 0644 "$HERE/ca-certificates.crt" "$CERTIFICATES"
if [ -f "$HERE/bin/galaxia-sc-agent" ]; then
  # Stop it first: a running program's file cannot be written over.
  systemd stop galaxia-sc-voltage.service galaxia-sc-rsl.service 2>/dev/null || true
  install -m 0755 "$HERE/bin/galaxia-sc-agent" "$SBIN/galaxia-sc-agent"
else
  echo "    WARNING: bin/galaxia-sc-agent is not in this folder, so there is no battery voltage and no signal light."
  echo "    The kit in a Galaxia FMS release has it. From the source, build it on a computer with Go:"
  echo "      GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o mock-systemcore/bin/ ./cmd/galaxia-sc-agent"
fi

echo "3/5 CAN HAT in the boot configuration"
if [ "$hat" = no ]; then
  echo "    Skipped (--no-hat): every SystemCore bus is virtual, robot code uses the CANivore."
elif ! config="$(boot_config)"; then
  echo "    WARNING: no config.txt under /boot. Add the CAN HAT's overlays yourself (see the README)."
elif grep -q '^[[:space:]]*dtoverlay=mcp251' "$config"; then
  # Kits before 2026-12-17 wrote the two interrupt pins the wrong way round: each controller's interrupt went to
  # the other one's handler and neither bus moved a frame. Only lines this installer wrote are put right.
  if grep -q '^# Galaxia mock SystemCore' "$config" &&
    grep -q '^dtoverlay=mcp2515-can0,oscillator=[0-9]*,interrupt=25$' "$config" &&
    grep -q '^dtoverlay=mcp2515-can1,oscillator=[0-9]*,interrupt=23$' "$config"; then
    cp "$config" "$config.before-irq-swap"
    sed -i -E -e 's/^(dtoverlay=mcp2515-can0,oscillator=[0-9]+,interrupt=)25$/\123/' \
      -e 's/^(dtoverlay=mcp2515-can1,oscillator=[0-9]+,interrupt=)23$/\125/' "$config"
    echo "    Put right: the HAT's two interrupt pins were the wrong way round (old file: $config.before-irq-swap)."
  else
    echo "    Already there, left as it is:"
  fi
  grep -E '^[[:space:]]*(dtoverlay=mcp251|dtparam=spi)' "$config" | sed 's/^/      /'
else
  cp "$config" "$config.before-galaxia"
  # The SystemCore image sets up its own CAN controllers on pins the HAT uses (its chip selects, its data
  # lines and one of its interrupts), and switches the HAT's SPI bus off. Those lines are switched off here.
  sed -i -E 's/^[[:space:]]*(dtoverlay=(spi[1-6]-|sc-mcp25|i2c1,pins_10_11)|dtparam=spi=off)/#galaxia# &/' "$config"
  if grep -q '^#galaxia# ' "$config"; then
    echo "    Switched off in $config, because they use the HAT's pins:"
    grep '^#galaxia# ' "$config" | sed 's/^#galaxia# /      /'
  fi
  {
    echo
    echo "[all]"
    echo "# Galaxia mock SystemCore: the two MCP2515 controllers of the CAN HAT."
    echo "# The interrupt pins are the HAT's; the oscillator is the crystal beside each chip."
    grep -q '^[[:space:]]*dtparam=spi=on' "$config" || echo "dtparam=spi=on"
    # Waveshare 2-CH CAN HAT: the controller on chip select 0 (can0) interrupts on GPIO 23, the one on chip
    # select 1 (can1) on GPIO 25. Confirmed on David's Pi 5.
    echo "dtoverlay=mcp2515-can0,oscillator=$hat_oscillator,interrupt=23"
    echo "dtoverlay=mcp2515-can1,oscillator=$hat_oscillator,interrupt=25"
  } >>"$config"
  echo "    Added to $config (the old file is $config.before-galaxia):"
  tail -n 3 "$config" | sed 's/^/      /'
fi
# The CAN script and the check read this, since on the SystemCore image config.txt is not mounted later.
rm -f "$HAT_RECORD"
if [ "$hat" != no ] && config="$(boot_config)"; then
  grep -E '^[[:space:]]*(dtoverlay=mcp251|dtparam=spi)' "$config" >"$HAT_RECORD" || rm -f "$HAT_RECORD"
fi

echo "4/5 Services"
for service in $SERVICES; do
  install -m 0644 "$HERE/systemd/$service" "$UNITS/$service"
done
# Only "galaxia-sc remote on" starts this one, so it is not enabled.
install -m 0644 "$HERE/systemd/galaxia-sc-remote.service" "$UNITS/galaxia-sc-remote.service"
# The image loads robot_heartbeat here, before any CAN interface exists, where it fails. can-bringup.service
# loads it at the right moment.
rm -f "$ROOT/etc/modules-load.d/robot_heartbeat.conf"
for service in $IMAGE_CAN_SERVICES; do
  mkdir -p "$UNITS/$service.d"
  printf '[Unit]\nConditionPathExists=!/usr/local/sbin/galaxia-sc-can\n' >"$UNITS/$service.d/galaxia.conf"
  for link in "$UNITS"/*.wants/"$service"; do
    [ -e "$link" ] || [ -L "$link" ] || continue
    rm -f "$link"
    grep -qsx "$service" "$DISABLED" || echo "$service" >>"$DISABLED"
    echo "    Switched off the image's own $service (can-bringup.service does its work on a Pi)"
  done
done
if [ -f "$UNITS/robot.service" ] || [ -f "$ROOT/usr/lib/systemd/system/robot.service" ]; then
  # The image's robot.service waits 5 to 15 seconds at every start for all five buses to say "UP", which a virtual
  # bus never says. can-bringup.service has them ready before it instead.
  mkdir -p "$(dirname "$ROBOT_DROPIN")"
  printf '[Unit]\nAfter=can-bringup.service\n\n[Service]\nExecStartPre=\n' >"$ROBOT_DROPIN"
fi
systemd daemon-reload
# shellcheck disable=SC2086
systemd enable $SERVICES >/dev/null 2>&1 || systemd enable $SERVICES
# The address, the voltage and the signal light take effect now. The CAN buses wait for the reboot, so a running robot program
# does not lose them under its feet.
# (Not during the Pi's first start from a prepared card, where nothing else runs yet: see firstboot.sh.)
[ -n "$GALAXIA_SC_NO_START" ] || systemd restart galaxia-sc-net.service galaxia-sc-internet.service \
  galaxia-sc-voltage.service galaxia-sc-rsl.service

echo "5/5 Done"
echo
if [ -z "$ROOT" ]; then
  echo "    Robot address: $("$SBIN/galaxia-sc-net" --print 2>/dev/null)"
fi
echo "    Now:  sudo reboot"
echo "    Then: galaxia-sc check"
