---
title: "API: sign-in, accounts and invites"
description: "Galaxia FMS API: signing an app in, accounts, invites and the record of who did what."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: sign-in, accounts and invites

Signing an app in, accounts, invites and the record of who did what. The address, signing in and errors are on [The API](../index.md).

## Sign an app in

```http
POST /api/v1/auth/login
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `username` | string | yes |  |
| `password` | string | yes |  |
| `device` | string |  | What the device is called |

**Answer `200`**: Signed in; the token is shown this once

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `token` | string | yes |  |
| `account` | [Account](shapes.md#account) | yes |  |
| `field` | [FieldRef](shapes.md#fieldref) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `429`, `503`

## Make the field's first account, an admin

```http
POST /api/v1/auth/setup
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `username` | string | yes |  |
| `password` | string | yes |  |
| `name` | string |  |  |
| `device` | string |  |  |
| `code` | string |  | The setup code shown on the field's own computer; not needed on it |
| `fieldName` | string |  |  |
| `signInRequired` | boolean |  | Whether the FMS's own pages need a login. Default `true` |

**Answer `200`**: Signed in; the token is shown this once

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `token` | string | yes |  |
| `account` | [Account](shapes.md#account) | yes |  |
| `field` | [FieldRef](shapes.md#fieldref) | yes |  |

[Errors](../index.md#errors): `400`, `404`, `409`, `429`, `503`

## What an invite is for

```http
POST /api/v1/auth/invite
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `code` | string | yes |  |

**Answer `200`**: The invite

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `role` | [Role](shapes.md#role) | yes |  |
| `roleName` | string | yes |  |
| `team` | integer | yes |  |
| `name` | string | yes |  |
| `expiresAt` | time | yes |  |
| `field` | [FieldRef](shapes.md#fieldref) | yes |  |

[Errors](../index.md#errors): `400`, `404`, `429`

## Make an account with an invite, and sign in

```http
POST /api/v1/auth/join
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `code` | string | yes |  |
| `username` | string | yes |  |
| `password` | string | yes |  |
| `name` | string |  |  |
| `device` | string |  |  |

**Answer `200`**: Signed in; the token is shown this once

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `token` | string | yes |  |
| `account` | [Account](shapes.md#account) | yes |  |
| `field` | [FieldRef](shapes.md#fieldref) | yes |  |

[Errors](../index.md#errors): `400`, `404`, `429`, `503`

## Ask for an account, which an admin approves

```http
POST /api/v1/auth/request
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `username` | string | yes |  |
| `password` | string | yes |  |
| `name` | string |  |  |
| `team` | integer |  |  |
| `device` | string |  |  |

**Answer `202`**: Asked

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `pending` | boolean | yes |  |

[Errors](../index.md#errors): `400`, `409`, `429`, `503`

## Sign out

```http
POST /api/v1/auth/logout
```

**Answer `204`**: Done

[Errors](../index.md#errors): `401`

## Change the name of the own account

```http
POST /api/v1/auth/profile
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string | yes |  |

**Answer `200`**: The account

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `account` | [Account](shapes.md#account) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `409`

## Change the own password

```http
POST /api/v1/auth/password
```

Signs the account out on its other devices.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `current` | string | yes |  |
| `password` | string | yes |  |

**Answer `204`**: Done

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `429`, `503`

## Where the own account is signed in

```http
GET /api/v1/auth/sessions
```

**Answer `200`**: The sign-ins

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `sessions` | list of [SignIn](shapes.md#signin) | yes |  |

[Errors](../index.md#errors): `401`

## Sign the own account out on one device

```http
DELETE /api/v1/auth/sessions/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `204`**: Done

[Errors](../index.md#errors): `400`, `401`, `404`

## The devices somebody is signed in on, with what they may do

```http
GET /api/v1/auth/devices
```

Needs the accounts permission. For what decides which device may reach what on the field's network.

**Answer `200`**: The devices

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `devices` | list of [SignedInDevice](shapes.md#signedindevice) | yes |  |

[Errors](../index.md#errors): `401`, `403`

## An address that opens one of the FMS pages signed in

```http
POST /api/v1/auth/web-session
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `path` | string | yes | Such as /setup/settings |

**Answer `200`**: The address, good once and for a minute

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `url` | string | yes |  |

[Errors](../index.md#errors): `400`, `401`

## Every account

```http
GET /api/v1/accounts
```

This and everything below /accounts, /invites and /audit needs the accounts permission.

**Answer `200`**: The accounts

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `accounts` | list of [Account](shapes.md#account) | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Make an account

```http
POST /api/v1/accounts
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `username` | string | yes |  |
| `password` | string | yes |  |
| `name` | string |  |  |
| `role` | [Role](shapes.md#role) | yes |  |
| `team` | integer |  | Needed for the team role |
| `extra` | [Permissions](shapes.md#permissions) |  |  |
| `ends` | string |  | When it stops by itself, as in PATCH. Not for an admin |

**Answer `201`**: The account

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `account` | [Account](shapes.md#account) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `409`, `503`

## Change, turn off or approve an account

```http
PATCH /api/v1/accounts/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  |  |
| `role` | [Role](shapes.md#role) |  |  |
| `team` | integer |  | Needed for the team role |
| `extra` | [Permissions](shapes.md#permissions) |  |  |
| `withheld` | [Permissions](shapes.md#permissions) |  |  |
| `permissions` | object of boolean |  | Single permissions to give or take away, whatever the role says, such as {"robot": false}. An account always keeps view, stop and stop\_own if its role has them, and an admin has everything |
| `disabled` | boolean |  |  |
| `pending` | boolean |  | false approves the account |
| `ends` | string |  | When the account stops by itself: "" for never, "tonight" for 5:00 at the end of this evening, "week" for a week after that, or a time such as 2027-01-31T18:00:00Z. Not for an admin |

**Answer `200`**: The account

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `account` | [Account](shapes.md#account) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`

## Delete an account

```http
DELETE /api/v1/accounts/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `204`**: Done

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`

## Give an account a new password

```http
POST /api/v1/accounts/{id}/password
```

Signs it out everywhere.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `password` | string | yes |  |

**Answer `204`**: Done

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `503`

## Where an account is signed in

```http
GET /api/v1/accounts/{id}/sessions
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `200`**: The sign-ins

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `sessions` | list of [SignIn](shapes.md#signin) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Sign an account out on one device

```http
DELETE /api/v1/accounts/{id}/sessions/{session}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |
| `session` | address | integer | yes |  |

**Answer `204`**: Done

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## The invites that can still be used

```http
GET /api/v1/invites
```

**Answer `200`**: The invites

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `invites` | list of [Invite](shapes.md#invite) | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Make an invite

```http
POST /api/v1/invites
```

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  |  |
| `role` | [Role](shapes.md#role) | yes |  |
| `team` | integer |  | Needed for the team role |
| `extra` | [Permissions](shapes.md#permissions) |  |  |
| `maxUses` | integer |  | Default `1` |
| `hours` | integer |  | How long the code works. Default `24` |
| `ends` | string |  | When each account made with it stops by itself: "" for never, "tonight" for 5:00 at the end of this evening, "week" for a week after that, or a time such as 2027-01-31T18:00:00Z. Not for an admin |

**Answer `201`**: The invite; its code and link are shown this once

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `invite` | [Invite](shapes.md#invite) | yes |  |
| `code` | string | yes |  |
| `link` | string | yes | For a QR code the app reads |

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Withdraw an invite

```http
DELETE /api/v1/invites/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `204`**: Done

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Who did what, newest first

```http
GET /api/v1/audit
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `limit` | query | integer |  | From 1 to 500. Default `100` |
| `before` | query | integer |  | The id of an entry; answers with older ones |

**Answer `200`**: The activity log

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `entries` | list of [AuditEntry](shapes.md#auditentry) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`

## Give an account that ends more time

```http
POST /api/v1/accounts/{id}/extend
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `hours` | integer | yes | From 1 to 12 |

**Answer `200`**: The account now

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `account` | [Account](shapes.md#account) | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Make an invite for each name on a list

```http
POST /api/v1/invites/team
```

All of them, or none. Each is for one person. Not for admins and mentors.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `role` | [Role](shapes.md#role) | yes |  |
| `team` | integer |  | Needed for the team role |
| `names` | list of string | yes |  |
| `hours` | integer |  | How long the codes work. Default `24` |
| `ends` | string |  | When their accounts stop by themselves, as in /api/v1/invites |

**Answer `201`**: The invites in the order of the names; codes and links are shown this once

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `invites` | list of object | yes |  |
| `invites[].invite` | [Invite](shapes.md#invite) | yes |  |
| `invites[].code` | string | yes |  |
| `invites[].link` | string | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `409`
