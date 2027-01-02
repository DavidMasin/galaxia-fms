---
title: Events and the journal
description: Follow everything that happens on a Galaxia field as a stream of events, with the name and shape of each event.
---

# Events and the journal

Whatever happens on the field becomes an event: a match starts, a score changes, a robot connects, a device goes away. This
page is for somebody whose program should follow along, and lists every event with what is in it.

> [!NOTE]
> **Tried in simulation only.** The match events here come from a whole simulated match. The events of robots, cameras and
> devices were read from the program's code. Tell us how it went:
> [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## What an event looks like

```json
{
  "seq": 14,
  "time": "2027-01-02T14:43:09.8447177Z",
  "type": "match.phase_changed",
  "match": "T",
  "data": {"duration": 20, "index": 0, "phase": "auto", "robots": "auto"}
}
```

| Field | Meaning |
|---|---|
| `seq` | Grows by one with every event. It starts again from 1 when the FMS starts |
| `time` | When it happened, in UTC |
| `type` | The name, the most general part first |
| `match` | The short name of the match, from its countdown until its result is committed. Left out at other times |
| `run` | The number of the practice run that is going on. Left out at other times |
| `data` | Depends on the type. Left out when there is nothing to say |

## Three ways to listen

Each takes `types`, a list with commas of the events you want. `match` means every event that starts with `match.`; without
`types` you get all of them.

**Server-Sent Events** are the easiest. The connection stays open and each event arrives as it happens:

```bash
curl -N "http://localhost:8080/api/v1/events/stream?types=match,score"
```

```text
retry: 2000

id: 12
event: match.started
data: {"seq":12,"time":"2027-01-02T14:43:09.844684322Z","type":"match.started","match":"T","data":{"lateMs":0.687,"time":"2027-01-02T14:43:09.843990247Z"}}
```

A line with `: keep-alive` comes every 15 seconds.

**A WebSocket** at `/api/v1/events/ws` sends each event as one text message. Your side sends nothing. In a web page of
your own this is the way that works, because the browser lets such a page read nothing else of the FMS. But a browser cannot
send a token with it, so it works only while everybody may watch without a login. Otherwise let a program on a computer
listen with the token and pass the events on to your page.

**Asking again and again** works where nothing can stay open. Give the last `seq` you have:

```bash
curl "http://localhost:8080/api/v1/events?since=10&types=match.started,match.ended"
```

```json
{
  "complete": true,
  "events": [
    {"seq": 12, "time": "2027-01-02T14:43:09.844684322Z", "type": "match.started", "match": "T",
     "data": {"lateMs": 0.687, "time": "2027-01-02T14:43:09.843990247Z"}},
    {"seq": 31, "time": "2027-01-02T14:45:52.854396629Z", "type": "match.ended", "match": "T",
     "data": {"matchTime": 163}}
  ],
  "lastSeq": 47,
  "more": false
}
```

When `more` is true, ask again from the last event you got: at most 1,000 come at once.

## Missing nothing

- **After a break**, connect again with the last `seq` you have, as `?since=31` or in the header `Last-Event-ID`. Browsers
  send that header by themselves. Without either, a stream starts with what happens from now on.
- **The FMS remembers the last 5,000 events**, and none from before its start. If some you asked for are gone, the stream
  sends `stream.gap`, whose `data` has the `seq` `after` which and `before` which they are missing. When you ask without a
  stream, `complete` is false. Then load again what you show, such as `/api/v1/match`.
- **After a restart of the FMS** `seq` starts from 1. A stream that is asked for with an older, higher `since` then stays
  silent until the count has passed it. So after every break ask `/api/v1/health` first: if its `lastEvent` is lower than
  yours, the FMS has started again. Load what you show, and connect with `since=0`. A browser's `EventSource` connects again by
  itself with the old number, so close it and make a new one.

## Every event

"Often" marks events that can come many times a second.

### Match

| Event | When | In `data` |
|---|---|---|
| `match.loaded` | A match was loaded onto the field | `id`, `type`, `shortName`, `teams`: the team number by station, 0 where there is none |
| `match.countdown` | The countdown to the start began | `t0`: when the match starts, in UTC milliseconds since 1970; `beats`: when each beat sounds, in milliseconds from `t0`; `intro`; `voice` |
| `match.countdown_cancelled` | The start was called off | `reason` |
| `match.started` | The match started | `time`; `lateMs`: how late the FMS was |
| `match.phase_changed` | A new phase began | `phase`, `index`, `robots`: what the robots do in it; `duration` in seconds |
| `match.cue` | A cue of the game fired | `cue`, which can be empty; `sound`, `phase` |
| `match.marked` | A referee marked a moment for the film | `by` |
| `match.ended` | The match ran to its end | `matchTime` in seconds |
| `match.aborted` | The match was stopped early | `matchTime` in seconds |
| `match.committed` | The result was committed and is official | `id`; `winner`: the alliance, empty for a tie; `scores` by alliance |
| `match.result_edited` | A committed result was changed | The same |

### Score

`score.changed` (often) comes for each change of the score, and `score.undone` when one is taken back. Both have the change in
`data`:

```json
{
  "seq": 1, "time": "2027-01-02T14:43:32.849865858Z", "phase": "transition", "match_time": 23.005875932,
  "element": "auto_winner", "op": "set", "value": "red",
  "source": {"kind": "rule", "id": "trigger-1", "name": "Game rule"}
}
```

| Field | Meaning |
|---|---|
| `seq` | The number of the change in this match. It is not the event's `seq` |
| `phase`, `match_time` | When in the match, in seconds from its start |
| `alliance`, `robot` | Whose it is, and the robot's position from 1, where that applies |
| `element` | An element of the game, or `foul`, `card`, `disqualified` or `bypassed` |
| `op`, `value` | What was done: `increment`, `decrement`, `set`, `toggle`, `timer_start`, `timer_stop`, `add` or `remove` |
| `rule` | For a foul, the rule |
| `bucket` | The phase it counts for, if that is another one |
| `reverts` | The `seq` of the change that this one takes back |
| `source` | Who did it: `kind` is `device`, `scorer`, `referee`, `admin`, `rule` or `api` |

The event tells what changed, not what the score is now. Ask `/api/v1/match` for that.

### Field and stations

| Event | When | In `data` |
|---|---|---|
| `station.status` | Something changed at a station | `station`, `team`, `changed`: the names of what changed; `driverStation`, `robot`, `radio`, `eStop`, `aStop`, `bypass` as they are now |
| `station.bandwidth` | A team went over the bandwidth limit, or came back under it | `station`, `team`, `overLimit`, `mbps`, `limitMbps`, `peakMbps`, `secondsOver` |
| `station.stop_command` | A team E-stop display asked for a stop | `station`; `command`: `estop`, `astop` or `astop_release`; `accepted`; `reason` if it was refused; `display`, `nickname`, `address`, `user` |
| `field.volunteers` | The field was signalled safe for volunteers | |
| `field.reset` | The field was signalled safe for everybody, to reset it | |
| `field.closed` | The signal was taken back | |

### Practice

| Event | When | In `data` |
|---|---|---|
| `practice.started`, `practice.ended` | A practice run began or ended | `run`, `startedAt`, `driver`, `teams`, `part`, `partName`, `seconds`, `stopped`; with a drill also `drill`, `result`, `resultText` |

### Cameras

| Event | When | In `data` |
|---|---|---|
| `camera.offline`, `camera.online` | A field camera went away or came back, also when the program that receives the pictures falls silent | `camera`, `label`, `live`, `problem` |

### Field devices

`id` is the device and `channel` one of its inputs or outputs. [Devices](../devices.md) explains both.

| Event | When | In `data` |
|---|---|---|
| `device.pending` | A new device waits to be let in | `id`, `name` |
| `device.online`, `device.offline` | A device connected or went away | `id`, `transport` |
| `device.manifest` | A device described its channels | `id`, `manifest` |
| `device.input` (often) | An input changed | `id`, `channel`, `value`, `via`; `ts` and `conf` if the device sends them |
| `device.output` (often) | A command was sent to an output | `id`, `channel`, `command` |
| `device.fault`, `device.fault_cleared` | A safety binding faulted, or its fault was cleared | `id`, `binding`, `reason` |
| `device.refused` | A binding refused an input | `id`, `binding`, `reason` |
| `device.checking` | An input was seen while somebody tries the devices by hand | `id`, `channel` |
| `device.checked` | Somebody said whether a part worked | `id`, `channel`, `ok` |
| `motion.stopped` | All moving parts are kept still. Comes at every start of the FMS | `reason` |
| `motion.allowed` | They may move again | |
| `motion.limit` | A part moved for as long as it may and was stopped | `id`, `channel`, `name`, `reason` |
| `outputs.off` | All outputs were switched off, or given back | `off` |

### Automations

`automation.started`, `automation.step`, `automation.done`, `automation.ended`, `automation.failed`, `automation.skipped` and
`automation.person` say what the [automations](../automation.md) did. `ended` means before all steps were done; `skipped` means
that a condition kept it from starting; `person` means that somebody paused or allowed something. In `data`: `seq`, `time`,
`kind`, `automation`, `name`, `text`, `phase`, `matchTime`.

### Robot

These come from what the robot says of itself, for the robot of the [Robot page](../robot-data.md). Each has the `team`. Use them
to inform people, never to decide that a robot is safe. At most 60 of each kind are sent in a minute.

| Event | When | In `data`, besides `team` |
|---|---|---|
| `robot.connected`, `robot.disconnected` | The robot answers, or stopped answering | |
| `robot.enabled` | It was enabled or changed its mode | `mode`, `at` |
| `robot.disabled` | It was disabled or lost | `reason`: `disabled`, `e_stop` or `lost`; `at` |
| `robot.code_started` | Its program started | `code`: `project`, `version`, `branch`, `changed`, `built`, or null |
| `robot.alert`, `robot.alert_cleared` | Its program warned of something, or stopped warning | `level`, `text` |
| `robot.limit` | A value went past a limit, or came back | `name`, `topic`, `value`, `over` |
| `robot.check` | A line of the robot's check got better or worse | `id`, `name`, `state` and `was`: `ok`, `warn` or `bad`; `words`, `fix` |
| `robot.recording_saved` | A recording ended | `id`, `seconds` |
| `robot.battery_advice` | The battery should be changed | `battery`, `name`, `level`: `soon` or `now`; `words` |
| `robot.battery_changed` | Somebody said which battery is in the robot | `battery`, `name` |

### Programming page

| Event | When | In `data` |
|---|---|---|
| `bench.run` | A stopwatch finished a run | `stopwatch`, `name`, `seconds`, `at` |
| `bench.result` | A measurement was stored | `measurement`, `name`, `value`, `exact`, `missed`, `at` |

### The FMS

| Event | When | In `data` |
|---|---|---|
| `system.started` | The FMS started. A few events come before it, such as `system.game_changed` | `game` |
| `system.game_changed` | Another game was chosen | `id`, `hash` |
| `system.game_reloaded` | A game's file was read again | `id`, `valid` |

`schedule.changed`, `alliance_selection.updated`, `alliance_selection.finalized` and `rankings.updated` have names already, but
the FMS does not send them yet.

Three more are notices of the way the events reach you and not of the field: `stream.gap` in a stream, `webhook.gap` and
`webhook.test` in a [webhook](../webhooks.md).

## The journal

The FMS also writes every event to a file, one for each day by the clock of its computer, and keeps 30 days. Use it to look at
an evening that is over. Once the field has accounts, it needs a login or a token, also where watching is open.

1. Ask which days there are:

    ```bash
    curl -H "Authorization: Bearer <your token>" http://10.0.100.5:8080/api/v1/journal
    ```

    ```json
    {"days":[{"day":"2027-01-02","bytes":578}],"keepDays":30}
    ```

2. Get a day. Each line is one event, as above:

    ```bash
    curl -H "Authorization: Bearer <your token>" -o evening.jsonl http://10.0.100.5:8080/api/v1/journal/2027-01-02
    ```

The files themselves are in the folder `journal` beside the FMS's database. An event `journal.gap` in a file marks events that
could not be written.

Next: [webhooks](../webhooks.md), which send the same events to your program, or [every route](reference/index.md).
