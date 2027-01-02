---
title: ESP32 (Arduino)
description: Connect an ESP32 to Galaxia FMS with the Arduino library - install it, the smallest program, lights, moving parts, cable and USB.
---

# ESP32 (Arduino)

How to write a program for an ESP32 that sends a sensor to Galaxia FMS or shows what the FMS says. For people who have
uploaded an Arduino sketch before. The first time? [Add your first sensor](../tutorial-first-sensor.md) goes slower.

> [!NOTE]
> **Tried in simulation only.** Every program on this page and every example was built for the ESP32, and a firmware that uses
> the library ran on a simulated ESP32. No run on a real board is known yet. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## What you need

- An ESP32 board, such as the "ESP32-WROOM-32 DevKit", and a USB cable that carries data.
- [PlatformIO](https://platformio.org/install) (`pip install platformio`), or the Arduino IDE.
- Galaxia's files: [download the ZIP](https://github.com/Galaxia5987/galaxia-fms/archive/refs/heads/main.zip) and unpack it.
- Galaxia FMS on a computer that the board can reach over Wi-Fi. The original ESP32 joins 2.4 GHz networks only.

## 1. Install the library

**PlatformIO.** Make a folder with this `platformio.ini`, and put your program into its folder `src` as `main.cpp`:

```ini
[env:esp32dev]
platform = espressif32@8.0.0
board = esp32dev
framework = arduino
monitor_speed = 115200
lib_deps =
  symlink://<the unpacked folder>/sdk/arduino
```

The other libraries that it needs are downloaded by themselves.

**Arduino IDE.** Choose an ESP32 board with the Arduino-ESP32 core 3. Make a ZIP of the folder `sdk/arduino` and add it with
**Sketch → Include Library → Add .ZIP Library**. Then install **MQTT** by Joel Gaehwiler, **ArduinoJson** by Benoit Blanchon and
**Adafruit NeoPixel** in the Library Manager. (We have not tried the Arduino IDE ourselves.)

## 2. The smallest program

It counts how often GPIO 27 is pulled to ground, such as by a beam sensor or a button.

```cpp
#include <Galaxia.h>

GalaxiaDevice dev("beam-red-1", "Red goal beam break");
Counter balls = dev.counterPin("count", 27);

void setup() {
  dev.wifi("<your Wi-Fi>", "<your password>");
  dev.connect("10.0.100.5", "<your token>");  // The address of the computer with the FMS.
}

void loop() {
  dev.loop();
}
```

[Where the token comes from](index.md#getting-a-token).

## 3. Upload it and see it connect

```sh
pio run -t upload
pio device monitor
```

The monitor shows:

```text
galaxia: connected to the FMS as beam-red-1
galaxia: waiting for approval on the FMS Devices page
```

Press **Approve** on **Setup → Devices**. The board connects again by itself, and the second line no longer comes. Then choose
what the counter is for on **Setup → Field electronics**.

## Lights, and a part that moves

This one has a button, a lamp on a relay board, a light strip and a gate motor. Until the FMS is there, the strip blinks amber.

> [!WARNING]
> Connect the relay board's **VCC** to **3.3 V**, not to 5 V: on 5 V its inputs can put 5 V on the pin and destroy the board. If the
> relays then do not click, take the **JD-VCC** jumper off and give only **JD-VCC** 5 V (**VIN** on the ESP32). The
> [stack light](examples.md#for-a-board) is wired like this.

> [!WARNING]
> A motor needs its own driver and supply, never a pin of the board. Keep hands away from a part that the field can move, and
> have a switch that cuts its power.

```cpp
#include <Galaxia.h>

const int END_SWITCH = 32;  // To ground while the gate is fully open.

GalaxiaDevice dev("goal-red", "Red goal");
Digital button = dev.digitalPin("button", 26);    // A button to ground: on while it is pressed.
DigitalOut lamp = dev.relay("lamp", 16, true);    // true: this relay board is on when the pin is low.
LedStrip strip = dev.ledStrip("strip", 4, 30);    // 30 lights, data on GPIO 4.
DigitalOut gate = dev.digitalOut("gate", 18);     // The motor driver's input.

void setup() {
  pinMode(END_SWITCH, INPUT_PULLUP);

  dev.moving("gate");                             // Off at once when the connection is lost.
  dev.onLimits("gate", 3000);                     // Never longer than 3 seconds.
  dev.onlyWhile("gate", [] { return digitalRead(END_SWITCH) == HIGH; });

  galaxia::StripCommand waiting;
  waiting.look.pattern = galaxia::kBlink;
  waiting.look.a = {255, 110, 0};
  waiting.look.ms = 2000;
  waiting.brightness = 0.3;
  strip.limit(0.5).whenOffline(waiting);

  dev.wifi("<your Wi-Fi>", "<your password>");
  dev.connect("10.0.100.5", "<your token>");
}

void loop() {
  dev.loop();
}
```

Moving parts stay still until somebody presses **Let them move** in the FMS:
[Moving parts](../automation.md#moving-parts). A light strip needs its own 5 V supply: see the
[wiring of the example](examples.md#for-a-board).

## Show the time left

Every device hears the state of the match, and needs no job in the FMS for it:

```cpp
#include <Galaxia.h>

GalaxiaDevice dev("pit-timer", "Pit timer");

void setup() {
  Serial.begin(115200);
  dev.wifi("<your Wi-Fi>", "<your password>");
  dev.connect("10.0.100.5", "<your token>");
}

void loop() {
  dev.loop();
  static uint32_t last = 0;
  if (dev.field().valid && millis() - last >= 1000) {
    last = millis();
    Serial.printf("%s %s %.0f s\n", dev.field().state, dev.field().phase, (double)dev.field().phaseRemainingNow());
  }
}
```

## A network cable instead of Wi-Fi

Use a cable for anything that stops something: Wi-Fi drops out in a full hall. Set the network up as its own library says, then
call `dev.ethernet(...)` in place of `dev.wifi(...)`. Two whole sketches:

- [EthernetESP32](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/arduino/examples/EthernetESP32/EthernetESP32.ino) for a WT32-ETH01,
- [EthernetW5500](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/arduino/examples/EthernetW5500/EthernetW5500.ino) for a W5500 module.

## USB instead of a network

```cpp
#include <Galaxia.h>

GalaxiaDevice dev("beam-red-1", "Red goal beam break");
Counter balls = dev.counterPin("count", 27);

void setup() {
  Serial.begin(115200);
  dev.usb(Serial);
  dev.connect();
}

void loop() {
  dev.loop();
}
```

Plug the board into the computer with the FMS and choose its port on `/setup/devices/serial`. It needs no token, but still
somebody who approves it.

## Good to know

- **No `delay()`** in the sketch. Everything waits for it, also a stop button. Use `millis()`, as above.
- **Pins carry 3.3 V.** 5 V into a pin can destroy the board.
- On the original ESP32, GPIO 34 to 39 are inputs without a pull-up, GPIO 6 to 11 belong to the flash memory, and 0, 2, 12 and
  15 matter when the board starts. Do not use those for a first try.
- Make every channel before `connect`, outside of `setup()` as here.

## If it does not work

| The monitor shows | Do this |
|---|---|
| Nothing from `galaxia:` | Set the monitor to 115200. Check the Wi-Fi name and password: the board tries the FMS only once it is on the Wi-Fi |
| `cannot reach the FMS at ...` | Check the address. Is the FMS running, and does the firewall of its computer let port 1883 in? |
| `the FMS refused ... (code 4)` | Wrong token. Give the device a new one on **Setup → Devices** and put it into the sketch |
| `the FMS refused ... (code 5)` | Somebody blocked the device. Unblock it on **Setup → Devices** |
| `the FMS refused ... (code 2)` | The id is not allowed: lowercase letters, digits and dashes, and not `plc` or `inline` |
| `waiting for approval` | Press **Approve** on **Setup → Devices** |
| `GPIO ... has no internal pull resistor` | Use another pin, or add a resistor from the pin to 3.3 V |

## Next

- [Every function of this library](arduino-reference.md)
- [Examples](examples.md) with wiring
