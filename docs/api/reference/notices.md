---
title: "API: notices"
description: "Galaxia FMS API: the list of what somebody at the field should know now."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: notices

The list of what somebody at the field should know now. The address, signing in and errors are on [The API](../index.md).

## What somebody at the field should know now

```http
GET /api/v1/notices
```

The notices of the evening that whoever asks may see, newest first. A notice is told once and stays until it is over. It changes nothing at the field and does not say that a robot is stopped.

**Answer `200`**: The notices

It is [Notices](shapes.md#notices).

[Errors](../index.md#errors): `401`, `403`

## Remember that an account has looked at the notices

```http
POST /api/v1/notices/seen
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `id` | integer | yes | The newest notice that was looked at |

**Answer `200`**: The newest one this account has looked at now; 0 without an account

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `seen` | integer | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## The notices as they come

```http
GET /api/v1/notices/ws
```

A websocket. The message `notices` has the newest 50 in the shape of `GET /api/v1/notices`, at once and after each change. The app gets the same message on `/api/v1/app/live`. The part of the app that listens on a locked phone answers `{"type": "told", "data": {"id": 1767024000000}}` once it has shown one, so that Apple is not asked too.

**Answer `101`**: The websocket is open

[Errors](../index.md#errors): `401`, `403`

## How this field can tell the phone that asks while its app is closed

```http
GET /api/v1/notices/phone
```

Only for the app, with the token of its own sign-in, as the other requests under this path.

**Answer `200`**: What this field can do for the phone

It is [PhoneNotices](shapes.md#phonenotices).

[Errors](../index.md#errors): `401`, `403`

## Give the field the phone's push token

```http
POST /api/v1/notices/phone
```

It is kept with the app's sign-in and ends with it. A field without a key for Apple does not keep it.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `token` | string | yes | The token in hexadecimal digits |

**Answer `200`**: What this field can do for the phone

It is [PhoneNotices](shapes.md#phonenotices).

[Errors](../index.md#errors): `400`, `401`, `403`

## Tell this phone nothing more while its app is closed

```http
DELETE /api/v1/notices/phone
```

**Answer `200`**: What this field can do for the phone

It is [PhoneNotices](shapes.md#phonenotices).

[Errors](../index.md#errors): `401`, `403`

## Get a token that can only listen to `/api/v1/notices/ws`

```http
POST /api/v1/notices/phone/key
```

The one that this phone had before stops working. It ends with the app's sign-in.

**Answer `200`**: The token, which is not shown again

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `token` | string | yes |  |

[Errors](../index.md#errors): `401`, `403`
