---
title: Python library reference
description: Every function of the Python library for field devices, with its arguments and defaults.
---

# Python library reference

All that the Python package `galaxia` has. To start, read [Python](python.md) first.

This page is made from the source by [tools/docs-sdk](https://github.com/Galaxia5987/galaxia-fms/blob/main/tools/docs-sdk/reference.py), from [device.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/python/src/galaxia/device.py), [channels.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/python/src/galaxia/channels.py), [gpio.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/python/src/galaxia/gpio.py). Do not change it by hand.

## The device

### `Device`

```python
galaxia.Device(device_id, name=None, fw="1.0.0", board=None)
```

`device_id` has 1 to 40 lowercase letters, digits and dashes, and is not `plc` or `inline`. `name` and `fw` are shown on the Devices page. Without `board` the library names the computer itself.

Values that the program may set, before it connects:

| Value | What |
|---|---|
| `kind` | What the device is, such as `"stack-light"`. See [the manifest](../devices.md#manifest). |
| `place` | Where it stands: `"R1"` to `"B3"`, `"red"`, `"blue"` or `"field"`. |
| `ota` | `True` only if your program installs updates itself. The `update` command then comes to `on_command`. |
| `on_reboot` | A function that is called when the FMS asks for a restart. Without one the program starts itself again. |

## Connecting

### `connect`

```python
dev.connect(host, token, port=1883, background=True)
```

Starts connecting to the FMS broker. Reconnection is automatic. With background=True (the default) a thread runs `loop()`; otherwise call `loop()` yourself at least every 10 ms.

### `run_forever`

```python
dev.run_forever()
```

Blocks forever (use it as the last line of a script that only reacts to callbacks).

### `loop`

```python
dev.loop()
```

Does the periodic work: debounce, scheduled outputs, animations, status, heartbeat. `connect()` runs it in a background thread unless you passed background=False.

### `wait_connected`

```python
dev.wait_connected(timeout=None)
```

Blocks until the device is connected (the SDK keeps retrying meanwhile). After `timeout` seconds it raises Refused if the FMS refused the last attempt (with the reason), and TimeoutError otherwise.

### `disconnect`

```python
dev.disconnect()
```

Says goodbye to the FMS (status offline) and stops.

## Inputs

These send something to the FMS. Make every channel before you connect.

### `counter`

```python
dev.counter(channel_id, name=None)
```

A total that only goes up, such as balls through a goal. You call `increment`. `name` is shown where the FMS lists the channel.

### `digital`

```python
dev.digital(channel_id, name=None, debounce_ms=0, invert=False)
```

On or off. You call `set`. With `debounce_ms` a change is sent once it has held that long. `invert` turns on into off.

### `analog`

```python
dev.analog(
    channel_id,
    name=None,
    unit=None,
    min=None,
    max=None,
    deadband=0.0,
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
dev.safety_stop(channel_id, name=None, recover_ms=50)
```

A stop circuit that is closed while all is well. You call `set`. Closed again counts after `recover_ms`. For a button on a pin take `gpio.safety_input`.

## Outputs

The FMS switches these. Make every channel before you connect. Give a function that is called with each change. Where a channel has a pin, the library drives it, and needs no function.

### `digital_out`

```python
dev.digital_out(channel_id, name=None, on_change=None)
```

On or off. `on_change(on)` is called with `True` or `False`.

### `relay`

```python
dev.relay(channel_id, name=None, on_change=None)
```

The same as `digital_out`. The FMS shows it as a relay.

### `pwm`

```python
dev.pwm(channel_id, name=None, on_change=None, unit=None, min=None, max=None)
```

A level from 0 to 1, such as a brightness. `on_change(level)` is called with it.

### `led_strip`

```python
dev.led_strip(channel_id, pixels, name=None, on_frame=None, limit=1.0)
```

A light strip of `pixels` lights. The library draws every pattern. `on_frame(frame)` is called with a list of `(r, g, b)` each time the picture changes: send it to the strip. `limit` caps the brightness, from 0 to 1.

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

The longest time the output may be on (0: no limit), after which the FMS has to switch it off before it goes on again, and the shortest rest in between.

### `only_while`

```python
dev.only_while(channel_id, allowed)
```

The output is on only while `allowed()` returns True, whatever the FMS says. It is asked before switching on and every 10 ms while on, on the SDK's threads: keep it short. Once it was held back, the output waits for a new command.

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

The FMS clock in UTC milliseconds, from field/clock; the system clock until the first message.

### `clock_synced`

```python
dev.clock_synced
```

`True` once the clock of the FMS is known.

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

True once the FMS has accepted this device's output and command subscriptions, which it does for an approved device.

### `fms_heard`

```python
dev.fms_heard
```

True while the FMS is really heard, and not only the connection still open.

### `refusal`

```python
dev.refusal
```

The Refused error from the last connection attempt, or None if it was accepted.

## Functions of yours that are called

Keep them short: the connection waits for them.

### `on_connect`

```python
dev.on_connect(callback)
```

`callback()` each time the device (re)connects to the FMS.

### `on_field_state`

```python
dev.on_field_state(callback)
```

`callback(state: FieldState)` on every field/state message.

### `on_field_message`

```python
dev.on_field_message(callback)
```

`callback(name, payload)` for every message under field/ (name is "clock", "state" and so on).

### `on_command`

```python
dev.on_command(callback)
```

`callback(command: dict)` for cmd messages the SDK does not handle itself (it handles identify and reboot). An update command comes here too, if `ota` is set.

### `on_identify`

```python
dev.on_identify(callback)
```

`callback()` when someone presses Identify. LED strips also flash white for five seconds.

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

Flashes the LED strips for five seconds and calls the on_identify callbacks.

## What a channel can do

The functions above give back a channel. Keep it in a variable and use these.

### `counter.increment`

```python
counter.increment(n=1, conf=None, ts=None)
```

Adds `n`, 1 if you give none, and sends the new total. It cannot go down. `conf` is how sure a vision program is, from 0 to 1. `ts` is when it happened, in milliseconds on the clock of the FMS.

### `digital.set`

```python
digital.set(value, conf=None, ts=None)
```

Sends on or off if it changed. `conf` is how sure a vision program is, from 0 to 1. `ts` is when it happened, in milliseconds on the clock of the FMS.

### `analog.set`

```python
analog.set(value, conf=None, ts=None)
```

Sends the number if it changed enough. `conf` is how sure a vision program is, from 0 to 1. `ts` is when it happened, in milliseconds on the clock of the FMS.

### `encoder.set`

```python
encoder.set(value, conf=None, ts=None)
```

Sends the position if it changed. `conf` is how sure a vision program is, from 0 to 1. `ts` is when it happened, in milliseconds on the clock of the FMS.

### `text.set`

```python
text.set(text, conf=None, ts=None)
```

Sends the text, also when it is the same as before. `conf` is how sure a vision program is, from 0 to 1. `ts` is when it happened, in milliseconds on the clock of the FMS.

### `safety_stop.set`

```python
safety_stop.set(safe)
```

`True` while the stop circuit is closed, so while all is well. A stop goes out at once.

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

## Errors

### `Refused`

```python
galaxia.Refused
```

The FMS refused the connection. `code` is the MQTT 3.1.1 return code: 2 (the id is invalid or reserved), 4 (wrong token) or 5 (blocked). The SDK keeps trying, every 30 seconds at most, so a device that is approved again or given its token recovers by itself.

## The pins of a Raspberry Pi

These are in `galaxia.gpio` and need gpiozero. Pins are BCM numbers. Each gives back the channel.

### `gpio.digital_input`

```python
gpio.digital_input(
    device,
    channel_id,
    pin,
    name=None,
    pull_up=True,
    debounce_ms=20,
    invert=False)
```

A button or switch: 1 while pressed (pin pulled to ground when pull_up is True, to 3.3 V otherwise).

### `gpio.counter_input`

```python
gpio.counter_input(
    device,
    channel_id,
    pin,
    name=None,
    pull_up=True,
    edge="pressed",
    bounce_ms=None)
```

Counts on a pin. `edge` is `"pressed"`, `"released"` or `"both"`. A beam break that pulls the pin to ground counts as pressed. `bounce_ms` is for switches that bounce.

### `gpio.safety_input`

```python
gpio.safety_input(
    device,
    channel_id,
    pin,
    name=None,
    pull_up=True,
    recover_ms=50,
    open_pin=None)
```

A stop button with a normally closed contact between the pin and ground. Closed is safe. Open, so pressed or a cut wire, is a stop. A second, normally open contact goes between `open_pin` and ground: both closed at once is a stop too.

### `gpio.digital_output`

```python
gpio.digital_output(device, channel_id, pin, name=None, active_high=True, relay=False)
```

A light, relay or buzzer on a pin. Many relay boards switch on with a low pin: pass active_high=False.

### `gpio.pwm_output`

```python
gpio.pwm_output(device, channel_id, pin, name=None, frequency=1000, active_high=True)
```

A PWM output, level 0 to 1.

## Drawing a light strip yourself

### `galaxia.render`

```python
galaxia.render(command, pixels, t, limit=1.0)
```

The colours of `pixels` LEDs for an led_strip command at field time `t` (UTC milliseconds): a list of (r, g, b) tuples. `limit` is this SDK's own brightness cap (1 means none); it multiplies `br`.
