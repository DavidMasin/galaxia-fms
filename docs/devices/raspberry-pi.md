---
title: A Raspberry Pi as a device
description: Connect a Raspberry Pi with buttons, sensors or a vision program to Galaxia FMS as a field device.
---

# A Raspberry Pi as a device

When a board with a few pins is not enough, such as for counting with a camera, a Raspberry Pi can be a field device. This page is for
someone who can use a terminal and a little Python. For a plain button or beam, an ESP32 is cheaper and starts faster.

> [!NOTE]
> **Not tried on a Raspberry Pi yet.** The program ran on a computer without pins, against a real FMS. The install script and
> the pins are untried. Tell us how it went: [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## Before you start

- A Raspberry Pi 3, 4, 5 or Zero 2 W with Raspberry Pi OS Bookworm or newer, and internet for the install.
- The name and password of your devices' Wi-Fi.
- The FMS at `10.0.100.5`, the usual address. For another one, change `FMS_ADDRESS` at the top of `galaxia_device.py`.

> [!WARNING]
> A Raspberry Pi's pins take 3.3 V. A sensor or a relay board that puts 5 V on a pin damages it. Use only a relay board with VCC and
> JD-VCC apart: jumper off, VCC on 3.3 V, JD-VCC on 5 V. Wire with the power off, and never connect a motor or an LED
> strip's supply to a pin.

## Install

On the Pi, with your own Wi-Fi name and password in the last line:

```sh
git clone https://github.com/Galaxia5987/galaxia-fms
cd galaxia-fms/field-devices/raspberry-pi
WIFI_NAME="<your devices' Wi-Fi>" WIFI_PASSWORD="<its password>" sh install.sh
```

The script installs the library, adds the Wi-Fi without leaving the one you are on, and makes the program start with the Pi. Without the
two names it uses the published default, which everybody can look up: choose your own.

Then take the Pi to the field. It shows up on **Setup → Field electronics** as `rpi-` and the Pi's name.
[Add it](add-a-device.md) like any device.

## What it has

| Part | Pin (BCM) | Wire |
|------|-----------|------|
| `button` | GPIO 17 | A button from the pin to ground |
| `count` | GPIO 27 | The output of a beam sensor, or a switch, from the pin to ground |
| `light` | GPIO 22 | An LED with a 220 Ω resistor to ground, or the input of a relay board whose VCC is on 3.3 V (see the warning) |

Leave out what you do not need.

## Add your own part

Open `galaxia_device.py` and add your parts under "Your own channels". A vision program that counts is two lines:

```python
balls = dev.counter("balls", "Balls seen")
# later, each time your program sees one go in:
balls.increment(conf=0.93)
```

`conf` is how sure your program is, from 0 to 1. The FMS keeps it with the score change. Restart the program with
`sudo systemctl restart galaxia-device`. Every call is in [the Python library](../sdk/index.md).

## Try it on a laptop first

The same program runs on any computer with Python 3.9 or newer, without pins:

```sh
cd galaxia-fms/field-devices/raspberry-pi
pip install ../../sdk/python
GALAXIA_FMS=127.0.0.1 python3 galaxia_device.py
```

```text
No GPIO here (galaxia.gpio needs gpiozero: pip install "galaxia-device[gpio]"): the channels work, but no pins are read.
Galaxia field device rpi-demo, connecting to the FMS at 127.0.0.1.
Connected to the FMS as rpi-demo
Waiting for approval on the FMS Devices page
```

## If it does not work

`journalctl -u galaxia-device -f` shows what the program says.

| You see | Do |
|---------|----|
| It never connects | Is the Pi on the devices' network? Does `ping 10.0.100.5` answer? Does the firewall of the FMS computer allow port 1883? |
| Refused, wrong token | `token.txt` beside the program was deleted, so the Pi has a new key. On its page in **Field electronics** press **It is the same board** |
| "No GPIO here" on a real Pi | The GPIO packages are missing: run `install.sh` again with internet |

> [!CAUTION]
> Cut the power of a Pi without shutting it down often enough, and its SD card can break. Keep a copy of the card.

## Next

- [Add a device](add-a-device.md): let the Pi in and give its parts jobs
- [Score from a sensor](score-from-a-sensor.md)
