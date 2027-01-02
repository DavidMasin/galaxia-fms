---
title: "API: field devices"
description: "Galaxia FMS API: field devices, their jobs, firmware and moving parts."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: field devices

Field devices, their jobs, firmware and moving parts. The address, signing in and errors are on [The API](../index.md).

## The WebSocket connection of a field device

```http
GET /api/v1/devices/ws
```

For field devices, not for API clients. JSON text frames, starting with a hello that carries the id and the token of the device. The messages are in [devices](../../devices.md) (WebSocket).

Needs no login.

**Answer `101`**: Switching to the WebSocket protocol

[Errors](../index.md#errors): `503`

## A field device announces or updates its manifest

```http
PUT /api/v1/devices/{id}/manifest
```

For field devices that cannot hold a connection open. See [devices](../../devices.md) (HTTP).

Needs the device's own token, sent as `Authorization: Bearer <token>`.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Send**

It is object.

**Answer `200`**: The manifest was taken

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `approved` | boolean | yes | False while the device waits for approval |

[Errors](../index.md#errors): `400`, `401`, `403`, `413`, `422`, `503`

## A field device reports one input

```http
POST /api/v1/devices/{id}/in/{ch}
```

Needs the device's own token, sent as `Authorization: Bearer <token>`.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `ch` | address | string | yes | The id of one of the input channels of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `v` | anything | yes | The value; a number, or text for a text channel |
| `seq` | integer |  |  |
| `conf` | number |  | Confidence from 0 to 1 |
| `ts` | integer |  |  |

**Answer `204`**: The input was taken

[Errors](../index.md#errors): `400`, `401`, `403`, `413`, `422`, `503`

## A field device asks what its outputs should show

```http
GET /api/v1/devices/{id}/out
```

Answers at once when since is missing or is not the current number of the device; otherwise waits up to wait seconds for a change.

Needs the device's own token, sent as `Authorization: Bearer <token>`.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `since` | query | integer |  | The seq of the last answer the device has |
| `wait` | query | integer |  | Seconds to wait for a change, at most 60. From 0 to 60 |

**Answer `200`**: Every output in force; a channel missing from outputs is off

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `seq` | integer | yes |  |
| `outputs` | object of object | yes | Channel id to output command ([devices](../../devices.md)) |
| `commands` | list of object |  |  |
| `commands[].do` | one of `identify`, `reboot` |  |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `503`

## Every field device and how it is doing

```http
GET /api/v1/devices
```

For people and programs. health says in plain words what is wrong with a device and what to do about it.

**Answer `200`**: The devices, and how many need a look

It is [DeviceList](shapes.md#devicelist).

[Errors](../index.md#errors): `401`, `403`, `500`

## One device, with what happened to it lately

```http
GET /api/v1/devices/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `401`, `403`, `404`

## Change what people say about a device

```http
PATCH /api/v1/devices/{id}
```

Fields left out keep their value. mapX and mapY go together, from 0 to 1; onMap false takes the device off the map.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  |  |
| `place` | string |  | Where it is, in words: Station R1, Red side |
| `notes` | string |  |  |
| `required` | boolean |  | No match starts while it is not connected |
| `mapX` | number |  | From 0 to 1 |
| `mapY` | number |  | From 0 to 1 |
| `onMap` | boolean |  |  |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Take a device's jobs away and forget it

```http
DELETE /api/v1/devices/{id}
```

If it connects again it is a new device. Refused during a match.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `204`**: It is gone

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Let a waiting device in

```http
POST /api/v1/devices/{id}/approve
```

Only after a person has recognised the device: from then on what it sends counts.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Refuse a device from now on

```http
POST /api/v1/devices/{id}/block
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Let a blocked device wait to be let in again

```http
POST /api/v1/devices/{id}/unblock
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Make a device blink

```http
POST /api/v1/devices/{id}/identify
```

Only one that was let in: a device without a job does nothing, so letting it in first is harmless.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Restart a device

```http
POST /api/v1/devices/{id}/restart
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Clear the faults of a stop device

```http
POST /api/v1/devices/{id}/clear-faults
```

Refused while the stop is still pressed or the device is away.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Accept the new key of a device that was erased

```http
POST /api/v1/devices/{id}/accept-key
```

Only when a person knows that it is the same board.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Ask a device to load a firmware file

```http
POST /api/v1/devices/{id}/update
```

The file has to be stored first. Only for a device with canUpdate, and never during a match.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `file` | string | yes |  |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Give a device the jobs of another one

```http
POST /api/v1/devices/{id}/copy
```

With mirror, alliances and stations are those of the other side of the field.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `from` | string | yes |  |
| `mirror` | boolean |  |  |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Which channel of a new device would take over from which one of this device

```http
GET /api/v1/devices/{id}/replacement/{new}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `new` | address | string | yes | The id of the device that takes over |

**Answer `200`**: The plan

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `channels` | list of object | yes |  |
| `channels[].channel` | string | yes |  |
| `channels[].name` | string | yes |  |
| `channels[].type` | string | yes |  |
| `channels[].to` | string | yes | Empty if nothing fits |
| `channels[].choices` | list of string | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## Let a new device take over from this one, which is then forgotten

```http
POST /api/v1/devices/{id}/replacement/{new}
```

The new device gets the name, the place and the jobs in every game and field profile. Refused during a match.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `new` | address | string | yes | The id of the device that takes over |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `channels` | object of string |  | The channel of the new device for a channel of the old one, where the plan is not right |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## The jobs a channel can have in the active game

```http
GET /api/v1/devices/{id}/channels/{channel}/jobs
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `channel` | address | string | yes | The id of one of the channels of the device |

**Answer `200`**: The jobs, the one the channel is made for first

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `jobs` | list of [DeviceJob](shapes.md#devicejob) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## Give a channel a job, in place of the one it has

```http
PUT /api/v1/devices/{id}/channels/{channel}/job
```

answers holds an answer for each question of the job, by the question's id. Refused during a match.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `channel` | address | string | yes | The id of one of the channels of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `job` | string | yes |  |
| `answers` | object |  |  |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Take a channel's job away

```http
DELETE /api/v1/devices/{id}/channels/{channel}/job
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `channel` | address | string | yes | The id of one of the channels of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Make an output show itself for four seconds

```http
POST /api/v1/devices/{id}/channels/{channel}/show
```

Refused during a match, and for an output that moves something.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `channel` | address | string | yes | The id of one of the channels of the device |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Move a moving part while a person holds a button

```http
POST /api/v1/devices/{id}/channels/{channel}/move
```

Send it four times a second for as long as the button is held, and once with level 0 when it is let go: after 0.7 seconds of silence the part stops.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `channel` | address | string | yes | The id of one of the channels of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `level` | number | yes | From 0 to 1 |

**Answer `204`**: It was told to move

[Errors](../index.md#errors): `400`, `401`, `403`

## Store whether a channel worked when a person tried it

```http
POST /api/v1/devices/{id}/channels/{channel}/checked
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | The id of the device |
| `channel` | address | string | yes | The id of one of the channels of the device |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `ok` | boolean | yes |  |

**Answer `200`**: The device as it is now

It is [DeviceAnswer](shapes.md#deviceanswer).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Start trying devices by hand

```http
POST /api/v1/device-check
```

Until it ends, the buttons of these devices do nothing to the field; stops and aborting a match always work. checking of each channel says how far it is. It ends when a match begins, or after ten quiet minutes. No devices means all of them.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `devices` | list of string |  |  |

**Answer `200`**: The devices that are being tried

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `devices` | list of string | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## End it

```http
DELETE /api/v1/device-check
```

**Answer `204`**: It ended

[Errors](../index.md#errors): `401`, `403`

## Let the moving parts move again

```http
POST /api/v1/device-motion/allow
```

After a stop, and after each start of the FMS. A person has looked at the field first. Needs the devices or the run\_matches permission.

**Answer `200`**: Whether they may move now

It is [DeviceMotion](shapes.md#devicemotion).

[Errors](../index.md#errors): `401`, `403`, `409`

## Stop every moving part

```http
POST /api/v1/device-motion/stop
```

They stay still until somebody allows them to move. Needs the stop permission. It does not stop robots.

**Answer `200`**: Whether they may move now

It is [DeviceMotion](shapes.md#devicemotion).

[Errors](../index.md#errors): `401`, `403`

## The ready-made devices somebody can build

```http
GET /api/v1/device-kits
```

A kit's id is the kind that a device built from it has. galaxia-device-setup loads the board.

**Answer `200`**: Every kit, by group

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `kits` | list of object | yes |  |
| `kits[].id` | string | yes |  |
| `kits[].title` | string | yes |  |
| `kits[].group` | string | yes |  |
| `kits[].summary` | string | yes |  |
| `kits[].place` | string | yes | station, alliance or field; empty for anywhere |
| `kits[].boards` | list of string | yes | The best one first |
| `kits[].volts` | integer | yes | The supply it needs besides the board's own; 0 for none |
| `kits[].amps` | integer | yes |  |
| `kits[].parts` | list of object | yes |  |
| `kits[].parts[].name` | string | yes |  |
| `kits[].parts[].optional` | boolean | yes |  |
| `kits[].notes` | list of string | yes | What to look out for |
| `kits[].withoutFms` | string | yes | What it does while the FMS is out of reach |

[Errors](../index.md#errors): `401`, `403`

## The stored firmware files

```http
GET /api/v1/device-firmware
```

**Answer `200`**: The files, newest first

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `files` | list of [FirmwareFile](shapes.md#firmwarefile) | yes |  |

[Errors](../index.md#errors): `401`, `403`, `500`

## A firmware file, as a device fetches it

```http
GET /api/v1/device-firmware/{file}
```

Open to anyone on the field network, because a board has no login.

Needs no login.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `file` | address | string | yes | A name of letters, digits, dashes and dots that ends in .bin |

**Answer `200`**: The file

As `application/octet-stream`.

**Answer `206`**: A part of it

As `application/octet-stream`.

[Errors](../index.md#errors): `400`, `404`

## Store a firmware file

```http
PUT /api/v1/device-firmware/{file}
```

The body is the program of an ESP32 board, at most 8 MB.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `file` | address | string | yes | A name of letters, digits, dashes and dots that ends in .bin |

**Send**

As `application/octet-stream`.

**Answer `200`**: It is stored

It is [FirmwareFile](shapes.md#firmwarefile).

[Errors](../index.md#errors): `400`, `401`, `403`, `500`

## Delete a firmware file

```http
DELETE /api/v1/device-firmware/{file}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `file` | address | string | yes | A name of letters, digits, dashes and dots that ends in .bin |

**Answer `204`**: It is gone

[Errors](../index.md#errors): `400`, `401`, `403`, `404`
