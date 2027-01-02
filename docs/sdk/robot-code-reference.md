---
title: Robot code library reference
description: Every function of the field library for robot code, in Java, Kotlin and Python.
---

# Robot code library reference

All that the library for robot code has. To start, read [Robot code](robot-code.md) first.

This page is made from the source by [tools/docs-sdk](https://github.com/Galaxia5987/galaxia-fms/blob/main/tools/docs-sdk/reference.py), from [Field.java](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/java/galaxia/Field.java), [galaxia_field.py](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/robot/python/galaxia_field.py). Do not change it by hand.

## The field

### `Field.start`

```java
void Field.start()
```

In Python:

```python
field.start(names: bool = False) -> None
```

Tells the field which code is on the robot. Call it once, when the robot starts. In Java the facts come from `galaxia-build.gradle`, and using anything else of the library does the same. In Python they come from the deploy, and `names=True` adds the names of the computer and its user.

### `Field.isConnected`

```java
boolean Field.isConnected()
```

In Python:

```python
field.is_connected() -> bool
```

Whether the field spoke in the last moment. Without it every sensor reads as nothing.

### `Field.isStopPressed`

```java
boolean Field.isStopPressed()
```

In Python:

```python
field.is_stop_pressed() -> bool
```

Whether a stop of the field is pressed, as far as the field is heard: false also means "not known". It is news and no safety. Only the Driver Station stops the robot.

### `Field.problem`

```java
String Field.problem()
```

In Python:

```python
field.problem() -> str
```

Why the field did not do the last thing it refused, such as a lamp that nobody has allowed yet, or "".

### `Field.sensor`

```java
Sensor Field.sensor(String name)
```

In Python:

```python
field.sensor(name: str) -> Sensor
```

A sensor of the field by its name, such as "goal/beam".

### `Field.lamp`

```java
Lamp Field.lamp(String name)
```

In Python:

```python
field.lamp(name: str) -> Lamp
```

A lamp, light strip or display of the field by its name, such as "goal/strip". It lights once somebody has allowed it on the Programming page. Anything that could move is refused there.

### `Field.play`

```java
void Field.play(String output, String sound)
```

In Python:

```python
field.play(output: str, sound: str) -> None
```

Plays a sound once, such as `play("goal/horn", "buzzer")`. Call it at the moment, not in every loop.

### `Field.stopwatch`

```java
Result Field.stopwatch(String id)
```

In Python:

```python
field.stopwatch(id: str) -> Result
```

What a stopwatch of the Programming page measured, by its id, such as "line-to-goal".

### `Field.measurement`

```java
Result Field.measurement(String id)
```

In Python:

```python
field.measurement(id: str) -> Result
```

What any measurement of the Programming page gave, by its id.

### `Field.mark`

```java
void Field.mark(String name)
void Field.mark(String name, boolean on)
```

In Python:

```python
field.mark(name: str, on: bool | None = None) -> None
```

Marks a moment, such as `shot`, for the stopwatches and the recording of the robot. With `on` it marks something that lasts, and may be called in every loop.

### `Field.code`

```java
void Field.code(String fact, String value)
```

In Python:

```python
field.code(fact: str, value: str) -> None
```

Tells the field a fact about this code, such as `code("GitSHA", BuildConstants.GIT_SHA)`.

## A sensor

`Field.sensor(...)` gives one.

### `Sensor.isOnline`

```java
boolean isOnline()
```

In Python:

```python
is_online() -> bool
```

Whether the field is there and this sensor's device is connected to it.

### `Sensor.isOn`

```java
boolean isOn()
```

In Python:

```python
is_on() -> bool
```

Whether it is on, such as a beam that something breaks. False also when its device is away.

### `Sensor.value`

```java
double value(double otherwise)
```

In Python:

```python
value(otherwise: float = 0.0) -> float
```

What it measures or has counted, or otherwise when its device is away.

### `Sensor.text`

```java
String text()
```

In Python:

```python
text() -> str
```

The last text a reader read, or "" when its device is away.

### `Sensor.counter`

```java
Counter counter()
```

In Python:

```python
counter() -> Counter
```

Counts how often it comes on from now on, also what passed between two loops. Make it once, as a field of the class, and not at the moment of the shot: the field's first count takes a moment to arrive.

## A counter

`counter()` of a sensor gives one.

### `Counter.get`

```java
long get()
```

In Python:

```python
get() -> int
```

How often the sensor came on since the counter was made or set to zero.

### `Counter.reset`

```java
void reset()
```

In Python:

```python
reset() -> None
```

Sets this counter to zero.

## A lamp

`Field.lamp(...)` gives one. Every function may be called in every loop.

### `Lamp.on`

```java
void on()
```

In Python:

```python
on() -> None
```

Switches a lamp on.

### `Lamp.off`

```java
void off()
```

In Python:

```python
off() -> None
```

Switches a lamp off. It stays off for the field's own signals too, until `giveBack`.

### `Lamp.set`

```java
void set(boolean on)
void set(double value)
```

In Python:

```python
set(value: bool | float) -> None
```

Switches a lamp, sets a brightness from 0 to 1, or shows a number on a display.

### `Lamp.show`

```java
void show(String words)
```

In Python:

```python
show(words: str) -> None
```

Lights or a text: "green", "blink red 200", "progress blue 0.5", "off"; "Hello" on a display.

### `Lamp.giveBack`

```java
void giveBack()
```

In Python:

```python
give_back() -> None
```

Gives it back to the field, which shows on it what it would without robot code.

## A measurement

`Field.stopwatch(...)` and `Field.measurement(...)` give one.

### `Result.last`

```java
double last(double otherwise)
```

In Python:

```python
last(otherwise: float = 0.0) -> float
```

The last result, in seconds for a stopwatch, or otherwise when there is none.

### `Result.isNew`

```java
boolean isNew()
```

In Python:

```python
is_new() -> bool
```

True once after each new result.
