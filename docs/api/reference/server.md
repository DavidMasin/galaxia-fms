---
title: "API: the server"
description: "Galaxia FMS API: the clock, health, this description as a file, who a request comes from, the field's name and the roles."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: the server

The clock, health, this description as a file, who a request comes from, the field's name and the roles. The address, signing in and errors are on [The API](../index.md).

## The server's clock

```http
GET /api/v1/time
```

For measuring how far a display's or device's clock is from the server's.

**Answer `200`**: Current time

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `t` | integer | yes | UTC milliseconds since 1970 |
| `us` | integer | yes | The same moment in UTC microseconds since 1970 |
| `iso` | time | yes |  |

## Whether the server is up and what it is doing

```http
GET /api/v1/health
```

**Answer `200`**: Health

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `status` | one of `ok` | yes |  |
| `uptimeSec` | integer | yes |  |
| `game` | string | yes | Id of the active game |
| `matchState` | [MatchState](shapes.md#matchstate) | yes |  |
| `lastEvent` | integer | yes | Sequence number of the latest event |

## This description

```http
GET /api/v1/openapi.yaml
```

**Answer `200`**: The OpenAPI description in YAML

As `application/yaml`.

## This description, as JSON

```http
GET /api/v1/openapi.json
```

**Answer `200`**: The OpenAPI description in JSON

It is object.

## Whether logins are needed, and who this request comes from

```http
GET /api/v1/auth
```

For a program to check its token, and for pages to show who is logged in. Always open.

**Answer `200`**: The answer

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `required` | boolean | yes | Whether logins are on |
| `identity` | null or object | yes |  |
| `identity.name` | string | yes | The username, admin, or the name of the token |
| `identity.role` | [Role](shapes.md#role) | yes |  |
| `identity.token` | boolean | yes | Identified by an API token rather than a login |
| `identity.permissions` | [Permissions](shapes.md#permissions) |  |  |
| `account` | null or [Account](shapes.md#account) |  | The account of a login; null for an API token |

[Errors](../index.md#errors): `401`

## Which field this is

```http
GET /api/v1/field
```

How an app recognises the field before signing in. Always open.

**Answer `200`**: The field

It is [Field](shapes.md#field).

## Name the field, and choose what needs a login

```http
PATCH /api/v1/field
```

Needs the accounts permission. What needs a login cannot change while a match runs.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  |  |
| `signInRequired` | boolean |  |  |
| `openReading` | boolean |  |  |

**Answer `200`**: The field

It is [Field](shapes.md#field).

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## What each role may do

```http
GET /api/v1/roles
```

Always open.

**Answer `200`**: The roles and permissions

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `roles` | list of object | yes |  |
| `permissions` | list of object | yes |  |

## How notices on phones are set up

```http
GET /api/v1/setup/phone_notices
```

**Answer `200`**: What is set up now

It is [PhoneNoticesSetup](shapes.md#phonenoticessetup).

[Errors](../index.md#errors): `401`, `403`

## Set the names of the field's Wi-Fi networks

```http
POST /api/v1/setup/phone_notices/wifi
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `wifi` | list of string | yes |  |

**Answer `200`**: What is set up now

It is [PhoneNoticesSetup](shapes.md#phonenoticessetup).

[Errors](../index.md#errors): `400`, `401`, `403`

## Put in the key for Apple's push service

```http
POST /api/v1/setup/phone_notices/key
```

Only from the field's own computer. No request gives the key out again.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `key` | string | yes | The text of the .p8 file |
| `keyId` | string | yes |  |
| `teamId` | string | yes |  |

**Answer `200`**: What is set up now

It is [PhoneNoticesSetup](shapes.md#phonenoticessetup).

[Errors](../index.md#errors): `400`, `401`, `403`

## Forget the key, and what Apple knows the phones by

```http
DELETE /api/v1/setup/phone_notices/key
```

**Answer `200`**: What is set up now

It is [PhoneNoticesSetup](shapes.md#phonenoticessetup).

[Errors](../index.md#errors): `401`, `403`

## Have Apple show the line on every phone that asked for it

```http
POST /api/v1/setup/phone_notices/try
```

**Answer `200`**: How many of the phones Apple took it for

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `sent` | integer | yes |  |
| `phones` | integer | yes |  |

[Errors](../index.md#errors): `401`, `403`, `409`, `502`
