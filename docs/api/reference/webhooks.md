---
title: "API: webhooks"
description: "Galaxia FMS API: adding webhooks and reading their delivery log."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: webhooks

Adding webhooks and reading their delivery log. The address, signing in and errors are on [The API](../index.md).

## The webhooks, without their secrets

```http
GET /api/v1/webhooks
```

Admin only, like every webhook route. Receivers are described in [webhooks](../../webhooks.md).

**Answer `200`**: The webhooks, and what a webhook can subscribe to

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `webhooks` | list of [Webhook](shapes.md#webhook) | yes |  |
| `outboxDepth` | integer | yes | Deliveries waiting to be sent, over all webhooks |
| `eventTypes` | list of object | yes |  |
| `eventTypes[].type` | string | yes |  |
| `eventTypes[].group` | string | yes |  |
| `eventTypes[].description` | string | yes |  |
| `eventTypes[].default` | boolean |  | Chosen for a new webhook |
| `eventTypes[].highRate` | boolean |  | Can come many times a second |
| `eventTypes[].planned` | boolean |  | Not published yet |
| `defaultEvents` | list of string | yes |  |

[Errors](../index.md#errors): `401`, `403`

## Add a webhook

```http
POST /api/v1/webhooks
```

**Send**

It is [WebhookChanges](shapes.md#webhookchanges).

**Answer `201`**: The new webhook, with its secret

It is [Webhook](shapes.md#webhook).

[Errors](../index.md#errors): `400`, `401`, `403`

## One webhook, with its secret

```http
GET /api/v1/webhooks/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `200`**: The webhook

It is [Webhook](shapes.md#webhook).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Change a webhook

```http
PUT /api/v1/webhooks/{id}
```

Fields left out keep their value. Deliveries already waiting go to the new URL with the new secret.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Send**

It is [WebhookChanges](shapes.md#webhookchanges).

**Answer `200`**: The webhook as it is now

It is [Webhook](shapes.md#webhook).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Delete a webhook, its outbox and its delivery log

```http
DELETE /api/v1/webhooks/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `204`**: Deleted

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Give a webhook a new random secret

```http
POST /api/v1/webhooks/{id}/secret
```

Deliveries already waiting are signed with it from their next attempt.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `200`**: The webhook, with its new secret

It is [Webhook](shapes.md#webhook).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Send a test delivery

```http
POST /api/v1/webhooks/{id}/test
```

An event of type webhook.test, sent even while the webhook is disabled.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `202`**: The delivery, queued

It is [WebhookDelivery](shapes.md#webhookdelivery).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## The delivery log of a webhook, newest first

```http
GET /api/v1/webhooks/{id}/deliveries
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |
| `status` | query | one of `pending`, `succeeded`, `failed` |  | Only deliveries with this status |
| `offset` | query | integer |  | At least 0. Default `0` |
| `limit` | query | integer |  | From 1 to 500. Default `50` |

**Answer `200`**: A page of the log

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `deliveries` | list of [WebhookDelivery](shapes.md#webhookdelivery) | yes |  |
| `total` | integer | yes | How many deliveries match in all |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Send a delivery again

```http
POST /api/v1/webhooks/{id}/deliveries/{deliveryId}/resend
```

With the same id and body, signed with a new timestamp, and retried for another 24 hours if it fails. It is sent even while the webhook is disabled.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |
| `deliveryId` | address | string | yes | The id of the delivery, as in the X-Galaxia-Delivery header |

**Answer `202`**: The delivery, queued again

It is [WebhookDelivery](shapes.md#webhookdelivery).

[Errors](../index.md#errors): `400`, `401`, `403`, `404`
