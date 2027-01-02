---
title: "API: events and the journal"
description: "Galaxia FMS API: what happened on the field, asked for or streamed."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: events and the journal

What happened on the field, asked for or streamed. The address, signing in and errors are on [The API](../index.md).

## Events after a sequence number

```http
GET /api/v1/events
```

For clients that poll. The server remembers the last 5000 events.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `since` | query | integer |  | Default `0` |
| `types` | query | string |  | Comma-separated event type prefixes, such as "match,score.changed". Empty means every event |
| `limit` | query | integer |  | From 1 to 1000. Default `1000` |

**Answer `200`**: Events, oldest first

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `events` | list of [Event](shapes.md#event) | yes |  |
| `complete` | boolean | yes | False when events after "since" have already been forgotten |
| `more` | boolean | yes | True when the limit cut the list short |
| `lastSeq` | integer | yes |  |

[Errors](../index.md#errors): `400`, `401`

## Live events as Server-Sent Events

```http
GET /api/v1/events/stream
```

Each event has its sequence number as the SSE id and its type as the SSE event name, so EventSource resumes after a reconnect. When events could not be delivered (forgotten, or the client fell behind), a "stream.gap" event says so: reload state from the read endpoints. A comment line keeps the connection open every 15 seconds.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `since` | query | integer |  | Start after this sequence number. Without it (and without Last-Event-ID), only new events |
| `Last-Event-ID` | header | string |  |  |
| `types` | query | string |  | Comma-separated event type prefixes, such as "match,score.changed". Empty means every event |

**Answer `200`**: An open event stream

As `text/event-stream`.

[Errors](../index.md#errors): `400`, `401`

## Live events over a WebSocket

```http
GET /api/v1/events/ws
```

The same events and gap notices as the SSE stream, one JSON event per text message.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `since` | query | integer |  |  |
| `types` | query | string |  | Comma-separated event type prefixes, such as "match,score.changed". Empty means every event |

**Answer `101`**: Switching to the WebSocket protocol

[Errors](../index.md#errors): `400`, `401`

## The days the event journal has a file for

```http
GET /api/v1/journal
```

Every event is also appended to a file, one per day by the clock of the computer the FMS runs on, in a folder named journal beside the database. The journal outlives a restart, which the event stream does not.

**Answer `200`**: The days, newest first

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `days` | list of object | yes |  |
| `days[].day` | string | yes |  |
| `days[].bytes` | integer | yes |  |
| `keepDays` | integer | yes | Files older than this many days are deleted |

[Errors](../index.md#errors): `401`

## The events of one day

```http
GET /api/v1/journal/{day}
```

One JSON object per line (JSON Lines), in the envelope of the event stream, in the order they happened. Sequence numbers begin again each time the FMS starts, which a system.started event marks. A line of type journal.gap says that the events between two sequence numbers were lost before they could be written.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `day` | address | string | yes |  |

**Answer `200`**: The file of that day, as an attachment

As `application/x-ndjson`.

[Errors](../index.md#errors): `400`, `401`, `404`
