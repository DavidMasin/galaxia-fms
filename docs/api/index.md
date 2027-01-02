---
title: The API
description: Read matches, scores and events from Galaxia FMS with a program of your own, and run the field from a script.
---

# The API

With the API a program of yours can read what happens on the field, and do what a person can do on Galaxia's pages. This
page is for somebody who writes a scoreboard, a stream overlay, a chat bot or a script.

> [!NOTE]
> **Tried in simulation only.** The examples here were run against the FMS with a simulated match, not on a real field.
> Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## What there is

| You want to | Use |
|---|---|
| Ask for the match, the schedule, rankings or teams | The [routes](reference/index.md) under `/api/v1` |
| Hear at once what happens | The [event stream](events.md) |
| Have the FMS call your program | [Webhooks](../webhooks.md) |
| Get matches, scores or rankings as a table | The exports, such as `/api/v1/exports/rankings.csv` |
| Read what happened on another day | The [event journal](events.md#the-journal) |
| Let people sign in to an app of yours | [Signing in from an app](sign-in.md) |
| Connect a button, a sensor or a light | Not this API: a [field device](../devices.md) |

## The first call

You need a computer on the field's network and the address of the FMS. On a field that is `http://10.0.100.5:8080`. To try
it without a field, start the FMS on your own computer with `./galaxia-fms -dev`; the address is then
`http://localhost:8080`.

1. Ask whether the FMS is there. This works without signing in, always:

    ```bash
    curl http://localhost:8080/api/v1/health
    ```

    ```json
    {"game":"rebuilt-style","lastEvent":4,"matchState":"pre_match","status":"ok","uptimeSec":3}
    ```

2. Ask for the match on the field:

    ```bash
    curl http://localhost:8080/api/v1/match
    ```

    The answer is long. Its beginning, shortened and with line breaks added:

    ```json
    {
      "state": "pre_match",
      "matchTimeSec": 0,
      "phaseId": "",
      "match": {
        "id": 0, "type": "Test", "shortName": "T", "longName": "Test Match", "status": "scheduled",
        "teams": {"blue": [0, 0, 0], "red": [0, 0, 0]},
        "result": null
      }
    }
    ```

What is under `score` depends on the game, because Galaxia runs any game from a file. `/api/v1/game` describes the game that
is active, with the names of its elements and points.

## Signing in

A new field has no accounts, and until there is one the whole API is open to everybody on the field's network, except what
manages the accounts. Once the field has an account:

- **Changing anything needs a login or a token**, unless **Ask for a login to control the field** was turned off there.
- **Reading stays open** until an admin turns off **Let everybody watch without a login** on **Setup → Accounts**, under
  **This field**. The journal needs a login or a token even then. A request with a wrong token is refused, also for reading.
- `/time`, `/health`, `/auth`, `/field`, `/roles`, `/openapi.yaml` and `/openapi.json` are always open.

A program uses an **API token**:

1. Open **Setup → Accounts** as an admin and go to **API tokens**.
2. Write a name that says which program it is for, choose a role, and press **Create token**. Take the smallest role that
   is enough: **Viewer** only reads. [Roles](../accounts.md#roles) says what each can do.
3. Copy the token. It is shown only once.
4. Send it with every request:

    ```bash
    curl -H "Authorization: Bearer <your token>" http://10.0.100.5:8080/api/v1/matches
    ```

5. Ask the FMS who it takes you for:

    ```bash
    curl -H "Authorization: Bearer <your token>" http://10.0.100.5:8080/api/v1/auth
    ```

    ```json
    {
      "required": true,
      "identity": {"name": "Scoreboard", "role": "read-only", "token": true, "permissions": ["view", "internet"]},
      "account": null
    }
    ```

> [!WARNING]
> Whoever has a token can do what its role can. Plain HTTP sends it readable to others on the same network. Keep it out of
> a public repository and out of a web page that others open. If it gets out, revoke it on **Setup → Accounts**: it stops
> working at once. The FMS also answers HTTPS on the same port, with
> [a certificate of the field's own](../accounts.md#encrypted-sign-in).

## Sending something

Send JSON, with its type. This starts the match on the field, which needs a role that may run matches:

```bash
curl -X POST -H "Authorization: Bearer <your token>" -H "Content-Type: application/json" \
  -d '{}' http://10.0.100.5:8080/api/v1/match/start
```

```json
{"matchId":0,"state":"countdown"}
```

> [!WARNING]
> This enables robots and can move parts of the field. Nobody may be on the field when a script starts a match. A stop sent
> with `POST /api/v1/stop` goes through the network and the FMS, so it is an extra stop and never the only one: keep the
> Driver Station's own stop and the robot's main breaker within reach.
> It stops a robot only in FMS mode. In normal mode the driver stations control their robots, and the answer says so with
> `"driverStationsInControl": true`: the stop then reaches no robot.

## Errors

An answer that is not 2xx carries a sentence that says why:

```json
{"error":"the read-only role cannot do this; it needs admin, mentor or operator"}
```

| Status | What it means | What to do |
|---|---|---|
| `400` | The request could not be read, or a value is not allowed | Read the sentence and correct the request |
| `401` | Nobody is signed in, or the token is wrong or revoked | Send a token that is listed on **Setup → Accounts** |
| `403` | The role may not do this, or a page of another site asked | Use a token with a role that the sentence names |
| `404` | There is no such thing | Check the address and the id |
| `409` | Not possible now, such as starting a match that is not ready | Ask for `/api/v1/match` and try again later |
| `413`, `415` | Too large, or not sent as the right type | Add `Content-Type: application/json` |
| `421` | The FMS was asked by a name that is not the field's, without a token | Use its address, such as `http://10.0.100.5:8080` |
| `422` | It was read, but its content has faults | The answer lists them |
| `429` | Too many failed sign-ins, or too many people waiting for an account | Wait a minute, or ask an admin |
| `502` | Galaxia Field or another program did not answer | Check that it runs |
| `503` | Not ready or not set up | Read the sentence |

## Good to know

- **Use the event stream instead of asking often.** It tells you within moments and costs the field almost nothing.
- **Use the FMS's clock.** `/api/v1/time` gives it in milliseconds and microseconds, so that your countdown agrees with the
  displays.
- **Expect new fields.** An answer can get more fields in a later release; ignore those you do not know.
- **Times** are in UTC, as in `2027-01-02T14:42:42.457Z`.
- **From a web page of your own**, the browser does not let your page read the API's answers, apart from the WebSocket of
  the event stream. Ask from a program on a computer and pass on what you need.
- **A few older routes** lie under `/api/` without `v1`, such as `/api/rankings`. Galaxia's own displays use them. They are
  not described and can change, so do not build on them.

## Where to go next

- [Every route](reference/index.md)
- [Events and the journal](events.md)
- [Webhooks](../webhooks.md)
- [Command line](command-line.md)
