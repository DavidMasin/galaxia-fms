---
title: Python
description: Connect a Raspberry Pi, a vision program or a script to Galaxia FMS with Python - install, the smallest program, pins and lights.
---

# Python

How to connect a Raspberry Pi with buttons and lights, a vision program that counts game pieces, or any script to Galaxia FMS.
For people who know a little Python. For robot code in Python take [the other library](robot-code.md).

> [!NOTE]
> **Tried in simulation only.** The programs on this page ran against a real FMS program on one computer, the one with pins on
> pretended pins. They have not run on a Raspberry Pi yet. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## What you need

- Python 3.9 or newer, and Git.
- Galaxia FMS on a computer that this one can reach.

## 1. Install the library

```sh
python3 -m venv field
source field/bin/activate
pip install "galaxia-device @ git+https://github.com/Galaxia5987/galaxia-fms#subdirectory=sdk/python"
```

On Windows the second line is `field\Scripts\activate`. For the pins of a Raspberry Pi the last line is:

```sh
pip install "galaxia-device[gpio] @ git+https://github.com/Galaxia5987/galaxia-fms#subdirectory=sdk/python"
```

## 2. The smallest program

It counts one ball each time you press Enter. Put your own program in its place.

```python
from galaxia import Device

dev = Device("vision-red", "Red goal camera")
balls = dev.counter("count", "Balls seen")

dev.connect("10.0.100.5", "<your token>")  # The address of the computer with the FMS.
dev.wait_connected(timeout=10)
print("Connected. Enter counts a ball, Ctrl+C ends.")

while True:
    input()
    balls.increment(conf=0.93)  # How sure the program is. Leave it out if it cannot say.
    print(balls.total)
```

[Where the token comes from](index.md#getting-a-token).

## 3. Start it and approve it

Start the program. Press **Approve** on **Setup → Devices**. The FMS ends the connection for a moment, and the library makes a new one.
Then choose what the counter is for on **Setup → Field electronics**.

The connection runs beside your program in a thread of its own. `wait_connected` stops with `galaxia.Refused` and the reason
if the FMS does not want the device, and with `TimeoutError` if it does not answer.

## Pins of a Raspberry Pi

Numbers are BCM numbers, as on most pin charts. The button and the counter go between the pin and ground. The lamp's pin
goes to **IN** of a relay board, whose **GND** goes to the Pi's ground.

> [!WARNING]
> Connect the relay board's **VCC** to **3.3 V**, not to 5 V: on 5 V its inputs can put 5 V on the pin and destroy the Pi. If the
> relays then do not click, take the **JD-VCC** jumper off and give only **JD-VCC** 5 V. The
> [stack light](examples.md#for-a-board) is wired like this.

```python
from galaxia import Device, gpio

dev = Device("goal-red", "Red goal")
gpio.digital_input(dev, "button", 17)                                      # On while it is pressed.
gpio.counter_input(dev, "count", 27)                                       # Counts a beam or a button.
gpio.digital_output(dev, "lamp", 5, active_high=False, relay=True)         # A relay board that is on when the pin is low.

dev.connect("10.0.100.5", "<your token>")
dev.run_forever()
```

The lamp goes off by itself about a second after the FMS is gone. A part that moves needs `dev.moving("...")` as well: see
[Without the FMS](index.md#without-the-fms).

> [!WARNING]
> When the Python program itself dies, nothing is left that watches the time limits of its outputs. Do not let a program on a
> Raspberry Pi move a part that can hurt somebody, unless a stop button cuts that part's power.

## Lights and the match

Your functions are called when the FMS wants something, or when the match changes:

```python
from galaxia import Device

dev = Device("sign-1", "Sign at the door")
dev.display("line", on_change=lambda text, number: print("show:", text))
dev.led_strip("strip", 30, on_frame=lambda frame: print("first light:", frame[0]))  # Send it to your strip here.


@dev.on_field_state
def match(state):
    print(state.state, state.phase, state.phase_remaining, state.scores)


dev.connect("10.0.100.5", "<your token>")
dev.run_forever()
```

They run on the threads of the library, so keep them short. An error in one of them is logged, and the device goes on.

## If it does not work

To see what the library does, put this at the top of the program:

```python
import logging

logging.basicConfig(level=logging.INFO)
```

| You see | Do this |
|---|---|
| `TimeoutError: not connected to the FMS` | Check the address. Is the FMS running, and does the firewall of its computer let port 1883 in? |
| `Refused: the FMS refused the token` | Give the device a new one on **Setup → Devices** and put it into the program |
| `Refused: the FMS refused the device` | Somebody blocked it. Unblock it on **Setup → Devices** |
| `Waiting for approval` | Press **Approve** on **Setup → Devices** |
| `RuntimeError: add channels before connect()` | Move the line with the channel above `connect` |
| `error: externally-managed-environment` | Make the environment first, as in step 1 |

## Next

- [Every function of this library](python-reference.md)
- [Robot code in Python](robot-code.md)
