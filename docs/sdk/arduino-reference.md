---
title: ESP32 library reference
description: Every function of the Arduino library for field devices, with its arguments and defaults.
---

# ESP32 library reference

All that the Arduino library `Galaxia` has. To start, read [ESP32](arduino.md) first.

This page is made from the source by [tools/docs-sdk](https://github.com/Galaxia5987/galaxia-fms/blob/main/tools/docs-sdk/reference.py), from [Galaxia.h](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/arduino/src/Galaxia.h). Do not change it by hand.

## The device

### `GalaxiaDevice`

```cpp
GalaxiaDevice(
    const char* id,
    const char* name = nullptr,
    const char* firmware = "1.0.0");
```

`id` has 1 to 40 lowercase letters, digits and dashes, and is not `plc` or `inline`. `name` and `firmware` are shown on the Devices page.

## Connecting

Choose one way: Wi-Fi, Ethernet or USB. Then call `connect`.

### `wifi`

```cpp
void wifi(const char* ssid, const char* password);
```

Joins a Wi-Fi with the board's own radio. The original ESP32 joins 2.4 GHz networks only.

### `ethernet`

```cpp
void ethernet(Client& client, IPAddress (*localIp)() = nullptr);
```

Uses a network that the sketch has set up, such as a W5500 or the board's own Ethernet. `localIp` tells the FMS the board's address.

### `usb`

```cpp
void usb(Stream& port, bool read = true);
```

Uses the USB cable to the computer of the FMS, and no network. With `read` false the sketch reads the port itself and gives each line to `usbLine`.

### `usbLine`

```cpp
void usbLine(const char* line, size_t length);
```

One line that came from the FMS, when the sketch reads the port itself.

### `connect`

```cpp
void connect(const char* host, const char* token, uint16_t port = 1883);
void connect();
```

Where the FMS is, and the device's token. Call it once, in `setup()`. `loop()` then makes the connection. After `usb` it needs nothing.

### `server`

```cpp
void server(const char* host, uint16_t port = 1883);
```

Goes to another address at the next attempt.

### `loop`

```cpp
void loop();
```

Call it in every pass of `loop()`. Do not use `delay()` in the sketch: everything waits for it.

### `disconnect`

```cpp
void disconnect();
```

Tells the FMS that the device leaves, and closes the connection.

## Inputs

These send something to the FMS. Make every channel before `connect`. `name` is shown where the FMS lists the channel.

### `counter`

```cpp
Counter counter(const char* id, const char* name = nullptr);
```

A total that only goes up. You call `increment`.

### `counterPin`

```cpp
Counter counterPin(
    const char* id,
    int pin,
    uint8_t mode = INPUT_PULLUP,
    int edge = FALLING,
    uint32_t debounceUs = 2000,
    const char* name = nullptr);
```

Counts on a pin by itself, also while the network is busy. `edge` is `FALLING`, `RISING` or `CHANGE`. Two counts closer than `debounceUs` microseconds are one.

### `digital`

```cpp
Digital digital(const char* id, const char* name = nullptr);
```

On or off. You call `set`.

### `digitalPin`

```cpp
Digital digitalPin(
    const char* id,
    int pin,
    uint8_t mode = INPUT_PULLUP,
    bool invert = true,
    uint16_t debounceMs = 20,
    const char* name = nullptr);
```

Reads a pin by itself. As it stands, a button between the pin and ground is on while it is pressed. A change is sent once it has held for `debounceMs`.

### `analog`

```cpp
Analog analog(const char* id, const char* name = nullptr);
```

A number, such as a weight. You call `set`. Scale it in the FMS, not in the sketch.

### `encoder`

```cpp
Encoder encoder(const char* id, const char* name = nullptr);
```

A position that can go below zero. You call `set`.

### `text`

```cpp
Text text(const char* id, const char* name = nullptr);
```

A text, such as the number of a tag. You call `set`.

### `safetyStop`

```cpp
SafetyStop safetyStop(
    const char* id,
    int pin = -1,
    uint8_t mode = INPUT_PULLUP,
    const char* name = nullptr);
```

A stop circuit between the pin and ground that is closed while all is well. Open, so pressed or a cut wire, is a stop. The device then tells the FMS five times a second that it is there. With `pin` -1 you call `set`.

## Outputs

The FMS switches these. Make every channel before `connect`. Most come in two kinds: one drives a pin, the other calls a function of yours.

### `digitalOut`

```cpp
DigitalOut digitalOut(
    const char* id,
    int pin,
    bool activeLow = false,
    const char* name = nullptr);
DigitalOut digitalOut(
    const char* id,
    DigitalHandler onChange,
    const char* name = nullptr);
```

On or off. `activeLow` is for a part that is on when the pin is low.

### `relay`

```cpp
DigitalOut relay(
    const char* id,
    int pin,
    bool activeLow = false,
    const char* name = nullptr);
DigitalOut relay(const char* id, DigitalHandler onChange, const char* name = nullptr);
```

The same as `digitalOut`. The FMS shows it as a relay. Most relay boards need `activeLow`.

### `pwm`

```cpp
Pwm pwm(const char* id, int pin, uint32_t frequency = 5000, const char* name = nullptr);
Pwm pwm(const char* id, PwmHandler onChange, const char* name = nullptr);
```

A level from 0 to 1, such as a brightness, in 1024 steps on a pin.

### `ledStrip`

```cpp
LedStrip ledStrip(
    const char* id,
    int pin,
    uint16_t pixels,
    neoPixelType type = NEO_GRB + NEO_KHZ800,
    const char* name = nullptr);
```

A WS2812 light strip. The library draws every pattern. `type` is that of Adafruit NeoPixel.

### `display`

```cpp
Display display(
    const char* id,
    TextHandler onText = nullptr,
    const char* name = nullptr);
```

A text or a number to show. Give a function, or ask `changed()` in `loop()`.

### `sound`

```cpp
Sound sound(const char* id, TextHandler onPlay, const char* name = nullptr);
```

Your function is called once for each sound, with its name, such as `buzzer`.

## What an output may do

Each output goes off by itself when the FMS is gone. These functions change that for one channel, named by its id. See [Without the FMS](index.md#without-the-fms). Call them before `connect`. A timer on the board keeps them every 10 ms, also when the sketch hangs.

### `moving`

```cpp
void moving(const char* channel);
```

The output moves something. It goes off at once when the connection is lost, goes off when the FMS stops repeating its command, and never moves by itself after a start.

### `holdsPlace`

```cpp
void holdsPlace(const char* channel);
```

A moving part that is told a position, such as a servo on a `pwm` output. Without the FMS it stays where it is.

### `onLimits`

```cpp
void onLimits(const char* channel, uint32_t maxOnMs, uint32_t minOffMs = 0);
```

The longest time on, and the shortest rest after it. When the time is up the output stays off until the FMS has switched it off once. For a horn, or a solenoid that burns.

### `onlyWhile`

```cpp
void onlyWhile(const char* channel, std::function<bool()> allowed);
```

The output is on only while your function returns true, such as "the gate is not fully open". A timer calls it too, so only read pins or variables in it. For `digitalOut` and `relay`.

### `keepWhenOffline`

```cpp
void keepWhenOffline(const char* channel);
```

A lamp that keeps its last command without the FMS. Not for a moving part or one with a longest time on.

## The match and the clock

### `field`

```cpp
const FieldState& field();
```

The last [state of the field](#the-state-of-the-field).

### `onFieldState`

```cpp
void onFieldState(FieldStateHandler handler);
```

Your function is called with each new state of the field.

### `fieldTimeMs`

```cpp
int64_t fieldTimeMs();
```

The clock of the FMS in UTC milliseconds, or 0 before it is known.

### `clockSynced`

```cpp
bool clockSynced();
```

True once the clock of the FMS is known.

## The state of the connection

### `connected`

```cpp
bool connected();
```

True while there is a connection to the FMS.

### `approved`

```cpp
bool approved();
```

True while the device is connected and somebody has approved it.

### `fmsHeard`

```cpp
bool fmsHeard();
```

True while the FMS is really heard, and not only the connection still open.

### `refusal`

```cpp
int refusal();
```

Why the FMS refused the last attempt: 2 the id is not allowed, 4 wrong token, 5 blocked, or 0. The device tries again every 30 seconds.

### `serverHost`

```cpp
const char* serverHost();
```

The address that it connects to.

### `identifying`

```cpp
bool identifying();
```

True during the five seconds after somebody pressed **Identify**.

## Functions of yours that are called

They run inside `loop()`. Keep them short. Each has room for one function.

### `onCommand`

```cpp
void onCommand(CommandHandler handler);
```

Your function gets each command that the library does not handle itself.

### `onIdentify`

```cpp
void onIdentify(EventHandler handler);
```

Your function is called when somebody presses **Identify**. Strips and the board's light flash anyway.

### `onReboot`

```cpp
void onReboot(EventHandler handler);
```

Your function is called instead of the restart that the FMS asks for.

## What the FMS is told

All of it may be left out.

### `kind`

```cpp
void kind(const char* kind);
```

What the device is, such as `goal-counter`. See [the manifest](../devices.md#manifest).

### `place`

```cpp
void place(const char* place);
```

Where it stands: `R1` to `B3`, `red`, `blue` or `field`.

### `job`

```cpp
void job(const char* channel, const char* job);
```

What a channel is for, such as `count`. The FMS offers it first. See [the jobs](../devices.md#field-electronics).

### `battery`

```cpp
void battery(int percent);
```

What is left of a battery, 0 to 100. -1: there is none.

### `updateStatus`

```cpp
void updateStatus(const char* text);
```

How an update is going, such as `37%`.

### `ota`

```cpp
void ota(bool can);
```

True only if the sketch installs updates itself. The `update` command then comes to `onCommand`.

### `setBoard`

```cpp
void setBoard(const char* board);
```

The name of the board on the Devices page.

### `setFirmware`

```cpp
void setFirmware(const char* firmware);
```

The version on the Devices page.

## For trying a board

### `identifyPin`

```cpp
void identifyPin(int pin);
```

The light that blinks for **Identify**. -1: none.

### `logTo`

```cpp
void logTo(Print* out);
```

Where the library writes what it does. `&Serial` if you say nothing, `nullptr` for nowhere.

### `tryOutput`

```cpp
bool tryOutput(const char* channel, JsonObjectConst command);
```

Gives an output a command as the FMS would, for a test without the FMS. False if there is no such output.

### `endTry`

```cpp
void endTry(const char* channel);
```

Ends such a test. The output goes back to what the FMS wants, or off.

### `values`

```cpp
void values(JsonObject out);
```

Writes into `out` what every channel reads or shows now.

## What a channel can do

The functions above give back a channel. Keep it in a variable and use these. `Sound` has none.

### `Counter.increment`

```cpp
void increment(uint32_t n = 1);
```

Adds `n` and sends the new total.

### `Counter.total`

```cpp
uint32_t total();
```

The total since the board started.

### `Digital.set`

```cpp
void set(bool value);
```

Sends on or off if it changed.

### `Digital.value`

```cpp
int value();
```

0 or 1, or -1 before the first reading.

### `SafetyStop.set`

```cpp
void set(bool safe);
```

True while the stop circuit is closed, so while all is well. Only for a channel without a pin.

### `SafetyStop.safe`

```cpp
bool safe();
```

True while it reads safe.

### `SafetyStop.alsoOpen`

```cpp
SafetyStop& alsoOpen(int pin);
```

The pin of the button's second, normally open contact. Both contacts closed at once, as with a crushed cable, is a stop too.

### `Analog.set`

```cpp
void set(double value);
```

Sends the number if it changed enough.

### `Analog.value`

```cpp
double value();
```

The last number that was sent.

### `Analog.deadband`

```cpp
Analog& deadband(double amount);
```

A change of this much or less is not sent. 0 if you say nothing.

### `Analog.minInterval`

```cpp
Analog& minInterval(uint32_t ms);
```

At most one value in this many milliseconds. 100 if you say nothing.

### `Analog.unit`

```cpp
Analog& unit(const char* unit);
```

The unit that the FMS shows, such as `kg`.

### `Analog.range`

```cpp
Analog& range(double min, double max);
```

The smallest and the largest value that the FMS shows.

### `Encoder.set`

```cpp
void set(int32_t position);
```

Sends the position if it changed, at most every 50 ms.

### `Encoder.value`

```cpp
int32_t value();
```

The last position that was sent.

### `Text.set`

```cpp
void set(const char* text);
```

Sends the text, also when it is the same as before.

### `DigitalOut.on`

```cpp
bool on();
```

True while it is on.

### `Pwm.level`

```cpp
float level();
```

The level now, from 0 to 1.

### `Pwm.unit`

```cpp
Pwm& unit(const char* unit);
```

The unit that the FMS shows.

### `Pwm.range`

```cpp
Pwm& range(double min, double max);
```

The smallest and the largest value that the FMS shows.

### `LedStrip.limit`

```cpp
LedStrip& limit(double fraction);
```

Caps the brightness, from 0 to 1, for a small power supply.

### `LedStrip.whenOffline`

```cpp
LedStrip& whenOffline(const galaxia::StripCommand& look);
```

What the strip shows without the FMS, also before the first connection. Choose something that nobody takes for "all is well".

### `LedStrip.pixels`

```cpp
Adafruit_NeoPixel* pixels();
```

The Adafruit NeoPixel object behind the strip.

### `Display.text`

```cpp
const char* text();
```

What to show, also for a number.

### `Display.number`

```cpp
double number();
```

The number, if it is one.

### `Display.isNumber`

```cpp
bool isNumber();
```

True if the FMS sent a number.

### `Display.changed`

```cpp
bool changed();
```

True once after each change.

## The state of the field

`dev.field()` and the callback of `onFieldState` give this.

| Value | Type | What |
|---|---|---|
| `valid` | `bool` | True once the first message came. |
| `state` | text | `idle`, `countdown`, `running`, `post` or `timeout`. |
| `phase` | text | The id of the phase in the game's file, such as `auto`. |
| `phaseRemaining` | `float` | Seconds left in the phase when the message came, or `NAN`. |
| `matchRemaining` | `float` | Seconds left in the match when the message came, or `NAN`. |
| `t0` | `int64_t` | While counting down: when the match starts, on the clock of `fieldTimeMs()`. |

### `FieldState.running`

```cpp
bool running();
```

True while a match runs.

### `FieldState.phaseRemainingNow`

```cpp
float phaseRemainingNow();
```

Seconds left in the phase, counted down between two messages.

### `FieldState.score`

```cpp
float score(const char* alliance);
```

The points of `"red"` or `"blue"`, or `NAN`.

## Limits

Change one with `build_flags = -DNAME=value` in `platformio.ini`.

| Name | Default | What |
|---|---|---|
| `GALAXIA_MAX_CHANNELS` | 24 | Channels of one device |
| `GALAXIA_MQTT_BUFFER` | 2048 | Bytes of the longest message, such as the manifest |
| `GALAXIA_QUEUE` | 8 | Commands for later that wait at one output |
| `GALAXIA_TEXT_MAX` | 64 | Bytes of a text or a tag, one of them for its end |
| `GALAXIA_MAX_SEGMENTS` | 16 | Parts of a light strip that can look different |
