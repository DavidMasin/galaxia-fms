---
title: Field devices reference
description: The device protocol of Galaxia FMS over MQTT, WebSocket, HTTP and USB, with bindings, lighting and safety in full.
---

# Field devices: the reference

How electronics connect to Galaxia FMS: the device protocol, how inputs and outputs are bound to the match, the
Lighting page, and safety. This is the reference, for somebody who writes firmware or wants an exact
rule. To set up a field, start with [Field devices](devices/overview.md); to build one sensor, with
[Add your first sensor](tutorial-first-sensor.md).

> [!NOTE]
> **Tried in simulation only.** The protocol runs against simulated devices, and the firmware on a simulated ESP32. No real
> board has run a match with it yet. Tell us how it went: [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

How the code is put together is in [architecture.md](architecture.md#devices-m5).

## Overview

A **device** is anything that sends field inputs to the FMS or shows field outputs: an ESP32 with a beam-break
sensor, a Pico W driving an LED strip, a Raspberry Pi running a vision program, a browser page pretending to be a
device, or the field PLC.

1. A device connects and sends its **manifest**: its id, name, firmware version and **channels**. A channel is
    one input (a button, a counter, a reading) or one output (a light, a strip, a display).
2. A device the FMS has not seen before is **pending** until someone approves it on the Devices page.
3. **Bindings**, made on the Bindings page, say what each input does (add to a score, start the match, stop a
    robot) and what each output shows. LEDs and stack lights are set on the **Lighting** page, which turns its
    scenes into output bindings.
4. Bindings are stored per game and per **field profile** (a named physical setup, such as "tent"), and can be
    exported and imported as YAML.

The FMS code never names a particular device or channel. Everything is data.

## Transports

All transports carry the same messages into the same device registry.

| Transport | Address | For |
|-----------|---------|-----|
| MQTT 3.1.1 or 5 | TCP port 1883 | ESP32, Pico W, Raspberry Pi, vision programs. The primary transport. |
| MQTT over WebSocket | `ws://<fms>:8083/mqtt` | Browser-based devices |
| WebSocket | `ws://<fms>:8080/api/v1/devices/ws` | Scripts that would rather not use MQTT |
| HTTP | `http://<fms>:8080/api/v1/devices/...` | The simplest clients: inputs only, plus long-polled outputs |
| USB serial | a port chosen on `/setup/devices/serial`, 115200 baud | Boards with no network |
| Virtual | in the FMS | Development and tests, driven from a web page and the command line |

The MQTT broker runs inside the FMS. The ports are settings (`DeviceMqttPort`, `DeviceMqttWsPort`, under Field
Devices on Setup → Settings); a port of 0 turns that listener off. MQTT over WebSocket accepts any path; `/mqtt` is the one browser clients use by
default.

## MQTT

### Connecting

- Client id = MQTT username = the device id: lowercase letters, digits and dashes, at most 40 characters.
- Password = the device's token.
- Set a Last Will on the status topic: payload `{"online":false}`, retained.
- Keep-alive 15 seconds.

The FMS decides as follows:

| The id is | The token | Result |
|-----------|-----------|--------|
| Unknown | anything | Accepted as **pending**. The FMS remembers the token it presented. |
| Pending | anything | Accepted as pending. The remembered token is replaced. |
| Approved | matches | Accepted. |
| Approved | does not match | Refused (bad username or password). The device's row on the Devices page says why. |
| Blocked | anything | Refused (not authorised). |

Approving a pending device pins the token it last presented. A device can also be created on the Devices page
first, in which case the FMS generates the token (32 random bytes in URL-safe base64, without padding) and shows a
ready-to-paste snippet for each SDK.

Tokens are stored as SHA-256 hashes. They are long random strings, so a slow hash adds nothing.

In detail:

- The refusal codes are, for MQTT 3.1.1 and 5: bad username or password `0x04` / `0x86`, not authorised `0x05` /
    `0x87`. A client id that is not a valid device id, or is reserved, is refused with `0x02` / `0x85`. The reserved
    ids are `plc` (the field PLC) and `inline` (the broker's own client). A username other than the client id is a bad
    username.
- Approving, blocking or deleting a connected device, or giving it a new token, drops its connection, so that it
    connects again with its new rights (a device that was pending must subscribe to its outputs again, which it may
    now do). An SDK must reconnect by itself. Losing the connection within five seconds of being approved is not a
    fault.
- A device that was approved without ever presenting a token (a virtual or serial one) cannot connect over MQTT
    until it is given one on the Devices page.
- The FMS takes a device to be offline when the broker sees its connection go, which is also when the broker sends
    its Last Will. The will is for other subscribers; `{"online":false}` on the status topic changes nothing by itself.
- A session a device leaves without a clean start is forgotten after 60 seconds. Devices should connect clean.

### Topics

Every topic starts with `galaxia/v1/`. `{id}` is the device id, `{ch}` a channel id.

| Topic | Direction | Retained | Payload |
|-------|-----------|----------|---------|
| `dev/{id}/manifest` | device → FMS | yes | The manifest, below |
| `dev/{id}/status` | device → FMS | yes | `{"online":true,"up":8123,"rssi":-58,"ip":"10.0.100.61","heap":182000}` every 5 s; Last Will `{"online":false}` |
| `dev/{id}/in/{ch}` | device → FMS | no | `{"v":1,"seq":42}`, optionally `"conf":0.93` and `"ts":123456` |
| `dev/{id}/hb` | device → FMS | no | `{"seq":9,"ch":{"stop":1}}` every 200 ms, from devices with safety channels |
| `dev/{id}/out/{ch}` | FMS → device | yes | An output command, below |
| `dev/{id}/cmd` | FMS → device | no | `{"do":"identify"}`, `{"do":"reboot"}` |
| `field/clock` | FMS → all | no | `{"t":1794510000123}`: UTC milliseconds, every second |
| `field/state` | FMS → all | yes | `{"state":"running","phase":"teleop","phase_remaining":93.4,"match_remaining":120.1,"scores":{"red":41,"blue":38}}` on every change and once a second. During the countdown to a match: `"state":"countdown","t0":1794510003000,"beats":[-3000,-2000,-1000,0]` |

What a device may do:

| | Publish | Subscribe |
|---|---------|-----------|
| Approved | `dev/{id}/manifest`, `dev/{id}/status`, `dev/{id}/in/+`, `dev/{id}/hb` | `dev/{id}/out/+`, `dev/{id}/cmd`, `field/#` |
| Pending | `dev/{id}/manifest`, `dev/{id}/status` | `field/#` |

Anything else is refused by the broker. A device that only wants the match clock or state needs no bindings: it
subscribes to `field/#`.

Outputs are retained, so a device that restarts gets its current outputs as soon as it subscribes. Removing a
binding clears the retained output.

In detail:

- Clearing an output publishes an empty retained message, which removes the retained one; a device that receives
    an empty message on `out/{ch}` turns that output off.
- A `sound` command is not retained, so that a device that restarts does not play it again.
- `field/state` is published when the state, the phase or a score changes, and once a second otherwise; the
    remaining times alone do not count as a change. When the broker (re)starts it publishes every output in force and
    the last field state again.
- `state` is `idle`, `countdown`, `running`, `post` or `timeout`. While it is `countdown`, between Start being
    pressed and the match starting:

    - `t0` is the moment the match starts, in UTC milliseconds on the clock `field/clock` tells;
    - `beats` is when each beat of the countdown falls relative to `t0`, in milliseconds, ending with the start
        itself at 0.

    A device that keeps the field clock can act on the beat by itself; one that does not lets the FMS do the timing
    with an output bound to `countdown.beat` or `countdown.go`. If the start is called off the state goes back to
    `idle`. A match that starts without a countdown goes from `idle` straight to `running`.

The fields the payloads above leave open (this is what the FMS and all three SDKs do):

- **`seq` in `in`** is one counter per device, across all its input channels, counting from 1 when the device
    starts. Heartbeats have their own counter.

    - The FMS keeps the last `seq` with the input's value, in the `device.input` event and on the Devices page's
        data, so a gap shows that messages were lost.
    - It never reorders or drops a message because of its `seq`. Counters are safe to repeat, because a counter
        sends its running total.

- **`ts` in `in`** is when the device read the value, in field-clock UTC milliseconds (the device's estimate from
    `field/clock`). It is optional: the FMS applies an input when it arrives. The Programming page times by it, to about a
    hundredth of a second instead of a twentieth ([programming.md](programming.md#how-exact)).
- **`up` in `status`** is the device's uptime in seconds.
- **Several commands with future `at` times** on one channel queue in time order. A new command replaces every
    pending command due at or after its own time.

    - So a command for now cancels everything pending, such as a cancelled countdown.
    - Commands sent ahead for successive moments are all kept.
    - The SDKs keep a limited number per channel and drop the oldest beyond it: 8 on Arduino and MicroPython, 32 in
        the Python SDK.

### Manifest

```json
{
  "proto": 1,
  "id": "beam-red-1",
  "name": "Red goal beam break",
  "fw": "1.0.0",
  "sdk": "galaxia-arduino/0.1.0",
  "board": "esp32dev",
  "channels": [
    { "id": "count", "dir": "in", "type": "counter", "name": "Balls through goal" },
    { "id": "beam", "dir": "in", "type": "digital", "name": "Beam state" },
    { "id": "stop", "dir": "in", "type": "digital", "name": "E-stop", "safety": true },
    { "id": "strip", "dir": "out", "type": "led_strip", "name": "Goal lights", "pixels": 30 }
  ]
}
```

| Field | Required | Notes |
|-------|----------|-------|
| `proto` | yes | Always 1 |
| `id` | yes | Must equal the MQTT client id |
| `name`, `fw`, `sdk`, `board` | no | Shown on the Devices page |
| `channels[].id` | yes | Lowercase letters, digits and underscores; unique within the device |
| `channels[].dir` | yes | `in` or `out` |
| `channels[].type` | yes | See the tables below |
| `channels[].name` | no | Shown in the binding editors |
| `channels[].safety` | no | `digital` inputs only: a normally-closed stop circuit with a heartbeat. See [Safety](#safety). |
| `channels[].pixels` | `led_strip` | Number of LEDs, 1 or more; not allowed on other types |
| `channels[].unit`, `min`, `max` | no | For `analog` inputs and `pwm` outputs only: shown in the editors |

Optional hints for the person who sets the device up. A value the FMS does not know is ignored, never a reason
to refuse the manifest.

| Field | Notes |
|-------|-------|
| `kind` | The ready-made design it is built from, such as `goal-counter`: lowercase letters, digits and dashes, at most 40 |
| `place` | Where it is meant for: a station (`R1` to `B3`), an alliance or `field`. It chooses the station or alliance of the device's jobs. |
| `ota` | `true` when the device takes the [`update` command](#updating-firmware-over-the-network) |
| `channels[].job` | The [job](#field-electronics) the channel is made for, offered first |

A manifest that breaks any of these rules is refused as a whole, with every problem listed, and shows as the
device's last refusal on the Devices page (the "only" rules above are checked).

**Input types**

| Type | `v` | Notes |
|------|-----|-------|
| `digital` | 0 or 1 | The FMS detects edges. |
| `counter` | running total since the device started | The FMS works from differences, so a lost message loses nothing. A total lower than the last one means the device restarted, and the new total is counted in full. |
| `analog` | number | Scaling, offset and thresholds are set in the binding, not the firmware. |
| `encoder` | signed number | A position. |
| `text` | string | RFID tags, barcodes. |

In detail:

- `v` may also be `true` or `false` (1 or 0). A digital value other than 0 or 1, a negative counter total, or a
    value of the wrong kind is refused and shows on the Devices page; a number sent on a `text` channel is taken as
    its text.
- The first total the FMS ever receives from a counter only sets the starting point: the FMS cannot tell how much
    of it was counted while it was not listening (before the device was approved, say). A device should report each
    counter, at 0, right after its manifest when it starts. The last total of every counter is stored, so a restart of
    the FMS counts nothing again.
- An input from a pending device, or sent before the manifest, is refused.

**Output types and commands**

| Type | Command |
|------|---------|
| `digital`, `relay` | `{"v":1}` or `{"v":0}` |
| `pwm` | `{"v":0.35}`, from 0 to 1 |
| `led_strip` | `{"p":"blink","c":["#ff0000"],"ms":500,"br":0.6}`; see below |
| `display` | `{"text":"1:32"}` or `{"v":92}` |
| `sound` | `{"play":"buzzer"}` |

An LED strip command:

| Key | Meaning |
|-----|---------|
| `p` | Pattern: `off`, `solid`, `blink`, `pulse`, `chase`, `rainbow`, `progress` |
| `c` | Colours as `#rrggbb`. `blink`, `pulse` and `chase` use the first, alternating with the second if there is one (black otherwise). `progress` fills with the first over the second. |
| `ms` | Period in milliseconds for `blink`, `pulse`, `chase` and `rainbow` |
| `v` | Fill fraction for `progress`, 0 to 1 |
| `br` | Brightness, 0 to 1 (default 1) |
| `seg` | Optional list of segments, each `{"s":0,"n":10,"p":...,"c":[...],"ms":...,"v":...}` with its own pattern; LEDs not in any segment are off. When present, the top-level pattern is ignored. |

Any command may carry `"at": <UTC milliseconds>` to say when to show it. Devices keep their clock from
`field/clock` (or NTP). A command whose time has passed is shown at once.

**Pattern definitions**. Every strip, the Lighting page's preview and the virtual devices draw patterns
the same way, from the shared field clock, so strips on different devices blink and chase in step. `t` is the
field clock in milliseconds (UTC), `n` the number of LEDs in the strip or segment, `i` the LED's index within it,
`A` the first colour, `B` the second (black when absent), and `ms` the period, with the default shown.

| Pattern | LED `i` at time `t` |
|---------|---------------------|
| `off` | black |
| `solid` | `A` |
| `blink` (500) | `A` while `t mod ms < ms / 2`, otherwise `B` |
| `pulse` (1500) | `B + (A − B) × k`, with `k = (1 − cos(2π (t mod ms) / ms)) / 2` |
| `chase` (1000) | `A` when `(i − head) mod n < max(1, ⌊n / 8⌋)`, otherwise `B`, where `head = ⌊(t mod ms) / ms × n⌋` |
| `rainbow` (3000) | the hue `(i / n + (t mod ms) / ms) mod 1` at full saturation and value |
| `progress` | `A` when `i < round(v × n)`, otherwise `B` |

Brightness `br` multiplies each channel last, after the pattern. With `reverse` set on a fixture (Lighting page)
the FMS reverses the segment order itself; devices always count from LED 0.

## WebSocket

`ws://<fms>:8080/api/v1/devices/ws`. JSON text frames, one message each.

1. The device sends `{"type":"hello","id":"...","token":"...","manifest":{...}}`.
2. The FMS answers `{"type":"welcome","approved":true}`, or `{"type":"welcome","approved":false}` for a pending
    device (which may then only send `status`), or closes the socket with a reason.
3. The device sends `{"type":"status",...}`, `{"type":"in","ch":"count","v":3}` and `{"type":"hb","seq":9,"ch":{...}}`
    with the same fields as the MQTT payloads.
4. The FMS sends `{"type":"out","ch":"strip",...command}`, `{"type":"cmd","do":"identify"}`, and
    `{"type":"field",...}` with the `field/state` payload. On connect it sends every current output.

Closing the socket marks the device offline.

In detail:

- The hello must come within 10 seconds. Anything else first closes the socket with code 1002; a binary frame
    closes it with 1003.
- A refused device is closed with 1008 and the reason: a bad token, a blocked device, an invalid device id, or a
    reserved one.
- `manifest` in the hello is optional. To change the manifest, connect again. When the manifest in the hello is
    refused, the welcome carries `"error"`, and the refusal shows on the Devices page.
- Approving, blocking or deleting a connected device, or giving it a new token, closes the socket with 1012; the
    device should connect again.
- A newer connection with the same id closes the older one with 1008 ("replaced by a newer connection"), which
    counts as a dropped connection.
- The FMS pings every 5 s. A connection that sends nothing, pongs included, for 15 s is closed, and the device goes
    offline.
- The FMS sends `{"type":"clock",...}` every second with the `field/clock` payload. On connect it sends the last
    field state.
- An `out` with no command fields (`{"type":"out","ch":"strip"}`) clears the output: the device turns it off.
- A pending device's `in` and `hb` are dropped. Messages are at most 64 KiB.

## Phones and tablets as field elements

`/panels/element` makes a phone or tablet a device of its own (for scorer and referee logins, and admin): a big +1
button (`count`, a counter), a hold button (`button`, digital) and a light (`light`, a digital output that lights
the screen). The page keeps its own device id (`phone-xxxxxx`) and token in the browser, connects over the
WebSocket transport, and waits on Setup → Devices to be approved like any device; **Rename** sets the name shown
there, and **Identify** flashes the screen. Its manifest says `"sdk": "galaxia-phone"` (`device.PhoneSDK`):
**a phone can never start a match**. A `start_match` binding to one is refused when saved, and one saved before the
phone first connected does nothing.

## HTTP

For a client that cannot hold a connection open. Every request carries `Authorization: Bearer <token>`.

| Request | Purpose |
|---------|---------|
| `PUT /api/v1/devices/{id}/manifest` | Announce or update the manifest |
| `POST /api/v1/devices/{id}/in/{ch}` | One input, body `{"v":1}` |
| `GET /api/v1/devices/{id}/out?since=<seq>&wait=30` | Waits up to `wait` seconds for an output newer than `since`, then returns `{"seq":12,"outputs":{"strip":{...}}}` |

An HTTP device counts as online for 15 seconds after each request. HTTP devices cannot carry safety channels.

In detail:

- Errors come back as `{"error":"..."}`. The statuses are 401 for a missing or bad token, 400 for an invalid id,
    and 403 for a reserved id, a blocked device, or a pending device's `in` or `out`.
- `PUT manifest` answers `{"approved":bool}`. A manifest with a safety channel is refused with 422 and why.
- `POST in` answers 204. An unreadable input gets 400; one the FMS refuses gets 422 with why.
- `GET out` answers at once when `since` is missing or differs from the device's current number. Otherwise it
    waits up to `wait` seconds (default 0, at most 60), and answers 20 ms after a change, so all the changes from one
    evaluation arrive together.
- `outputs` holds every output in force; a channel missing from it is off. Sounds sent since `since` appear in
    `outputs` once. Device commands come as `"commands":[{"do":"identify"}]`.
- Sequence numbers start from the clock when the FMS starts. A number from an earlier run, or 0 after the device
    restarts, is answered at once, without old sounds or commands.
- A waiting request keeps the device online.
- Approving needs nothing from the device. Blocking or deleting a device ends its waiting requests with 403 and
    takes it offline at once.
- Request bodies are at most 64 KiB.

## USB serial

One JSON object per line, 115200 baud, `\n` line ends.

- Device to FMS: `{"t":"manifest",...}`, `{"t":"status",...}`, `{"t":"in","ch":"count","v":3}`,
    `{"t":"hb","seq":9,"ch":{...}}`.
- FMS to device: `{"t":"out","ch":"strip",...command}`, `{"t":"cmd","do":"identify"}`,
    `{"t":"clock","t_ms":1794510000123}` every second.

A serial device needs no token: being plugged into the FMS computer is the credential. It still has to be
approved the first time.

In detail:

- Ports are chosen on `/setup/devices/serial` and stored in the setting `DeviceSerialPorts` (none by default). A
    change applies at once, but not while a match is on the field or uncommitted.
- A port that cannot be opened, or is lost (unplugged), is tried again every second, so plugging a board back in
    reconnects it.
- The FMS opens the port with DTR and RTS on. A device sends its manifest when it starts and whenever the port is
    opened (DTR rises). Until then everything else on the port is ignored, and the serial page says so.
- Lines that do not start with `{` are logging and are ignored. `\r\n` is accepted. Lines are at most 64 KiB.
- An `out` with no command fields clears the output. Field state is not sent over serial.
- Approving takes effect on the line at once. Blocking takes the device offline. Deleting makes it a new pending
    device.
- A manifest with another id on the same port is another device, and the old one goes offline.

## The PLC

The field PLC appears on the Devices page as a device named `plc`, with one `digital` input channel per PLC input
and one read-only output channel per coil. For safety, the station stops, the field stop and the "FTA ready"
switch on the PLC keep working exactly as in Cheesy Arena, directly in the arena code; they are shown on the
Devices page but are not bindings, and the coils stay driven by the arena. A PLC that is configured but cannot be
reached is a device fault and blocks the match start, as before.

The `plc` device is there while a PLC address is set, and online while the PLC answers; it is never stored
and cannot be edited, blocked or deleted. Its channel ids are the PLC's names in snake case (`red1EStop` becomes
`red1_e_stop`). Its inputs may be bound like any device's; its coils cannot. The coils shown are the states the
arena drives them to; overrides made for field testing are not shown. A stop bound to a PLC input faults if the PLC
stops answering.

## The device pages

Most people need only [Field electronics](#field-electronics). The pages below show everything a device sends and is
told.

**Setup → Devices** lists the devices waiting for approval first, with a large Approve button, then every device:

- its connection and health;
- its channels, with inputs live and outputs as they show now;
- its faults and its last refusal.

**Add device** creates an approved device and shows its token once, with a snippet for each SDK and the command
line. An output can be tested by hand from its card unless a binding or the Lighting page drives it, and the page
says which. While a test lasts, neither can take the channel. A test ends by itself after 30 seconds, and is refused
while a match runs. A Connections card lists each transport with its
addresses and how many devices use it, and the PLC.

**Setup → Bindings** edits the binding set of the active game and field profile, as cards that read as sentences or
as YAML. Every change is checked by the FMS, and a set with errors cannot be saved. The card choices come from the
game and the devices: the actions a channel type allows, the elements devices may change, the operations an element
type takes.

**Setup → Devices → Virtual devices** makes devices inside the FMS, from seven templates or a pasted manifest:

- the templates are a button, a beam-break counter, an E-stop box, an analog sensor, an RFID reader, a 30-pixel strip
    and a 4-relay stack light;
- they need approval like any device;
- they keep running when the page is closed;
- they announce `sdk: galaxia-virtual`.

A counter's first click sends the total the device holds first, so that it counts.

`galaxia-fms device sim --broker <fms>:1883 --token <secret> --manifest <file>` does the same from a terminal, over
MQTT. It reads commands from standard input:

- `in <channel> <value>`, or `+n` for a counter;
- `hb on|off`;
- `status`, `help` and `quit`.

The pages' own API is under `/setup/devices`, `/setup/devices/virtual` and `/setup/bindings`;
`/api/v1/devices/{id}/...` with a device's own token belongs to the devices ([HTTP](#http)), and the rest of
`/api/v1/devices` to people and apps ([Field electronics](#for-apps)). Match play shows a "Device faults" panel
while any fault is latched, with a button that clears the faults of devices that are back.

Field actions:

- `commit` does what **Commit and post** does, including loading the next match.
- `next_match` loads the first unplayed match. It is refused while a played match waits to be committed.
- Both run one at a time with the Match play buttons.

## Without a match

**Run → Programming** shows every sensor live, times the robot with them, and shares them with the robot's code:
[programming.md](programming.md).

## Field electronics

**Setup → Field electronics** (`/setup/electronics`) is where a device is added and looked after, on a computer or a
phone. It needs an account that may set up devices: an admin, a mentor or a field technician
([accounts.md](accounts.md)). It writes the same bindings and fixtures as the Bindings and Lighting pages, so
whatever is set up here can be refined there.

[Add a device](devices/add-a-device.md) and [Look after the devices](devices/look-after.md) explain it step by step. This
section says what stands behind it.

**Add a device** goes step by step: power it, pick it from the ones waiting and see it blink, give it a name and a
place, choose what each part does, then try each part. Nothing is let in by itself. A device that has just been let in
does nothing until one of its parts has a job.

For **a new, empty board** the guide lists the ready-made devices of [field-devices/kits](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits/README.md)
with what they need. `galaxia-device-setup` then loads the board, on the computer it is plugged into. Such a board names
its place and jobs, so the guide has the place filled in and offers the right job first.

**Jobs** say what one input or output is for. The choice depends on the type of the channel and on the game: only the
elements that devices may change are offered.

| Id | For | What it does |
|----|-----|--------------|
| `count`, `mark`, `follow`, `toggle`, `choose`, `timer`, `measure`, `read_option` | Inputs | Changes an element of the game's score |
| `start_match`, `start_gate`, `abort_match`, `field_reset`, `volunteers`, `commit`, `next_match` | Inputs | Runs the field |
| `estop`, `astop`, `field_stop` | Inputs | Stops a robot or the field |
| `lights`, `lamp`, `pulse`, `clock`, `score`, `team`, `sound` | Outputs | Shows something |

Jobs cannot be changed in a match. A phone can never be given a job that starts or stops anything. A stop on an
ordinary button works, with a warning: only a [safety channel](#safety) notices a cut wire.

**Health** is one sentence for each problem and what to do about it: gone, a cut stop circuit, weak Wi-Fi (under
-75 dBm), a low battery (under 20 %), connections that keep dropping (3 in half an hour), restarts and their reason
(2 in half an hour), an input that has not let go for 2 minutes, a part without a job, a part not checked. A stop that nobody has tried counts as a problem to look at. The device
says the rest in its status message, all optional:

| Field in `status` | Notes |
|-------------------|-------|
| `batt` | Battery left, 0 to 100 |
| `reset` | Why the board last started: `power`, `brownout`, `crash`, `watchdog`, `software`; anything else is shown as it is |
| `update` | How a firmware update is going, in words, during one and after one that failed |

**The field check** walks past every part before an event. An input is ticked off when it has been seen to change both
ways; an output is shown for 4 seconds and the person says whether it was right. A part that moves does so only while
its button on the page is held. While the check runs, start and other field buttons do nothing; **stops and aborts
always work**. It ends when a match begins, when the page is left, or after 10 minutes without a sign of life.

**Replacing a broken device**: connect the new one, open the old one and choose **Replace**. The new device takes the
name, place, jobs and lights, and the old one is forgotten; it is refused if a part has no equal on the new one. A part
matches one of the same type, a stop circuit only a stop circuit, and something that moves only something that moves.
Automations, checks and moving-part settings that name the old device go along to the new one. **Copy**
gives a second device the same jobs, for another station or alliance.

**The map** shows where each device is, and **labels** prints a QR code for each that opens its page.

### Updating firmware over the network

A person puts a firmware file on the device's page and starts it. The device must be approved and connected, must
have said `ota`, and no match may be running. It gets on `dev/{id}/cmd`:

```json
{"do":"update","url":"http://10.0.100.5:8080/api/v1/device-firmware/counter.bin","size":912345,"sha256":"<hex>","version":"1.3.0"}
```

It downloads the file, checks `size` and `sha256` **before** changing over to it, restarts, and announces the new `fw`.
If anything is wrong it keeps the old firmware and says so in `update`. The file is served without a login, as boards
have none: never build a password into firmware that is updated this way. Files are kept in the folder `firmware`
beside the FMS, not in its backups.

### For apps

`GET /api/v1/devices` lists the devices with their health, parts and jobs for any login; everything that changes
something needs an account that may set up devices. Approving, blinking, jobs, showing, checking, copying, replacing and firmware all have
an address, described in [openapi.yaml](openapi.yaml).

## Bindings

### Input bindings

```yaml
inputs:
  - id: red-goal
    device: beam-red-1
    channel: count
    action: { score: balls, op: increment, alliance: red }
    phases: [auto, teleop]          # only while one of these phases is running; empty means any time
  - id: red-climb-sensor
    device: climb-red
    channel: plate
    edge: rising                    # rising (default), falling or both: digital inputs only
    invert: false
    debounce_ms: 30                 # the input must hold its new value this long to count
    min_interval_ms: 500            # ignore further triggers for this long after one
    action: { score: climb, op: set, value: high, alliance: red, robot: 1 }
  - id: hold-timer
    device: platform-red
    channel: level
    action: { score: balance, op: hold, alliance: red }   # timer runs while the input is 1
  - id: scale
    device: load-cell
    channel: kg
    scale: 0.001                    # analog: value = raw * scale + offset
    offset: -0.2
    action: { score: payload, op: set, alliance: blue }
  - id: start-button
    device: arcade-1
    channel: button
    action: { field: start_match }
  - id: estop-red-1
    device: estop-box-red
    channel: stop
    action: { field: estop, station: R1 }
```

**Score actions** apply a change to the live score, with the device as its source. The game must allow devices
to edit the element (its `edit` list) and the element must accept the current phase; the FMS refuses the change
otherwise and shows the refusal on the Devices page.

| Op | Input types | Effect |
|----|-------------|--------|
| `increment`, `decrement` | digital (per edge), counter (by the difference) | Changes a counter, or a number by `value` (default 1) |
| `set` | digital (per edge), analog, encoder, text | Sets a boolean, enum or number. With a digital input `value` is required. With analog and encoder, the scaled reading is the value. With text, the text must be an option id of the enum. |
| `toggle` | digital (per edge) | Flips a boolean |
| `hold` | digital | Starts a timer on 1 and stops it on 0 |
| `timer_start`, `timer_stop` | digital (per edge) | Starts or stops a timer |

`alliance` is required unless the element is field-scope; `robot` (1 to the alliance size) is required for
robot-scope elements. An `analog` binding may set `threshold` (and `hysteresis`) to act as a digital input instead.

**Field actions**

| Action | Effect |
|--------|--------|
| `start_match` | Starts the match, if every start condition is met. With the start button required, it counts as a press of it first |
| `start_gate` | Presses the start button: with **Require the start button** on (Settings > Field), the loaded match cannot start until it is pressed. It starts nothing itself; a phone may be one |
| `abort_match` | Aborts the match |
| `estop`, `astop` | Emergency or autonomous stop of `station`, latched as for a driver station stop |
| `field_stop` | Aborts the match and holds every robot disabled, like the field E-stop |
| `field_reset` | Signals field reset (the "field is safe to enter" lights) |
| `volunteers` | Signals volunteers to the field |
| `commit` | Commits and posts the score, as the **Commit and post** button does |
| `next_match` | Loads the next match, if the current one is committed |

Field actions fire on the input's active edge. `estop`, `astop` and `field_stop` are held while the input is
active (0 on a safety channel, 1 otherwise) and latch like the station stops do.

In detail, about input bindings:

- Binding ids are 1 to 64 letters, digits, dots, dashes and underscores, unique among the inputs and outputs of a
    set. Unknown keys in a binding are errors, so that a typo is not silently ignored.
- A binding to a device the FMS has not heard from yet is kept, with a warning, and checked when the device sends
    its manifest. A binding that does not fit a device's manifest (a channel it does not have, of the wrong direction
    or type, or an op that does not suit it) is an error: the set is not saved, and a saved binding that stops fitting
    when a device's manifest changes stops working and is listed as a problem until it fits again.
- A digital input rests at 0 (inactive): a first reading of 0 is no edge, a first reading of 1 is a rising one. A
    binding saved while its input is active takes that level without acting on it (a stop is held at once).
- `edge`, `invert` and `debounce_ms` are for digital inputs, and analog or encoder ones with a `threshold`. A
    threshold turns on when the scaled reading reaches it and off when it falls below `threshold - hysteresis`. A
    safety channel cannot be inverted. A debounced level that holds for `debounce_ms` counts even if no further message
    arrives. `min_interval_ms` does not apply to counters. A stop takes no `edge`, `min_interval_ms` or `phases`: it
    is held at any time. `hold` takes no `edge`.
- `scale` (default 1), `offset` (default 0) and `threshold` are for analog and encoder inputs.
- With a counter input, `increment` and `decrement` change the element by the difference and take no `value`.
    With a digital input, `value` is the amount (a positive number; a whole one for a counter element). `set` with an
    analog or encoder input sets a number element; with a text input, an enum. Such a `set` is applied only when the
    reading differs from the last one applied (a refused one is tried again with the next reading).
- Outside a match, and once the score grace after it has passed, score actions do nothing and are not reported as
    refusals. `phases` lets through input in the score grace after one of its phases ended, as the score credits it to
    that phase.
- `start_gate` is refused unless the start button is required, and outside the time before a match. A press counts
    for the loaded match only: starting the match uses it up, and loading or resetting a match takes it back.
- `field_reset` and `volunteers` are refused while a match is in progress. `commit` and `next_match` are carried out
    by the web layer, off the arena loop; if it refuses, the refusal shows on the device.
- A refusal shows on the device (with how many times in a row it happened) and is published as `device.refused` at
    most once a second for the same device, binding and reason.
- The change's source is `{kind: device, id: <device id>, name: "<device name> · <channel name or id>"}`, with the
    input's `conf` as its confidence.

### Output bindings

```yaml
outputs:
  - id: stack-green
    device: stack-light
    channel: green
    when: "match_state == 'running'"          # on while true
  - id: goal-strip
    device: goal-red
    channel: strip
    alliance: red                              # "own" in expressions
    when: "own.hub_active"
    look: { p: blink, c: ["alliance"], ms: 400 }
    else: { p: solid, c: ["#101010"] }
  - id: fill
    device: timer-strip
    channel: strip
    look: { p: progress, c: ["#00c853", "#202020"], v: "phase_remaining / phase_duration" }
  - id: buzzer
    device: stack-light
    channel: buzzer
    on: phase.teleop.start                     # an event instead of a condition
    pulse_ms: 300
```

- `when` and the expressions inside `look` use the game's live expression names (see
    [game-definition.md](game-definition.md#live)), plus `stations` (by station id: `team`, `connected`, `ready`,
    `estop`, `astop`, `bypass`), `field_reset`, `volunteers`, `fault`, and `start_gate` (`on`: the start button is
    required; `pressed`: it has been pressed for the loaded match), so that a lamp in the button can show
    `start_gate.on && !start_gate.pressed`.
- `inputs["<device>"].<channel>` is the latest value of any device's input, so that a lamp can follow a sensor directly:
    `when: "inputs['beam-red-1'].beam == 1"`. An input that has said nothing yet, or whose device is offline, reads 0
    (`""` for text).
- `alliance` sets `own`. The colour `"alliance"` means that alliance's colour from the game.
- `on` fires a pulse on an event instead: `match.start`, `match.end`, `match.abort`, `phase.<id>.start`,
    `phase.<id>.end`, `cue.<id>`, `score.posted`, and from the countdown to a match `countdown.start`,
    `countdown.beat` (each beat), `countdown.go` (the start it ends with) and `countdown.cancel` (it was called off).
    `pulse_ms` is how long the output stays on. Outputs are evaluated every 50 ms, so a pulse follows its event by
    up to that.
- `digital`, `relay` and `pwm` outputs take `when` (on/off) or `value` (an expression giving 0 to 1 for `pwm`).
    The FMS blinks a digital output itself when its look says `blink`.
- An output channel can be driven by one binding, or by the Lighting page, not both.

The FMS evaluates output bindings 20 times a second and sends a command only when it changes.

In detail, about output bindings:

- `stations` is keyed by the field's stations, `R1` to `B3`, the ones the game leaves unused included. `connected`
    means the driver station is connected and its robot linked; `ready` that nothing at the station keeps the match
    from starting.
- `on` and `when` cannot be used together. `on` needs `pulse_ms` (except on a `sound` output), and `pulse_ms` is
    only for `on`. An event that fires during a pulse starts it again.
- A `digital`, `relay` or `pwm` output needs `when`, `value` or `on`. With `value` and `when`, the value applies
    while the condition holds. Its `look` and `else` may only set `p` (`off`, `solid` or `blink`) and `ms` (the
    blink period, 1000 by default); `else` is how it looks while the condition is false (off without one). Blinking
    starts on, from the moment the condition last changed. A `pwm` value is clamped to 0..1.
- A `led_strip` output needs a `look`; without an `else` it is off while the condition is false. Colours are
    `#rrggbb` or `alliance`, which needs the binding's `alliance`. Fills (`v`, a number or an expression) are clamped
    to 0..1 and rounded to a thousandth, so that a fill that follows the clock is not sent on every evaluation.
- A `display` output needs a `value`: a string is shown as `{"text":...}`, a number as `{"v":...}`. While `when` is
    false (or after a pulse) it shows `{"text":""}`.
- A `sound` output takes `look: { play: <sound> }` and `on` or `when`: it plays when the event fires or the
    condition turns true. Nothing else applies to it.
- The PLC's coils cannot be bound. A binding to a device whose manifest is not known yet sends nothing until it is.
- An output whose expression fails keeps its last command; the failure is logged once.
- A digital output that blinks sends `{"v":1}` and `{"v":0}` in turn, and each is a `device.output` event.

## The Lighting page

LEDs and stack lights are configured on Setup → Lighting, without writing bindings.

- **Fixtures** (per field profile): every `led_strip`, `digital`, `relay` and `pwm` output that should show
    lighting. Each has a name, an optional alliance, a brightness limit, an optional reversed direction, and named
    **segments** (a start LED and a count, each with an optional alliance of its own).
- **Scenes** (per game and field profile): a grid with field moments down the side and fixtures or segments
    across the top. Each cell is a look: pattern, colours, period, optional progress value, and an optional
    `when` condition. Colours can be fixed, `alliance` (the fixture's or segment's alliance), `winner` (the
    winning alliance's colour) or a theme colour.
- **Moments**, highest priority first:

    | Moment | When |
    |--------|------|
    | `estop` | Any station E-stop or the field stop is active |
    | `fault` | A device fault is latched |
    | `countdown_go` | For 1 second from the start of a match that was counted down to |
    | `countdown_beat` | For 0.3 seconds from each beat of the countdown to a match |
    | `cue.<id>` | For 2 seconds after the cue fires |
    | `phase.<id>` | While that phase runs |
    | `countdown` | From Start being pressed until the match starts |
    | `score_posted` | For 10 seconds after a score is posted |
    | `match_end` | After the match, until the score is posted |
    | `field_reset` | Field reset signalled |
    | `volunteers` | Volunteers signalled |
    | `teams_ready` | Before the match, with every station ready |
    | `awards` | The alliance station displays show the logo |
    | `idle` | Otherwise |

- A cell left empty falls through to the next moment down that has a look for it.
- **Preview** shows each fixture as a simulated strip. **Test** sends a scene to the hardware. **Identify**
    flashes one fixture.
- A new fixture gets a starting set of scenes: off during the countdown with a white flash on each beat and green
    for a second at the start, alliance colour during the match, green on field reset, purple for volunteers, red
    blinking on E-stop, orange blinking on a fault, white at idle.

In detail:

- **Targets and fall-through.**

    - A cell's target is a fixture (the whole strip) or `<fixture>/<segment>`.
    - For each run of LEDs the FMS goes down the moments that apply now and takes the first look that applies:
        the segment's own, else the whole fixture's at that moment.
    - A cell whose `when` is false, or whose expression fails, falls through. `idle` always applies.
    - Ids are lowercase letters, digits, `-` and `_`, at most 40.

- **Moments in detail.**

    - `estop` includes the PLC's and devices' field stops.
    - `fault` is any latched device fault.
    - Of several cues, the most recent comes first.
    - `match_end` lasts until a score is posted after the match.
    - `teams_ready` applies only before a match, when every station the game uses is ready. It stops applying when
        Start is pressed.
    - The three countdown moments exist only for a match that is counted down to. `countdown_go` and
        `countdown_beat` come before the cues so that the start shows even over a cue of the first phase. A fixture
        set up before these moments existed has no look for them and shows its idle look during the countdown;
        give it looks on the Lighting page.

- **Colours.**

    - The choices are `#rrggbb`, `alliance`, `winner` and `off`, with at most two per look.
    - `alliance` is the alliance of the LEDs the look is drawn on: the segment's, else the fixture's. It is white
        where there is none.
    - `winner` is white after a tie, or before any match is posted.
    - Theme colours are not available yet.

- **Fixture kinds.**

    - Strips take every pattern.
    - `digital` and `relay` take `off`, `solid` and `blink`; `pwm` also takes `progress`. These show no colours,
        and they blink the way output bindings do.
    - A pwm level is the brightness × the fixture's limit (× the fill).

- **Brightness** is the look's `br` times the fixture's limit.

    - With segments, the command carries the brightest piece's brightness and dims the others through their
        colours. A rainbow cannot be dimmed that way.

- **Pieces.**

    - A whole-fixture look split around a segment's own look is sent as pieces.
    - A progress bar still fills as one bar, while chase and rainbow run within each piece.
    - With `reverse`, pieces are mirrored and a progress bar fills from the fixture's first LED.
    - Fills are a whole number of LEDs.

- **Test and Identify.** Test shows one moment over idle for 10 seconds, taking every condition as true.
    Identify sends `identify` and blinks the fixture white for 3 seconds.
- **Starting scenes** are given once per fixture and game; a cleared cell stays clear. Imported fixtures get
    none.
- **Channel claims.** The page refuses a fixture on a channel a binding drives. A fixture whose channel something
    else drives is shown as not driven, and is retried every 5 seconds.
- **Profiles.** Lighting is kept by the profile's id, so renaming a profile keeps it. The active profile is
    chosen on Setup → Settings, under Field Devices. Export and import carry one profile's fixtures and its scenes
    for the active game.

## Safety

- A `safety` input is wired normally closed: the circuit is closed, and the input reads 1, while things are
    safe. A broken wire reads as a stop.
- A device with safety channels sends `hb` every 200 ms with the state of each.
- If a device bound to a stop is silent for 1 second, disconnects, or reports a safety channel as 0, the FMS acts
    as if the stop was pressed and **latches a fault**. The fault stays until an operator clears it on the Devices
    page or Match play, and only clears if the device is back and reporting safe.
- A match cannot start while a device bound to a stop is offline or faulted, or while any device marked
    **required** is offline. The stop panel of the driver station app is the one exception, and only while the driver
    stations enable the robots (normal mode, driver stations in control): it leaves Galaxia then, its stop being the
    Driver Station's space bar, so neither its absence nor the fault of its leaving holds up a clock. Both count again as
    soon as Galaxia holds the robots. Stop boxes are always waited for, because they also stop what moves on the field.
- **A wireless device must never be the only E-stop path.** The driver station E-stops and the wired field stops
    are the primary stops. A wireless stop box is a convenience on top of them.

In detail:

- The heartbeat watchdog watches every approved, connected device that has a safety channel bound to a stop.
    Silence is counted from the last heartbeat, or from the moment the device connected; when a device falls silent,
    every stop bound to it faults, since none of them can be trusted.
- A safety channel that reads 0 latches a fault on its stop, which holds the stop after it reads 1 again. A plain
    digital input bound to a stop holds the stop while it is active and latches nothing.
- Faults are also latched on every stop of a device that disconnects (unless it is reconnecting because it was just
    approved), that connects again before its old connection was seen to go, or that is blocked.
- A fault is cleared on request only if the device is approved and connected, has sent a heartbeat within the last
    second (if it has a safety channel bound to a stop), and reports every stop bound to it as released; otherwise the
    request says why. Removing a stop binding drops its fault.
- A stop device that is pending, blocked or has never connected also keeps a match from starting, and so does an
    active field stop from a device. Each condition names the device and the stops bound to it.
- Without a PLC, a station's device stops are its only buttons. With a PLC, a station is stopped if either stops
    it, and either's field stop aborts the match. A device's A-stop button counts as a physical button for the team
    E-stop display: while it is pressed the display cannot release the A-stop, and letting go of it releases one
    made from the display too (see [architecture.md](architecture.md#match-state-machine-m3b)).

### Moving parts

An output that moves something (a motor, a gate, a solenoid, a servo) is not a lamp. The manifest marks it with
`"moving": true`, on a `digital`, `relay` or `pwm` output, and people can mark any such output on the Automation page
([automation.md](automation.md#moving-parts)).
Every command to a marked output passes one guard in the FMS, whoever sends it: a binding, the Lighting page, an
automation or a person's button.

A moving part is kept still:

- while an emergency stop, the field stop or a stop device's fault is active, and after an aborted match. **It stays
    still until a person presses "Let them move"** on the Field control or the Field electronics page, and even then a
    command that was in force has to be given anew;
- after each start of the FMS, until a person lets it move in the same way;
- outside a match, unless it is set to move at any time. A person holding its button may move it between matches;
- while the field is marked safe to enter;
- after its longest time without a break (`max_on_ms`, 10 seconds if nobody says otherwise), until it is let go of;
- during its rest between two movements (`min_off_ms`), and while a part it must never move together with is moving;
- while the A-stop of the station its device stands at is pressed (its place, or the manifest's `place`);
- when its device drops out. It does not start by itself when the device comes back.

What was asked for while the device was away, the field was marked safe or the A-stop was pressed is not done later: it
has to be asked anew. A person holding the button, or starting a match, asks anew. This holds for a servo too: it does
not travel because a stop is lifted.

After a start of the FMS or a change of the field profile, no `digital`, `relay` or `pwm` output is switched on until the
FMS has read which of them people marked as moving parts. This takes a moment. If it cannot be read, they stay off and
the Automation page says so.

The stops reach the guard from the arena's loop, in the same pass that handles the stop. They do not depend on the
automations.

On the wire:

| Where | Field | Meaning |
|-------|-------|---------|
| Manifest, output channel | `moving` | It moves something, **and the device obeys `ttl`**. Do not set it otherwise. |
| Manifest, output channel | `max_on_ms`, `min_off_ms` | Optional: what the maker allows. Also for an output that moves nothing, such as a horn. |
| Manifest, output channel | `offline` | `"keep"`: the device leaves the output as it is without the FMS (a servo). Otherwise it turns it off. |
| Command | `ttl` | Milliseconds after which the device turns the output off by itself unless it hears the command again. |
| Command | `since` | When this movement began, UTC milliseconds: the same in every repeat, another one when it is asked anew. |
| Status | `stopped` | `{"gate": 1794510000000}`: a movement (its `since`) the device ended by itself while the FMS goes on asking for it. |

- While a part moves, the FMS repeats its command every 250 ms with `"ttl":1000`. An FMS that stops, a sleeping PC, a
    lost Wi-Fi or a pulled cable therefore stops the motor within a second.
- It does not start again when the silence ends, however short it was: the device ignores repeats of a movement (`since`)
    that it ended by itself, and says so in its status (`stopped`), and the FMS then keeps the part still until it is asked
    anew. An FMS that was held up itself for a second does the same. A device whose program does not know `since` yet starts
    the part again if the silence was too short for the FMS to notice that the device was away.
- A command that moves something is never retained, and never sent to a device because it connects. A board must start
    with its moving outputs off.
- Turning a part off clears the output (an empty message).
- A part set to **hold** when it must stop (a servo, whose 0 is a position; only a `pwm` output can be) stays at its level, gets no `ttl` and no
    longest time, and is sent a command only when it changes.
- An output of the type `digital`, `relay` or `pwm` that people marked, on a device that does not say `moving` itself,
    is guarded by the FMS but has no timeout of its own: nothing would turn it off if the FMS went away. It therefore moves
    only while a person holds its button, never for a binding or an automation. The pages say so.
- A moving part is not tested by hand on the Devices page: it moves while its button is held (`HoldMoving`, repeated by
    the page; 0.7 seconds of silence stop it).

**A horn** or another output that moves nothing but must not stay on says `max_on_ms` and `min_off_ms`. The FMS keeps them
as well as the device: it turns the output off, and it goes on again only when it is asked anew. Such a command is not
retained, so that the horn does not sound again because its board restarted.

**Closing the FMS**, in its window or from the field app, first switches every output off, for the boards whose own
program would keep the last command. A crash, a sleeping PC or a lost Wi-Fi cannot do that: see the SDKs for what a board
does by itself.

**All outputs off** (`Manager.SetOutputsOff`) switches every output of every device off until it is lifted. Stops are
inputs and go on working.

## Field profiles

A field profile is a named physical setup, such as "tent" or "school gym". Bindings and lighting scenes are kept
per game and per profile; fixtures are kept per profile. The active profile is chosen in Settings. A new event
starts with one profile, `default`.

A profile's name is free text, unique; renaming a profile keeps its bindings, and the active profile cannot
be deleted. Binding sets are stored as the YAML the Bindings page exports.

## Restoring a backup

Devices, binding sets and lighting are part of the event database, so restoring a backup (Setup → Settings)
replaces them. The Devices, Bindings and Lighting pages show the restored event at once, and save to it. The FMS
does not need a restart.

- A device the backup has is what the backup says: approved, pending or blocked, with its token, name and notes.
    If it is connected and nothing about its rights changed, it stays connected. If its rights changed it is made
    to connect again, and it is refused if the backup blocks it or pins another token for it.
- A connected device the backup does not have is **pending again**, like a new device. Approve it on the
    Devices page. A device that is neither connected nor in the backup is forgotten.
- Counters go on counting from the last total the FMS heard, so nothing is scored twice.
- Stops stay as they are. A stop that is pressed stays pressed, and a latched fault stays latched, as long as
    the restored bindings still bind that channel to a stop. A fault whose stop the restored bindings do not have
    is cleared, and `device.fault_cleared` says so.
- A stop device that loses its approval in the restore faults every stop bound to it. Approve it, and clear the
    faults once it reports safe.
- The bindings and the lighting in force are the backup's, for the field profile and the game the restored event
    uses. Fixtures the backup does not have are switched off.

## Events

Devices publish on the event bus:

| Type | Data |
|------|------|
| `device.online`, `device.offline` | `id`, `transport` |
| `device.pending` | `id`, `name` |
| `device.manifest` | `id`, the manifest |
| `device.input` | `id`, `channel`, `value`, `conf`, `via` (the transport), `ts` if the device sent one |
| `device.output` | `id`, `channel`, the command |
| `device.fault`, `device.fault_cleared` | `id`, `binding`, `reason` |
| `device.refused` | `id`, `binding`, `reason`: an input the FMS would not apply |
| `device.checking` | `id`, `channel`: the field check saw the first half of an input's change |
| `device.checked` | `id`, `channel`, `ok`: a part was tried in the field check |
| `motion.stopped`, `motion.allowed` | Moving parts are kept still (`reason`), or may move again |
| `motion.limit` | A moving part reached its longest time |
| `outputs.off` | Every output was switched off, or let go again |

`device.pending` is published when an unknown device first connects, with its id as its name (the manifest
comes later), and when restoring a backup makes a connected device pending again. `device.input` is published for every input message, and for a heartbeat's channel only when its
value changes; `conf` is left out when the input had none. `device.output` is published for every command sent,
including clearing (a null command). `device.refused` also covers a malformed message, a manifest that is refused
and a field action that failed (`binding` is empty when no binding was involved); it is published at most once a
second for the same device, binding and reason.
