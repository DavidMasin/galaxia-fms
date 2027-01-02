---
title: "API: driver practice"
description: "Galaxia FMS API: practice runs, drills and what the field is used for."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: driver practice

Practice runs, drills and what the field is used for. The address, signing in and errors are on [The API](../index.md).

## How driver practice stands

```http
GET /api/v1/practice
```

Practice is one or more robots driving alone, without a schedule: a whole match, one part of it, or free driving. The answer is also sent as the message "practice" of the live websocket, when anything but the times in it changes.

**Answer `200`**: How practice stands

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `401`, `403`

## Set what is practised

```http
POST /api/v1/practice/setup
```

Puts practice on the field in place of the match that waits there; nothing starts. Fields that are left out stay as they were. While no team was ever named, the rest is only kept for later. A team that is not on the team list is added to it. Refused with 409 while a match or a run is going on, or while the result of a match is not committed. Needs the run\_matches or the practice permission.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `teams` | object of integer |  | Team number by station such as R1; stations that are not named stay empty |
| `part` | string |  | The id of one of the parts |
| `driver` | string |  |  |
| `freeMinutes` | integer |  | When free driving ends by itself. At least 1 |

**Answer `200`**: How practice stands now

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Start the run

```http
POST /api/v1/practice/start
```

It starts for the same reasons, and is refused for the same reasons, as a match. Right after a run it starts the next one with the same setup. Needs the run\_matches or the practice permission.

**Answer `200`**: How practice stands now

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `401`, `403`, `409`

## End the run

```http
POST /api/v1/practice/stop
```

Ends it as a match is aborted: every robot stops. Needs the run\_matches, practice or stop permission.

**Answer `200`**: How practice stands now

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `401`, `403`, `409`

## Make the next run ready

```http
POST /api/v1/practice/next
```

The same teams and part again. It does not start it. Needs the run\_matches or the practice permission.

**Answer `200`**: How practice stands now

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `401`, `403`, `409`

## Mark this moment of the run

```http
POST /api/v1/practice/mark
```

Keeps the seconds since the start, to find the moment again. Needs the run\_matches, practice or score permission.

**Answer `200`**: How practice stands now

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `401`, `403`, `409`

## Take the last mark back

```http
DELETE /api/v1/practice/mark
```

Needs the run\_matches, practice or score permission.

**Answer `200`**: How practice stands now

It is [Practice](shapes.md#practice).

[Errors](../index.md#errors): `401`, `403`, `409`

## The practice runs there have been, the latest first

```http
GET /api/v1/practice/runs
```

Without a sign-in, on a field with accounts, driver and note are empty.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `team` | query | integer |  | Only runs of this team |
| `limit` | query | integer |  | At most 1000. Default `100` |

**Answer `200`**: The runs

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `runs` | list of [PracticeRun](shapes.md#practicerun) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## Correct the driver or the note of a run

```http
PATCH /api/v1/practice/runs/{id}
```

Needs the run\_matches or the practice permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `driver` | string |  |  |
| `note` | string |  |  |

**Answer `200`**: The run now

It is [PracticeRun](shapes.md#practicerun).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Delete a run

```http
DELETE /api/v1/practice/runs/{id}
```

Needs the run\_matches or the practice permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `204`**: It is deleted

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`

## What the field is used for

```http
GET /api/v1/field-use
```

It decides only which pages and buttons are shown first; everything works with any use.

**Answer `200`**: The use

It is [FieldUse](shapes.md#fielduse).

[Errors](../index.md#errors): `401`, `403`

## Choose what the field is used for

```http
PUT /api/v1/field-use
```

Needs the settings permission.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `use` | one of `programming`, `practice`, `event` | yes |  |

**Answer `200`**: The use now

It is [FieldUse](shapes.md#fielduse).

[Errors](../index.md#errors): `400`, `401`, `403`

## The drills, and the field's sensors and lamps that one can use

```http
GET /api/v1/practice/drills
```

**Answer `200`**: The drills

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `drills` | list of [Drill](shapes.md#drill) | yes |  |
| `removed` | list of object | yes | Those that were taken off the list and can be brought back |
| `removed[].id` | string | yes |  |
| `removed[].name` | string | yes |  |
| `sensors` | list of [DrillChannel](shapes.md#drillchannel) | yes |  |
| `lamps` | list of [DrillChannel](shapes.md#drillchannel) | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Make a drill, or change one

```http
POST /api/v1/practice/drills
```

Needs the run\_matches or the practice permission. Without an id it is a new one. When what the drill asks changes, its version goes up and results count from there. A lamp that may be a moving part is refused.

**Send**

It is [Drill](shapes.md#drill).

**Answer `200`**: The drill as it was stored

It is [Drill](shapes.md#drill).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`

## Take a drill off the list; its runs stay

```http
DELETE /api/v1/practice/drills/{id}
```

Needs the run\_matches or the practice permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `204`**: It is off the list

[Errors](../index.md#errors): `401`, `403`, `404`, `409`

## Bring a drill back that was taken off the list

```http
POST /api/v1/practice/drills/{id}/restore
```

Needs the run\_matches or the practice permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `204`**: It is on the list

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`

## How a driver does over time

```http
GET /api/v1/practice/progress
```

Needs a sign-in once the field has accounts, also when everybody may watch.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `driver` | query | string |  | The driver, in any case of letters. Without it only the list of drivers has something in it |

**Answer `200`**: The progress

It is [PracticeProgress](shapes.md#practiceprogress).

[Errors](../index.md#errors): `401`, `403`

## The practice runs as a table for a spreadsheet, the latest first

```http
GET /api/v1/practice/runs.csv
```

Needs a sign-in once the field has accounts, also when everybody may watch.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `driver` | query | string |  | Only runs of this driver |
| `team` | query | integer |  | Only runs of this team |

**Answer `200`**: The table, with a first line of column names

As `text/csv`.

[Errors](../index.md#errors): `400`, `401`, `403`
