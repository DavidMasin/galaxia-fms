---
title: Recipes for sensors and buttons
description: Connect a sensor or button to the score or the match from Galaxia Field's Automation tab, without writing YAML.
---

# Recipes for sensors and buttons

The **Automation** tab of Galaxia Field connects a field device to the score or the match, without writing a file. It is for whoever
adds sensors and buttons to the field.

What you need: Galaxia running, and a [field device](../devices.md) that is approved in it. For a first one, see [Your first sensor](../tutorial-first-sensor.md).

1. Open **Galaxia Field → Automation**. Each card is a recipe.
2. Choose the device, and what it should do.
3. Look at the binding that the card shows, and press **Add to Galaxia**.
4. Press the button, or put a game piece through the sensor. In Galaxia, **Setup → Bindings** should show it.

| Recipe | Makes |
|---|---|
| **Count game pieces** | a counter or beam break that adds one to a score element |
| **Time while held** | a switch that runs a timer element while it is held |
| **Mark it done** | a button that sets a yes/no element |
| **Start button** | a button that starts the match |
| **Ready-to-start button** | a button to press before each match can start. Turn on **Require the start button** in Galaxia's settings too |
| **Station stop button** | an E-stop or A-stop for one station |

> [!WARNING]
> A stop button over the network is an extra stop. Press it with a robot on blocks before each event, and keep the Driver Station's own stop and the main breaker within reach.

## Write your own

A recipe is a file in the folder `automations` beside the program. Copy one and change it: it is a card the next time the tab opens.

```yaml
title: Count game pieces
icon: "🔢"
description: A beam break or a counter adds one to a score element for every piece it sees.
needs:
  - { id: sensor, kind: device_channel, label: Sensor, types: [counter, digital] }
  - { id: element, kind: score_element, label: Score element it counts, types: [counter, number] }
  - { id: alliance, kind: alliance, label: Alliance that scores }
inputs:
  - id: "count-{{.sensor.device}}-{{.sensor.channel}}"
    device: "{{.sensor.device}}"
    channel: "{{.sensor.channel}}"
    action: { score: "{{.element}}", op: increment, alliance: "{{.alliance}}" }
```

`needs` are the questions, and `inputs` the [binding](../devices.md#bindings), with the answers put in.

| Kind of question | What it gives |
|---|---|
| `device_channel` | `.x.device`, `.x.channel`, `.x.type` |
| `score_element` | the element. One that is counted per robot asks for the robot too |
| `alliance`, `station` | the one chosen |
| `phases` | a list: `{{join .x ", "}}` |
| `choice` | one of `choices` |
| anything else | text |

## If it does not work

| What you see | Do |
|---|---|
| The device is not in the list | Approve it in Galaxia first |
| Nothing counts | Is a match running? Most score elements count only in their phase |
| It is gone after you changed the game | A binding belongs to one game and field profile. Add it there too |

Next: [Field devices](../devices.md), [Automations in Galaxia](../automation.md).
