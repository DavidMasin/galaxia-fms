---
title: "API: the robot and its batteries"
description: "Galaxia FMS API: the robot's values, recordings, code and batteries."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: the robot and its batteries

The robot's values, recordings, code and batteries. The address, signing in and errors are on [The API](../index.md).

## The robot as it says it is

```http
GET /api/v1/robot
```

Read from the robot over NetworkTables; nothing is ever written to it. Every robot route needs the robot permission, and a team's account may ask only while its own team's robot is read. What is not known is null: after two seconds without a word from the robot, enabled and mode are not known.

**Answer `200`**: The robot now

It is [Robot](shapes.md#robot).

[Errors](../index.md#errors): `401`, `403`

## The robot's values now

```http
GET /api/v1/robot/values
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `search` | query | string |  | Words that must all be in the name |
| `name` | query | list of string |  | Only the values with these names |
| `limit` | query | integer |  | At most this many, 200 without it |

**Answer `200`**: The values by name

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `total` | integer | yes | How many there are without the limit |
| `values` | list of object | yes |  |
| `values[].name` | string | yes | The topic, with #x or #0 for a part of it |
| `values[].kind` | one of `number`, `flag`, `text` | yes |  |
| `values[].unit` | string | yes |  |
| `values[].value` | number or boolean or string or null | yes |  |
| `values[].age` | number | yes | Seconds since the robot set it |

[Errors](../index.md#errors): `401`, `403`

## The last seconds of some values

```http
GET /api/v1/robot/history
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `name` | query | list of string |  | The values, at most 12 |
| `seconds` | query | integer |  | At most 60, 30 without it |

**Answer `200`**: What each value was. It holds from its time until the next one

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `now` | time | yes |  |
| `series` | list of [RobotSeries](shapes.md#robotseries) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## Mark a moment of the recording

```http
POST /api/v1/robot/marks
```

In the recording that goes on, or in one that ended in the last minutes.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `text` | string |  | At most 300 characters |
| `ago` | number |  | Seconds since the moment, as the words take a while to type |

**Answer `200`**: The mark is kept

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `recording` | string | yes |  |
| `at` | number | yes | Seconds after the recording's start |

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Record by hand, or end it

```http
POST /api/v1/robot/record
```

While on, it also goes on when the robot is disabled. Each time the robot is enabled is recorded without it.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `on` | boolean | yes |  |

**Answer `200`**: The robot now

It is [Robot](shapes.md#robot).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Say who has the robot

```http
POST /api/v1/robot/holder
```

A note for people, which stops nobody and goes after three hours. An empty name takes it away.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  | At most 40 characters |
| `note` | string |  | At most 120 characters |

**Answer `200`**: The robot now

It is [Robot](shapes.md#robot).

[Errors](../index.md#errors): `400`, `401`, `403`

## The recordings, newest first

```http
GET /api/v1/robot/recordings
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `limit` | query | integer |  | At most this many, 50 without it |
| `before` | query | string |  | Only older ones than the recording with this id |
| `starred` | query | string |  | 1 for only those with a star |
| `search` | query | string |  | Words in the title, note, code or marks |
| `run` | query | string |  | Only those of this practice run |

**Answer `200`**: The recordings

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `recordings` | list of [RobotRecording](shapes.md#robotrecording) | yes |  |
| `usedBytes` | integer | yes |  |
| `mostBytes` | integer | yes | The oldest without a star go when it is reached |

[Errors](../index.md#errors): `401`, `403`

## One recording

```http
GET /api/v1/robot/recordings/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The recording

It is [RobotRecording](shapes.md#robotrecording).

[Errors](../index.md#errors): `401`, `403`, `404`

## Say how a recording went

```http
PATCH /api/v1/robot/recordings/{id}
```

What is not sent stays as it is.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `title` | string |  | At most 120 characters |
| `note` | string |  | At most 5000 characters |
| `result` | one of empty, `good`, `bad` |  |  |
| `starred` | boolean |  | It is kept when room is made |

**Answer `200`**: The recording

It is [RobotRecording](shapes.md#robotrecording).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Delete a recording

```http
DELETE /api/v1/robot/recordings/{id}
```

Needs the robot\_code permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `204`**: It is gone

[Errors](../index.md#errors): `401`, `403`, `404`, `409`

## What is in a recording

```http
GET /api/v1/robot/recordings/{id}/values
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The values by name

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `values` | list of object | yes |  |
| `values[].name` | string | yes |  |
| `values[].kind` | one of `number`, `flag`, `text` | yes |  |
| `values[].min` | number or null | yes |  |
| `values[].max` | number or null | yes |  |
| `values[].last` | number or boolean or string or null | yes |  |
| `values[].changes` | integer | yes |  |

[Errors](../index.md#errors): `401`, `403`, `404`

## Values of a recording over time

```http
GET /api/v1/robot/recordings/{id}/series
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |
| `name` | query | list of string |  | The values, at most 12 |
| `points` | query | integer |  | At most this many of each, 1000 without it. The lowest and highest of each stretch stay |
| `from` | query | number |  | Seconds after the start |
| `to` | query | number |  | Seconds after the start |

**Answer `200`**: What each value was, by seconds after the start. It holds from its time until the next one

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `series` | list of [RobotSeries](shapes.md#robotseries) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## The recording as WPILib's log file

```http
GET /api/v1/robot/recordings/{id}/log.wpilog
```

AdvantageScope opens it.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The file

As `application/octet-stream`.

[Errors](../index.md#errors): `401`, `403`, `404`

## Values of a recording as a table

```http
GET /api/v1/robot/recordings/{id}/log.csv
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |
| `name` | query | list of string |  | The values, one column each |

**Answer `200`**: One line for each time that one of them changed

As `text/csv`.

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Which robot is read and what is watched

```http
GET /api/v1/robot/settings
```

**Answer `200`**: The settings

It is [RobotSettings](shapes.md#robotsettings).

[Errors](../index.md#errors): `401`, `403`

## Change what is watched

```http
PATCH /api/v1/robot/settings
```

What is not sent stays as it is. Pins and limits need the robot permission, the rest robot\_code.

**Send**

It is [RobotSettings](shapes.md#robotsettings).

**Answer `200`**: The settings

It is [RobotSettings](shapes.md#robotsettings).

[Errors](../index.md#errors): `400`, `401`, `403`

## Which code runs on the robot

```http
GET /api/v1/robot/code
```

What the code says of itself: anything that reaches the robot can write it, so it is no proof. running is null while the robot does not answer or has only just done so.

**Answer `200`**: The code that runs, and the last that was seen

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `connected` | boolean | yes |  |
| `running` | [RobotCodeEntry](shapes.md#robotcodeentry) or null | yes |  |
| `last` | [RobotCodeEntry](shapes.md#robotcodeentry) or null | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Which code ran on the robot, newest first

```http
GET /api/v1/robot/code/journal
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `day` | query | string |  | Only this day, from 5:00 to 5:00, such as 2026-12-29 or today |
| `limit` | query | integer |  | At most this many, 50 without it |
| `before` | query | string |  | Only older ones than the entry with this id |

**Answer `200`**: The entries

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `entries` | list of [RobotCodeEntry](shapes.md#robotcodeentry) | yes |  |
| `more` | boolean | yes | There are older ones |

[Errors](../index.md#errors): `400`, `401`, `403`

## Write a note to an entry

```http
PATCH /api/v1/robot/code/journal/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `note` | string | yes | Up to 500 letters; empty takes it away |

**Answer `200`**: The entry

It is [RobotCodeEntry](shapes.md#robotcodeentry).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## The evening with the robot

```http
GET /api/v1/robot/tonight
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `day` | query | string |  | From 5:00 to 5:00, such as 2026-12-29; today without it |

**Answer `200`**: The evening

It is [RobotEvening](shapes.md#robotevening).

[Errors](../index.md#errors): `400`, `401`, `403`

## The robot's batteries

```http
GET /api/v1/batteries
```

Which one is in the robot, how tired each is, which to take next, and whether to change it now. It rests on what the robot says and on what people entered, so it is advice only. A team's account sees its own.

**Answer `200`**: Everything as it is now

It is [Batteries](shapes.md#batteries).

[Errors](../index.md#errors): `401`, `403`

## Add a battery

```http
POST /api/v1/batteries
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string | yes | At most 30 characters |

**Answer `200`**: Everything as it is now

It is [Batteries](shapes.md#batteries).

[Errors](../index.md#errors): `400`, `401`, `403`

## Say which battery is in the robot

```http
POST /api/v1/batteries/current
```

Give the battery, or an empty one if none is in it, or same if it was not changed; same also puts the advice away. It counts from since, or without it from when the question about it came up, or from now.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `battery` | string |  |  |
| `same` | boolean |  |  |
| `since` | time |  |  |

**Answer `200`**: Everything as it is now

It is [Batteries](shapes.md#batteries).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## The recordings of which nobody said the battery, newest first

```http
GET /api/v1/batteries/uses
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `limit` | query | integer |  | At most this many, 100 without it |

**Answer `200`**: The recordings

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `uses` | list of [BatteryUse](shapes.md#batteryuse) | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Say which battery a recording was made with

```http
PATCH /api/v1/batteries/uses/{recording}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `recording` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `battery` | string | yes | Empty if it is not known |

**Answer `200`**: Everything as it is now

It is [Batteries](shapes.md#batteries).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## One battery and what it did, newest first

```http
GET /api/v1/batteries/{id}
```

A battery's printed label has the address http://field/batteries/ID as a QR code.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The battery

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `battery` | [Battery](shapes.md#battery) | yes |  |
| `uses` | list of [BatteryUse](shapes.md#batteryuse) | yes |  |
| `manage` | boolean | yes |  |

[Errors](../index.md#errors): `401`, `403`, `404`

## Change a battery

```http
PATCH /api/v1/batteries/{id}
```

What is left out stays.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  | At most 30 characters |
| `note` | string |  | At most 500 characters |
| `bought` | string |  | The month, as 2025-01, or empty |
| `aside` | boolean |  |  |
| `retired` | boolean |  |  |
| `charged` | boolean |  | It is full now |

**Answer `200`**: Everything as it is now

It is [Batteries](shapes.md#batteries).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Delete a battery

```http
DELETE /api/v1/batteries/{id}
```

Its recordings stay, as those of a battery nobody named. Needs the permission to put code on the robot.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: Everything as it is now

It is [Batteries](shapes.md#batteries).

[Errors](../index.md#errors): `401`, `403`, `404`

## What is wrong with the robot, and what to do

```http
GET /api/v1/robot/check
```

It only reads. The answer is what the robot and the field's radio say, and never means that the robot cannot move. What nobody told is in notKnown. Programs that check often leave measure out, and ask once a second at most.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `measure` | query | one of `1` |  | Measure the link closely for 3 seconds first. During a match it is left out |

**Answer `200`**: The check

It is [RobotCheck](shapes.md#robotcheck).

[Errors](../index.md#errors): `401`, `403`

## The connection to the robot over the last hours

```http
GET /api/v1/robot/connection
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `minutes` | query | integer |  | At most 1440, 240 without it |

**Answer `200`**: A point for every 10 seconds, oldest first. While the robot is away there is only the first one

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `now` | time | yes |  |
| `every` | number | yes | Seconds that a point stands for |
| `points` | list of [RobotLinkPoint](shapes.md#robotlinkpoint) | yes |  |
| `words` | list of string | yes | What the bad moments have in common |

[Errors](../index.md#errors): `401`, `403`

## How the robot's own logs are fetched

```http
GET /api/v1/robot/own-logs
```

The logs that the robot's program writes on the robot, through DogLog or WPILib's DataLogManager. They are only read.

**Answer `200`**: The settings without the password, and what goes on

It is [RobotOwnLogs](shapes.md#robotownlogs).

[Errors](../index.md#errors): `401`, `403`

## Change how the robot's own logs are fetched

```http
PATCH /api/v1/robot/own-logs
```

Needs the robot\_code permission. What is not sent stays as it is. The password is kept on the field's computer and is never given out again; another user without a password forgets it.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `on` | boolean |  |  |
| `user` | string |  | Empty for the logins that robot controllers come with. At most 100 characters |
| `password` | string |  | At most 100 characters |
| `port` | integer |  | Of the robot's SSH, or 0 for the usual one. From 0 to 65535 |
| `mostBytes` | integer |  | The most that is fetched of one log at once |

**Answer `200`**: The settings

It is [RobotOwnLogs](shapes.md#robotownlogs).

[Errors](../index.md#errors): `400`, `401`, `403`

## Sign in to the robot and list its logs

```http
POST /api/v1/robot/own-logs/check
```

Needs the robot\_code permission. The robot controller that answers is accepted from then on, also if another one was there before. 409 says why it cannot be done now, such as that the robot is enabled.

**Answer `200`**: What was found

It is [RobotOwnLogs](shapes.md#robotownlogs).

[Errors](../index.md#errors): `401`, `403`, `409`

## The robot's own log of a recording

```http
GET /api/v1/robot/recordings/{id}/own.wpilog
```

The part of the log on the robot from the recording's start until 3 seconds after its end. It begins exactly at startUs, on the same clock as log.wpilog. 404 says why there is none.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The file

As `application/octet-stream`.

[Errors](../index.md#errors): `401`, `403`, `404`

## Fetch the robot's own log of a recording, or try once more

```http
POST /api/v1/robot/recordings/{id}/own-log
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: The recording, whose ownLog says how it goes

It is [RobotRecording](shapes.md#robotrecording).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`
