---
title: "API: automations and the field's outputs"
description: "Galaxia FMS API: what the field does by itself, and switching its outputs off."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: automations and the field's outputs

What the field does by itself, and switching its outputs off. The address, signing in and errors are on [The API](../index.md).

## What the field does by itself, and how it stands

```http
GET /api/v1/automations
```

Every automation in words, whether it runs, when it last started; the moving parts and what keeps them still; the field checks before a match; and the messages for the people running the field. The events automation.\*, motion.\*, outputs.off and field.\* say when to ask again.

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `401`, `403`

## What the automations did lately, newest first

```http
GET /api/v1/automations/log
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `limit` | query | integer |  | From 1 to 500. Default `100` |

**Answer `200`**: The log

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `entries` | list of object | yes |  |
| `entries[].seq` | integer | yes |  |
| `entries[].time` | time | yes |  |
| `entries[].kind` | one of `started`, `step`, `done`, `ended`, `failed`, `skipped`, `person` | yes |  |
| `entries[].automation` | string |  |  |
| `entries[].name` | string |  |  |
| `entries[].text` | string | yes |  |
| `entries[].phase` | string |  |  |
| `entries[].matchTime` | number |  |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## Pause every automation

```http
POST /api/v1/automations/pause
```

Ends the ones that run and starts no more until resumed. Needs the stop, run\_matches or devices permission.

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Let the automations go on

```http
POST /api/v1/automations/resume
```

Needs the run\_matches or devices permission.

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Start an automation

```http
POST /api/v1/automations/{id}/run
```

As if its button was pressed. Needs the run\_matches or devices permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## End an automation that is running

```http
POST /api/v1/automations/{id}/end
```

What it moved stops. Needs the stop, run\_matches or devices permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Switch an automation on

```http
POST /api/v1/automations/{id}/on
```

Needs the devices permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Switch an automation off

```http
POST /api/v1/automations/{id}/off
```

Needs the devices permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Switch every output off, or let them work again

```http
POST /api/v1/field_control/outputs
```

Every lamp, sound and motor of the field devices goes off and stays off. Stops go on working. Switching off needs the stop, run\_matches or devices permission; back on, run\_matches or devices.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `off` | boolean | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Tell the people around the field

```http
POST /api/v1/field_control/signal
```

volunteers may enter, field\_reset (it is safe for everyone), or field\_closed again. Not while a match is in progress. Needs the run\_matches, referee or devices permission.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `signal` | one of `volunteers`, `field_reset`, `field_closed` | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`

## Put a message away

```http
POST /api/v1/field_control/dismiss
```

On every page and app. seq 0 puts all of them away. Needs the stop, run\_matches or devices permission.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `seq` | integer | yes |  |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `415`

## Ignore a field check for this match

```http
POST /api/v1/field_control/checks/{id}/ignore
```

It counts again with the next match. Needs the run\_matches or devices permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes |  |

**Send** (may be left out)

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `ignore` | boolean |  | Default `true` |

**Answer `200`**: How everything stands now

It is [FieldControl](shapes.md#fieldcontrol).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `415`
