---
title: "API: matches, teams and results"
description: "Galaxia FMS API: the match on the field, running it, the schedule, rankings, teams, exports and stops."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: matches, teams and results

The match on the field, running it, the schedule, rankings, teams, exports and stops. The address, signing in and errors are on [The API](../index.md).

## The match on the field now

```http
GET /api/v1/match
```

**Answer `200`**: The current match, its clock and its live score

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `match` | [MatchSummary](shapes.md#matchsummary) |  |  |
| `state` | [MatchState](shapes.md#matchstate) | yes |  |
| `matchTimeSec` | integer | yes |  |
| `phaseIndex` | integer | yes | Index into the game's phases, or -1 outside a match |
| `phaseId` | string | yes |  |
| `phaseTimeSec` | integer | yes |  |
| `phaseRemainingSec` | integer | yes |  |
| `timeoutDurationSec` | integer |  |  |
| `countdown` | object |  | Present while the state is countdown and something is counted |
| `countdown.t0` | integer | yes | When the match starts, in UTC milliseconds since 1970 |
| `countdown.beats` | integer | yes | How many beats are counted before it |
| `score` | object | yes | The live score, in the shape of the realtimeScore message in [architecture](../../architecture.md) |
| `robots` | list of object | yes | The robots of the match, for the stations that have a team |
| `robots[].station` | string | yes | Such as R1 |
| `robots[].team` | integer | yes |  |
| `robots[].connected` | boolean | yes |  |
| `robots[].enabled` | boolean | yes |  |
| `robots[].battery` | number | yes | Volts; 0 when there is no reading |
| `robots[].bypassed` | boolean | yes |  |
| `robots[].stopped` | boolean | yes | By an E-stop or an A-stop |
| `drivesObs` | boolean |  | The FMS switches OBS's scenes and records in it, so that no other program should |

[Errors](../index.md#errors): `401`

## The matches of one type, with their results

```http
GET /api/v1/matches
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `type` | query | one of `practice`, `qualification`, `playoff` |  | Default `qualification` |

**Answer `200`**: Matches

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `matches` | list of [MatchSummary](shapes.md#matchsummary) | yes |  |

[Errors](../index.md#errors): `400`, `401`

## One match with its full result and audit log

```http
GET /api/v1/matches/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `200`**: The match

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `match` | [MatchSummary](shapes.md#matchsummary) | yes |  |
| `computed` | object or null |  | The computed result (scoring.Result), recomputed from the stored raw state |
| `state` | object |  | The stored raw state (scoring.State) |
| `changes` | list of [ScoreChange](shapes.md#scorechange) | yes | Every score change, including undo records |

[Errors](../index.md#errors): `400`, `401`, `404`

## Qualification rankings

```http
GET /api/v1/rankings
```

**Answer `200`**: Rankings, best first

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `columns` | list of object | yes | The game's ranking order, without the random tiebreaker |
| `columns[].name` | string | yes |  |
| `columns[].decimals` | integer | yes |  |
| `rankings` | list of object | yes |  |
| `rankings[].rank` | integer | yes |  |
| `rankings[].previousRank` | integer |  |  |
| `rankings[].team` | integer | yes |  |
| `rankings[].rp` | number | yes |  |
| `rankings[].played` | integer | yes |  |
| `rankings[].wins` | integer | yes |  |
| `rankings[].losses` | integer | yes |  |
| `rankings[].ties` | integer | yes |  |
| `rankings[].disqualifications` | integer |  |  |
| `rankings[].values` | list of number | yes | One value per column |
| `rankings[].stats` | object of number |  |  |

[Errors](../index.md#errors): `401`

## The teams at the event

```http
GET /api/v1/teams
```

**Answer `200`**: Teams

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `teams` | list of object | yes |  |
| `teams[].id` | integer | yes |  |
| `teams[].name` | string |  |  |
| `teams[].nickname` | string |  |  |
| `teams[].city` | string |  |  |
| `teams[].stateProv` | string |  |  |
| `teams[].country` | string |  |  |
| `teams[].schoolName` | string |  |  |
| `teams[].rookieYear` | integer |  |  |
| `teams[].robotName` | string |  |  |

[Errors](../index.md#errors): `401`

## Add a team

```http
POST /api/v1/teams
```

Refused once there is a qualification schedule.

**Send**

It is [TeamChanges](shapes.md#teamchanges).

**Answer `201`**: Added

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Playoff alliances

```http
GET /api/v1/alliances
```

**Answer `200`**: Alliances

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `alliances` | list of object | yes |  |
| `alliances[].number` | integer | yes |  |
| `alliances[].teams` | list of integer | yes |  |
| `alliances[].lineup` | list of integer |  |  |

[Errors](../index.md#errors): `401`

## Download matches, scores, rankings or the audit log

```http
GET /api/v1/exports/{file}
```

CSV for spreadsheets or JSON for programs. Columns that depend on the game (breakdown rows, element and derived points, ranking points) come from the game each match was played with; in scores.csv they are named breakdown.\<id>, points.\<id> and rp.\<id>.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `file` | address | one of `matches.csv`, `matches.json`, `scores.csv`, `scores.json`, `rankings.csv`, `rankings.json`, `audit.csv`, `audit.json` | yes |  |
| `type` | query | one of `practice`, `qualification`, `playoff` |  | Only matches of this type; every played type when absent. Ignored for rankings |

**Answer `200`**: The export, as an attachment

As `text/csv`.

It is anything.

[Errors](../index.md#errors): `400`, `401`, `404`

## What the robots did between two moments

```http
GET /api/v1/match_logs
```

The match log of every robot in every match that ran in that time, test matches included: a sample every half second. The camera program asks for it after a match, to show it beside the film.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `from` | query | time | yes |  |
| `to` | query | time | yes | At most 6 hours after from |

**Answer `200`**: The logs, by their start and station

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `brownoutRiskVolts` | number | yes | A battery below this is a risk |
| `logs` | list of object | yes |  |
| `logs[].match` | string | yes |  |
| `logs[].matchType` | string | yes |  |
| `logs[].team` | integer | yes |  |
| `logs[].station` | string | yes |  |
| `logs[].start` | time | yes | When the match's clock started, by the clock of the FMS's computer. Only to the second when the journal has no event of it |
| `logs[].samples` | object | yes | Lists of the same length. What is not known is null |
| `logs[].samples.time` | list of number | yes | Seconds since start |
| `logs[].samples.connected` | list of boolean | yes |  |
| `logs[].samples.enabled` | list of boolean | yes | By the FMS |
| `logs[].samples.dsEnabled` | list of boolean or null | yes | By the driver station |
| `logs[].samples.eStop` | list of boolean | yes |  |
| `logs[].samples.aStop` | list of boolean | yes |  |
| `logs[].samples.battery` | list of number or null | yes | Volts |
| `logs[].samples.tripMs` | list of integer or null | yes | To the robot and back |
| `logs[].samples.lost` | list of integer | yes | Packets lost since the sample before |
| `logs[].report` | object | yes | As from /api/v1/diagnostics/connection |

[Errors](../index.md#errors): `400`, `401`

## How well a robot stayed connected through a match

```http
GET /api/v1/diagnostics/connection/{matchId}/{stationId}
```

Built from the team's match log: packets lost, round-trip times, battery (with brownout risk), radio link rates and signal, and every disconnection, with a verdict of good, watch or poor and plain findings. One report per time the match was played.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `matchId` | address | integer | yes |  |
| `stationId` | address | string | yes |  |

**Answer `200`**: Reports

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `match` | string | yes |  |
| `station` | string | yes |  |
| `team` | integer | yes |  |
| `plays` | list of object | yes |  |
| `plays[].startTime` | string | yes |  |
| `plays[].file` | string | yes | Path of the raw CSV log |
| `plays[].report` | object | yes |  |
| `plays[].report.verdict` | one of `good`, `watch`, `poor` | yes |  |
| `plays[].report.findings` | list of string | yes |  |
| `plays[].report.lostPackets` | integer |  |  |
| `plays[].report.lossPercent` | number |  |  |
| `plays[].report.robotDownSec` | number |  |  |
| `plays[].report.outages` | list of object | yes |  |
| `plays[].report.outages[].link` | one of `driver station`, `robot` |  |  |
| `plays[].report.outages[].startSec` | number |  |  |
| `plays[].report.outages[].endSec` | number |  |  |

[Errors](../index.md#errors): `400`, `401`, `404`

## Everything about the match, live

```http
GET /api/v1/app/live
```

A websocket that the phone app follows. It sends the messages that the FMS's own pages get, as {type, data}: game, matchLoad, matchTime, arenaStatus, realtimeScore, scorePosted, scoringStatus, audienceDisplayMode, allianceStationDisplayMode, eventStatus, practiceQueue, practice and deviceFaults, each at once and again when it changes. It answers a message of type ping with pong, and takes no commands. audienceDisplayMode, allianceStationDisplayMode, eventStatus, practiceQueue and deviceFaults, each at once and again when it changes. Whoever may let computers in to the robot also gets computers, as {waiting: 1}, how many ask for it now. It answers a message of type ping with pong, and takes no commands. audienceDisplayMode, allianceStationDisplayMode, eventStatus, practiceQueue and deviceFaults, each at once and again when it changes. An account with the robot permission, other than a team's, also gets robot, which is the answer of /robot without console, limits, pins and manage. It answers a message of type ping with pong, and takes no commands.

**Answer `101`**: The websocket is open

[Errors](../index.md#errors): `401`

## Stop the match or a robot

```http
POST /api/v1/stop
```

Needs the stop permission; a team account may stop its own robot. Stopping what is stopped already is no error, so a request without an answer can be sent again. The answer tells how the field is, not what was asked for.

**Send**

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `target` | string | yes | "match", or a station such as R1 |
| `kind` | one of `estop`, `astop`, `astop_release` |  | For a station: until the match ends (estop, the default), for the autonomous period only (astop), or undo an astop made before the match |

**Answer `200`**: How the field is now

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `stopped` | boolean | yes | Galaxia keeps what was asked for from moving |
| `state` | string | yes |  |
| `driverStationsInControl` | boolean | yes | Galaxia turns the driver stations away, so its stops reach no robot |

[Errors](../index.md#errors): `400`, `401`, `403`, `409`

## Run a match

```http
POST /api/v1/match/{command}
```

Match Play's commands: load, start, abort, commit, discard, bypass, teams, timeout, timeout\_text, signal\_volunteers, signal\_reset, clear\_faults, show\_result, audience\_display, station\_display, test\_name, bypass\_empty (the stations without a team), same\_teams (another match with the teams of the last test or practice match) and commit\_again (commit, then same\_teams).

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `command` | address | string | yes |  |

**Send** (may be left out)

| Field | Type | Needed | Meaning |
|---|---|---|---|
| `data` | anything |  | What the command needs: {"MatchId": 12} for load and show\_result (0 is the test match; load is refused with 409 while a finished match is not committed, unless "DiscardResult" is true), {"MuteMatchSounds": false} for start, a station for bypass, {"Red1": 5987, ..., "Blue3": 0} for teams (with "AddTeams": true, teams missing from the team list are added to it), {"DurationSec": 480, "Description": "..."} for timeout, and a mode for the displays |
| `onMatch` | integer |  | Refuse the command if this match is not the one on the field any more |

**Answer `200`**: Done

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `state` | string | yes |  |
| `matchId` | integer | yes | The match on the field now |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`

## Save a copy of the database

```http
POST /api/v1/backup
```

Needs the settings permission. The copy holds the accounts and the field's passwords, so it is saved on the field's computer and not sent.

**Answer `200`**: Saved

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `path` | string | yes | Where the copy is on the field's computer |

[Errors](../index.md#errors): `401`, `403`, `500`

## Change a team

```http
PATCH /api/v1/teams/{id}
```

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Send**

It is [TeamChanges](shapes.md#teamchanges).

**Answer `200`**: Changed

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |

[Errors](../index.md#errors): `400`, `401`, `403`, `404`

## Take a team off the list

```http
DELETE /api/v1/teams/{id}
```

Refused once there is a qualification schedule.

| Parameter | Where | Type | Needed | Meaning |
|---|---|---|---|---|
| `id` | address | integer | yes |  |

**Answer `204`**: Gone

[Errors](../index.md#errors): `400`, `401`, `403`, `404`, `409`
