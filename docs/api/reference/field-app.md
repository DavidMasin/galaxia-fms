---
title: "API: Galaxia Field"
description: "Galaxia FMS API: a fixed list of routes that the FMS passes on to Galaxia Field."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: Galaxia Field

A fixed list of routes that the FMS passes on to Galaxia Field. The address, signing in and errors are on [The API](../index.md).

## The field app's GET /api/state

```http
GET /api/v1/field-app/state
```

Passed on to the field app on the same computer. Needs a sign-in with the view permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/events

```http
GET /api/v1/field-app/events
```

Passed on to the field app on the same computer. Needs a sign-in with the view permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/timer

```http
GET /api/v1/field-app/timer
```

Passed on to the field app on the same computer. Needs a sign-in with the view permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/timer

```http
POST /api/v1/field-app/timer
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/plan/{mode}

```http
GET /api/v1/field-app/plan/{mode}
```

Passed on to the field app on the same computer. Needs a sign-in with the view permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `mode` | address | string | yes |  |

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/preflight/{mode}

```http
GET /api/v1/field-app/preflight/{mode}
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `mode` | address | string | yes |  |

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/health

```http
GET /api/v1/field-app/health
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/network

```http
GET /api/v1/field-app/network
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/mode

```http
POST /api/v1/field-app/mode
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/cancel

```http
POST /api/v1/field-app/cancel
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/confirm

```http
POST /api/v1/field-app/confirm
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/dismiss

```http
POST /api/v1/field-app/dismiss
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/undo

```http
POST /api/v1/field-app/undo
```

Passed on to the field app on the same computer. Needs a sign-in with the field\_mode permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/fix/{mode}/{fix}

```http
POST /api/v1/field-app/fix/{mode}/{fix}
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `mode` | address | string | yes |  |
| `fix` | address | string | yes |  |

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/health/reset

```http
POST /api/v1/field-app/health/reset
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/switch/identify

```http
POST /api/v1/field-app/switch/identify
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/radio

```http
GET /api/v1/field-app/radio
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/radio/robot/check

```http
POST /api/v1/field-app/radio/robot/check
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/radio/robot/program

```http
POST /api/v1/field-app/radio/robot/program
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/radio/galaxia

```http
POST /api/v1/field-app/radio/galaxia
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/radio/field

```http
POST /api/v1/field-app/radio/field
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/automation

```http
GET /api/v1/field-app/automation
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/automation/preview

```http
POST /api/v1/field-app/automation/preview
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/automation/add

```http
POST /api/v1/field-app/automation/add
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/automation/remove

```http
POST /api/v1/field-app/automation/remove
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's PUT /api/network/port/{port}

```http
PUT /api/v1/field-app/network/port/{port}
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `port` | address | string | yes |  |

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's PUT /api/network/device/{mac}

```http
PUT /api/v1/field-app/network/device/{mac}
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `mac` | address | string | yes |  |

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/network/apply

```http
POST /api/v1/field-app/network/apply
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/network/confirm

```http
POST /api/v1/field-app/network/confirm
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's GET /api/internet/steps

```http
GET /api/v1/field-app/internet/steps
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/internet

```http
POST /api/v1/field-app/internet
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/internet/check

```http
POST /api/v1/field-app/internet/check
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`

## The field app's POST /api/internet/fix/{fix}

```http
POST /api/v1/field-app/internet/fix/{fix}
```

Passed on to the field app on the same computer. Needs a sign-in with the settings permission.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `fix` | address | string | yes |  |

**Any other answer**: What the field app answers

[Errors](../index.md#errors): `401`, `403`, `502`
