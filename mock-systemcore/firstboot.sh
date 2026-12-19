#!/bin/bash
# Installs the mock SystemCore kit the first time a prepared SD card starts, with nobody logged in.
#
# galaxia-sc-setup puts this file on the card's boot partition as galaxia/setup.sh, beside the kit (kit.tgz) and
# the answers (setup.txt), and adds words to cmdline.txt that make the Pi run it instead of starting normally.
# It installs the kit, takes those words out again and the Pi restarts into the finished system. What happened
# is in galaxia/setup.log on the card, which any computer can read.
#
# If a Pi starts normally with nothing installed, its image ignored those words. Then run this by hand, after
# mounting the boot partition where the image does not (the SystemCore image):
#   sudo mount /dev/mmcblk0p2 /mnt && sudo bash /mnt/galaxia/setup.sh

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BOOT="$(dirname "$HERE")"
# A folder that stands for the Pi's disk, for the kit's tests.
ROOT="${GALAXIA_SC_ROOT:-}"
KIT="$ROOT/usr/local/share/galaxia-mock-systemcore"

# The boot partition can be read-only at this point.
[ -n "$ROOT" ] || mount -o remount,rw "$BOOT" 2>/dev/null
exec >>"$HERE/setup.log" 2>&1
echo "== Galaxia mock SystemCore setup, $(date '+%Y-%m-%d %H:%M:%S') =="

# First of all, so that a failure further down cannot make the Pi run this at every start.
if [ -f "$BOOT/cmdline.txt" ]; then
  sed -i -e 's/ *systemd\.run="[^"]*"//' -e 's/ *systemd\.run_success_action=[^ ]*//' \
    -e 's/ *systemd\.run_failure_action=[^ ]*//' -e 's/ *systemd\.unit=kernel-command-line\.target//' \
    "$BOOT/cmdline.txt"
  echo "cmdline.txt is back to: $(cat "$BOOT/cmdline.txt")"
fi

# The answers are NAME=value lines, possibly written on Windows.
setting() {
  tr -d '\r' <"$HERE/setup.txt" 2>/dev/null | sed -n "s/^$1=//p" | tail -n 1
}
team="$(setting TEAM)"
hat="$(setting HAT)"
oscillator="$(setting HAT_OSCILLATOR)"
voltage="$(setting VOLTAGE)"

status=0
rm -rf "$KIT"
mkdir -p "$KIT"
if ! tar -xzf "$HERE/kit.tgz" -C "$KIT"; then
  echo "FAILED: could not unpack $HERE/kit.tgz"
  status=1
else
  options=(--team "$team")
  if [ "$hat" = no ]; then
    options+=(--no-hat)
  elif [ -n "$oscillator" ]; then
    options+=(--hat-oscillator "$oscillator")
  fi
  [ -n "$voltage" ] && options+=(--voltage "$voltage")
  echo "install.sh ${options[*]}"
  GALAXIA_SC_NO_START=1 GALAXIA_SC_BOOT="$BOOT" bash "$KIT/install.sh" "${options[@]}" </dev/null || status=1
fi


# CTRE's CANivore driver, when galaxia-sc-setup put it on the card (canivore.tgz is the files of CTRE's
# canivore-usb package). It works only on the kernel it was built for, so it is left out on any other; the
# kit itself works without it.
if [ "$status" = 0 ] && [ -f "$HERE/canivore.tgz" ]; then
  kernel="${GALAXIA_SC_KERNEL:-$(uname -r)}"
  built="$(setting CANIVORE_KERNEL)"
  unpacked="$(mktemp -d)"
  if [ -n "$built" ] && [ "$built" != "$kernel" ]; then
    echo "CANivore driver NOT installed: it is built for kernel $built and this system runs $kernel."
    echo "  Get CTRE's canivore-usb package for this SystemCore OS build and install it with opkg."
  elif ! tar -xzf "$HERE/canivore.tgz" -C "$unpacked" || ! ko="$(find "$unpacked" -name canivore-usb.ko | head -n 1)" ||
    [ -z "$ko" ]; then
    echo "CANivore driver NOT installed: $HERE/canivore.tgz does not hold canivore-usb.ko."
  else
    modules="$ROOT/usr/lib/modules/$kernel/updates/canivore-usb"
    mkdir -p "$modules" "$ROOT/usr/bin"
    cp "$ko" "$modules/canivore-usb.ko"
    for program in caniv canivore_setup canivore_shutdown; do
      [ -f "$unpacked/usr/bin/$program" ] && cp "$unpacked/usr/bin/$program" "$ROOT/usr/bin/$program" &&
        chmod 755 "$ROOT/usr/bin/$program"
    done
    # As CTRE's own package does: these two set the CANivore up for programs that are not root.
    chmod u+s "$ROOT/usr/bin/canivore_setup" "$ROOT/usr/bin/canivore_shutdown" 2>/dev/null
    if [ -z "$ROOT" ]; then
      depmod -a "$kernel"
      modprobe canivore-usb || echo "  (it loads at the next start, when the CANivore is plugged in)"
    fi
    echo "CANivore driver installed for kernel $kernel: a CANivore on USB becomes a CAN bus after the restart."
  fi
  rm -rf "$unpacked"
fi

if [ "$status" = 0 ]; then
  # After the next start, once, leave the kit's own check on the card too: it says whether the CAN buses, the
  # address and the voltage came up, without anyone logging in.
  device="$(findmnt -no SOURCE "$BOOT" 2>/dev/null | head -n 1)"
  cat >"$ROOT/etc/systemd/system/galaxia-sc-firstcheck.service" <<UNIT
[Unit]
Description=Mock SystemCore: write the first check to the SD card's boot partition

[Service]
ExecStart=/usr/local/sbin/galaxia-sc first-check ${device:-none} $(basename "$HERE")/check.txt

[Install]
WantedBy=multi-user.target
UNIT
  [ -n "$ROOT" ] || systemctl enable galaxia-sc-firstcheck.service
  echo "DONE: the kit is installed. The Pi restarts now; about a minute later galaxia/check.txt appears here."
else
  echo "FAILED: the kit is not installed. Fix what is named above and run this script again (see the README)."
fi
sync
exit "$status"
