#!/usr/bin/env python3
"""A Galaxia field device for a Raspberry Pi, ready to run as it is.

It connects to the FMS at its usual address and shows up on the FMS's Devices page, waiting to be approved. Its id
comes from the Pi's name (rpi-<hostname>) and its token is made on the first start and kept in token.txt beside this
file, so every Pi running this is a device of its own. install.sh sets it to start with the Pi.

It has, out of the box (BCM pin numbers):
  button  a button from GPIO 17 to ground: 1 while pressed
  count   counts each time GPIO 27 is pulled to ground (a beam-break sensor or a switch)
  light   an LED or relay on GPIO 22, switched by the FMS; it goes off when the FMS is gone
Bind them to the game on the FMS (or with a recipe in the field app); unused ones do no harm. Add your own below
"Your own channels".
"""

import logging
import os
import re
import secrets
import signal
import socket
import sys
from pathlib import Path

from galaxia import Device

# ---- Settings ---------------------------------------------------------------------------------------------------
FMS_ADDRESS = os.environ.get("GALAXIA_FMS", "10.0.100.5")  # the FMS computer
DEVICE_ID = os.environ.get("GALAXIA_DEVICE_ID", "")        # empty: rpi-<hostname>. Or a name: "vision-red"
DEVICE_NAME = ""                                           # shown on the Devices page; empty: "Field device <id>"
BUTTON_PIN = 17
COUNT_PIN = 27
LIGHT_PIN = 22
# -----------------------------------------------------------------------------------------------------------------

HERE = Path(__file__).resolve().parent
log = logging.getLogger("galaxia-device")


def device_id():
    """rpi- and the Pi's name, as the FMS wants ids: lowercase letters, digits and dashes, at most 40."""
    if DEVICE_ID:
        return DEVICE_ID
    name = re.sub(r"[^a-z0-9]+", "-", socket.gethostname().lower()).strip("-")
    return ("rpi-" + name)[:40].strip("-") if name else "rpi-device"


def token():
    """The device's password: made once and kept, so the FMS knows it again after a restart."""
    path = HERE / "token.txt"
    try:
        saved = path.read_text().strip()
        if len(saved) >= 16:
            return saved
    except FileNotFoundError:
        pass
    made = secrets.token_hex(16)
    path.write_text(made + "\n")
    path.chmod(0o600)
    return made


def add_pins(dev):
    """The button, counter and light on the Pi's pins. Away from a Pi (no GPIO) the channels are still there, so the
    device can be tried on any computer."""
    try:
        from galaxia import gpio

        gpio.digital_input(dev, "button", BUTTON_PIN, "Button")
        gpio.counter_input(dev, "count", COUNT_PIN, "Count")
        gpio.digital_output(dev, "light", LIGHT_PIN, "Light")
    except Exception as error:  # no gpiozero, or not a Pi
        log.warning("No GPIO here (%s): the channels work, but no pins are read.", error)
        have = {channel.id for channel in dev.channels}
        if "button" not in have:
            dev.digital("button", "Button")
        if "count" not in have:
            dev.counter("count", "Count")
        if "light" not in have:
            dev.digital_out("light", "Light", on_change=lambda on: log.info("Light %s", "on" if on else "off"))
    # What they are for, so that the FMS can suggest how to use them. The button could be anything.
    dev.job("count", "count")
    dev.job("light", "lamp")


def main():
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s", stream=sys.stdout)
    ident = device_id()
    dev = Device(ident, DEVICE_NAME or f"Field device {ident}")
    dev.kind = "all-rounder"
    add_pins(dev)

    # Your own channels: for example a vision program's counter.
    #   balls = dev.counter("balls", "Balls seen")
    #   ... balls.increment(conf=0.93)

    dev.on_identify(lambda: log.info("Identify: this is %s.", ident))
    log.info("Galaxia field device %s, connecting to the FMS at %s.", ident, FMS_ADDRESS)
    dev.connect(FMS_ADDRESS, token())
    # The system stops this with a signal that ends Python on the spot, with the pins left as they are. As an ordinary
    # exit, everything is switched off first.
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
    try:
        dev.run_forever()
    finally:
        dev.disconnect()


if __name__ == "__main__":
    main()
