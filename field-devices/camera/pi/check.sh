#!/bin/sh
# Looks after a camera's Raspberry Pi. install.sh puts it in place; systemd runs it.
#   check.sh start      once after turning on: writes how the last run ended on the card's first partition, where any
#                       computer can read it when the Pi no longer answers
#   check.sh            every minute: turns the network off and on again when it has been gone for a while
# A person can protect the card, so that turning the Pi off at any moment does not damage it. Then what the system
# writes stays in memory and is gone after a restart, all but the cameras' settings:
#   sudo galaxia-camera-check protect     and   sudo galaxia-camera-check unprotect     Both restart the Pi.
#   check.sh load       before the cameras of a protected Pi start: takes the settings from the card
#   check.sh save       after they changed: puts them there
# shellcheck disable=SC2317,SC2329 # on_card calls functions by their names.
set -u
card=/boot/firmware
[ -d "$card" ] || card=/boot
settings=/var/lib/private/galaxia-camera/settings.json
saved=$card/galaxia-settings.json

is_protected() { [ "$(findmnt -no FSTYPE /)" = overlay ]; }

# on_card runs a command that writes on the card's first partition. On a protected Pi that is read-only all other time.
on_card() {
	(
		flock 9
		if is_protected; then mount -o remount,rw "$card"; fi
		"$@"
		result=$?
		sync
		if is_protected; then mount -o remount,ro "$card"; fi
		exit "$result"
	) 9> /run/galaxia-camera-card
}

# At any moment there is a whole file: the new one, or the one before.
save_settings() { cp "$settings" "$saved.new" && sync "$saved.new" && mv "$saved.new" "$saved"; }

write_started() {
	{
		echo "Turned on: $(date)"
		echo "Address: $(hostname -I)"
		echo "Power and heat (0x0 is good, anything else not): $(vcgencmd get_throttled 2>&1)"
		echo "Memory card: $(dmesg | grep -iE 'mmc.*(error|timeout)|I/O error|EXT4-fs error' | tail -n 5)"
		if is_protected; then echo "The card is protected. galaxia-log.txt is from the last time the network was gone."; fi
	} > "$card/galaxia-started.txt"
	# A protected Pi does not remember its last run.
	is_protected || write_log -1
}

write_log() { journalctl -b "$1" -n 300 --no-pager > "$card/galaxia-log.txt" 2>&1; }

case ${1:-} in
start)
	# The network takes a moment, and the address is what a person looks for in this file.
	tries=0
	while [ -z "$(hostname -I | tr -d ' ')" ] && [ "$tries" -lt 30 ]; do
		tries=$((tries + 1))
		sleep 1
	done
	on_card write_started
	exit 0
	;;
load)
	mount -o remount,ro "$card"
	# Half a file is worse than what was there when the card was protected.
	if [ "$(tail -c 1 "$saved" 2>/dev/null)" = "}" ]; then
		cp "$saved" "$settings" && chown --reference="$(dirname "$settings")" "$settings"
	fi
	exit 0
	;;
save)
	# Several changes in a row are written once.
	sleep 2
	cmp -s "$settings" "$saved" || on_card save_settings
	exit
	;;
protect)
	[ "$(id -u)" = 0 ] || { echo "Run it with sudo."; exit 1; }
	if is_protected; then echo "The card is protected already."; exit 0; fi
	if ! command -v overlayroot-chroot >/dev/null; then
		echo "Installing overlayroot (this needs the internet)..."
		apt-get update && apt-get install -y --no-install-recommends overlayroot || exit 1
	fi
	if [ -f "$settings" ]; then on_card save_settings || exit 1; fi
	# A swap file would be copied into the memory that it is to spare.
	mkdir -p /etc/rpi/swap.conf.d
	printf '[Main]\nMechanism=zram\n' > /etc/rpi/swap.conf.d/galaxia-camera.conf
	# Before its first start is over, a new Pi would set itself up again after every restart.
	tries=0
	while [ -d /var/lib/cloud/instance ] && [ ! -e /var/lib/cloud/instance/boot-finished ] && [ "$tries" -lt 300 ]; do
		tries=$((tries + 1))
		sleep 1
	done
	grep -q overlayroot= "$card/cmdline.txt" || sed -i '1s/^/overlayroot=tmpfs /' "$card/cmdline.txt" || exit 1
	sync
	echo "From the next start on the card is protected. Restarting."
	systemctl --no-block reboot
	exit 0
	;;
unprotect)
	[ "$(id -u)" = 0 ] || { echo "Run it with sudo."; exit 1; }
	if ! is_protected; then echo "The card is not protected."; exit 0; fi
	# The settings go to where the cameras look for them without the protection.
	if [ -f "$saved" ]; then overlayroot-chroot tee "$settings" < "$saved" > /dev/null || exit 1; fi
	on_card sed -i 's/overlayroot=tmpfs *//' "$card/cmdline.txt" || exit 1
	echo "From the next start on the card is written to as usual. Restarting."
	systemctl --no-block reboot
	exit 0
	;;
esac

if is_protected; then cmp -s "$settings" "$saved" || on_card save_settings; fi
count_file=/run/galaxia-camera-check
# Pictures go out, so the network works, whatever the router thinks.
if [ -n "$(ss -Hnt state established '( dport = :8791 )')" ]; then
	rm -f "$count_file"
	exit 0
fi
# The receiver may just be off. Then the router still answers, by ARP at least: some do not answer a ping.
router=$(ip -4 route show default | awk '{print $3; exit}')
if [ -n "$router" ]; then
	ping -c 1 -W 2 "$router" >/dev/null 2>&1
	if ip -4 neigh show to "$router" | grep -qE 'REACHABLE|DELAY|STALE|PROBE|PERMANENT'; then
		rm -f "$count_file"
		exit 0
	fi
fi
count=$(($(cat "$count_file" 2>/dev/null || echo 0) + 1))
echo "$count" > "$count_file"
# After 5 minutes, and then less and less often: with the router off there is nothing to mend.
case $count in
	5 | 15 | 45 | 135)
		echo "No network for $count minutes. Turning it off and on again."
		if [ "$count" = 5 ] && is_protected; then on_card write_log 0; fi
		if command -v nmcli >/dev/null; then
			nmcli networking off
			sleep 3
			nmcli networking on
		else
			systemctl restart networking dhcpcd 2>/dev/null
		fi
		;;
esac
exit 0
