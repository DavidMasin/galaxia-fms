---
title: "API: games"
description: "Galaxia FMS API: the active game and the game definitions."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: games

The active game and the game definitions. The address, signing in and errors are on [The API](../index.md).

## The active game

```http
GET /api/v1/game
```

What browsers build scoring panels and displays from: alliances, stations, phases, elements, fouls, cards, breakdown rows, ranking points and layout hints. See [game-definition](../../game-definition.md).

**Answer `200`**: The active game's view

It is [GameView](shapes.md#gameview).

[Errors](../index.md#errors): `401`, `503`

## Every game in the games folder, valid or not

```http
GET /api/v1/games
```

**Answer `200`**: Games

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `games` | list of object | yes |  |
| `games[].id` | string | yes |  |
| `games[].name` | string | yes |  |
| `games[].description` | string |  |  |
| `games[].valid` | boolean | yes |  |
| `games[].hash` | string |  |  |
| `games[].diagnostics` | list of [Diagnostic](shapes.md#diagnostic) | yes |  |

[Errors](../index.md#errors): `401`

## One game's definition

```http
GET /api/v1/games/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | Pattern `^[a-z][a-z0-9-]{0,39}$` |

**Answer `200`**: The game

It is [GameDocument](shapes.md#gamedocument).

[Errors](../index.md#errors): `400`, `401`, `404`

## Save a game definition

```http
PUT /api/v1/games/{id}
```

Requires the admin login while an admin password is set. Nothing is written if it has errors.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | string | yes | Pattern `^[a-z][a-z0-9-]{0,39}$` |

**Send**

As `text/plain`.

**Answer `200`**: Saved

It is [GameDocument](shapes.md#gamedocument).

**Answer `307`**: Redirect to the login page

**Answer `422`**: The definition has errors; nothing was written

It is [GameDocument](shapes.md#gamedocument).

[Errors](../index.md#errors): `400`, `401`, `403`, `413`

## Check a game definition without saving it

```http
POST /api/v1/games/validate
```

**Send**

As `text/plain`.

**Answer `200`**: The result of the check

It is [GameDocument](shapes.md#gamedocument).

[Errors](../index.md#errors): `401`, `413`

## Score a raw state with a game, in a sandbox

```http
POST /api/v1/games/score
```

The test-match sandbox behind the game editor. Nothing on the field changes.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `id` | string |  | A saved game; or give yaml instead |
| `yaml` | string |  |  |
| `state` | object |  | The compact state form described in [game-definition](../../game-definition.md) (Worked examples) |
| `params` | object of number |  |  |
| `playoff` | boolean |  |  |
| `clock` | object |  |  |
| `clock.phase` | string |  |  |
| `clock.elapsed` | number |  |  |

**Answer `200`**: The computed result, live values and raw state

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `result` | object | yes |  |
| `live` | object | yes |  |
| `state` | object | yes |  |

[Errors](../index.md#errors): `400`, `401`, `404`, `422`
