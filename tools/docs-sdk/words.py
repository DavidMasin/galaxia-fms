"""What the source of the libraries does not say about a function, for reference.py, and the order of the pages.

Write here only what the source cannot say in its own comment. Short sentences: many readers do not read English daily.
"""

# Public by name, but not for a program that uses the library.
INTERNAL = ("manifest", "tick", "handle", "apply", "channels", "uptime_ms")
CHANNEL_INTERNAL = INTERNAL + ("identify", "value", "total", "safe")

IN = "These send something to the FMS. Make every channel before you connect."
OUT = ("The FMS switches these. Make every channel before you connect. Give a function that is called with each "
       "change. Where a channel has a pin, the library drives it, and needs no function.")
SAFE = ("Each output goes off by itself when the FMS is gone. These functions change that for one channel, named by its id. "
        "See [Without the FMS](index.md#without-the-fms).")

GROUPS = (
    ("Connecting", "", ("wifi", "connect", "start", "run", "run_forever", "loop", "wait_connected", "disconnect")),
    ("Inputs", IN, ("counter", "counter_pin", "digital", "digital_pin", "analog", "encoder", "text", "safety_stop")),
    ("Outputs", OUT, ("digital_out", "relay", "pwm", "led_strip", "display", "sound")),
    ("What an output may do", SAFE,
     ("moving", "holds_place", "on_limits", "only_while", "keep_when_offline")),
    ("The match and the clock", "", ("field_state", "phase_remaining", "field_time_ms", "clock_synced")),
    ("The state of the connection", "Without brackets: these are values.",
     ("connected", "approved", "fms_heard", "refusal")),
    ("Functions of yours that are called", "Keep them short: the connection waits for them.",
     ("on_connect", "on_field_state", "on_field_message", "on_command", "on_identify")),
    ("What the FMS is told", "", ("job", "battery", "update_status", "identify")),
)

CHANNELS = (("Counter", "counter"), ("Digital", "digital"), ("Analog", "analog"), ("Encoder", "encoder"),
            ("Text", "text"), ("SafetyStop", "safety_stop"), ("LedStrip", "led_strip"))
CHANNEL_VALUES = ("value", "total", "safe", "job")
FIELD_STATE = ("state", "phase", "phase_remaining", "match_remaining", "scores", "t0", "beats", "raw")

NAME = "`name` is shown where the FMS lists the channel."
CONF = "`conf` is how sure a vision program is, from 0 to 1."
TS = " `ts` is when it happened, in milliseconds on the clock of the FMS."

_both = {
    "kind": "What the device is, such as `\"stack-light\"`. See [the manifest](../devices.md#manifest).",
    "place": "Where it stands: `\"R1\"` to `\"B3\"`, `\"red\"`, `\"blue\"` or `\"field\"`.",
    "ota": "`True` only if your program installs updates itself. The `update` command then comes to `on_command`.",
    "counter": "A total that only goes up, such as balls through a goal. You call `increment`. " + NAME,
    "digital": "On or off. You call `set`. With `debounce_ms` a change is sent once it has held that long. `invert` turns "
               "on into off.",
    "analog": "A number, such as a weight. You call `set`. A change of `deadband` or less is not sent, and at most one "
              "value goes out in `min_interval_ms`. `unit`, `min` and `max` are only shown. Scale the number in the FMS, "
              "not here.",
    "encoder": "A position that can go below zero. You call `set` with a whole number.",
    "text": "A text, such as the number of a tag. You call `set`.",
    "digital_out": "On or off. `on_change(on)` is called with `True` or `False`.",
    "relay": "The same as `digital_out`. The FMS shows it as a relay.",
    "pwm": "A level from 0 to 1, such as a brightness. `on_change(level)` is called with it.",
    "display": "A text or a number to show. `on_change(text, number)`: `number` is `None` when it is a text.",
    "sound": "`on_play(name)` is called once for each sound, such as `\"buzzer\"`.",
    "keep_when_offline": "A lamp keeps its last command without the FMS, instead of going off. A moving part or one with a "
                         "longest time on is refused with a `ValueError`.",
    "connected": "`True` while there is a connection to the FMS.",
    "field_state": "The last [state of the field](#the-state-of-the-field), or `None` before the first.",
    "phase_remaining": "Seconds left in this phase, counted down between two messages of the FMS. `None` before the first.",
    "counter.increment": "Adds `n`, 1 if you give none, and sends the new total. It cannot go down. " + CONF,
    "digital.set": "Sends on or off if it changed. " + CONF,
    "analog.set": "Sends the number if it changed enough. " + CONF,
    "encoder.set": "Sends the position if it changed. " + CONF,
    "text.set": "Sends the text, also when it is the same as before. " + CONF,
    "safety_stop.set": "`True` while the stop circuit is closed, so while all is well. A stop goes out at once. Only for a "
                       "channel without a pin.",
    "channel.value": "The last value: what an input sent, or what an output shows. A display has `text` and `number` "
                     "instead, a light strip `frame`.",
    "channel.total": "A counter's total since the program started.",
    "channel.safe": "`True` while a stop circuit reads safe.",
    "channel.job": "What the channel is for. Set it with `dev.job(...)`.",
    "field_state.state": "`\"idle\"`, `\"countdown\"`, `\"running\"`, `\"post\"` or `\"timeout\"`.",
    "field_state.phase": "The id of the phase in the game's file, such as `\"auto\"`.",
    "field_state.phase_remaining": "Seconds left in the phase when the message came.",
    "field_state.match_remaining": "Seconds left in the match when the message came.",
    "field_state.scores": "The points of each alliance, such as `{\"red\": 41, \"blue\": 38}`.",
    "field_state.t0": "While counting down: when the match starts, in milliseconds on the clock of the FMS.",
    "field_state.beats": "While counting down: when each beat falls, in milliseconds from `t0`. The last is 0.",
    "field_state.raw": "The whole message as it came.",
}

ARDUINO_GROUPS = (
    ("The device", "", ("GalaxiaDevice",)),
    ("Connecting", "Choose one way: Wi-Fi, Ethernet or USB. Then call `connect`.",
     ("wifi", "ethernet", "usb", "usbLine", "connect", "server", "loop", "disconnect")),
    ("Inputs", "These send something to the FMS. Make every channel before `connect`. " + NAME,
     ("counter", "counterPin", "digital", "digitalPin", "analog", "encoder", "text", "safetyStop")),
    ("Outputs", "The FMS switches these. Make every channel before `connect`. Most come in two kinds: one drives a pin, the "
     "other calls a function of yours.",
     ("digitalOut", "relay", "pwm", "ledStrip", "display", "sound")),
    ("What an output may do", SAFE + " Call them before `connect`. A timer on the board keeps them every 10 ms, also when "
     "the sketch hangs.",
     ("moving", "holdsPlace", "onLimits", "onlyWhile", "keepWhenOffline")),
    ("The match and the clock", "", ("field", "onFieldState", "fieldTimeMs", "clockSynced")),
    ("The state of the connection", "", ("connected", "approved", "fmsHeard", "refusal", "serverHost", "identifying")),
    ("Functions of yours that are called", "They run inside `loop()`. Keep them short. Each has room for one function.",
     ("onCommand", "onIdentify", "onReboot")),
    ("What the FMS is told", "All of it may be left out.",
     ("kind", "place", "job", "battery", "updateStatus", "ota", "setBoard", "setFirmware")),
    ("For trying a board", "", ("identifyPin", "logTo", "tryOutput", "endTry", "values")),
)

ROBOT_CLASSES = (("Field", "The field"), ("Sensor", "A sensor"), ("Counter", "A counter"), ("Lamp", "A lamp"),
                 ("Result", "A measurement"))
ROBOT_INTRO = {
    "Sensor": "`Field.sensor(...)` gives one.",
    "Counter": "`counter()` of a sensor gives one.",
    "Lamp": "`Field.lamp(...)` gives one. Every function may be called in every loop.",
    "Result": "`Field.stopwatch(...)` and `Field.measurement(...)` give one.",
}

WORDS = {
    "python": {
        **{key: text + TS if text.endswith(CONF) else text for key, text in _both.items()},
        "safety_stop.set": "`True` while the stop circuit is closed, so while all is well. A stop goes out at once.",
        "on_reboot": "A function that is called when the FMS asks for a restart. Without one the program starts itself again.",
        "Device": "`device_id` has 1 to 40 lowercase letters, digits and dashes, and is not `plc` or `inline`. `name` and "
                  "`fw` are shown on the Devices page. Without `board` the library names the computer itself.",
        "led_strip": "A light strip of `pixels` lights. The library draws every pattern. `on_frame(frame)` is called with a "
                     "list of `(r, g, b)` each time the picture changes: send it to the strip. `limit` caps the brightness, "
                     "from 0 to 1.",
        "clock_synced": "`True` once the clock of the FMS is known.",
        "safety_stop": "A stop circuit that is closed while all is well. You call `set`. Closed again counts after "
                       "`recover_ms`. For a button on a pin take `gpio.safety_input`.",
        "gpio.safety_input": "A stop button with a normally closed contact between the pin and ground. Closed is safe. Open, "
                             "so pressed or a cut wire, is a stop. A second, normally open contact goes between `open_pin` "
                             "and ground: both closed at once is a stop too.",
        "gpio.counter_input": "Counts on a pin. `edge` is `\"pressed\"`, `\"released\"` or `\"both\"`. A beam break that pulls "
                              "the pin to ground counts as pressed. `bounce_ms` is for switches that bounce.",
    },
    "micropython": {
        **_both,
        "on_reboot": "A function that is called when the FMS asks for a restart. Without one the board restarts.",
        "Device": "`device_id` has 1 to 40 lowercase letters, digits and dashes, and is not `plc` or `inline`. `name` and "
                  "`fw` are shown on the Devices page. Without `board` MicroPython names the board.",
        "wifi": "The Wi-Fi to join. The Pico W joins 2.4 GHz networks only.",
        "counter_pin": "Counts on a pin, also while the network is busy. `edge` is `\"falling\"`, `\"rising\"` or `\"both\"`, "
                       "`pull` is `\"up\"`, `\"down\"` or `None`. Two counts closer than `debounce_ms` are one.",
        "digital_out": "On or off. With a `pin` the library drives it. `active_low` is for a part that is on when the pin is "
                       "low, as most relay boards are. `on_change(on)` is called with `True` or `False`.",
        "pwm": "A level from 0 to 1, such as a brightness, on a `pin` with the frequency `freq`. `on_change(level)` is called "
               "with it. `unit`, `min` and `max` are only shown.",
        "refusal": "Why the FMS last refused the device: 2 the id is not allowed, 4 wrong token, 5 blocked. `None` if it never "
                   "did.",
        "approved": "`True` while the device is connected and somebody has approved it.",
        "on_field_state": "Your function is called with each new [state of the field](#the-state-of-the-field).",
        "on_command": "Your function is called with each command that the library does not handle itself.",
        "on_identify": "Your function is called when somebody presses **Identify**. Strips and the board's light flash anyway.",
        "identify": "Flashes the strips and the light on the board for five seconds, as **Identify** does.",
    },
    "arduino": {
        "GalaxiaDevice": "`id` has 1 to 40 lowercase letters, digits and dashes, and is not `plc` or `inline`. `name` and "
                         "`firmware` are shown on the Devices page.",
        "wifi": "Joins a Wi-Fi with the board's own radio. The original ESP32 joins 2.4 GHz networks only.",
        "ethernet": "Uses a network that the sketch has set up, such as a W5500 or the board's own Ethernet. `localIp` tells "
                    "the FMS the board's address.",
        "usb": "Uses the USB cable to the computer of the FMS, and no network. With `read` false the sketch reads the port "
               "itself and gives each line to `usbLine`.",
        "usbLine": "One line that came from the FMS, when the sketch reads the port itself.",
        "connect": "Where the FMS is, and the device's token. Call it once, in `setup()`. `loop()` then makes the connection. "
                   "After `usb` it needs nothing.",
        "server": "Goes to another address at the next attempt.",
        "loop": "Call it in every pass of `loop()`. Do not use `delay()` in the sketch: everything waits for it.",
        "disconnect": "Tells the FMS that the device leaves, and closes the connection.",
        "counter": "A total that only goes up. You call `increment`.",
        "counterPin": "Counts on a pin by itself, also while the network is busy. `edge` is `FALLING`, `RISING` or `CHANGE`. "
                      "Two counts closer than `debounceUs` microseconds are one.",
        "digital": "On or off. You call `set`.",
        "digitalPin": "Reads a pin by itself. As it stands, a button between the pin and ground is on while it is pressed. A "
                      "change is sent once it has held for `debounceMs`.",
        "analog": "A number, such as a weight. You call `set`. Scale it in the FMS, not in the sketch.",
        "encoder": "A position that can go below zero. You call `set`.",
        "text": "A text, such as the number of a tag. You call `set`.",
        "safetyStop": "A stop circuit between the pin and ground that is closed while all is well. Open, so pressed or a cut "
                      "wire, is a stop. The device then tells the FMS five times a second that it is there. With `pin` -1 "
                      "you call `set`.",
        "digitalOut": "On or off. `activeLow` is for a part that is on when the pin is low.",
        "relay": "The same as `digitalOut`. The FMS shows it as a relay. Most relay boards need `activeLow`.",
        "pwm": "A level from 0 to 1, such as a brightness, in 1024 steps on a pin.",
        "ledStrip": "A WS2812 light strip. The library draws every pattern. `type` is that of Adafruit NeoPixel.",
        "display": "A text or a number to show. Give a function, or ask `changed()` in `loop()`.",
        "sound": "Your function is called once for each sound, with its name, such as `buzzer`.",
        "moving": "The output moves something. It goes off at once when the connection is lost, goes off when the FMS stops "
                  "repeating its command, and never moves by itself after a start.",
        "holdsPlace": "A moving part that is told a position, such as a servo on a `pwm` output. Without the FMS it stays "
                      "where it is.",
        "onLimits": "The longest time on, and the shortest rest after it. When the time is up the output stays off until the "
                    "FMS has switched it off once. For a horn, or a solenoid that burns.",
        "onlyWhile": "The output is on only while your function returns true, such as \"the gate is not fully open\". A timer "
                     "calls it too, so only read pins or variables in it. For `digitalOut` and `relay`.",
        "keepWhenOffline": "A lamp that keeps its last command without the FMS. Not for a moving part or one with a longest "
                           "time on.",
        "field": "The last [state of the field](#the-state-of-the-field).",
        "onFieldState": "Your function is called with each new state of the field.",
        "fieldTimeMs": "The clock of the FMS in UTC milliseconds, or 0 before it is known.",
        "clockSynced": "True once the clock of the FMS is known.",
        "connected": "True while there is a connection to the FMS.",
        "approved": "True while the device is connected and somebody has approved it.",
        "fmsHeard": "True while the FMS is really heard, and not only the connection still open.",
        "refusal": "Why the FMS refused the last attempt: 2 the id is not allowed, 4 wrong token, 5 blocked, or 0. The device "
                   "tries again every 30 seconds.",
        "serverHost": "The address that it connects to.",
        "identifying": "True during the five seconds after somebody pressed **Identify**.",
        "onCommand": "Your function gets each command that the library does not handle itself.",
        "onIdentify": "Your function is called when somebody presses **Identify**. Strips and the board's light flash anyway.",
        "onReboot": "Your function is called instead of the restart that the FMS asks for.",
        "kind": "What the device is, such as `goal-counter`. See [the manifest](../devices.md#manifest).",
        "place": "Where it stands: `R1` to `B3`, `red`, `blue` or `field`.",
        "job": "What a channel is for, such as `count`. The FMS offers it first. See "
               "[the jobs](../devices.md#field-electronics).",
        "battery": "What is left of a battery, 0 to 100. -1: there is none.",
        "updateStatus": "How an update is going, such as `37%`.",
        "ota": "True only if the sketch installs updates itself. The `update` command then comes to `onCommand`.",
        "setBoard": "The name of the board on the Devices page.",
        "setFirmware": "The version on the Devices page.",
        "identifyPin": "The light that blinks for **Identify**. -1: none.",
        "logTo": "Where the library writes what it does. `&Serial` if you say nothing, `nullptr` for nowhere.",
        "tryOutput": "Gives an output a command as the FMS would, for a test without the FMS. False if there is no such "
                     "output.",
        "endTry": "Ends such a test. The output goes back to what the FMS wants, or off.",
        "values": "Writes into `out` what every channel reads or shows now.",
        "Counter.increment": "Adds `n` and sends the new total.",
        "Counter.total": "The total since the board started.",
        "Digital.set": "Sends on or off if it changed.",
        "Digital.value": "0 or 1, or -1 before the first reading.",
        "SafetyStop.set": "True while the stop circuit is closed, so while all is well. Only for a channel without a pin.",
        "SafetyStop.safe": "True while it reads safe.",
        "SafetyStop.alsoOpen": "The pin of the button's second, normally open contact. Both contacts closed at once, as with a "
                               "crushed cable, is a stop too.",
        "Analog.set": "Sends the number if it changed enough.",
        "Analog.value": "The last number that was sent.",
        "Analog.deadband": "A change of this much or less is not sent. 0 if you say nothing.",
        "Analog.minInterval": "At most one value in this many milliseconds. 100 if you say nothing.",
        "Analog.unit": "The unit that the FMS shows, such as `kg`.",
        "Analog.range": "The smallest and the largest value that the FMS shows.",
        "Encoder.set": "Sends the position if it changed, at most every 50 ms.",
        "Encoder.value": "The last position that was sent.",
        "Text.set": "Sends the text, also when it is the same as before.",
        "DigitalOut.on": "True while it is on.",
        "Pwm.level": "The level now, from 0 to 1.",
        "Pwm.unit": "The unit that the FMS shows.",
        "Pwm.range": "The smallest and the largest value that the FMS shows.",
        "LedStrip.limit": "Caps the brightness, from 0 to 1, for a small power supply.",
        "LedStrip.whenOffline": "What the strip shows without the FMS, also before the first connection. Choose something that "
                                "nobody takes for \"all is well\".",
        "LedStrip.pixels": "The Adafruit NeoPixel object behind the strip.",
        "Display.text": "What to show, also for a number.",
        "Display.number": "The number, if it is one.",
        "Display.isNumber": "True if the FMS sent a number.",
        "Display.changed": "True once after each change.",
        "FieldState.valid": "True once the first message came.",
        "FieldState.state": "`idle`, `countdown`, `running`, `post` or `timeout`.",
        "FieldState.phase": "The id of the phase in the game's file, such as `auto`.",
        "FieldState.phaseRemaining": "Seconds left in the phase when the message came, or `NAN`.",
        "FieldState.matchRemaining": "Seconds left in the match when the message came, or `NAN`.",
        "FieldState.t0": "While counting down: when the match starts, on the clock of `fieldTimeMs()`.",
        "FieldState.running": "True while a match runs.",
        "FieldState.phaseRemainingNow": "Seconds left in the phase, counted down between two messages.",
        "FieldState.score": "The points of `\"red\"` or `\"blue\"`, or `NAN`.",
        "GALAXIA_MAX_CHANNELS": "Channels of one device",
        "GALAXIA_MQTT_BUFFER": "Bytes of the longest message, such as the manifest",
        "GALAXIA_QUEUE": "Commands for later that wait at one output",
        "GALAXIA_TEXT_MAX": "Bytes of a text or a tag, one of them for its end",
        "GALAXIA_MAX_SEGMENTS": "Parts of a light strip that can look different",
    },
    "robot": {
        "Counter.reset": "Sets this counter to zero.",
        "Lamp.set": "Switches a lamp, sets a brightness from 0 to 1, or shows a number on a display.",
        "Field.start": "Tells the field which code is on the robot. Call it once, when the robot starts. In Java the facts come "
                       "from `galaxia-build.gradle`, and using anything else of the library does the same. In Python they come "
                       "from the deploy, and `names=True` adds the names of the computer and its user.",
        "Field.measurement": "What any measurement of the Programming page gave, by its id.",
        "Field.mark": "Marks a moment, such as `shot`, for the stopwatches and the recording of the robot. With `on` it marks "
                      "something that lasts, and may be called in every loop.",
    },
}
