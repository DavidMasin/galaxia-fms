---
title: Add your first sensor
description: From an ESP32 and a light beam to a score that counts, step by step, with or without the hardware.
---

# Add your first sensor

From an ESP32 board and a light beam to the audience display counting balls. It is for somebody who wants to write a small program
for a board and see the whole way once. You wire the sensor, load the board, let it in, give it its job and watch it count in a
test match.

> [!NOTE]
> **Tried in simulation only.** Steps 1, 5, 6 and 7 were played with a simulated board on release 1.6.1. The wiring and the
> program have not run on a real board yet. Tell us how it went: [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

**No hardware yet?** Do step 1, then [pretend to be the board](#no-hardware-yet), then go on with step 5.
**No wish to program?** The **Goal counter** of the [ready-made devices](devices/ready-made.md) does the same.

## What you need

- An original ESP32 DevKit board ("ESP32-WROOM-32 DevKit") and a USB cable that carries data.
- An infrared break-beam pair, such as Adafruit 2167: a sender with 2 wires and a receiver with 3 wires.
- A computer with Python and a copy of the [repository](https://github.com/Galaxia5987/galaxia-fms). PlatformIO, the program that
    loads the board, comes with `pip install platformio`.
- Galaxia FMS running, on a network that the board can join over 2.4 GHz Wi-Fi. Write down the FMS computer's address on that
    network, here `10.0.100.5`.

## 1. Choose the game

In the FMS, open **Setup → Settings**, tab **Game**, choose **Ball Count** and save. It is the simplest game: a ball is worth 2 points in
autonomous and 1 in teleop.

## 2. Wire it

Do this with the USB cable unplugged.

| Sensor wire | ESP32 pin |
|-------------|-----------|
| Receiver red (+) and sender red (+) | 3V3 |
| Receiver black and sender black | GND |
| Receiver white (signal) | GPIO 27 |

![The sender and the receiver wired to 3V3 and GND, and the receiver's white wire to GPIO 27](images/devices/beam-break-wiring.svg)

Point the sender at the receiver. Nothing else is needed: the board's own pull-up resistor reads the receiver.

> [!WARNING]
> Connect the sensor to **3V3**, not to 5V. The pins of an ESP32 take 3.3 V.

## 3. Set three things in the program

Open `examples/beam-break-counter/arduino/beam_break_counter/beam_break_counter.ino`:

```cpp
GalaxiaDevice dev("beam-red-1", "Red goal beam break");
Counter balls = dev.counterPin("count", 27, INPUT_PULLUP, FALLING);

void setup() {
  Serial.begin(115200);
  dev.wifi("field-devices", "wifi-password");   // 1. your Wi-Fi name and password
  dev.connect("10.0.100.5", "device-token");    // 2. the FMS address  3. a token
}

void loop() {
  dev.loop();
}
```

The token is this device's password. Make up a long random one; a password generator is fine. The FMS remembers it when you let the
device in, and from then on refuses a board that claims the same name with another token.

## 4. Load the board

With the board on USB, in a terminal:

```sh
cd examples/beam-break-counter
pio run -t upload
pio device monitor
```

The first time, this downloads the ESP32 tools, which takes a few minutes. Then the monitor shows:

```text
galaxia: connected to the FMS as beam-red-1
galaxia: waiting for approval on the FMS Devices page
```

## 5. Let it in and give it its job

1. In the FMS, open **Setup → Field electronics**. **Red goal beam break** is waiting under **New here**. Press **Set it up**.
    ![The new device waiting under New here](images/devices/waiting.png)
2. Under **Where it is**, press **Red side**. Then press **This is ours, go on**. The FMS now drops the board's connection once, so that it
    comes back with its new rights. That takes a second or two.
3. **Balls through goal** is the board's counter. Press **Choose**. The guide offers **Count game pieces**, **Balls**, for **Red**: press
    **Use this**, then **Next**.
    ![The job Count game pieces, with Balls and Red chosen](images/devices/choose-a-job.png)
4. Pass a hand through the beam. The page ticks the counter off: **Works**.
    ![The counter is ticked off](images/devices/try-it.png)
5. Press **Next**, then **Done**.

## 6. Watch it count

1. Open **Tournament → Match play**. Press **Bypass** at all six stations, as no robots play.
2. Under **Audience display** choose **Match play**. To see it, open **Displays → Audience** in a second window.
3. Press **Start match**. After the countdown, pass a ball or a hand through the beam.

Red's score goes up by 2 for each ball in autonomous, and by 1 in teleop. Here are two balls in autonomous and one in teleop:

![Match play with 0 for blue and 5 for red](images/devices/score-counts.png)

Press **Abort match** when you have seen enough.

The board sends its running total and the FMS adds the difference, so a lost message loses no ball. When the board restarts, it says
so by sending a total of 0, and counting goes on from there.

## 7. See the rule behind it

The guide made a **binding**. Open **Setup → Bindings** to read it as a sentence, and the tab **YAML** to read it as text:

```yaml
inputs:
  - id: beam-red-1.count
    device: beam-red-1
    channel: count
    action:
      score: balls
      op: increment
      alliance: red
```

[Score from a sensor](devices/score-from-a-sensor.md) shows what else a rule can do.

## No hardware yet?

Save this as `manifest.json` in the folder with the FMS program. It is what the board says about itself when it connects:

```json
{
  "proto": 1,
  "id": "beam-red-1",
  "name": "Red goal beam break",
  "channels": [
    { "id": "count", "dir": "in", "type": "counter", "name": "Balls through goal" }
  ]
}
```

The simulator is in the FMS's own program. Leave the FMS running, open a second terminal in the folder with the program, and start
it with your FMS's address and any secret as the token. On Windows, write `.\galaxia-fms.exe` for `./galaxia-fms`:

```sh
./galaxia-fms device sim --broker localhost:1883 --token any-secret --manifest manifest.json
```

Go on with step 5. Where it says to pass a hand through the beam, type `in count +1` and press Enter.

Without a terminal: [make a virtual device](devices/without-hardware.md) and press **+1**.

## If it does not work

| You see | Check |
|---------|-------|
| The monitor keeps saying "cannot reach the FMS" | The FMS address, that the FMS is running, and that the firewall of its computer lets port 1883 through |
| No "connected" line at all | The Wi-Fi name and password. An ESP32 joins only 2.4 GHz networks |
| "the FMS refused ... wrong token" | The device was let in with another token. Put that one back, or press **It is the same board** on its page in **Field electronics**. The board tries again every 30 seconds |
| "the FMS refused ... blocked" | Somebody pressed **Not ours** or **Block it**. Undo it under **Blocked devices** at the bottom of **Field electronics** |
| Connected, but the score does not move | Is a match running? Does the page of the device show a job for **Balls through goal**? Is **Ball Count** still the active game? |
| One ball counts more than once | The sensor's signal is not clean: keep the wire short, or twist it with its ground wire |

## Next

- [Field devices](devices/overview.md): everything else a device can do
- [More examples](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples): a start button, a stack light, an LED strip, a stop
    box, a match timer, a scale and a tag reader
- [The libraries](sdk/index.md) for ESP32, Raspberry Pi Pico W and Python
- [Build your field's electronics](electronics/index.md): power, cases, and what to buy
