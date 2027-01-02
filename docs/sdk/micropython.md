---
title: Pico W (MicroPython)
description: Connect a Raspberry Pi Pico W or Pico 2 W to Galaxia FMS with MicroPython - install, the smallest program, lights and moving parts.
---

# Pico W (MicroPython)

How to write a program for a Raspberry Pi Pico W or Pico 2 W that sends a sensor to Galaxia FMS or shows what the FMS says. For
people who know a little Python.

> [!NOTE]
> **Tried in simulation only.** The library and the programs on this page ran on a computer with stand-ins for the board, its
> pins and its network. They have not run on a real Pico yet. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## What you need

- A Raspberry Pi **Pico W** or **Pico 2 W**. A Pico without the W has no Wi-Fi. The Wi-Fi must be 2.4 GHz.
- MicroPython 1.29 or newer on it: hold **BOOTSEL** while you plug it in, and copy the `.uf2` file from
  [micropython.org](https://micropython.org/download/?vendor=Raspberry%20Pi) for your board onto the drive that appears.
- `mpremote` on your computer: `pip install mpremote`.

## 1. Install the library

With the board on USB and your computer on the internet:

```sh
mpremote mip install github:Galaxia5987/galaxia-fms/sdk/micropython/package.json@main
```

This puts `galaxia.py` and the one library that it needs, `mqtt_as`, on the board.

## 2. The smallest program

It counts how often GP15 is pulled to ground, such as by a beam sensor or a button. Save it as `main.py`.

```python
import galaxia

dev = galaxia.Device("beam-red-1", "Red goal beam break")
balls = dev.counter_pin("count", 15)

dev.wifi("<your Wi-Fi>", "<your password>")
dev.connect("10.0.100.5", "<your token>")  # The address of the computer with the FMS.
dev.run()
```

[Where the token comes from](index.md#getting-a-token).

## 3. Copy it and see it connect

```sh
mpremote cp main.py :main.py
mpremote reset
mpremote repl
```

**Ctrl+]** leaves the last one. The program now starts whenever the board gets power. Press **Approve** on **Setup → Devices**: the board
connects again by itself, which takes about seven seconds. Then choose what the counter is for on **Setup → Field electronics**.

## Lights, and a part that moves

This one has a button, a lamp on a relay board, a light strip and a gate motor. Until the FMS is there, the strip blinks amber.

> [!WARNING]
> Connect the relay board's **VCC** to **3.3 V**, not to 5 V: on 5 V its inputs can put 5 V on the pin and destroy the board. If the
> relays then do not click, take the **JD-VCC** jumper off and give only **JD-VCC** 5 V (**VBUS** on the Pico W). The
> [stack light](examples.md#for-a-board) is wired like this.

> [!WARNING]
> A motor needs its own driver and supply, never a pin of the board. Keep hands away from a part that the field can move, and
> have a switch that cuts its power.

```python
import galaxia
from machine import Pin

end_switch = Pin(12, Pin.IN, Pin.PULL_UP)  # To ground while the gate is fully open.

dev = galaxia.Device("goal-red", "Red goal")
button = dev.digital_pin("button", 14)              # A button to ground: on while it is pressed.
dev.relay("lamp", 16, active_low=True)              # This relay board is on when the pin is low.
strip = dev.led_strip("strip", 0, 30, limit=0.5)    # 30 lights, data on GP0.
dev.digital_out("gate", 18)                         # The motor driver's input.

dev.moving("gate")                                  # Off at once when the connection is lost.
dev.on_limits("gate", 3000)                         # Never longer than 3 seconds.
dev.only_while("gate", lambda: end_switch.value() == 1)
strip.when_offline({"p": "blink", "c": ["#ff6e00"], "ms": 2000, "br": 0.3})

dev.wifi("<your Wi-Fi>", "<your password>")
dev.connect("10.0.100.5", "<your token>")
dev.run()
```

Moving parts stay still until somebody presses **Let them move** in the FMS:
[Moving parts](../automation.md#moving-parts). A light strip needs its own 5 V supply: see the
[wiring of the example](examples.md#for-a-board).

## Your own code in between

`dev.run()` never ends. Give it a function, and it calls that again and again, every 5 ms:

```python
import galaxia
from machine import ADC

sensor = ADC(26)

dev = galaxia.Device("scale-red", "Red scale")
weight = dev.analog("weight", deadband=50)


def loop():
    weight.set(sensor.read_u16())


dev.wifi("<your Wi-Fi>", "<your password>")
dev.connect("10.0.100.5", "<your token>")
dev.run(loop)
```

Keep the function short, and do not use `time.sleep()` in it: everything waits for it. In a program with `asyncio`, call
`await dev.start()` in place of `dev.run()`.

## If it does not work

| You see | Do this |
|---|---|
| `ImportError: no module named 'mqtt_as'` | Install the library again as in step 1: `mqtt_as` comes with it |
| `galaxia: cannot reach the FMS yet` | Check the Wi-Fi name, the password and the address. Is the FMS running, and does the firewall of its computer let port 1883 in? |
| `the FMS refused the connection (code 4)` | Wrong token. Give the device a new one on **Setup → Devices** and put it into the program |
| `the FMS refused the connection (code 5)` | Somebody blocked the device. Unblock it on **Setup → Devices** |
| `ValueError: bad device id` | Only lowercase letters, digits and dashes |
| `no timer to look after the moving parts` | The time limits are then kept by the program alone: never let it block |

## Next

- [Every function of this library](micropython-reference.md)
- [Examples](examples.md): six of them have a program for the Pico
- [How it deals with `mqtt_as` and with the Pico's numbers](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/micropython/README.md#why-mqtt_as)
