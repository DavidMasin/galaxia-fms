---
title: Cases to print
description: "3D printed boxes, holders and clamps for field electronics: how to make the files, which parts you need and how to print them."
---

# Cases to print

Boxes for the boards and the stop buttons, a holder for the beam sensors, and a clamp for the field's edge. This page is for whoever has the printer.

> [!NOTE]
> **Nobody has printed these yet.** They were checked on the computer only. Expect to correct a hole or two, and print `fit_test` first. Tell us how it went:
> [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

![Four drawings: a see-through box with a red and a black stop button on a yellow lid, a small box with an ESP32 board inside and its lid above, a beam sensor holder on the edge of a goal, and the flat fit test with holes of different sizes](../images/build-electronics/cases.png)

> [!WARNING]
> The boxes are not waterproof, and a printed box does not make a stop button a safety device. Do not put a mains power supply into one.

## Make the files

The cases are a program that draws them, so that every size can be changed. You need Python.

1. Download the repository: on [its page](https://github.com/Galaxia5987/galaxia-fms), **Code → Download ZIP**, and unpack it.
2. In a terminal, in that folder:

    ```sh
    pip install cadquery trimesh
    python field-devices/kits/cases/cases.py out
    ```

3. After about a minute the folder `out` has one STL file for each part, already lying the way it prints, and the last line says
    `26 parts, 0 problems`. `cases.step` has them all for a CAD program.

## What to print

| For | Print |
|---|---|
| **First: does it fit?** | `fit_test` |
| Counter, sensor or lights with an ESP32 DevKit | `node_base_esp32`, `node_lid`, `board_clamp` |
| The same with a WT32-ETH01 | `node_base_wt32`, `node_lid`, `board_clamp` |
| E-stop and A-stop | `panel_base_wt32`, `panel_lid_2x22`, `board_clamp` |
| One 22 mm button | `panel_base_wt32` or `panel_base_esp32`, `panel_lid_1x22`, `board_clamp` |
| One beam | 2 × `beam_holder`, 2 × `beam_cover` |
| A box on a tube or an edge | `field_clamp` |
| A cable hole you do not use | `gland_plug` |

There are also parts for a clock and for a sign: see [the full list](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/cases/README.md).

## Print them

1. Print **`fit_test`** and try your real button, board, cable gland and insert in it. Two boards with the same name can differ by some millimetres.
2. If something does not fit, change its size at the top of `cases.py` and make the files again.
3. Use these settings: 0.4 mm nozzle, 0.2 mm layers, **no supports**, and leave the part as the file has it.
4. Print the lid of a stop box in **yellow**. Put a label of another colour around the A-stop, so that only the red button looks like an emergency stop.

| Part | Material | Walls | Infill |
|---|---|---|---|
| Boxes, lids, `board_clamp` | PETG, or ASA in the sun | 4 | 20 % |
| `beam_holder`, `field_clamp` | PETG | 5 | 40 % |

## Put it together

- **Screws:** M3 x 8 button head, into M3 heat-set inserts of 4.6 mm outside and about 5 mm long. Each lid takes 4, each `board_clamp` 2, each `beam_holder` 2.
- `field_clamp` also takes 2 of the M3 screws and inserts.
- `beam_holder` and `field_clamp` each take one M5 x 25 screw with a nut, and a rubber foot.
- **Board:** slide its front end into the groove at the opening, push `board_clamp` against the other end and tighten it. The pins point down.
- **Cables:** PG7 cable glands. Without one, tie the cable to the bridge beside the hole, so that a pull never reaches the wires.
- The stop box has room for **one layer** of contacts behind the button. Put the NC and the NO block side by side, not one behind the other.

## Next

Back to [Where to start](index.md), or to [Stop buttons](stop-buttons.md) to fill the box.
