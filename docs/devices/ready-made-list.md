---
title: All ready-made devices
description: Every ready-made field device of Galaxia, with its wiring drawing, what it does and the parts it needs.
---

<!-- Written by docs/devices/list_kits.py from field-devices/kits/. Do not edit: change the catalog and run it again. -->

# All ready-made devices

What you can build without programming, for the person choosing what the field needs. [Ready-made devices](ready-made.md)
says how to load a board and add it to the field; [Build your field's electronics](../electronics/index.md) is about
boards, power and wiring.

> [!NOTE]
> **Nobody has built any of these yet.** The program of the boards ran on a simulated ESP32 and the drawings were made
> by a program. Build **First try** on a breadboard first. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> Wire with all power off. An ESP32's pins take 3.3 V, never 5 V. The stop buttons here are an extra stop, never the only
> one. Anything that moves needs a cover, and a fuse or plug that you pull before you reach in.

> [!IMPORTANT]
> Some drawings feed a short LED strip from the 5 V pin of an ESP32 DevKit, behind its USB charger, such as the Goal counter.
> Give a strip its own 5 V supply instead, with its ground joined to the board's.

Each drawing is for the board that suits the device best. The link under it has the full parts list with notes, and the
drawing for the other board if there is one.

## Stops and buttons

### Field crew panel

Four buttons for the crew: field is safe, volunteers may enter, post the score, load the next match.

![Wiring of the field crew panel on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/field-panel-devkit.svg)

- **It has:** Field is safe, Volunteers may enter, Post the score, Next match
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** the field as a whole
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 22 mm green push button with an open (NO) contact; 22 mm blue push button with an open (NO) contact; 22 mm white push button with an open (NO) contact; 22 mm black push button with an open (NO) contact
- **Without the FMS:** Pressing does nothing. A press is not kept for later.

Look out for:

- Label the buttons. The printed lid has room above each hole.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/field-panel.md)

### Field stop button

One stop button at the scoring table that stops every robot at once.

![Wiring of the field stop button on the WT32-ETH01 (network cable)](../images/devices/kits/field-stop-eth.svg)

- **It has:** Field stop, Listening light (optional)
- **Board:** WT32-ETH01 (network cable) or ESP32 DevKit (Wi-Fi)
- **For:** the field as a whole
- **Parts:** WT32-ETH01 board; USB to serial adapter, 3.3 V (CP2102 or CH340); Network cable to the field's switch; 5 V supply, 2 A; Fuse holder with a 2 A fuse; 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact; LED with a 330 ohm resistor
- **Without the FMS:** The FMS counts it as pressed when it does not hear it for one second.

Look out for:

- It adds to the E-stops of the stations and never replaces them.
- Use the board with the network cable, on the same switch as the FMS.
- Losing this box in a match stops the match, so tape down its cable.
- Test it before each event day.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/field-stop.md)

### Field gate switch

Tells the FMS that a gate of the field is closed, so that no match starts while somebody stands inside.

![Wiring of the field gate switch on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/gate-switch-devkit.svg)

- **It has:** Gate closed, Second gate closed (optional)
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** the field as a whole
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 2 × Magnet contact that closes when the gate is closed
- **Without the FMS:** The FMS counts a gate it does not hear as not closed.

Look out for:

- Use a contact that is closed while the gate is closed. Then a broken wire reads as an open gate.
- Choose the automation "Gate closed" on the FMS's Automation page.
- It keeps people from starting too early. It does not replace looking.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/gate-switch.md)

### Start button

A big green button for the head referee. It says that the field is clear, or starts the match.

![Wiring of the start button on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/start-button-devkit.svg)

- **It has:** Start button, Button light (optional)
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** the field as a whole
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 22 mm green push button with an open (NO) contact; LED with a 330 ohm resistor
- **Without the FMS:** Pressing it does nothing. A press is not kept for later.

Look out for:

- As delivered it only says "ready". Turn on "Require the start button" in the FMS under Settings, Field.
- To make it start the match itself, give it the job "Start the match" on the FMS's page.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/start-button.md)

### Team stop buttons

An E-stop and an A-stop for one driver station, with a light that shows that the FMS listens.

![Wiring of the team stop buttons on the WT32-ETH01 (network cable)](../images/devices/kits/team-stop-eth.svg)

- **It has:** E-stop, A-stop (optional), Listening light (optional)
- **Board:** WT32-ETH01 (network cable) or ESP32 DevKit (Wi-Fi)
- **For:** a driver station
- **Parts:** WT32-ETH01 board; USB to serial adapter, 3.3 V (CP2102 or CH340); Network cable to the field's switch; 5 V supply, 2 A; Fuse holder with a 2 A fuse; 2 × 22 mm latching stop button, twist to release, with one closed (NC) and one open (NO) contact; LED with a 330 ohm resistor
- **Without the FMS:** The FMS counts a stop button it does not hear for one second as pressed. While the FMS itself is off, this box stops nothing. Use the driver station's own stop.

Look out for:

- This is never the only stop. The driver station's own stop, and the robot's main breaker, always stay.
- Use the board with the network cable. A Wi-Fi stop works, but Wi-Fi can be crowded in a full hall.
- Use both contacts of each button. The closed one stops when a wire breaks, the open one when the closed one jams.
- Test every button before each event day: press it, look at the match page, twist it back, clear the fault.
- A cut wire, a pulled network cable or a dead board also stops the robot. That is meant to be so.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/team-stop.md)

## Lights, clocks and signs

### Big match timer

Four digits, 17 cm tall, that the whole hall can read.

![Wiring of the big match timer on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/big-timer-devkit.svg)

- **It has:** Big match timer
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; 5 V supply, 5 A; Fuse holder with a 5 A fuse; WS2812B LED strip, 5 V, 60 LEDs a metre; 74AHCT125 level shifter; 330 ohm resistor; 1000 uF capacitor, 10 V or more
- **Without the FMS:** It shows ---- in dim amber.

Look out for:

- Cut the strip into 28 pieces of 3 LEDs and 2 single ones. The cases' page shows the way the strip runs.
- Feed 5 V to the strip at both ends, or the far digits turn yellow.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/big-timer.md)

### Goal and field lights

A long LED strip around a goal or along the field, for patterns, bars and phases of the match.

![Wiring of the goal and field lights on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/goal-lights-devkit.svg)

- **It has:** Field lights
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; 5 V supply, 5 A; Fuse holder with a 5 A fuse; WS2812B LED strip, 5 V, 60 LEDs a metre; 74AHCT125 level shifter; 330 ohm resistor; 1000 uF capacitor, 10 V or more
- **Without the FMS:** Two amber LEDs blink slowly and the rest is dark.

Look out for:

- Feed 5 V and GND to the strip again every 2.5 m, or its far end turns yellow.
- Make the wires of the supply 1.5 mm2 or thicker.
- Choose what it shows on the FMS's Lighting page.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/goal-lights.md)

### Horn

A real horn for the start and the end of the match.

![Wiring of the horn on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/horn-devkit.svg)

- **It has:** Horn
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** the field as a whole
- **Its own supply:** 12 V, 5 A
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal); 12 V horn of 3 A or less; 1N5822 diode (3 A); 12 V supply, 5 A; Fuse holder with a 5 A fuse
- **Without the FMS:** It goes silent within a second.

Look out for:

- The board itself ends every blast after three seconds, whatever the FMS says.
- Keep it away from ears. A car horn makes about 110 dB at one metre.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/horn.md)

### Match timer

A small clock for the table or a driver station that shows the time left in the match.

![Wiring of the match timer on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/match-timer-devkit.svg)

- **It has:** Match timer
- **Board:** ESP32 DevKit (Wi-Fi)
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; MAX7219 LED matrix, 4 blocks in a row (FC-16); 74AHCT125 level shifter
- **Without the FMS:** It shows ---- so that nobody takes an old number for the time.

Look out for:

- It keeps its own clock between messages, so it does not jump. The FMS has to say nothing about it.
- The blocks have an arrow or DIN on one end. The wires go there.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/match-timer.md)

### Team number or score sign

A row of dots that shows the team number at a station, or an alliance's score.

![Wiring of the team number or score sign on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/sign-devkit.svg)

- **It has:** Sign
- **Board:** ESP32 DevKit (Wi-Fi)
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; MAX7219 LED matrix, 4 blocks in a row (FC-16); 74AHCT125 level shifter
- **Without the FMS:** It goes dark rather than show the last team.

Look out for:

- For a score, give it the job "Score" on the FMS's page.
- Four blocks fit five digits. Take eight for words.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/sign.md)

### Stack light

The tower light of the scoring table, red, blue, amber and green, with a buzzer.

![Wiring of the stack light on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/stack-light-devkit.svg)

- **It has:** Red, Blue, Amber (optional), Green (optional), Buzzer (optional)
- **Board:** ESP32 DevKit (Wi-Fi)
- **For:** the field as a whole
- **Its own supply:** 24 V, 2 A
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 5 × MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal); Stack light 24 V DC with red; Its blue lamp; Its amber lamp; Its green lamp; Its buzzer; 1N5822 diode (3 A); 24 V supply, 2 A; Fuse holder with a 2 A fuse
- **Without the FMS:** All lamps and the buzzer go off within about two seconds.

Look out for:

- Buy a stack light whose lamps share the + wire. The switches here switch the - side.
- The voltage has to match: most stack lights are 24 V, some 12 V.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/stack-light.md)

### Team light

A strip or ring of LEDs at a driver station that shows the team's state, like the lights over the glass.

![Wiring of the team light on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/team-light-devkit.svg)

- **It has:** Team light
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** a driver station
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; WS2812B LED strip, 5 V, 60 LEDs a metre; 74AHCT125 level shifter; 330 ohm resistor; 1000 uF capacitor, 10 V or more
- **Without the FMS:** Two amber LEDs blink slowly, so that a dark strip means no power.

Look out for:

- Choose what it shows on the FMS's Lighting page.
- Set the number of LEDs before you load the board. It also sets how big the supply has to be.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/team-light.md)

## Scoring sensors

### Distance sensor

Measures how far something is, such as how high a lift was raised or whether a robot stands in a zone.

![Wiring of the distance sensor on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/distance-devkit.svg)

- **It has:** Distance
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** one alliance's side
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; VL53L0X distance sensor board
- **Without the FMS:** Nothing is scored. The FMS gets the distance again when it is back.

Look out for:

- It is good to about 1.2 m indoors, less on black surfaces and in the sun.
- Take the foil off the sensor.
- Keep its wires under 50 cm.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/distance.md)

### Goal counter

Counts every game piece that breaks a light beam. The board does the counting, so a slow network misses none.

![Wiring of the goal counter on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/goal-counter-devkit.svg)

- **It has:** Goal, Second goal (optional), Goal light (optional)
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** one alliance's side
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 2 × Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike); WS2812B LED strip, 5 V, 60 LEDs a metre; 74AHCT125 level shifter; 330 ohm resistor; 1000 uF capacitor, 10 V or more
- **Without the FMS:** It goes on counting. What it counted while the FMS was gone is added when it comes back, unless the board itself restarted.

Look out for:

- Put the beam where one piece at a time passes. Two pieces side by side count as one.
- Aim the sender and the receiver at each other until the number stands still, then tighten the screws.
- Keep sun and stage lights off the receiver.
- Drop 20 pieces before each event day and compare the number.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/goal-counter.md)

### Scale

Weighs what lies in a basket or on a platform and turns it into a number of game pieces.

![Wiring of the scale on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/scale-devkit.svg)

- **It has:** Weight
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** one alliance's side
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; Bar load cell with an HX711 amplifier board
- **Without the FMS:** Nothing is scored. The FMS gets the weight again when it is back.

Look out for:

- Fix one end of the load cell and let the other end hang free. It has an arrow that points the way the load pushes.
- Set zero and one known weight on the FMS's page. Do it again when it was moved.
- Set the amplifier board to 80 readings a second if it has a jumper for it.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/scale.md)

### Tag reader

Reads the tag in a game piece or token and picks the matching option of the game.

![Wiring of the tag reader on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/tag-reader-devkit.svg)

- **It has:** Tag
- **Board:** ESP32 DevKit (Wi-Fi)
- **For:** one alliance's side
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; RC522 reader module; 13.56 MHz tags (MIFARE Classic or NTAG), pack of 10
- **Without the FMS:** Nothing is read.

Look out for:

- The tag has to be within about 3 cm, and flat to the reader. No metal close behind either.
- Hold a tag to it in the live test and copy its number. Then say what each tag means.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/tag-reader.md)

### Switches and touch sensors

Up to four switches that mark something as done, such as a lever pulled or a door closed.

![Wiring of the switches and touch sensors on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/touch-sensors-devkit.svg)

- **It has:** Switch 1, Switch 2 (optional), Switch 3 (optional), Switch 4 (optional)
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **For:** one alliance's side
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 4 × Roller limit switch
- **Without the FMS:** Nothing is scored. When the FMS is back it sees how the switches stand then.

Look out for:

- Anything that closes a contact works: a limit switch, a magnet contact, a pressure mat.
- For climbing or parking time, give a switch the job "Time while held".

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/touch-sensors.md)

## Things that move

### Motor gate with end switches

A gate or lift on a linear actuator that opens, closes and stops by itself at both ends.

![Wiring of the motor gate with end switches on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/gate-motor-devkit.svg)

- **It has:** Open, Close, Fully open, Fully closed
- **Board:** ESP32 DevKit (Wi-Fi)
- **Its own supply:** 12 V, 5 A
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 2 × Relay board, 5 V, with VCC and JD-VCC apart and an optocoupler; 2 × Roller limit switch; 12 V supply, 5 A; Fuse holder with a 5 A fuse; 12 V linear actuator or gear motor of 3 A or less; 1.5 mm2 wire for the motor and its supply
- **Without the FMS:** The motor stops at once when the connection is lost, and within one second when the FMS goes silent.

Look out for:

- After each start of the FMS nothing moves until a person presses "Let them move" on its Field electronics page.
- Put a fence or a cover where a hand could be squeezed. Software is not a guard.
- Wire the end switches to their closed (NC) contact, as drawn. Then a broken wire stops the motor.
- Do not use these two switches to let a match start. A broken wire reads as "reached". Use the gate switch kit.
- Pull the 12 V fuse before you reach in.
- Wire a stop button that cuts the 12 V by hand where a person stands next to it.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/gate-motor.md)

### Small gate or latch

A servo that opens a small gate, drops a piece or turns a flag.

![Wiring of the small gate or latch on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/gate-servo-devkit.svg)

- **It has:** Gate
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; 5 V supply, 5 A; Fuse holder with a 5 A fuse; Metal gear servo for 5 V, 20 kg cm
- **Without the FMS:** It stays where it is.

Look out for:

- After each start of the FMS nothing moves until a person presses "Let them move" on its Field electronics page.
- Keep fingers out of its way. It moves as soon as the FMS says so.
- Set how far it turns with the shortest and longest pulse. Start with 1300 and 1700 and widen from there.
- It stays without power until the first command, so it does not jump when the board starts.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/gate-servo.md)

### Switch for a motor or solenoid

Two switched outputs for a fan, a conveyor, a solenoid or a valve.

![Wiring of the switch for a motor or solenoid on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/power-switch-devkit.svg)

- **It has:** Output 1, Output 2 (optional)
- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **Its own supply:** 12 V, 5 A
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; 2 × MOSFET switch module that turns on with 3.3 V (LR7843 or AOD4184 with a screw terminal); 2 × Motor or solenoid for 12 V; 2 × 1N5822 diode (3 A); 12 V supply, 5 A; Fuse holder with a 5 A fuse
- **Without the FMS:** Both go off at once when the connection is lost, and within one second when the FMS goes silent.

Look out for:

- After each start of the FMS nothing moves until a person presses "Let them move" on its Field electronics page.
- Set the longest time on to what the part can stand. A small solenoid burns out in seconds.
- Never switch mains voltage with these modules. Use a finished, closed switch box for that.
- Put a cover where a hand could be squeezed.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/power-switch.md)

## Your own

### First try

One button, one counter and one light. Build it on a breadboard in ten minutes to see how it all works.

![Wiring of the first try on the ESP32 DevKit (Wi-Fi)](../images/devices/kits/all-rounder-devkit.svg)

- **It has:** Button, Counter (optional), Light
- **Board:** ESP32 DevKit (Wi-Fi)
- **Parts:** ESP32 DevKit board (ESP32-WROOM-32); USB cable that carries data; USB charger, 5 V 2 A; Push button with an open (NO) contact; Infrared break-beam pair, 5 mm LEDs (Adafruit 2168 or alike); LED with a 330 ohm resistor; Breadboard with jumper wires
- **Without the FMS:** The light goes off within about two seconds.

Look out for:

- Without a button, touch a wire from pin 13 to GND.

[Full parts list and every drawing](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/devices/all-rounder.md)

### Make your own

Put any of the parts together on one board. The program picks the pins and draws the wiring.

No drawing here: `galaxia-device-setup` draws the wiring for the parts you choose.

- **Board:** ESP32 DevKit (Wi-Fi) or WT32-ETH01 (network cable)
- **Without the FMS:** Whatever moves stops at once. Lamps go off within about two seconds. A servo stays where it is. Clocks show ----.

Look out for:

- Start with one part, load it, try it, and add the next one.
