---
title: Stop buttons
description: "Build a box with an E-stop and an A-stop for one driver station: which buttons to buy, how to wire both contacts, and how to test it."
---

# Stop buttons

A box with an E-stop and an A-stop for one driver station, on a network cable. It is for a field that wants the same buttons as at a competition.

> [!CAUTION]
> **This box is an extra stop, never the only one.** It works through a network, a program and the FMS, and each of them can fail. It is not a safety device.
>
> - The stop of the **Driver Station** stays within the driver's reach: Enter disables, and the space bar E-stops. In a match with an FMS the Driver Station
>   ignores both keys, [says its guide](https://docs.wpilib.org/en/stable/docs/software/firstdriverstation/first-driver-station-introduction.html), so there only the field's stops and the
>   breaker are left. That has not been tried with Galaxia yet.
> - The **robot's main breaker** stays within reach of somebody at the robot.
> - The box works **only while Galaxia holds the robots**, in the mode **FMS mode**. In **Normal mode**, and in **FMS mode, driver stations in control**, it stops no robot.

> [!NOTE]
> **Tried in simulation only.** The program ran on a simulated board against a real FMS, with pressed buttons, cut wires and lost power. No real box has been built yet. Test yours hard before you trust it. Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## The buttons

For each driver station buy two. Both are the same kind, in different colours:

| | E-stop | A-stop |
|---|---|---|
| Head | **Red** mushroom | Black or blue mushroom, **never red** |
| Background | **Yellow** | Not yellow, and a label "A-STOP" |
| Hole | 22 mm | 22 mm |
| How it works | Stays pressed, twist to release | The same |
| Contacts | **1 NC + 1 NO** | The same |

- **NC** (normally closed) is a contact that opens when you press. **NO** (normally open) closes when you press.
- Check that the contacts are included. Some listings are only the head.
- A button that comes in its own box, with "Emergency Stop" on it, is fine for the E-stop. Do not use the same one for the A-stop.
- Red on yellow is [kept for emergency stops](https://www.pilz.com/en-INT/support/faq/standards/articles/180023). People must not have to think about which is which.
- **Gold-plated contacts are better**, if you can choose. The board puts only 3.3 V and [less than 0.1 mA](https://www.espressif.com/sites/default/files/documentation/esp32_datasheet_en.pdf) through a contact (its own pull-up is about 45 kΩ), and ordinary industrial ones are
  often specified [at 24 V](https://docs.rs-online.com/e88d/A700000014718530.pdf). An old, dirty NC contact then gives a false stop. A dirty NO contact gives no sign, so the test
  below checks both.

**One board does both buttons of a station**, so you need one WT32-ETH01 for each driver station, not one for each button.

## Wire it

> [!WARNING]
> Nothing but the board's own low voltage goes to these buttons. Never mains, never the robot's battery, never the network cable.

[![Wiring of the stop box: 5 volt supply with a 2 amp fuse to the WT32-ETH01; E-stop NC contact from IO4 to GND and NO contact from IO14 to GND; A-stop NC contact from IO32 to GND and NO contact from IO33 to GND; green LED through a 330 ohm resistor from IO17 to GND](../images/build-electronics/team-stop-wiring.svg)](../images/build-electronics/team-stop-wiring.svg)

| Button | Contact | Pin on the WT32-ETH01 | Other side |
|---|---|---|---|
| E-stop | NC (1, 2) | IO4 | GND |
| E-stop | NO (3, 4) | IO14 | GND |
| A-stop | NC (1, 2) | CFG (IO32) | GND |
| A-stop | NO (3, 4) | 485_EN (IO33) | GND |
| Green LED, if you want it | through 330 ohm | TXD (IO17), on the long row | GND |

**Use both contacts.** The box says "safe" only while the NC contact is closed **and** the NO contact is open:

| What happens | The box says |
|---|---|
| The button is pressed | Stop |
| A wire of the NC contact breaks or comes loose | Stop |
| The NO wire touches GND | Stop |
| The NC wire touches GND | **Nothing. Only a test finds it.** Pressing still stops, through the NO contact |
| The NC contact sticks closed | Stop, through the NO contact |
| A wire of the NO contact breaks | **Nothing. Only a test finds it.** Pressing still stops, through the NC contact |
| The network cable, the power or the program fails | The FMS counts it as pressed after one second |

Keep the wires between the button and the board short, inside the box or right beside it. The long way is for the network cable.

## Power and network

- Give the board its own 5 V 2 A supply with a 2 A fuse and wire of [0.5 mm² or thicker](power.md#fuses), or a [PoE splitter](power.md#one-cable-for-power-and-network-poe).
- Plug it into the same switch as the FMS, with a cable that is taped down.

## Load it and give it its station

1. In `galaxia-device-setup`, pick **Team stop buttons** and the board **WT32-ETH01 (network cable)**.
2. Under **4. Where it goes**, choose the station, such as **Red station 1 (R1)**.
3. Load the board: [Load a WT32-ETH01](boards.md#load-a-wt32-eth01).
4. Press each button and twist it back. The page shows **STOP** and then **safe**.

    ![The parts of the stop box on the page of Galaxia device setup: the E-stop says STOP, the A-stop says safe, the listening light is off](../images/build-electronics/stop-live.png)

5. In the FMS, open **Setup → Field electronics**. The box is under **New here**. Press **Set it up**, name it, and press **This is ours, go on**.
6. In the next step, give **E-stop** the job **Emergency stop of one station** and **A-stop** the job **Autonomous stop of one station**,
    for the right station. Then press each button in the step that tries them.

> [!IMPORTANT]
> **Until step 6 is done, the box stops nothing**, even though it says "Ready: it works with the FMS."

The listening light needs a job too. It is a lamp like any other and shows what you choose for it.

## Test it before every event

Put the robot on blocks, with the wheels off the floor. One person stands at the robot's main breaker.

1. Start a test match and press the **E-stop**. The robot of this station must stop, and only this one.
2. Twist the button back. The stop must **stay** until somebody clears the fault on **Setup → Devices** or on Match play.
3. Do the same with the **A-stop** in autonomous. The robot drives again in teleop.
4. Pull the network cable. After about one second the station must be stopped. Plug it in and clear the fault.
5. Switch everything off and take one wire off the **NC** contact of each button. Switch on: the box must say stop. Put the wire back.
6. Switch everything off and take the **NO** wire of each button off its pin. Switch on and press: the box must **still** say stop. If it says safe, the NC wire touches GND somewhere. Put the wire back with the power off.
7. With the power off, check the **NO** contact with a meter: open when released, closed when pressed.

If one of these fails, take the box off the field and use the other stops.

A match does not start while a stop box is missing or has a fault.

## If it does not work

| You see | Do |
|---|---|
| The page always shows **STOP** | NC and NO are swapped, or an NC wire is loose |
| It works on the table, and pressing does nothing in a match | Step 6 is missing, the station is wrong, or Galaxia is not in **FMS mode** |
| "No network over the cable. Check both ends and the switch." | Check the cable and the port of the switch |
| False stops now and then | A loose screw or a dirty contact. Clean it or change the contact block |

## Next

[Cases to print](cases.md) has a box for two buttons. What the FMS does with a stop is in [Field devices: safety](../devices.md#safety).
