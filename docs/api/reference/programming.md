---
title: "API: the Programming page"
description: "Galaxia FMS API: sensors, outputs and stopwatches for the people who write the robot's code."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: the Programming page

Sensors, outputs and stopwatches for the people who write the robot's code. The address, signing in and errors are on [The API](../index.md).

## The field devices as the people who program the robot use them

```http
GET /api/v1/bench
```

The Programming page: every sensor with its value and count, every output that can be switched here, the stopwatches and the link to the robot. While somebody with the devices or robot\_code permission reads it at least every 20 seconds, what was switched on by hand stays on. See [programming](../../programming.md).

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `401`

## Share the sensors with the robot, or stop that

```http
POST /api/v1/bench/robot
```

Connects to the NetworkTables of the robot and publishes the sensors under /Galaxia/. It rests while a qualification or playoff match is loaded. Needs the devices or robot\_code permission.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `on` | boolean | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Switch an output by hand

```http
POST /api/v1/bench/outputs/{device}/{channel}
```

For lamps, LEDs, displays and sounds. What moves something, stops and outputs during a match are refused with 409. It ends by itself after 30 minutes, 20 seconds after nobody looks any more, and when a match starts. Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `device` | address | string | yes |  |
| `channel` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `value` | boolean or number or string or null | yes | true or false, a level from 0 to 1, a text for a display, the name of a sound, or for LEDs words such as "green", "blink #ff0000 200" or "progress green 0.5". null gives the output back |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`, `415`

## Let robot code switch an output, or stop that

```http
POST /api/v1/bench/outputs/{device}/{channel}/robot
```

What moves something is refused. Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `device` | address | string | yes |  |
| `channel` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `may` | boolean | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Say that nothing moves on an output

```http
POST /api/v1/bench/outputs/{device}/{channel}/nothing_moves
```

An output of the type digital, relay or pwm may drive a motor. It stays off here until somebody says that it is a lamp or the like. False takes that back and switches it off. Needs the devices permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `device` | address | string | yes |  |
| `channel` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `sure` | boolean | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Set the counts to zero

```http
POST /api/v1/bench/zero
```

Only for people: the counts that robot code reads go on. Needs the devices or robot\_code permission.

**Send**

It is object.

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Add or change a stopwatch

```http
POST /api/v1/bench/stopwatches
```

Without an id it adds one. The runs stay unless what it measures changes. Needs the devices or robot\_code permission.

**Send**

It is [BenchStopwatch](shapes.md#benchstopwatch).

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Delete a stopwatch

```http
DELETE /api/v1/bench/stopwatches/{id}
```

Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Forget the runs of a stopwatch

```http
POST /api/v1/bench/stopwatches/{id}/clear
```

All of them, or with last only the newest. Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `last` | boolean |  |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## The last seconds of some sensors

```http
GET /api/v1/bench/history
```

In the shape of /api/v1/robot/history, so that both can be drawn on one time line.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `name` | query | list of string |  | Sensors as device/channel, at most 12 |
| `seconds` | query | integer |  | At most 60, 30 without it |

**Answer `200`**: What each sensor was. It holds from its time until the next one; null while it was not connected

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `now` | time | yes |  |
| `series` | list of [RobotSeries](shapes.md#robotseries) | yes |  |

[Errors](../index.md#errors): `400`, `401`

## Say what is tried now

```http
POST /api/v1/bench/trying
```

A few words, such as "kP 0.2". The results from now on are put together under them. Needs the devices or robot\_code permission.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `text` | string | yes | At most 80 characters |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## A measurement with everything it gave

```http
GET /api/v1/bench/measurements/{id}
```

For who may see the robot, or change things on the Programming page.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The measurement and its results

It is [BenchResults](shapes.md#benchresults).

[Errors](../index.md#errors): `401`, `403`, `404`

## The results of a measurement as a table

```http
GET /api/v1/bench/measurements/{id}/results.csv
```

For who may see the robot, or change things on the Programming page.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: One line for each result, newest first

As `text/csv`.

[Errors](../index.md#errors): `401`, `403`, `404`

## Delete all results of a measurement

```http
DELETE /api/v1/bench/measurements/{id}/results
```

Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `401`, `403`, `409`

## Leave a result out, or count it again

```http
POST /api/v1/bench/measurements/{id}/results/{result}
```

Such as a run that somebody walked through. Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |
| `result` | address | integer | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `leftOut` | boolean | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Start a test, or end it

```http
POST /api/v1/bench/measurements/{id}/test
```

A lamp goes on after a pause and a sensor answers, so many times. It switches only what may be switched here, and starts nothing on a robot. It ends by itself when nobody reads /api/v1/bench or the measurement for 20 seconds, at a stop of the field and when a match comes. Needs the devices or robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `on` | boolean | yes |  |

**Answer `200`**: How everything stands now

It is [Bench](shapes.md#bench).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`
