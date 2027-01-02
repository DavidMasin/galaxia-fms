---
title: Power on the field
description: "How to power field electronics: USB chargers, PoE for boards on a cable, a 5 V supply for LED strips, fuses, and motors on their own."
---

# Power on the field

This page says how to get power to each board on a field, and what size of supply and fuse you need. It is for whoever buys and
wires the electronics.

> [!NOTE]
> **Tried in simulation only.** The values come from datasheets and from the program's own sums. Nobody has measured them on a built field yet. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> - **Mains voltage can kill.** Use only finished, closed and certified power supplies with a plug. Never open one, and do not
>   use the open metal kind with screw terminals for the mains wires.
> - **5 V is not harmless.** It does not shock you, but a supply of 5 A or more heats a thin or shorted wire until it burns. Put a fuse in
>   the + wire.
> - Switch the power off before you change any wire.

## Which supply for what

| What | Power |
|---|---|
| ESP32 DevKit with buttons, sensors or a small LED | A USB charger, 5 V 2 A |
| WT32-ETH01 | A 5 V 2 A supply, or a PoE splitter |
| An LED strip | Its own 5 V supply, sized for the strip: [see below](#led-strips) |
| A motor, a horn, a 12 V or 24 V lamp | Its own supply: [see below](#motors-horns-and-other-heavy-loads) |

A WT32-ETH01 needs a supply that can give [at least 500 mA](https://shop.robotclass.ru/image/data/datasheets/WT32-ETH01.pdf).

Choose supplies that say they have protection against overload and short circuit.

**Power banks** work for a short test. Many
[switch themselves off](https://www.hackster.io/news/greatscott-offers-low-cost-solutions-to-a-big-usb-power-bank-problem-low-current-shut-off-f98143bec9e4)
because one board takes so little. Never use one for a stop button.

## One cable for power and network: PoE

With Power over Ethernet, the network cable of a WT32-ETH01 brings its power too. It is useful for stop buttons, far from a socket.
The board itself cannot take power from the cable, so a **splitter** stands in front of it.

You need:

- a **PoE switch** or, for one board, a **PoE injector**, that says **IEEE 802.3af** (or 802.3at);
- for each board, a **PoE splitter** that says **802.3af** and **5 V output**, 2 A or more.

> [!CAUTION]
> Never use **passive PoE**, often sold as "24 V PoE". A standard (802.3af) source first checks that the other end wants power. A
> passive one [always has voltage on the cable](https://ethernetalliance.org/blog/2018/02/06/the-hazards-of-passive-poe/)
> and can destroy the board. Take care with injectors that came with a radio or a camera: many are passive.

1. Before you connect the board, plug the splitter into the PoE cable and measure its output with a meter. It must be
    about 5 V. Note which wire is **+**.
2. Switch the PoE off. Connect **+** to the board's **5V** pin and **-** to **GND**. Never to 3V3.
3. Plug the splitter's network plug into the board's network socket.
4. Switch the PoE on.

One 802.3af port brings [12.95 W](https://www.ti.com/lit/pdf/slva225) to the far end. After the splitter that is a little over 2 A at 5 V. It is enough
for a board with buttons and small lamps, and **not for a long LED strip or a motor**.

If the PoE switch loses its power, every stop box on it goes silent, and the FMS counts each as pressed. That is meant to be so, but
plug the switch in where nobody pulls the plug.

## LED strips

One WS2812B LED takes up to [60 mA](https://learn.adafruit.com/adafruit-neopixel-uberguide/powering-neopixels) when it is fully white. The program
limits the brightness: **Brightness** is 0.5 for most devices, which halves the current, and 0.4 for **Goal and field lights**.

| LEDs (60 a metre) | At full white, no limit | At brightness 0.5 | Supply at brightness 0.5 | Supply with no limit |
|---|---|---|---|---|
| 30 (0.5 m) | 1.8 A | 0.9 A | 5 V 3 A | 5 V 3 A |
| 60 (1 m) | 3.6 A | 1.8 A | 5 V 3 A | 5 V 5 A |
| 150 (2.5 m) | 9 A | 4.5 A | 5 V 10 A | Split the strip |
| 300 (5 m) | 18 A | 9 A | Split the strip | Split the strip |

The supply is for the strip and its board together, with a fifth to spare. **Stay at 10 A or less.** For more, split the strip into shorter
ones, each with its own supply, fuse and board.

- **Do not feed a strip through the board.** The 5V pin of a DevKit on USB goes through
  [a small diode made for 1 A](https://dl.espressif.com/dl/schematics/esp32_devkitc_v4-sch.pdf). Take the strip's 5 V straight
  from the supply.
- **Not through a breadboard either.** Its contacts are made for small currents.
- **Wire:** 1.5 mm² or thicker from the supply to the strip, for a fuse of up to 10 A, and as short as you can.
- **The strip's own thin leads and plug** are often made for only a few amps: a common plug, the JST SM, [takes 3 A](https://static.rapidonline.com/pdf/04-4893_v1.pdf). Solder the thick wire to the strip's 5 V and GND pads.
- **Feed it again** so that no LED is more than [1 m from a connection](https://learn.adafruit.com/adafruit-neopixel-uberguide/powering-neopixels) to 5 V and GND: every 2 m, and at the far end. Otherwise the far LEDs get yellow and dim.
- The brightness limit is only a setting in the board. The fuse is what protects the wire if that setting is wrong.

## Common ground

Join the **-** of every supply that feeds one device to the **GND** of its board. Without this the strip or the switch module does not
understand the board's signal. Do **not** join the **+** of two supplies.

## Fuses

Put one fuse in the + wire of each supply, close to the supply. Take the size in the drawing of your device. A fuse
never has a higher number than the supply, and never a higher number than the **thinnest** wire behind it can carry:

| Fuse | Every wire behind it | What that wire [may carry](https://t3.lappcdn.com/fileadmin/DAM/Lapp_USA/Brochures/Cable_Guide/Power_Rating.pdf) |
|---|---|---|
| Up to 3 A | 0.5 mm² or thicker | 3 A |
| Up to 5 A | 0.75 mm² or thicker | 6 A |
| Up to 10 A | 1.5 mm² or thicker | 16 A |

The last column is for cords of household and portable devices at 30 °C. Anything bigger, or wires in a bundle or a hot place, is sized by a person who knows electrics.

If a thinner wire branches off, such as the one to the board, give it a small fuse of its own where it branches off.

## Motors, horns and other heavy loads

> [!WARNING]
> A moving part can crush fingers, and software is not a guard. Put a cover or a fence where a hand could get in. Pull the
> fuse of the motor's supply before you reach in. Put a stop button that cuts the motor's supply by hand next to it.

> [!CAUTION]
> **Never put a diode across a motor that runs both ways**, such as the one of "Motor gate with end switches". Its two relays swap + and -, so in one direction the diode
> is a short circuit of the supply.

- **Never power a motor, a horn or a solenoid from a board.** A pin gives far too little current. The board switches a MOSFET module or a relay board, and that
  switches the load's own supply.
- **MOSFET module:** it must turn on with **3.3 V**. Do not take one with an IRF520: its maker gives its values [for 10 V](https://www.vishay.com/docs/91017/irf520.pdf).
- **Relay board:** it must have **VCC** and **JD-VCC** as separate pins. Take the jumper between them off. Then VCC goes to 3V3 and JD-VCC to 5 V, as in the [drawing of the motor gate](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/gate-motor.md). With the jumper on, VCC is 5 V too, and
  through the module's input that can reach the board's pin, which is made for 3.3 V.
  Some boards do not click with VCC on 3.3 V. Try yours before the motor is connected. If it does not click, take another board; do not put the jumper back.
- **Diode:** a motor, a horn or a solenoid that a MOSFET module switches on and off **in one direction** needs a diode across it, with the ring to +. It catches the voltage kick
  when it switches off.
- Use a board on a **cable** (WT32-ETH01) when the device allows it. "Motor gate with end switches" is made for the DevKit only: there the two end switches and the board's own time limit stop the motor, also without Wi-Fi.
- When the connection to the FMS is lost, the board switches what moves off by itself. A servo stays where it is.
- **Never switch mains voltage** with these modules.

What the FMS allows a moving part to do, and when, is in [Field devices](../devices.md#moving-parts).

## Next

The [First try](first-try.md) needs only a USB charger. For the sums of your own strip, see [Lights](lights.md).
