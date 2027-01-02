---
title: "API: cameras"
description: "Galaxia FMS API: the field's cameras."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: cameras

The field's cameras. The address, signing in and errors are on [The API](../index.md).

## The field's cameras and their recordings

```http
GET /api/v1/cameras
```

As the computer that collects the pictures reports them (galaxia-camera, in field-devices/camera). The pictures and videos themselves stay on that computer.

**Answer `200`**: The cameras

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `receivers` | list of [CameraReport](shapes.md#camerareport) with more | yes | One for each computer that collects pictures |
| `receivers[].address` | string | yes |  |
| `receivers[].lastSeen` | time | yes |  |
| `receivers[].live` | boolean | yes | It reported in the last seconds |
| `receivers[].here` | boolean | yes | The request came from this computer |
| `total` | integer | yes | Cameras that should be there |
| `live` | integer | yes | Cameras that send pictures now |
| `recording` | boolean | yes |  |
| `problems` | list of string | yes |  |

[Errors](../index.md#errors): `401`

## Report cameras

```http
POST /api/v1/cameras
```

Sent every two seconds by the computer that collects the pictures. The report replaces that computer's last one, and is kept only in memory. Any role may send it.

**Send**

It is [CameraReport](shapes.md#camerareport).

**Answer `204`**: Taken

[Errors](../index.md#errors): `400`, `401`, `415`

## The newest picture of a camera

```http
GET /api/v1/cameras/{address}/{name}/picture
```

Needs the field\_mode permission and a sign-in, also while the FMS has no passwords, because people are on the pictures. The FMS passes the picture on and keeps nothing. The computer that collects the pictures has to let the FMS's computer look (its -viewers), unless it is the same computer.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `address` | address | string | yes | The receiver's address |
| `name` | address | string | yes |  |

**Answer `200`**: The picture

As `image/jpeg`.

[Errors](../index.md#errors): `401`, `403`, `404`, `502`
