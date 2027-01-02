---
title: Pico W library reference
description: Every function of the MicroPython library for field devices, with its arguments and defaults.
---

# Pico W library reference

All that the MicroPython module `galaxia` has. To start, read [Pico W](micropython.md) first.

This page is made from the source by [tools/docs-sdk](https://github.com/Galaxia5987/galaxia-fms/blob/main/tools/docs-sdk/reference.py), from [galaxia.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/micropython/galaxia.py). Do not change it by hand.

## The device

### `Device`

```python
galaxia.Device(device_id, name=None, fw="1.0.0", board=None)
```

`device_id` has 1 to 40 lowercase letters, digits and dashes, and is not `plc` or `inline`. `name` and `fw` are shown on the Devices page. Without `board` MicroPython names the board.

Values that the program may set, before it connects:

| Value | What |
|---|---|
| `kind` | What the device is, such as `"stack-light"`. See [the manifest](../devices.md#manifest). |
| `place` | Where it stands: `"R1"` to `"B3"`, `"red"`, `"blue"` or `"field"`. |
| `ota` | `True` only if your program installs updates itself. The `update` command then comes to `on_command`. |
| `on_reboot` | A function that is called when the FMS asks for a restart. Without one the board restarts. |

## Connecting

### `wifi`

```python
dev.wifi(ssid, password)
```

The Wi-Fi to join. The Pico W joins 2.4 GHz networks only.

### `connect`

```python
dev.connect(host, token, port=1883)
```

Remembers where the FMS is. The connection itself is made by `run()` (or `start()`).

### `start`

```python
await dev.start(ticker=True)
```

Starts the SDK's tasks in a running asyncio program.

### `run`

```python
dev.run(loop=None, interval_ms=5)
```

Connects and runs forever, calling `loop()` (if given) every interval_ms.

## Inputs

These send something to the FMS. Make every channel before you connect.

### `counter`

```python
dev.counter(channel_id, name=None)
```

A total that only goes up, such as balls through a goal. You call `increment`. `name` is shown where the FMS lists the channel.

### `counter_pin`

```python
dev.counter_pin(channel_id, pin, name=None, pull="up", edge="falling", debounce_ms=2)
```

Counts on a pin, also while the network is busy. `edge` is `"falling"`, `"rising"` or `"both"`, `pull` is `"up"`, `"down"` or `None`. Two counts closer than `debounce_ms` are one.

### `digital`

```python
dev.digital(channel_id, name=None, debounce_ms=0, invert=False)
```

On or off. You call `set`. With `debounce_ms` a change is sent once it has held that long. `invert` turns on into off.

### `digital_pin`

```python
dev.digital_pin(channel_id, pin, name=None, pull="up", invert=True, debounce_ms=20)
```

A button or switch read by the SDK. With the default pull-up and invert, pressed (pin to ground) is 1.

### `analog`

```python
dev.analog(
    channel_id,
    name=None,
    unit=None,
    min=None,
    max=None,
    deadband=0,
    min_interval_ms=100)
```

A number, such as a weight. You call `set`. A change of `deadband` or less is not sent, and at most one value goes out in `min_interval_ms`. `unit`, `min` and `max` are only shown. Scale the number in the FMS, not here.

### `encoder`

```python
dev.encoder(channel_id, name=None, min_interval_ms=50)
```

A position that can go below zero. You call `set` with a whole number.

### `text`

```python
dev.text(channel_id, name=None)
```

A text, such as the number of a tag. You call `set`.

### `safety_stop`

```python
dev.safety_stop(
    channel_id,
    pin=None,
    name=None,
    pull="up",
    invert=False,
    recover_ms=50,
    open_pin=None)
```

A normally-closed stop circuit. With a pin, wire the contact between the pin and ground: closed reads safe (1), open (pressed, or a broken wire) reads stop (0). Without a pin, call `set(safe)` yourself. For a button with a second, normally-open contact, wire that one between open_pin and ground: both closed (a contact that is stuck, or wires that touch) is a stop too.

## Outputs

The FMS switches these. Make every channel before you connect. Give a function that is called with each change. Where a channel has a pin, the library drives it, and needs no function.

### `digital_out`

```python
dev.digital_out(channel_id, pin=None, name=None, on_change=None, active_low=False)
```

On or off. With a `pin` the library drives it. `active_low` is for a part that is on when the pin is low, as most relay boards are. `on_change(on)` is called with `True` or `False`.

### `relay`

```python
dev.relay(channel_id, pin=None, name=None, on_change=None, active_low=False)
```

The same as `digital_out`. The FMS shows it as a relay.

### `pwm`

```python
dev.pwm(
    channel_id,
    pin=None,
    name=None,
    on_change=None,
    freq=1000,
    unit=None,
    min=None,
    max=None)
```

A level from 0 to 1, such as a brightness, on a `pin` with the frequency `freq`. `on_change(level)` is called with it. `unit`, `min` and `max` are only shown.

### `led_strip`

```python
dev.led_strip(channel_id, pin, pixels, name=None, limit=1.0, on_frame=None)
```

A WS2812 (NeoPixel) strip on `pin`. limit caps the brightness (0 to 1), for example on USB power.

### `display`

```python
dev.display(channel_id, name=None, on_change=None)
```

A text or a number to show. `on_change(text, number)`: `number` is `None` when it is a text.

### `sound`

```python
dev.sound(channel_id, name=None, on_play=None)
```

`on_play(name)` is called once for each sound, such as `"buzzer"`.

## What an output may do

Each output goes off by itself when the FMS is gone. These functions change that for one channel, named by its id. See [Without the FMS](index.md#without-the-fms).

### `moving`

```python
dev.moving(channel_id)
```

The output moves something (a motor, a solenoid). It goes off as soon as the connection is lost, and when the FMS stops repeating its command.

### `holds_place`

```python
dev.holds_place(channel_id)
```

A moving part on a pwm output that goes to a position and stays there, such as a servo. Without the FMS it does not move. A relay has no position, so it cannot hold one: a motor would run on with nobody to stop it.

### `on_limits`

```python
dev.on_limits(channel_id, max_on_ms=0, min_off_ms=0)
```

The longest time the output may be on (0: no limit; at most a day), after which the FMS has to switch it off before it goes on again, and the shortest rest in between.

### `only_while`

```python
dev.only_while(channel_id, allowed)
```

The output is on only while `allowed()` returns True, whatever the FMS says. It is asked before switching on and every few ms while on, also from a timer: keep it short, such as reading a pin. Once it was held back, the output waits for a new command.

### `keep_when_offline`

```python
dev.keep_when_offline(channel_id)
```

A lamp keeps its last command without the FMS, instead of going off. A moving part or one with a longest time on is refused with a `ValueError`.

## The match and the clock

### `field_state`

```python
dev.field_state
```

The last [state of the field](#the-state-of-the-field), or `None` before the first.

### `phase_remaining`

```python
dev.phase_remaining()
```

Seconds left in this phase, counted down between two messages of the FMS. `None` before the first.

### `field_time_ms`

```python
dev.field_time_ms()
```

The FMS clock in UTC milliseconds, or None until the first field/clock message.

## The state of the connection

Without brackets: these are values.

### `connected`

```python
dev.connected
```

`True` while there is a connection to the FMS.

### `approved`

```python
dev.approved
```

`True` while the device is connected and somebody has approved it.

### `fms_heard`

```python
dev.fms_heard
```

True while the FMS is really heard, and not only the connection still open.

| Value | What |
|---|---|
| `refusal` | Why the FMS last refused the device: 2 the id is not allowed, 4 wrong token, 5 blocked. `None` if it never did. |

## Functions of yours that are called

Keep them short: the connection waits for them.

### `on_field_state`

```python
dev.on_field_state(callback)
```

Your function is called with each new [state of the field](#the-state-of-the-field).

### `on_command`

```python
dev.on_command(callback)
```

Your function is called with each command that the library does not handle itself.

### `on_identify`

```python
dev.on_identify(callback)
```

Your function is called when somebody presses **Identify**. Strips and the board's light flash anyway.

## What the FMS is told

### `job`

```python
dev.job(channel_id, job)
```

What a channel is for, such as "count" or "lamp" ([all of them](../devices.md#field-electronics)).

### `battery`

```python
dev.battery(percent)
```

The battery's charge, 0 to 100, for the Devices page. None: no battery.

### `update_status`

```python
dev.update_status(text)
```

How an update is going, such as "37%" or "failed: no space". Sent at once; None when there is none.

### `identify`

```python
dev.identify()
```

Flashes the strips and the light on the board for five seconds, as **Identify** does.

## What a channel can do

The functions above give back a channel. Keep it in a variable and use these.

### `counter.increment`

```python
counter.increment(n=1, conf=None)
```

Adds `n`, 1 if you give none, and sends the new total. It cannot go down. `conf` is how sure a vision program is, from 0 to 1.

### `digital.set`

```python
digital.set(value, conf=None)
```

Sends on or off if it changed. `conf` is how sure a vision program is, from 0 to 1.

### `analog.set`

```python
analog.set(value, conf=None)
```

Sends the number if it changed enough. `conf` is how sure a vision program is, from 0 to 1.

### `encoder.set`

```python
encoder.set(value, conf=None)
```

Sends the position if it changed. `conf` is how sure a vision program is, from 0 to 1.

### `text.set`

```python
text.set(text, conf=None)
```

Sends the text, also when it is the same as before. `conf` is how sure a vision program is, from 0 to 1.

### `safety_stop.set`

```python
safety_stop.set(safe)
```

`True` while the stop circuit is closed, so while all is well. A stop goes out at once. Only for a channel without a pin.

### `led_strip.when_offline`

```python
led_strip.when_offline(look)
```

What the strip shows while there is no FMS, also before the first connection: a command as the FMS sends them, such as `{"p":"blink","c":["#ff6e00"],"ms":2000,"br":0.4}`. Without one it is dark.

## Values of a channel

| Value | What |
|---|---|
| `value` | The last value: what an input sent, or what an output shows. A display has `text` and `number` instead, a light strip `frame`. |
| `total` | A counter's total since the program started. |
| `safe` | `True` while a stop circuit reads safe. |
| `job` | What the channel is for. Set it with `dev.job(...)`. |

## The state of the field

`dev.field_state` and the callback of `on_field_state` give this.

| Value | What |
|---|---|
| `state` | `"idle"`, `"countdown"`, `"running"`, `"post"` or `"timeout"`. |
| `phase` | The id of the phase in the game's file, such as `"auto"`. |
| `phase_remaining` | Seconds left in the phase when the message came. |
| `match_remaining` | Seconds left in the match when the message came. |
| `scores` | The points of each alliance, such as `{"red": 41, "blue": 38}`. |
| `t0` | While counting down: when the match starts, in milliseconds on the clock of the FMS. |
| `beats` | While counting down: when each beat falls, in milliseconds from `t0`. The last is 0. |
| `raw` | The whole message as it came. |

## Drawing a light strip yourself

### `galaxia.render`

```python
galaxia.render(command, pixels, t, limit=1.0)
```

The colours of `pixels` LEDs for an led_strip command at field time `t` (milliseconds): (r, g, b) tuples. `limit` is this device's own brightness cap; it multiplies `br`.
