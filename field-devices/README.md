# Field devices: ready to run

Code you put on a board as it is: it joins the field, finds the FMS and shows up on the FMS's **Devices** page.
Approve it there once, bind its channels to your game, and it is part of the field.

**Start with the [ready-made devices](kits/).** Stop buttons, team lights, clocks, goal counters, sensors, a horn and
more: each with a parts list, a wiring drawing, a case to print, and a program that loads the board over USB. No
programming, and each can be tried without any hardware. The folders below are for writing your own.

| Folder | For | Put it on the board |
|--------|-----|---------------------|
| [kits/](kits/) | Ready-made devices on an ESP32, with Wi-Fi or a network cable | Loaded by `galaxia-device-setup` |
| [arduino/](arduino/) | An ESP32 (any ESP32 DevKit, programmed like an Arduino) | Flash it with PlatformIO or the Arduino IDE |
| [raspberry-pi/](raspberry-pi/) | A Raspberry Pi 3, 4, 5 or Zero 2 W | Copy the folder and run `install.sh` |
| [camera/](camera/) | A USB camera on a Windows PC or a Raspberry Pi | Pictures of the field, collected on one computer; it does not show up on the Devices page |
| [follow/](follow/) | The driver station PC, with the cameras above | The robot follows a person and goes where they point or say; it does not show up on the Devices page |
| [tracker/](tracker/) | Nothing: the camera program has it inside | The robot and the balls in 3D, from the cameras above; it only looks |

A plain Arduino Uno or Nano has no Wi-Fi. Use an ESP32 instead (they cost a few dollars), or plug the Uno into the
FMS computer's USB (see [USB serial](../docs/devices.md#usb-serial)).

## How the field is set up for them

They expect the field as the field app sets it up, so nothing needs changing in the code:

1. **A Wi-Fi access point for devices.** Any 2.4 GHz Wi-Fi router, set to access point mode, plugged into **switch
   port 9**. Name its network `galaxia-devices`, password `galaxia-field`. Turn its DHCP on, handing out
   `10.0.100.100` to `10.0.100.199`, if it is the only one on the network (it usually is). Port 9 stays on the FMS's
   network in FMS mode and normal mode, so devices work in both. The VH-109 is for robots, not for these.
2. **The FMS** runs on the FMS computer at `10.0.100.5`. Devices talk to it on port **1883** (MQTT): allow that port
   in the FMS computer's Windows firewall (Windows asks the first time Galaxia starts; choose private networks).

To use another Wi-Fi name, password or FMS address, change the settings at the top of the code (Arduino) or in
`install.sh` and `galaxia_device.py` (Raspberry Pi).

## What each device has

This is what the programs in `arduino/` and `raspberry-pi/` have; a kit has what its page says. The same three
channels on both, so the field's recipes work with either. Use what you need, leave the rest unwired.

| Channel | Kind | ESP32 pin | Pi pin (BCM) | Wire |
|---------|------|-----------|--------------|------|
| `button` | digital input: 1 while pressed | GPIO 13 | GPIO 17 | a button from the pin to ground |
| `count` | counter: +1 each time the pin is pulled low | GPIO 27 | GPIO 27 | a beam-break receiver's output, or a switch, from the pin to ground |
| `light` | digital output, set by the FMS | GPIO 26 | GPIO 22 | an LED with a 220 Ω resistor to ground, or a relay board's input |

Each device names itself: `esp32-` and the end of the board's MAC address, or `rpi-` and the Pi's hostname. Its
token (its password to the FMS) is made the first time it starts and kept on the device. So many boards can run
the same code, and each one shows up on its own.

## Approving and binding

1. Start the device. It appears on the FMS at **Setup → Devices** as waiting for approval (the ESP32's Serial
   Monitor and the Pi's log say so too). Press **Approve**. The device reconnects by itself, now approved.
2. Bind it. In the field app, **Automation** turns a channel into game logic in a couple of clicks ("count game
   pieces" for `count`, "start button" for `button`, and so on). Or bind by hand on the FMS at **Setup → Bindings**.
3. **Setup → Field electronics** adds it step by step and gives each part its job. **Identify** on the Devices page blinks the ESP32's own LED (a Pi writes it in its log), so you know which
   board is which.

## ESP32

With [PlatformIO](https://platformio.org/install) (in VS Code, or the `pio` command), in the `arduino` folder:

```sh
pio run -t upload        # builds and flashes the board on USB
pio device monitor       # shows what it is doing
```

The monitor shows lines such as:

```text
Galaxia field device esp32-3c71bf
Joining Wi-Fi "galaxia-devices", then the FMS at 10.0.100.5.
On Wi-Fi, reaching the FMS (address 10.0.100.123)
Connected, waiting for approval (address 10.0.100.123)
Connected and approved (address 10.0.100.123)
```

With the **Arduino IDE**: install the Galaxia library as [sdk/arduino](../sdk/arduino/README.md) explains (it
needs the ESP32 boards package 3.x and three libraries from the Library Manager), open
`arduino/galaxia_device/galaxia_device.ino`, choose your ESP32 board and port, and upload. Open the Serial Monitor at
115200 baud.

## Raspberry Pi

On Raspberry Pi OS (Bookworm or newer), with the Pi on any network with internet for the install:

```sh
git clone https://github.com/Galaxia5987/galaxia-fms
cd galaxia-fms/field-devices/raspberry-pi
sh install.sh
```

`install.sh` installs the GPIO packages and the Galaxia library, adds the `galaxia-devices` Wi-Fi (without leaving
the network the Pi is on now), and makes the device start now and at every boot. Then take the Pi to the field.
`journalctl -u galaxia-device -f` shows what it is doing.

To try it from a terminal instead: `.venv/bin/python galaxia_device.py`. Away from a Pi it runs without pins, which
is handy for trying it on a laptop: `GALAXIA_FMS=10.0.100.5 python3 galaxia_device.py` after
`pip install ../../sdk/python`.

Add your own channels in `galaxia_device.py` (a vision program's counter, more buttons): the
[Python library](../sdk/python/README.md) lists them all.

## When it does not connect

| It says | Check |
|---------|-------|
| Waiting for Wi-Fi | The access point's name and password; that it is 2.4 GHz (an ESP32 cannot join 5 GHz). |
| Reaching the FMS, for a long time | That Galaxia is running on the FMS computer, its address is `10.0.100.5`, and port 1883 is allowed in its firewall. That the access point is in switch port 9. |
| The FMS refused it: wrong token | The device was approved before with another token (for example the Pi's `token.txt` was deleted). Delete the device on Setup → Devices, and approve it again when it reappears. |
| The FMS refused it: blocked | Someone pressed Block on Setup → Devices. Unblock it there. |

For small programs to start your own device from (a stack light, an LED strip, a wireless E-stop box and others), see
[examples/](../examples/).

This folder's code is MIT licensed, like the [SDKs](../sdk/LICENSE).
