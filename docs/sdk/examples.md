---
title: Examples
description: Nine small field devices with their wiring and program, and three examples for robot code, all ready to copy and change.
---

# Examples

Small projects to copy and change, each with a list of parts, a wiring picture, the program and the job to choose in the FMS. For
people who want to build and program a field device themselves. To have one without programming, take a
[ready-made device](https://galaxia5987.github.io/galaxia-fms/devices/ready-made/).

> [!NOTE]
> **Tried in simulation only.** Every ESP32 program here builds without a warning. None has run on a real board yet, as far as we
> know. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## For a board

> [!WARNING]
> Switch everything off before you change a wire. Pins carry 3.3 V: 5 V into a pin can destroy the board. Use finished, certified power
> supplies, and never switch mains voltage with a relay board.

> [!WARNING]
> **The stop box is an extra stop.** It goes through Wi-Fi and the FMS. The robot's main breaker stays within reach.
>
> **In two modes it stops no robot:** in **Normal mode** and in
> [FMS mode, driver stations in control](../field-modes.md#fms-mode-with-the-driver-stations-in-control).
> There only the Driver Station's own stop and the main breaker stop a robot.
> What each stop does in each mode: [Stopping a robot](https://galaxia5987.github.io/galaxia-fms/run/stops/).

> [!WARNING]
> **The light strip needs its own 5 V supply**: 60 lights at full white take up to 4 A. Put a fuse that fits the wire at the supply, join
> all the grounds, and do not connect USB while the board gets its 5 V from that supply.
> The picture shows no fuse, and names the level shifter only in its small print. Wire both: **Lights** in
> [Build your field's electronics](../electronics/lights.md) has them in its drawing.

The pictures show an ESP32. The pins of a Pico W are in the folder of each example.

<div class="grid cards" markdown>

-   **Beam-break counter**

    ![Wiring of the beam-break counter on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-beam-break-counter.svg)

    An infrared beam across a goal. Each ball that breaks it adds to the score.

    Boards: ESP32, Pico W. Channel: counter.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/beam-break-counter)

-   **Arcade button**

    ![Wiring of the arcade button on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-arcade-button.svg)

    A big button that starts the match. Robots can move at once: put it only where the person who presses it sees the whole field.

    Boards: ESP32, Pico W. Channel: digital.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/arcade-button)

-   **Limit switch**

    ![Wiring of the limit switch on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-limit-switch.svg)

    A switch under a platform. A timer of the game runs while a robot holds it down.

    Boards: ESP32, Pico W. Channel: digital.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/limit-switch)

-   **Stack light**

    ![Wiring of the stack light on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-stack-light.svg)

    Red, amber, green and a buzzer on a relay board. They follow the match.

    Boards: ESP32, Pico W. Channel: relay.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/stack-light)

-   **Light strip**

    ![Wiring of the light strip on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-led-strip.svg)

    60 lights that show what you choose on **Setup → Lighting**.

    Boards: ESP32, Pico W. Channel: LED strip.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/led-strip)

-   **Stop box**

    ![Wiring of the stop box on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-estop-box.svg)

    An extra stop button for one driver station, without a cable. It stops no robot in two modes: see the warning above.

    Boards: ESP32, Pico W. Channel: safety stop.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/estop-box)

-   **Match timer**

    ![Wiring of the match timer on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-match-timer.svg)

    A matrix of lights that shows the time left. It needs no job in the FMS.

    Boards: ESP32. Channel: none.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/match-timer)

-   **Load cell**

    ![Wiring of the load cell on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-load-cell.svg)

    A scale. The FMS turns the raw number into kilograms.

    Boards: ESP32. Channel: analog.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/load-cell)

-   **Tag reader**

    ![Wiring of the tag reader on an ESP32: every wire is listed in the README of the example](../images/sdk/wiring-rfid-reader.svg)

    Reads a tag and sets a choice of the game, such as where a robot is docked.

    Boards: ESP32. Channel: text.

    [Parts, program and job](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/rfid-reader)

</div>

### To use one

1. [Download the ZIP](https://github.com/Galaxia5987/galaxia-fms/archive/refs/heads/main.zip) of Galaxia and unpack it. Each example is a folder in `examples`, and takes the
   library from the folder beside it: leave it there.
2. In the program, change the Wi-Fi, the address of the FMS and [the token](index.md#getting-a-token). Give each copy of a device
   its own id.
3. In the folder of the example, on an ESP32:

    ```sh
    pio run -t upload
    pio device monitor
    ```

    On a Pico W, with [the library on it](micropython.md#1-install-the-library):

    ```sh
    mpremote cp micropython/main.py :main.py
    mpremote reset
    ```

4. On **Setup → Field electronics**, let the device in and give it its job: [Add a device](https://galaxia5987.github.io/galaxia-fms/devices/add-a-device/). A stop box
    stops nothing until it has its job. The README of each example has the same job as YAML for **Setup → Bindings**.

## For robot code

| Example | What it shows | Language |
|---|---|---|
| [Shot counter](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-shot-counter) | Counts how many shots go in, by a beam in the goal, and shows green or red on a light strip | Java |
| [Cycle timer](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-cycle-timer) | Prints the times that a stopwatch of the field measured, and shows them on a display | Java |
| [Robot with DogLog](https://github.com/Galaxia5987/galaxia-fms/tree/main/examples/robot-doglog) | A whole robot project that logs for the recordings and DogLog Studio, and moves nothing | Java |

They need [the library for robot code](robot-code.md).

## Next

- [Add your first sensor](../tutorial-first-sensor.md): the beam-break counter, step by step
- [The libraries](index.md)
