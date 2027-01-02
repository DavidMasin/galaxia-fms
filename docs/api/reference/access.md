---
title: "API: who can reach what"
description: "Galaxia FMS API: the devices and computers on the field's network, and what each can reach."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: who can reach what

The devices and computers on the field's network, and what each can reach. The address, signing in and errors are on [The API](../index.md).

## Who can reach what

```http
GET /api/v1/access
```

Every person, computer, phone and device, and what each can reach. This and what is below it needs the accounts permission. Changes to a person go through /accounts/{id}.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `robot` | query | string |  | With 1 the robot is asked for its own list too, when its last answer is getting old. This answer does not wait for it; ask again after a few seconds |

**Answer `200`**: Everything as it is now

It is [Access](shapes.md#access).

[Errors](../index.md#errors): `401`, `403`, `500`

## Change what a device can reach

```http
PATCH /api/v1/access/devices/{mac}
```

What is not sent stays as it is.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `mac` | address | string | yes | The device's MAC address |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `name` | string |  |  |
| `things` | object of string |  | A choice for each thing to change, from the thing's choices |
| `computersFrom` | list of string |  | The MAC addresses that may open this computer, when "computers" is "chosen" |
| `preset` | string |  | A set of choices in place of what the device has |
| `skipsSignIn` | boolean |  | Never ask it to sign in on the Wi-Fi |
| `signOut` | boolean |  |  |
| `confirm` | boolean |  | Needed to take a device off the robot's list while that is on, which cuts it off at once. Without it the change is refused, and the error says what is lost |
| `ends` | string |  | When what is chosen for it ends by itself, and it is as everybody again: "", "tonight", "week" or a time, as for an account. A preset without it lasts until somebody changes it |

**Answer `200`**: Everything as it is now

It is [Access](shapes.md#access).

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## Set the robot up for its own list, or switch the list on or off

```http
POST /api/v1/access/robot
```

Normal mode only, and not while a match runs. One device is put on the list with PATCH /access/devices/{mac} and {"things": {"robot": "listed"}}, or taken off with "", and nothing else in that change. Both wait on the robot: a device up to 45 seconds, the list up to 95.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `action` | one of `prepare`, `on`, `off`, `look` | yes | look only asks the robot again |
| `confirm` | boolean |  | Needed for on while nothing but the field's own computer is on the list, so nobody could drive |

**Answer `200`**: Everything as it is now

It is [Access](shapes.md#access).

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## Try whether one computer can open another now

```http
POST /api/v1/access/try
```

It can take half a minute. It changes nothing.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `from` | string |  | The MAC address of the computer that tries, or empty for the field's |
| `to` | string | yes | The MAC address of the one to open |

**Answer `200`**: What came of it

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `answer` | one of `yes`, `no`, `unknown` | yes |  |
| `tried` | boolean | yes | Really tried, and not worked out from the rules |
| `asChosen` | boolean | yes | It agrees with the rule, or there is nothing to agree with |
| `text` | string | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## Let a computer that asks in, or take it off the list

```http
POST /api/v1/access/asking/{key}
```

A computer with galaxia-guard, or a driver station app, asks once; the code in the answer of /access must be the one on its screen.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `key` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `letIn` | boolean | yes |  |

**Answer `200`**: Everything as it is now

It is [Access](shapes.md#access).

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## Computers that ask to work on the robot, and those that were let in

```http
GET /api/v1/computers
```

Needs a sign-in with the let\_in, robot and robot\_code permissions to change anything, and let\_in to read. Passed on to the field app on the same computer.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `code` | query | string |  | Only the waiting one whose own screen shows this code |

**Answer `200`**: The computers as they are now

It is [Computers](shapes.md#computers).

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## Let a computer in to the robot, refuse it, or take it off

```http
POST /api/v1/computers/{key}
```

With letIn, the code and what it asks for have to be sent back as they were shown to the person, who compared the code with the one on that computer's own screen. Nobody gives more than they may do themselves. Taking one off that was let in needs confirm, since it may be driving.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `key` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `letIn` | boolean | yes |  |
| `code` | string |  | The code as it was shown |
| `wants` | list of string |  | What it asks for as it was shown; without it, robot |
| `ends` | string |  | Until when, as "tonight", "week" or a time; empty for until it is taken off; "own", with an owner, for as long as the admin has somebody's own laptop remembered. An admin's yes to a driver station has no end. Anybody else gives a week at most, or "own" |
| `owner` | string |  | The username of whose own computer it is, one of people in the answer |
| `confirm` | boolean |  |  |

**Answer `200`**: The computers as they are now

It is [Computers](shapes.md#computers).

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## What ends soon and concerns whoever asks

```http
GET /api/v1/access/ending
```

From a quarter of an hour before the end: one's own account and laptop, and those of others for whoever may give them more time. A computer stays in it past its end while the robot may be driving. See [access](../../access.md).

**Answer `200`**: What ends, the soonest first

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `now` | time | yes |  |
| `ending` | list of [AccessEnding](shapes.md#accessending) | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Give a computer that was let in more time at the robot

```http
POST /api/v1/computers/{key}/extend
```

From its end, or from now when that is over. For whoever may let it in.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `key` | address | string | yes |  |

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `hours` | integer | yes | From 1 to 12 |

**Answer `200`**: The computers as they are now

It is [Computers](shapes.md#computers).

[Errors](../index.md#errors): `400`, `401`, `403`, `502`

## Where a new computer starts, for a QR code

```http
GET /api/v1/join
```

Open to everybody on the network, without a sign-in. It says nothing of who is here.

**Answer `200`**: The page of the field app for a new computer

It is [JoinStart](shapes.md#joinstart).

[Errors](../index.md#errors): `502`
