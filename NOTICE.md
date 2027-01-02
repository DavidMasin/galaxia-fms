# Notice

Galaxia FMS is a derivative of [Cheesy Arena](https://github.com/Team254/cheesy-arena), the field management
system written by Team 254 (Patrick Fairbank and contributors).

- Cheesy Arena is copyright (c) 2014 Team 254 and is used under the terms in [LICENSE](LICENSE). That file
  and every Team 254 copyright header in the source are kept unchanged.
- The licence permits use and modification for testing, scrimmages, off-season events and evaluation, and
  restricts redistribution of modifications. Read it before reusing this code.
- Galaxia FMS is not affiliated with or endorsed by Team 254 or by FIRST.

## The ready-made devices' firmware

`field-devices/kits/firmware/images/` holds built firmware for the ESP32. Its own source is in
`field-devices/kits/firmware/src/` and `sdk/arduino/src/`, MIT licensed. It is linked with these libraries, unchanged:

| Library | Version | Licence |
|---------|---------|---------|
| [Arduino core for the ESP32](https://github.com/espressif/arduino-esp32) | 3.3.12 | LGPL-2.1-or-later. It contains ESP-IDF (Apache-2.0) with FreeRTOS (MIT), lwIP (BSD), Mbed TLS (Apache-2.0) and newlib (BSD-like) |
| [Adafruit NeoPixel](https://github.com/adafruit/Adafruit_NeoPixel) | 1.15.6 | LGPL-3.0 |
| [MD_Parola](https://github.com/MajicDesigns/MD_Parola) | 3.7.5 | LGPL-2.1 |
| [MD_MAX72XX](https://github.com/MajicDesigns/MD_MAX72XX) | 3.5.1 | LGPL-2.1 |
| [ArduinoJson](https://github.com/bblanchon/ArduinoJson) | 7.4.3 | MIT, copyright (c) 2014-2026 Benoit Blanchon |
| [MQTT](https://github.com/256dpi/arduino-mqtt) | 2.5.3 | MIT, copyright (c) 2015 Joël Gähwiler |
| [HX711](https://github.com/bogde/HX711) | 0.7.5 | MIT, copyright (c) 2018 Bogdan Necula |
| [VL53L0X](https://github.com/pololu/vl53l0x-arduino) | 1.3.1 | MIT-style, copyright (c) 2017-2022 Pololu Corporation, with parts by STMicroelectronics (BSD) |
| [MFRC522](https://github.com/miguelbalboa/rfid) | 1.4.12 | Unlicense (public domain) |

Anyone may change an LGPL library and use the firmware with it: get its source from the links above, put the changed
library in `lib_deps` of `field-devices/kits/firmware/platformio.ini`, and run `python build.py` in that folder.
## Fonts and icons

- The font Rubik (`look/fonts/`) is copyright the Rubik Project Authors, under the SIL Open Font License in
  [look/fonts/Rubik-OFL.txt](look/fonts/Rubik-OFL.txt). `camera/share_font.ttf` is the same font at one weight.
- The icons in `cmd/galaxia-field/ui/icons.js` are from [Lucide](https://lucide.dev), under the ISC licence, some of them
  from Feather, under the MIT licence. Both are in
  [cmd/galaxia-field/ui/icons-LICENSE.txt](cmd/galaxia-field/ui/icons-LICENSE.txt).
- The 3D field draws with [three.js](https://threejs.org) r170 (`field-devices/tracker/web/three.js`), under the MIT licence in
  [field-devices/tracker/web/LICENSE-three.txt](field-devices/tracker/web/LICENSE-three.txt).
- The documentation site draws its diagrams with [Mermaid](https://mermaid.js.org) 11.17.2, its small build
  (`docs/assets/site/mermaid/mermaid.tiny.js`), under the MIT licence in
  [docs/assets/site/mermaid/LICENSE.txt](docs/assets/site/mermaid/LICENSE.txt).
- The face finder of the camera program, `blur/yunet_2023mar.onnx`, is YuNet from the
  [OpenCV Zoo](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet), under the MIT licence in
  [blur/yunet_LICENSE](blur/yunet_LICENSE).

## Libraries of note

The field app contains [wireguard-go](https://git.zx2c4.com/wireguard-go) (MIT licence) and the network stack of
[gVisor](https://gvisor.dev) (Apache License 2.0), for robot keys. WireGuard is a registered trademark of Jason A.
Donenfeld.

## What Galaxia changes

Galaxia keeps Cheesy Arena's match control, driver station communication, network configuration, scheduling,
playoff and publishing code, and replaces the parts that are written for one specific game with a
data-driven game definition engine, a device framework for field electronics, practice modes, an event bus
and API, and new displays. The plan and its progress are in [docs/PLAN.md](docs/PLAN.md).

The history of this repository contains the complete upstream history. Changes made for Galaxia begin after
upstream commit `248d9de` (2026-10-19).
