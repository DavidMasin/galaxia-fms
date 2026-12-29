# The field's library for robot code. Put this file beside robot.py. Nothing in it has to be changed.
# Guide: docs/programming.md of Galaxia FMS.
# SPDX-License-Identifier: MIT
"""The practice field's sensors and lamps for robot code, while the robot is worked on.

The names, such as "goal/beam", stand on the Programming page of Galaxia::

    import galaxia_field as field

    beam = field.sensor("goal/beam")
    shots = beam.counter()

    field.lamp("goal/strip").show("green" if beam.is_on() else "blink red")
    field.mark("shot")

Without a field, at a competition or at home, every sensor reads as nothing, lamps and marks do nothing, and nothing
here raises or waits. So the robot has to play without it: a sensor of the field must never be the only thing that ends
a movement. Nothing here can move a part of the field or stop a robot.

For RobotPy 2027.1 and later.
"""

import math
import re

try:
    import ntcore

    _nt = ntcore.NetworkTableInstance.get_default()
    _FAST = ntcore.PubSubOptions(periodic=0.01)
    _EVERY = ntcore.PubSubOptions(periodic=0.01, send_all=True)
    _SAME = ntcore.PubSubOptions(periodic=0.01, keep_duplicates=True)
except Exception:  # No NetworkTables, or an older RobotPy: as without a field.
    _nt = None

_SILENCE = 1.5  # [s] Galaxia speaks twice a second.
_ROOT = "/Galaxia/"

_open = {}
_sensors = {}
_lamps = {}
_results = {}
_uses = {}


def is_connected() -> bool:
    """Whether the field spoke in the last moment. Without it every sensor reads as nothing."""
    heartbeat = _subscribe("integer", "Heartbeat", -1)
    if heartbeat is None:
        return False
    last = heartbeat.get_atomic()
    return last.value >= 0 and ntcore._now() - last.time < _SILENCE * 1e9


def is_stop_pressed() -> bool:
    """Whether a stop of the field is pressed, as far as the field is heard: False also means "not known".

    It is news and no safety. Only the Driver Station stops the robot.
    """
    return is_connected() and _subscribe("boolean", "Stopped", False).get()


def problem() -> str:
    """Why the field did not do the last thing it refused, such as a lamp that nobody has allowed yet, or ""."""
    text = _subscribe("string", "Problem", "")
    return text.get() if is_connected() else ""


def sensor(name: str) -> "Sensor":
    """A sensor of the field by its name, such as "goal/beam"."""
    name = _clean(name, "Field/", "Count/")
    if name not in _sensors:
        _sensors[name] = Sensor(name)
    return _sensors[name]


def lamp(name: str) -> "Lamp":
    """A lamp, light strip or display of the field by its name, such as "goal/strip".

    It lights once somebody has allowed it on the Programming page. Anything that could move is refused there.
    """
    name = _clean(name, "Ask/")
    if name not in _lamps:
        _lamps[name] = Lamp(name)
    return _lamps[name]


def play(output: str, sound: str) -> None:
    """Plays a sound once, such as play("goal/horn", "buzzer"). Call it at the moment, not in every loop."""
    name = _clean(output, "Ask/")
    _use(name, "sound")
    _publish("string", "Ask/" + name, str(sound))
    # Otherwise it would play again whenever Galaxia connects again.
    _publish("string", "Ask/" + name, "")


def stopwatch(id: str) -> "Result":
    """What a stopwatch of the Programming page measured, by its id, such as "line-to-goal"."""
    return _result("Stopwatch/" + _clean(id, "Stopwatch/"))


def measurement(id: str) -> "Result":
    """What any measurement of the Programming page gave, by its id. Galaxia 1.3.0 has only stopwatches."""
    return _result("Measure/" + _clean(id, "Measure/"))


def mark(name: str, on: bool | None = None) -> None:
    """Marks this moment, such as "shot", for the stopwatches and in the field's recording of the robot.

    With on it marks something that lasts, when it begins and when it ends, and may be called in every loop.
    """
    topic = "Mark/" + re.sub("[^A-Za-z0-9_-]", "-", _clean(name, "Mark/"))
    for value in (True, False) if on is None else (bool(on),):
        _publish("boolean", topic, value)


def code(fact: str, value: str) -> None:
    """Tells the field a fact about this code, such as code("GitSHA", "4f1c...")."""
    if value and str(value).strip():
        _publish("string", "Code/" + _clean(fact, "Code/"), str(value))


def start(names: bool = True) -> None:
    """Tells the field which code this is, as RobotPy noted it at the deploy. Call it once in robotInit or __init__.

    Everybody who reaches the robot can read these facts, also at a competition. The names of the computer and of its
    user are among them, so that the team sees whose code is on the robot; names=False leaves both out.
    """
    try:
        from wpilib.deployinfo import get_deploy_data

        facts = get_deploy_data() or {}
        described = facts.get("git-desc")
        code("GitSHA", facts.get("git-hash"))
        code("GitBranch", facts.get("git-branch"))
        if described:
            dirty = described.endswith("-dirty")
            code("GitDirty", "Uncommitted changes" if dirty else "All changes committed")
        code("BuildDate", facts.get("deploy-date"))
        code("ProjectName", re.split(r"[\\/]", facts.get("code-path", "").rstrip("\\/"))[-1])
        if names:
            code("BuiltOn", facts.get("deploy-host"))
            code("BuiltBy", facts.get("deploy-user"))
    except Exception:
        pass  # The field then does not know which code this is, and everything else works.


class Sensor:
    """One sensor of the field."""

    def __init__(self, name: str):
        self._name = name
        self._online = "Field/" + name.split("/")[0] + "/Online"
        _subscribe("boolean", self._online, False)

    def is_online(self) -> bool:
        """Whether the field is there and this sensor's device is connected to it."""
        return is_connected() and _subscribe("boolean", self._online, False).get()

    def is_on(self) -> bool:
        """Whether it is on, such as a beam that something breaks. False also when its device is away."""
        return self._get("switch", "boolean", False, False)

    def value(self, otherwise: float = 0.0) -> float:
        """What it measures or has counted, or otherwise when its device is away."""
        return self._get("number", "double", 0.0, otherwise)

    def text(self) -> str:
        """The last text a reader read, or "" when its device is away."""
        return self._get("text", "string", "", "")

    def counter(self) -> "Counter":
        """Counts how often it comes on from now on, also what passed between two loops.

        Make it once, when the robot starts, and not at the moment of the shot: the field's first count takes a moment
        to arrive.
        """
        return Counter(self)

    def _get(self, used_as, kind, empty, otherwise):
        _use(self._name, used_as)
        subscriber = _subscribe(kind, "Field/" + self._name, empty)
        return subscriber.get(otherwise) if self.is_online() else otherwise

    def _total(self) -> int:
        """The field's own count since Galaxia started, or -1 as long as none has come."""
        _use(self._name, "count")
        count = _subscribe("integer", "Count/" + self._name, -1)
        # A device that counts by itself says its count as its value.
        counted = _subscribe("any", "Field/" + self._name, None)
        if count is None:
            return -1
        total = count.get()
        if total < 0:
            total = int(counted.get_double(-1))
        # The field says every count it has before its first sign of life, so this sensor has none yet.
        return 0 if total < 0 and self.is_online() else total


class Counter:
    """Counts a sensor for one part of the code. Two of them do not disturb each other."""

    def __init__(self, sensor: Sensor):
        self._sensor, self._seen, self._counted = sensor, -1, 0
        self.get()

    def get(self) -> int:
        """How often the sensor came on since the counter was made or set to zero."""
        total = self._sensor._total()
        if total >= 0:
            if self._seen >= 0:
                # Less than before: Galaxia started again.
                self._counted += total - self._seen if total >= self._seen else total
            self._seen = total
        return self._counted

    def reset(self) -> None:
        self.get()
        self._counted = 0


class Lamp:
    """One lamp, light strip or display of the field. Every method may be called in every loop."""

    def __init__(self, name: str):
        self._name, self._shown = name, None

    def on(self) -> None:
        """Switches a lamp on."""
        self.set(True)

    def off(self) -> None:
        """Switches a lamp off. It stays off for the field's own signals too, until give_back."""
        self.set(False)

    def set(self, value: bool | float) -> None:
        """Switches a lamp, sets a brightness from 0 to 1, or shows a number on a display."""
        try:
            if isinstance(value, bool):
                self._ask("boolean", value)
            elif math.isfinite(value):
                self._ask("double", float(value))
        except (TypeError, ValueError, OverflowError):
            pass

    def show(self, words: str) -> None:
        """Lights or a text: "green", "blink red 200", "progress blue 0.5", "off"; "Hello" on a display."""
        self._ask("string", str(words))

    def give_back(self) -> None:
        """Gives it back to the field, which shows on it what it would without robot code."""
        if self._shown is not None:
            self._ask("string", "")

    def _ask(self, kind, value):
        if self._shown == (kind, value):
            return
        topic = "Ask/" + self._name
        _use(self._name, "lamp")
        # A topic has one type as long as somebody publishes it.
        if self._shown and self._shown[0] != kind and _nt is not None:
            _open.pop(("publish", self._shown[0], topic)).close()
        _publish(kind, topic, value)
        self._shown = (kind, value)


class Result:
    """The results of a stopwatch or another measurement of the Programming page."""

    def __init__(self, topic: str):
        self._seen = 0
        self._value = None if _nt is None else _nt.get_double_topic(_ROOT + topic).subscribe(0.0, _SAME)

    def last(self, otherwise: float = 0.0) -> float:
        """The last result, in seconds for a stopwatch, or otherwise when there is none."""
        return self._value.get(otherwise) if is_connected() else otherwise

    def is_new(self) -> bool:
        """True once after each new result."""
        at = 0 if self._value is None else self._value.get_atomic().time
        new, self._seen = at > self._seen, max(at, self._seen)
        return new and is_connected()


def _result(topic):
    if topic not in _results:
        _results[topic] = Result(topic)
    return _results[topic]


def _use(name, used_as):
    """Tells the field what this code uses, so that its page can say when there is no such thing."""
    before = _uses.get(name)
    # Everything that turns on can be counted, so a count says the least about a sensor.
    if used_as != before and not (before and used_as == "count"):
        _uses[name] = used_as
        _publish("string", "Uses/" + name, used_as)


def _subscribe(kind, topic, empty):
    key = ("subscribe", kind, topic)
    if key not in _open and _nt is not None:
        if kind == "any":
            _open[key] = _nt.get_topic(_ROOT + topic).generic_subscribe(_FAST)
        else:
            _open[key] = getattr(_nt, f"get_{kind}_topic")(_ROOT + topic).subscribe(empty, _FAST)
    return _open.get(key)


def _publish(kind, topic, value):
    key = ("publish", kind, topic)
    if key not in _open and _nt is not None:
        _open[key] = getattr(_nt, f"get_{kind}_topic")(_ROOT + topic).publish(_EVERY)
    if key in _open:
        _open[key].set(value)


def _clean(name, *folders):
    """A name as it stands on the page, also when a whole topic was copied from there."""
    name = str(name or "").strip()
    for folder in folders:
        name = name.removeprefix(_ROOT + folder)
    return name
