# The ready-made devices' firmware

One program for every ready-made device in [field-devices/kits](../). It is the same on every board; what a board *is*
(a stop box, a clock, a goal counter) comes from its settings, which stay in its flash. Most people need nothing in
this folder: `galaxia-device-setup` carries the firmware ready built, loads it over USB and writes the settings.

It runs on the original ESP32: a DevKit board with Wi-Fi (`devkit`), or a WT32-ETH01 with a network socket (`eth`).
Not on an S2, S3, C3 or C6. It is built on the [Arduino library](../../../sdk/arduino/), so what a device says to the
FMS and what its outputs do without the FMS is written there.

## Settings

One JSON object, at most 3,900 characters:

```json
{
  "kind": "goal-counter", "name": "Red goal", "place": "red",
  "board": "devkit", "net": "wifi", "ssid": "galaxia-devices", "pass": "galaxia-field",
  "fms": "10.0.100.5", "port": 1883,
  "parts": [
    { "t": "counter", "id": "count", "name": "Goal", "job": "count", "pin": 27, "us": 5000 },
    { "t": "strip", "id": "light", "name": "Goal light", "job": "lights", "pin": 4, "n": 30, "limit": 0.5 }
  ]
}
```

- `id` may be left out: it becomes the kind and the board's own number, such as `goal-counter-3c71bf`.
- `net` is `wifi`, `eth` (only the `eth` board) or `usb` (a cable to the FMS computer).
- `place` is `R1` to `B3`, `red`, `blue` or `field`, or left out.
- `parts` has 1 to 16 entries. [src/parts.cpp](src/parts.cpp) lists the types of part and their fields.

Settings that cannot work (a pin used twice, one that cannot do the job, a missing name) are refused with the reason,
and the board keeps what it had. The board's token, its password to the FMS, is made at the first start and survives
new settings and new firmware.

## Talking to a board

One JSON object per line over USB at 115200 baud, or the same object as a `POST` to `/api` on the board's own page:

| Request | Answer |
|---------|--------|
| `{"galaxia":"hello"}` | Firmware, the board's number, its state and its settings without the Wi-Fi password |
| `{"galaxia":"set","config":{…}}` | New settings; the board restarts with them. Without `pass` the old password stays if the Wi-Fi is the same |
| `{"galaxia":"values"}` | What every channel reads or shows now |
| `{"galaxia":"test","ch":"lamp","v":1}` | Switches an output on for 3 s; one that moves or is switched, for 0.6 s, so ask again to go on |
| `{"galaxia":"networks"}` | The Wi-Fi networks the board hears |
| `{"galaxia":"restart"}`, `{"galaxia":"forget"}` | Start again; delete the settings and the token |

Every answer has `ok`, and `error` in words when it is false. Settings, tests and restarts are refused during a match.

`state` is one of `new` (no settings), `setup` (its own page is open), `wifi`, `wifi_missing`, `wifi_password`,
`cable`, `usb` (waiting for the FMS on the cable), `fms` (network, but nobody answers), `refused_id`, `refused_token`,
`blocked`, `pending` (waiting for approval), `silent` (connected, but the FMS says nothing) and `ready`.

### The board's own page

A DevKit without settings opens the Wi-Fi `galaxia-setup-<number>`, password `galaxia-field`, with a page at
<http://192.168.4.1> that tests the parts and changes the network. Holding the board's BOOT button for three seconds
opens it on a board with settings. The board leaves the FMS for that, so a stop box counts as pressed meanwhile, and
closes it again ten minutes after the last use. While a board is on the field nobody can change it over the network.

The `eth` board has no BOOT button to hold, because its network chip uses that pin.

### The light on a DevKit

Quick blinking: no network. Slow blinking: no FMS. Two short flashes: waiting for approval. On: ready.

### New firmware over the network

The FMS can send an approved device new firmware (`update` in [docs/devices.md](../../../docs/devices.md)). The board
takes it only from the FMS's own address and not during a match, checks the whole file before it switches to it, and
goes back to the old one if the new one does not reach the FMS within five minutes.

## Build

    pip install platformio
    python build.py            # builds, and writes images/
    python build.py --check    # says whether images/ is up to date

Commit `images/` with every change to `src/`, `platformio.ini` or `sdk/arduino/src`; the checks on GitHub compare
them. The four images go to 0x1000, 0x8000, 0xE000 and 0x10000. The settings and the token are at 0x9000, between
them, and stay when a board is loaded again. `pio run -t upload` in this folder loads a board without
`galaxia-device-setup`.

## Tests

The tests run the real firmware on a simulated ESP32 against a real FMS, and pull cables, freeze the FMS and hang the
board. They need [Espressif's QEMU](https://github.com/espressif/qemu/releases) (Linux: also `libslirp0`):

    pio run -e simulated
    go build -o galaxia-fms ../../..
    python test/test_firmware.py --qemu <qemu-system-xtensa> --fms ./galaxia-fms

`test_every_kit` also needs `--kits <file>` with the settings of the kits, and is skipped without. Name a test at the
end to run only that one. The FMS uses the MQTT port 1883, so no other FMS may run on the computer.

| Tried | Where |
|-------|-------|
| Settings, approval, stops, time limits, end switches, a hanging program, a frozen or closed FMS, a pulled cable | Simulated board, real FMS |
| Settings of every kit accepted, and their channels shown on the FMS | Simulated board, real FMS |
| Limits of outputs | A PC, `sdk/arduino/test/native` |
| **Never tried yet:** Wi-Fi, the network socket, the board's own page, updates over the network, LED strips, displays, sensors, the servo, the chip's own watchdog, and any real board | |

The simulated build differs from the real one in four places: the network goes through a second serial port, pins are
set over USB, there is no Wi-Fi, and an LED strip gets no data.
