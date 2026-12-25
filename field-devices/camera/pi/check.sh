#!/bin/sh
# Looks after a camera's Raspberry Pi. install.sh puts it in place; systemd runs it.
#   check.sh start   once after turning on: writes how the last run ended on the card's first partition, where any
#                    computer can read it when the Pi no longer answers
#   check.sh         every minute: turns the network off and on again when it has been gone for a while
set -u
if [ "${1:-}" = start ]; then
	card=/boot/firmware
	[ -d "$card" ] || card=/boot
	# The network takes a moment, and the address is what a person looks for in this file.
	tries=0
	while [ -z "$(hostname -I | tr -d ' ')" ] && [ "$tries" -lt 30 ]; do
		tries=$((tries + 1))
		sleep 1
	done
	{
		echo "Turned on: $(date)"
		echo "Address: $(hostname -I)"
		echo "Power and heat (0x0 is good, anything else not): $(vcgencmd get_throttled 2>&1)"
		echo "Memory card: $(dmesg | grep -iE 'mmc.*(error|timeout)|I/O error|EXT4-fs error' | tail -n 5)"
	} > "$card/galaxia-started.txt"
	journalctl -b -1 -n 300 --no-pager > "$card/galaxia-log.txt" 2>&1
	sync
	exit 0
fi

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
