---
title: "Architecture: how a match runs"
description: "For developers: the state the arena keeps, how a score is made from a game file, and the messages that browsers receive."
search:
  boost: 0.5
---

# Architecture: how a match runs on a game definition

This is the developer's map of the code that plays a match. It describes the state the arena keeps, how scoring
flows through it, and the exact messages browsers receive. The user-facing description of a game file is
[game-definition.md](game-definition.md); the overall plan is [PLAN.md](PLAN.md).

> [!NOTE]
> **Read this first.** This is a reference for people who change the code, and it is long. Nobody needs it to run a
> field: for that, read the [handbook](handbook.md). To find your way, start with [the map of the code](develop/code-map.md),
> then read these three parts: [the match state machine](#match-state-machine-m3b), [the live score](#live-score-m3b) and
> [the arena's lock](#the-arenas-lock). Look up the rest when you need it. Marks such as **(M3b)** and **(M5)** name the
> [milestone](milestones/index.md) in which a part was built.

Status: sections marked **(M3b)** describe the arena running on the game engine. The Go core (`field`, `model`,
`tournament`, `playoff`, `partner`, `plc`) and the `web` package with its operator pages are built to them, and
upstream's hard-coded 2026 game (packages `game` and `led`) is gone.

## Packages

| Package | Knows about |
|---------|-------------|
| `gamedef` | Game files: types, schema, validation, registry, the browser `View` |
| `rules` | Expressions |
| `scoring` | Raw state, changes, undo, computing results and rankings |
| `bus` | Events |
| `field` | The arena: stations, driver stations, the phase clock, the live score, notifiers |
| `model` | Stored records |
| `tournament`, `playoff` | Schedules, rankings across matches, brackets |
| `partner` | The Blue Alliance, Nexus, Blackmagic, Companion |
| `plc` | The field PLC: stops, stack lights, field reset. No game-specific inputs or outputs. |
| `device` | Field devices: registry, transports (MQTT, virtual), bindings, safety. Does not import `field`. |
| `automation` | What the field does by itself: triggers, steps, field checks, the dry run. Asks the arena through an interface; does not import `field`. |
| `camera` | The field cameras' own program (`cmd/galaxia-camera`). It follows the FMS over its API; the FMS never calls it. |
| `web` | HTTP handlers, templates, WebSockets |

Nothing outside `games/` may name a scoring element, phase or rule of a particular game.

## The active game (M3b)

- `EventSettings.GameId` selects the game (`model.DefaultGameId`, `rebuilt-style`, for a new event or a record
    written before games were selectable); `EventSettings.GameParams` overrides its parameter defaults. Only
    parameters the game declares are used.
- `Arena.Game` is the active `*gamedef.Game`. It never changes while a match is loaded past `PreMatch`:
    a new selection, changed parameters, or a changed file on disk, is applied by `Arena.refreshGame()` the next
    time the arena is in `PreMatch`. `Arena.LoadSettings()` calls it directly; a file change only marks a refresh
    as due, and the arena loop (`Update`) or `LoadMatch` carries it out, so the game is only ever replaced on the
    arena goroutine or by an operator's request. Replacing the game gives the loaded match a fresh, empty score.
- A selection that cannot be used never replaces a valid game: the arena keeps the game it has, and
    `LoadSettings()` returns the error after applying every other setting. That covers a missing game, an invalid
    file, and a game that does not fit the field.
- If the selected game cannot be used at startup, the arena falls back to the first game in the registry, by
    id, that loads and fits the field, and logs it. With no such game at all, startup fails.
- Until generic alliances land (milestone 3c) only games with exactly two alliances of at most three robots
    can be selected; `field.CheckGameSelectable(game)` says so in its error. Alliance index 0 occupies the `Red*`
    fields of `model.Match` and stations `R1..R3`; index 1 the `Blue*` fields and `B1..B3`, whatever the game calls
    its alliances. `Arena.AllianceId(index)` and `Arena.AllianceIndex(id)` convert, and
    `Arena.AllianceStationIds(index)` lists an alliance's stations by robot position. A game with fewer than three
    robots per alliance leaves the last stations unused; they are not needed to start a match.

## Match state machine (M3b)

`field.MatchState`:

| Value | Name | Meaning |
|-------|------|---------|
| 0 | `PreMatch` | A match is loaded and has not started |
| 1 | `Countdown` | Start was pressed and the match begins at a moment already fixed; see [The countdown](#the-countdown-m9). A match without a countdown passes through in one pass of the loop |
| 2 | `InMatch` | A phase is running; see `Arena.PhaseIndex` |
| 3 | `PostMatch` | The match ended or was aborted; scores are pending |
| 4 | `TimeoutActive` | A timeout or break is counting down |
| 5 | `PostTimeout` | Brief dwell after a timeout |

- While `InMatch`, `Arena.PhaseIndex` indexes `Game.Match.Phases`; in every other state it is -1.
    `Arena.CurrentPhase()` returns the phase, or nil in any other state. `Arena.MatchTimeSec()` is seconds since
    the match started while it is running, and seconds since the timeout started during `TimeoutActive` and
    `PostTimeout`; it is zero in every other state. `Arena.PhaseTimeSec()` is seconds into the current phase.
- Robots are enabled when the phase's `robots` is `auto` or `teleop`, and told they are in autonomous when it
    is `auto`. Before the match and during the countdown they are held disabled in the mode of the first phase.
    Station E-stop, A-stop
    (autonomous phases only) and bypass mask the enable as before. An E-stop stays latched for as long as the
    state is `InMatch` (and during `Countdown`, until the countdown sees it and calls the start off).
- A station is stopped by its PLC button, by a field device bound to its stop, or in software from the team
    E-stop display (`/displays/team_estop?station=R1`, one touch screen per station). The display's E-STOP works
    during `Countdown` and `InMatch` (`Arena.EStop`). Its A-STOP works before the match, during a timeout, during
    `Countdown` and during an autonomous phase (`Arena.AStop`). An A-stop made before the match
    (`AllianceStation.PreMatchAStop`) does not keep the match from starting: it keeps the robot disabled through
    the autonomous phases, and through any phase the game puts before them (`Arena.autonomousAhead`), and the team
    can release it from the display until the match starts (`Arena.ReleaseAStop`). An A-stop can also be made during
    such a phase. It does not carry over to a different team, and a held physical A-stop always wins, whether the
    button is the PLC's or a field device's (both reach `handleTeamStop` as the same level): letting go of the button
    releases a software A-stop made before the match too. Without a PLC, the arena loop releases software stops at
    the same points as it releases the PLC's.
- The display shows its buttons to anyone, but only a login that may stop robots (or no logins at all)
    can use them; it says so with a banner and a link to log in. A login made from the display lasts 16 hours,
    across browser restarts; other logins are unchanged. Every stop command, carried out or refused, is logged with
    the display that sent it and published as `station.stop_command` with the login that sent it, so that the
    journal keeps a record the log does not.
- On entering a phase: fire its `at: start` cues, run `phase_start` triggers, publish `match.phase_changed`.
    On leaving: fire `at: end` cues, run `phase_end` triggers. Cues with `remaining`/`elapsed` fire when their
    offset passes. A cue plays its sound, runs triggers bound to its id, and publishes `match.cue`. If the arena
    loop falls behind by more than a phase, it catches up through every phase in order in one pass, so no cue or
    trigger is skipped.
- When the last phase ends the state becomes `PostMatch`, running timers are stopped by rule changes, and
    `match.ended` is published. `AbortMatch()` does the same and publishes `match.aborted`.
- The seconds-remaining field sent to driver stations is the time left until the robots' state next changes:
    consecutive phases with the same `robots` value count down as one stretch, so a teleop split into several
    phases is one countdown, as at an official event. During a pause, before the match and during a timeout it
    is the length of the stretch that comes next.
- Game data sent to a driver station is the game's `ds_game_data` expression evaluated for that station, or
    empty if the game has none. It is evaluated every time a driver station packet is sent.
- Sound names: a cue's `sound` is played as `static/audio/<sound>.wav`. Three aliases keep the example games
    readable: `match_start` plays `start`, and `phase_end` and `match_end` play `end`. `Arena.MatchSounds()` lists
    every file name (without extension) a display may be asked to play, for preloading.
- Companion: "teleop start" is sent on entering the first phase whose `robots` is `teleop`; "endgame start" on
    any cue whose id is `endgame`.
- Field timers (team signs) count down the time until the robots are next told to do something different: the
    stretch of consecutive phases with the same `robots` value, and zero during a `disabled` phase. The rear text
    of a team sign is the first letter of the phase name with the seconds left in the phase, the game's
    `layout.team_sign` text for that alliance (the alliance score if the game has none; both scores in a playoff
    match), and that countdown.

Timeouts, test matches, field reset and volunteer signals, bypass, and the pre-start checks are unchanged
from Cheesy Arena. `Arena.TimeoutDurationSec` is the length of the timeout in progress.

## The countdown (M9)

Pressing Start does not start the match. `Arena.StartMatch()` checks that the match may start, then
`startCountdown` (`field/countdown.go`) fixes the moment it will start and enters `Countdown`. Everything on the
field is told that moment at once and counts down to it on its own clock, so the last beat lands for everyone at
the same instant however long the news took to arrive.

- **What is counted** comes from the game's `match.countdown` and the event's `CountdownMode` setting
    (`model.CountdownGame`, `CountdownQuick`, `CountdownOff`; Setup → Settings → Game).

    | | Beats | Line spoken first | From Start to the match |
    |---|-------|-------------------|-------------------------|
    | As the game says | `beats` | if it names a `voice` | 0.4 s + 2.6 s + one second a beat (6.0 s for three) |
    | Without a `voice` | `beats` | no | 0.4 s + 0.4 s + one second a beat |
    | Quick | `quick_beats` | no | 0.4 s + 0.4 s + one second a beat (1.8 s for one) |
    | Off, or a game with `enabled: false` | none | no | the loop's next pass, as before |

    The first 0.4 s is notice: time for the news to reach every display and device before anything is due.

- **At the start of the countdown** the arena does what belongs to "nobody on the field any more": the audience
    and alliance station displays go to the match screen, the PLC's match outputs are reset, field reset and
    volunteers are cleared, and Blackmagic recording starts. `Match.StartedAt` is set to the moment the match will
    start. The bus gets one `match.countdown` event, devices get `countdown.start`, and browsers the
    [`countdown`](#countdown) message.
- **During it** the loop fires a `countdown.beat` device event as each beat comes due. Robots stay disabled.
    The match cannot be loaded, reset or started again; the live expressions' `match_state` is `countdown`.
- **At its moment** the loop starts the match. `Arena.passDelay` shortens the loop's sleep so that a pass runs at
    that moment rather than up to 10 ms after it. In that pass, in order: `beginMatch` (the clock is set to the
    moment that was announced, not to when the loop got there), the driver station packet that enables the robots,
    and only then the bookkeeping that touches files (`openMatchRecords`: cycle time, team logs, Nexus). So
    robots are never enabled before the moment, and nothing slow stands between it and the packet.
    `match.started` carries `lateMs`, how long after its moment the match started; more than 20 ms is logged.
- **Calling it off.** `AbortMatch()` during the countdown, a field stop from the PLC or a device, or a team's
    E-stop puts the arena back in `PreMatch` (`cancelCountdown`): `match.countdown_cancelled` with the reason,
    the `countdown.cancel` device event, the abort sound, `Match.StartedAt` put back, recording stopped. Nothing
    was played, so nothing is left to commit, and Start works again as soon as the stop is released.
- **Browsers.** Three files in `static/js`:

    - `clock_sync.js` (`GalaxiaClock`) measures how far the page's clock is from the server's. It asks
        `GET /api/v1/time` six times at once and then every 5 s, and believes the answer with the shortest round
        trip, whose error is at most half that trip. The route answers without the arena's lock
        (`unlockedApiPaths`), since a wait for the lock would count as part of the trip.
    - `countdown.js` (`GalaxiaCountdown`) draws. Every frame is a function of "milliseconds until the start" on
        the server's clock, never of how many frames have passed, so displays agree and a dropped frame catches up.
        Sound is scheduled on the Web Audio clock. The numerals are drawn once into bitmaps and then only moved,
        scaled and faded, and the countdown's layers stay in place between countdowns; both are there because the
        alternative held frames for a quarter of a second (see the milestone report for the measurements).
    - `countdown_display.js` (`CountdownDisplay`) joins the two for a display: it arms the countdown when the
        message says `armed`, stops it on `cancelled`, and also on `idle` if it is still counting down to a start
        that has not come, which is how a display that was disconnected learns a start was called off. When the
        game arrives it draws the numerals and plays one countdown invisibly, so that the first real one does not
        pay for the browser's first-time work.

- **Displays.** The audience display (`countdown=overlay|full|light|off`, `sound=true|false`,
    `audioLatencyMs=<n>`) and the alliance station display (`countdown=`, no sound). `overlay` draws over whatever
    is on screen and suits a keyed or transparent display, and is what the audience display starts with; `full`
    dims the screen behind it, and is what the alliance station display starts with, because that display turns
    white when the match starts; `light` leaves out the particles and trailing copies, and is also what a display
    falls back to by itself when its first 30 frames run slow. `static/countdown_preview.html` plays the countdown
    alone and reports frame times.

## Live score (M3b)

`Arena.Score` is a `*field.MatchScore`:

```go
type MatchScore struct {
	Changes []scoring.Change   // Every change, including undo records. The audit log.
	State   *scoring.State     // scoring.Fold(Changes): raw values only.
	Result  *scoring.Result    // scoring.Compute(State): points, breakdown, winner, ranking points.
	Live    *scoring.LiveValues // The game's live values at the last tick.
}
```

All scoring goes through two methods. Like the rest of the arena they are called with the arena's lock held (see
[The arena's lock](#the-arenas-lock)); they take the score lock themselves. Code outside the `field` package reads
the score through `Arena.ScoreSnapshot()` and `Arena.BuildMatchResult()` rather than through `Arena.Score`.

```go
func (arena *Arena) ApplyScoreChange(change scoring.Change) (scoring.Change, error)
func (arena *Arena) UndoScoreChange(seq int, source scoring.Source) (scoring.Change, error)
```

`ApplyScoreChange` fills in `Seq`, `Time` (UTC), `Phase`, `MatchTime` and `Bucket`, checks that the source is
allowed, applies the change, recomputes, notifies browsers and publishes `score.changed`. A refused change is
not recorded; the error says why.

- **Phase and bucket.** While `InMatch`, `Phase` is the current phase. For `score_grace` seconds after a phase
    has ended, a change to an element that the ended phase accepted but the current one does not, or any device
    input to an element the ended phase accepted, is credited to the ended phase (`Bucket`). A phase with
    `robots: disabled` has no window of its own, because nothing can still be on its way from a phase in which
    nothing moved; the window of the phase before it carries on through it. While the match runs, a `Bucket`
    named by a `device`, `scorer` or `referee` is ignored, so that it cannot be used to get around an element's
    `phases`; `admin`, `rule` and `api` sources may name one. In `PostMatch`, `Phase` is `post` and `MatchTime`
    is the time at which the match stopped; device inputs arriving within `score_grace` seconds of the end are
    credited to the phase that was running when the match stopped, and later ones are refused; human edits to
    counters must name the `Bucket` themselves. In every other state changes are rejected, except from `admin`.
- **Taking away what an earlier phase scored.** A counter is kept per phase. While `InMatch`, a decrement that
    the phase it would be credited to cannot cover is credited to the latest earlier phase that can
    (`State.DecrementPhase`), and the change records that phase as its `Bucket`: a game piece scored in one
    phase and knocked out in the next. A source that names a `Bucket` is taken at its word, and a decrement no
    single phase can cover is refused as before.
- **Who may change what.** For `device`, `scorer` and `referee` sources during `InMatch`, the element must
    list that kind in `edit` and must accept the bucket phase. In `PostMatch` scorers and referees may change
    any element. `admin`, `rule` and `api` sources are not restricted. Fouls, cards and the alliance
    disqualification flag may be changed by `referee`, `admin` and `api` only.
- **Who played.** `AllianceState.Bypassed` holds the robot positions whose team took no part. The arena writes
    it in the pass that starts the match (`recordBypassedStations`, source kind `rule`, target `bypassed`), for
    each station that has a team and is bypassed; a station without a team needs no record, because a position
    whose team is 0 in `Options.Teams` already counts as bypassed. Expressions read it as `bypassed` on a robot.
    `device`, `scorer` and `referee` sources cannot change it; `admin` and `api` sources can, which is how match
    review corrects it. The arena's own changes are published as `score.changed`, browsers get the score once,
    later in the same pass, and panels are not sent them one by one.
- **Undo.** `UndoScoreChange` appends a change with `Reverts` set and rebuilds `State` with `scoring.Fold`.
    The source needs the permission it would need to make the change it undoes. A change can be undone once;
    undoing the undo record brings it back. It publishes `score.undone`.
- **Triggers** produce ordinary changes with source kind `rule`. A trigger that would leave a value exactly as
    it is (a boolean that is false and stays false, a number that keeps its value) makes no change, so a game
    that latches many places at once records only the ones that hold something. The triggers of one moment are
    applied as one step (`applyScoreChanges`): each change is recorded and published on its own, and the result
    is computed and sent to browsers once. One computation takes about 0.03 ms for the smallest example game
    and 0.46 ms for the largest (`BenchmarkCompute`, on the development laptop), and the phase a trigger fires
    in is not announced to the robots until its triggers are done.

Live values are re-evaluated on every pass of the arena loop (every 10 ms); if any changed, browsers are
notified.

The referees' confirmation of each alliance's fouls (`Arena.FoulsCommitted(id)`, `SetFoulsCommitted`,
`RefereeScoreReady()`) and the scoring panels' committed flags (`Arena.ScoringPanelRegistry`, keyed by panel id)
are workflow, not score: they are arena state and are reset when a match is loaded.

## Stored results (M3b)

```go
type MatchResult struct {
	Id         int `db:"id"`
	MatchId    int
	PlayNumber int
	MatchType  MatchType
	GameId     string
	GameHash   string                // Identifies the GameSnapshot the match was played with.
	Params     map[string]float64    // Event parameter overrides in force.
	Teams      map[string][]int      // Alliance id -> team number by robot position.
	Changes    []scoring.Change      // The audit log.
	State      *scoring.State        // Fold of Changes. Raw values, never totals.
}
```

- `GameSnapshot{Id, Hash, GameId, Yaml}` stores each distinct game file a result was played with
    (`Database.SaveGameSnapshot`, which stores a hash once; `GetGameSnapshot`; `GetSnapshotGame`, which parses
    each snapshot once). A result is always recomputed with its own snapshot, so editing a game later does not
    rewrite history.
- `Arena.BuildMatchResult()` returns the result of the loaded match as it stands (everything but `PlayNumber`)
    and saves the snapshot. `model.NewMatchResult(game)` is an empty result.
- `MatchResult.Compute(db, playoff)` loads the snapshot and returns the `scoring.Result` and the game.
    `playoff` turns on the game's playoff tiebreakers; callers pass the match's `UseTiebreakCriteria`, which the
    bracket sets for the matches that may not end level.
- Editing a result after the match appends changes with `Phase: "post"` (`MatchResult.Edit(game, change)`,
    `MatchResult.Undo(game, seq, source)`) and saves; the match winner, the rankings and the playoff bracket are
    then recalculated exactly as on first commit.
- A team is disqualified from a match when its robot position holds a card whose definition has
    `disqualifies: true` (`model.DisqualifiedPositions`). In playoffs that disqualifies the alliance:
    `Compute` does this for a result whose `MatchType` is `Playoff`, without changing the stored state.
- A team carries a card into its next match (`Team.YellowCard`) when its robot position held any card in the
    latest result of a completed qualification match; a playoff alliance (`Alliance.YellowCard`) when any robot
    position on its side did in a completed playoff match.
- `model.MatchStatus` (scheduled, hidden, red won, blue won, tie) is stored on the match and derived from
    `Result.Winner` by `model.MatchStatusFromResult(game, result)`: alliance index 0 is "red", index 1 is "blue".
- `model.Ranking` wraps `scoring.TeamRanking` and is keyed by `TeamId`. Rankings are rebuilt from every
    committed qualification result by `tournament.CalculateRankings(db, game, preservePreviousRank)`, which
    scores each result with its own snapshot and sorts with the event's active game.

## WebSocket messages (M3b)

Browsers connect to a page's `/websocket` endpoint and receive `{type, data}` messages. The ones that carry
game content:

### `game`

Sent on connect and whenever the active game changes. `data` is the `gamedef.View`: alliances, stations,
phases with start times and cues, elements with their widgets, foul types, rules, cards, breakdown rows,
ranking point names, ranking order columns, and layout hints. Browser code builds every game-dependent
control and readout from this and never hard-codes a name.

The old `matchTiming` message is gone: phase lengths are in the game view.

### `matchTime`

```json
{ "MatchState": 2, "MatchTimeSec": 37, "PhaseIndex": 2, "PhaseId": "teleop",
  "PhaseTimeSec": 20, "PhaseRemainingSec": 100, "TimeoutDurationSec": 0 }
```

`PhaseIndex` is -1 and `PhaseId` is empty outside `InMatch`. `TimeoutDurationSec` is the length of the timeout
or break that is counting down (or of the last one); during `TimeoutActive`, `MatchTimeSec` counts up towards
it. Sent once a second and on every state or phase change.

### `countdown`

```json
{ "state": "armed", "goAt": 1794510003000, "beats": 3, "intro": true, "voice": "drivers_behind_lines",
  "sound": true }
```

Sent to the audience and alliance station displays when a countdown starts, and `{"state":"cancelled"}` when it
is called off. A display that connects gets the current one: `armed` during a countdown, otherwise
`{"state":"idle"}`. `goAt` is the moment the match starts in UTC milliseconds on the server's clock, `intro`
whether a line is spoken before the first beat and `voice` which, and `sound` is false when the match's sounds
are muted. Nothing is sent at the start itself: every display already knows when it is.

### `realtimeScore`

```json
{
  "gameHash": "…",
  "seq": 41,
  "winner": "red",
  "tiebreak": "",
  "field": { "state": { }, "values": { }, "live": { } },
  "alliances": {
    "red": {
      "score": 16,
      "foulPoints": 0,
      "points": { "balls": 16 },
      "phasePoints": { "balls": { "auto": 6, "teleop": 10 } },
      "values": { },
      "breakdown": [ { "id": "auto_points", "name": "Auto", "value": 6 } ],
      "result": "win",
      "rp": { "win": 2 },
      "rpTotal": 2,
      "live": { },
      "state": {
        "elements": { "balls": { "counts": { "auto": 3, "teleop": 10 } } },
        "robots": [ { }, { }, { } ],
        "fouls": [ { "id": 7, "type": "foul", "phase": "teleop" } ],
        "cards": { },
        "disqualified": false
      }
    }
  }
}
```

`state` is the raw `scoring.AllianceState` (empty properties of a value or a foul are left out; `cards` is keyed
by robot position); everything else is computed. `seq` is the sequence number of the last change, 0 before the
first. Scoring panels render from `state`; displays render from the computed fields.

### `scoreChange`

Sent to scoring and referee panels for each change, so they can show an undo list:
`{ "change": <scoring.Change>, "undone": false }`. After an undo, `change` is the scoring change whose effect
was switched and `undone` says whether it is now out of effect.

A panel that connects is first sent the latest changes of the loaded match (at most twenty, oldest first) as
`scoreChange` messages, each with `undone` as it stands, so that its undo list survives a reload. They arrive
before the `game` message; a panel keeps them and draws its list once it has the game.

### `scorePosted`

The committed match, recomputed from the stored result with its own game snapshot:

```json
{
  "match": { },
  "gameId": "rebuilt-style",
  "gameHash": "…",
  "winner": "blue",
  "tiebreak": "",
  "allianceOrder": ["red", "blue"],
  "cards": [ { "id": "yellow", "name": "Yellow card", "color": "#fdd835", "secondBecomes": "red", "disqualifies": false } ],
  "alliances": {
    "red": {
      "name": "Red",
      "color": "#d32f2f",
      "teams": [101, 102, 103],
      "offFieldTeams": [],
      "score": 133,
      "breakdown": [ { "id": "auto_fuel_points", "name": "Auto fuel", "value": 18 } ],
      "rankingPoints": [ { "id": "win", "name": "Win", "value": 0 } ],
      "rpTotal": 0,
      "cards": { "1": "yellow" },
      "fouls": [ { "id": 36, "type": "major", "rule": "G418", "robot": 3, "phase": "endgame",
                   "typeName": "Major foul", "points": 15, "team": 103,
                   "ruleName": "Extended pinning", "ruleText": "…" } ],
      "result": "loss",
      "disqualified": false,
      "rankings": { "101": { "rank": 2, "previousRank": 1 } },
      "wins": 0,
      "destination": ""
    }
  }
}
```

`match` is the `model.Match` record. `teams` is by robot position and `cards` is keyed by robot position.
`rankings` holds each on-field team's rank before and after, for qualification matches only. `wins`,
`destination` and `offFieldTeams` describe the playoff series and are empty otherwise. `winner` is an alliance
id, or empty for a tie.

### `scoringStatus`

`{ "RefereeScoreReady": false, "PositionStatuses": { "<panel id>": { "Ready", "NumPanels", "NumPanelsReady" } } }`,
with one entry for every scoring panel position of the game.

### Commands from panels

| Panel | Command | Data |
|-------|---------|------|
| scoring, referee | `score` | `{ "alliance", "robot", "element", "op", "value", "bucket" }` |
| scoring, referee | `undo` | `{ "seq" }` |
| referee | `foul` | `{ "alliance", "robot", "type", "rule" }` adds; `{ "alliance", "remove": <foul id> }` removes; `{ "alliance", "update": <foul id>, "robot", "type", "rule" }` corrects |
| referee | `card` | `{ "alliance", "robot", "card" }`, empty card clears |
| scoring | `commitMatch` | none |

A refused command is answered with an `error` message that says why; nothing is recorded.

- `score` only changes scoring elements. Fouls, cards and the disqualification flag are refused there, because
    the commands of their own apply the rules that go with them. The source of a scoring panel's changes is
    `{kind: scorer, id: <panel id>, name: <panel name>}`; the head referee's panel's is
    `{kind: referee, id: head-referee, name: Head referee}` and a line referee's tablet's
    `{kind: referee, id: line-referee, name: <the name it was given>}`.
- A line referee's tablet (`/panels/referee?hr=false&name=...`) only calls fouls and corrects or removes its own
    (a foul's caller is the source of the change that added it); `score`, `undo`, `card`, `toggleBypass`, the signals
    and `commitAndPost` are the head referee's. Its `done` after the match counts it under the scoring panel registry's
    `referee:line` position, shown as `LineReferees` in the `scoringStatus` message; calling or changing a foul takes
    that back. Line referees inform the head referee and never hold up the commit.
- `foul` with `update` corrects the type, the rule or the robot of a foul that was already called. A foul is
    never modified in place: the old one is removed and the corrected one added, so it gets a new id and the audit
    log shows both. The new foul keeps the phase of the old one where the arena lets a referee name a phase (after
    the match). A rule is only kept if the game's catalogue lists it for the foul's type.
- `card` applies two rules from the game's card list before it changes anything. A card whose definition names a
    `second_becomes` card is replaced by that card when the team carries a card from an earlier match
    (`Team.YellowCard`, or `Alliance.YellowCard` in the playoffs) or already holds the same card in this match. A
    card with `disqualifies` cannot be a team's first card: asked for directly, it is refused unless the team
    already has a card in this match or carries one. In a playoff match `robot` may be 0, which gives the card to
    the alliance as a whole, that is to every robot position; that is what the referee panel does in the playoffs.
    The result editor of the match review page is not bound by these rules.

Scoring panel positions come from the game's `layout.scoring_panels`. A game that declares none gets one
panel per alliance, named by the alliance id, plus `field` if it has field elements. `Arena.ScoringPanels()`
returns them, and the pages are `/panels/scoring/<panel id>`. What a panel shows:

- an alliance or robot element, for each of the panel's `alliances` (all alliances if it lists none), if the
    element's `ui.group` is one of the panel's `groups` (any group if it lists none);
- a field element, if the panel lists no alliances and the group passes, or if the panel lists the element's
    group;
- nothing that has `ui.hidden`.

`/panels/scoring/<panel id>/manifest` is the web app manifest of a panel, for pinning it to a tablet's home
screen.

## Web pages and API (M3b)

- **Message order.** Every page that shows game content subscribes to `game` before `matchTime` and
    `realtimeScore`, so on connect the game always arrives first. A page must still cope with any order
    afterwards: when the game changes, the score of the new game and the new game can arrive either way round,
    and `realtimeScore.gameHash` says which game a score belongs to.
- **Colours.** `base.html` sets `--alliance-<index>-color` for the alliances of the active game; `game_view.js`
    keeps them up to date on pages that follow the game live. The classes `red-text`, `blue-text`, `bg-red` and
    `bg-blue` name the two sides of a page and take their colours from those variables.
- **Settings.** The settings page lists `Arena.Games.List()` and marks the games that have errors or do not
    pass `field.CheckGameSelectable`, with the reason. The event's overrides of the selected game's parameters are
    posted as `gameParam.<game id>.<param id>`; an empty value removes the override. While a match is in progress
    or uncommitted no other setting can be saved (reloading the settings reconnects the field hardware), but a
    changed game selection or changed parameters are stored at once. The web layer then calls
    `Arena.LoadSettings()` the next time a match is reset (load, commit or discard), which is what makes the
    arena take the selection into use once it is back in `PreMatch`.
- **Result editor** (`/match_review/<match id>/edit`, or `current` for the match on the field). The page embeds
    the view of the game the result was played with, the raw state and the computed summary; the form is built
    from them in the browser. Saving posts the edited raw state as `stateJson`. The server turns the difference
    into changes by source `{kind: admin, id: match_review}`: a counter is set phase by phase, a boolean or an
    enum is set in the phase the state names for it, a changed foul is removed and added again, and a part of
    the state that is left out is unchanged. For a stored result they are applied with `MatchResult.Edit`
    (`Phase: "post"`) and the match is committed again as an edit; for the match on the field they are applied
    with `Arena.ApplyScoreChange`. If any change is refused nothing is saved and the editor says why.
    `POST /match_review/<match id>/summary` takes the same JSON as its body and returns the summary without
    saving: `{ "winner", "winnerName", "winnerSlot", "tiebreak", "alliances": [ { "id", "name", "slot", "color",
    "teams", "score", "breakdown": [ { "id", "name", "value", "text" } ], "rankingPoints": [ ... ], "rpTotal",
    "result", "disqualified" } ], "errors": [ ] }`. `POST /match_review/<match id>/undo` with `seq` undoes one
    change of the audit log shown on the page, or brings an undone change back when given its undo record.
- **`GET /api/rankings`** returns `{ "Columns": [ { "Name", "Decimals", "Random" } ], "Rankings": [ { "TeamId",
    "Nickname", "Rank", "PreviousRank", "RP", "Played", "Wins", "Losses", "Ties", "Disqualifications", "Sort" } ],
    "HighestPlayedMatch" }`. `Columns` is the active game's ranking order and every ranking's `Sort` has exactly
    one value per column, whatever game the rankings were last calculated under.
- **`GET /api/matches/<type>`** returns each match with `Result`: the stored `MatchResult` and, under
    `Computed`, the `scoring.Result` it computes to with the game it was played with (`alliances` keyed by
    alliance id, `field`, `winner`, `tiebreak`). `Result` is null for a match without one.
- **Reports.** The rankings PDF and CSV print, between the ranking points and the win-loss-tie record, the
    columns of the active game's ranking order except its random tiebreaker, to the decimals the game asks for.
    The cycle time report measures referee time from `Game.Duration()` after the start of the match.

## The Blue Alliance (M3b)

- A played match is published with each alliance's computed score, and with a `score_breakdown` built from the
    game's `tba.breakdown` map: every expression is evaluated for each alliance, and a key containing dots
    (`hubScore.autoCount`) becomes a nested object. A game with no `tba` section is published without
    `score_breakdown`. TBA's "red" and "blue" are the first and second alliance of the game the match was played
    with.
- `TbaClient.PublishRankings(db, game)` publishes the active game's ranking order columns by name (the random
    key is left out), each team's stored sort value under each, and wins, losses, ties, dqs and played.

## Events on the bus (M3b)

| Type | Data |
|------|------|
| `match.loaded` | `id`, `type`, `shortName`, `teams` (station id -> team number) |
| `match.countdown` | `t0` (when the match starts, UTC milliseconds), `beats` (when each beat falls relative to it, in milliseconds, ending with 0), `intro`, `voice`. Not published for a match that starts without a countdown |
| `match.countdown_cancelled` | `reason`, in words |
| `match.started` | `time` (UTC), `lateMs` (how long after its moment the arena loop started the match) |
| `match.phase_changed` | `phase`, `index`, `robots`, `duration` |
| `match.cue` | `cue`, `sound`, `phase` |
| `match.aborted`, `match.ended` | `matchTime` |
| `match.committed`, `match.result_edited` | `id`, `winner`, `scores` (alliance id -> score) |
| `score.changed` | the `scoring.Change` |
| `score.undone` | the reverting `scoring.Change` |
| `station.status` | `station`, `team`, `changed` (which of the following changed), `driverStation`, `robot`, `radio`, `eStop`, `aStop`, `bypass` |
| `station.bandwidth` | `station`, `team`, `overLimit`, `mbps` (the access point's reading), `limitMbps`, `peakMbps` and `secondsOver` (since the match started): published when a team goes over the per-team bandwidth limit or comes back under it |
| `station.stop_command` | `station`, `command` (`estop`, `astop`, `astop_release`), `accepted`, `reason` (when refused), `display`, `nickname`, `address`, `user`: a stop command from a team E-stop display |
| `field.reset`, `field.volunteers` | none |
| `system.started` | `game`: the id of the active game. Published once, when the arena starts running. |
| `system.game_reloaded` | `id`, `valid` |
| `system.game_changed` | `id`, `hash` of the newly active game |

`match.committed` and `match.result_edited` are published by `Arena.PublishMatchCommitted(match, result,
edited)`, which the code that commits a result calls.

Field devices publish the `device.*` events listed at the end of [devices.md](devices.md).

**Sequence numbers** count from 1 in each run of the FMS. `system.started` marks where a run begins.

**The journal** (`bus/journal.go`, `Arena.Journal`). The bus remembers only recent events, and only while
the process lives. The journal is a subscriber of its own that appends every event to a file as one JSON
object per line:

- **Where.** A folder named `journal` beside the database file, one file per day by the local clock of the
    FMS computer: `2026-11-21.jsonl`. Files older than 30 days are deleted when the journal starts and when a
    new day's file begins.
- **When.** It starts in `Arena.Run`, so a test arena writes nothing, and first writes what the bus still
    remembers from before. Events reach the file within a second.
- **Falling behind.** If the bus drops events for the journal, it reads them back from the bus's memory.
    What the bus has also forgotten becomes a line of type `journal.gap` with `after` and `before`, the
    sequence numbers around what was lost.
- **Failing.** A disk that cannot be written is logged once, not once per event, and writing is tried again
    with the next event. The field runs either way.
- **Reading.** `GET /api/v1/journal` lists the days and `GET /api/v1/journal/{day}` downloads one.

## The arena's lock

The arena's state (the match and its clock, the stations, the display modes, the settings, the game in use) is
used by many goroutines: the arena loop, every web request, the driver station listeners, timers. Cheesy Arena
lets them all read and write it at once. Galaxia makes them take turns with one lock, `Arena.Lock` and `Unlock`
in `field/arena_lock.go`. Since 2026-11-21 the race detector is clean on every package, and CI requires it.

**The rule.**

- Code outside the `field` package takes the lock around whatever it reads or changes: `Lock`/`Unlock`, or
    `Do(func)`. The arena's own methods assume their caller holds it and never take it, so they can call each other.
- `Arena.Update` is the exception. It is one pass of the loop, takes the lock itself, and is called without it.
- A goroutine the arena starts takes the lock itself: the driver station listeners, the periodic tasks, delayed
    work (`arena.later`), the game file watcher, the field-action worker, the audience display automation.
- **Nothing waits while holding the lock**: not on a browser, not on the network, not on a long computation. The
    loop needs the lock a hundred times a second, and the loop is what enables and stops robots. Code that must
    wait calls `Arena.Unlocked(func)`, which lets go for the duration. The arena may have changed when it returns,
    so the caller checks again whatever it relied on.
- The lock is not reentrant. Code that holds it must not call `Update`, `Do`, or `Websocket.WriteNotifier`.

On Windows the FMS runs at above normal priority (`priority_windows.go`), so that the loop keeps its pace when other
programs, such as the field cameras' video, fill the processor.

**The web layer** (`web/arena_lock.go`). The router wraps every handler (`routeMux.HandleFunc`):

- the request body is read into memory first (at most 10 MB), so a slow upload is not waited for under the lock;
- the handler runs with the lock held;
- its answer is kept in memory and sent after the lock is released;
- a handler that takes the connection over (a websocket upgrade) releases the lock at that moment. After that it
    takes the lock for each message it handles, with `web.withArena`, which also holds back what it writes to the
    websocket until the lock is released (`Websocket.Hold` and `Release`);
- a handler that streams (the event stream, a journal download, a database download) calls `streamResponse` once
    it has what it needs from the arena.

Some routes are registered with `HandleUnlocked` instead: the four device transport endpoints, which only talk to the
device manager; what is passed on to the field app, which may take minutes; and the database restore, whose upload can
be larger than 10 MB. The last two take the lock to check the login, and the restore again to swap the database in.

What handlers do without the lock, through `Unlocked`: talking to The Blue Alliance and Nexus, hashing and
checking passwords, generating a schedule, writing a PDF out, writing a database backup, asking Windows for the
computer's addresses.

**Committing and loading.** Committing a match and loading the next one let go of the lock in the middle (the
backup, Nexus). So that a second commit or load cannot start in that gap, `web.beginMatchFlow` refuses it with a
message. It cannot wait instead: it would be waiting with the arena's lock held, which the first needs to finish.
`Arena.LoadMatch` asks Nexus before it changes anything, so the field is whole while Nexus answers.

**Parts with a lock of their own** do not need the arena's: the live score (`scoreMutex`), the display registry,
the scoring panel registry, the PLC, the access point and switches (status), the device manager, the lighting
engine, the bus, the journal, the webhook dispatcher. Their locks are taken after the arena's, never before.

**What other goroutines may read without the lock** is copied for them:

- the bus asks which match an event belongs to from whatever goroutine publishes; it gets a copy that `Unlock`
    refreshes (`refreshBusContext`);
- a notifier's message is encoded when `Notify` is called, by the caller, who holds the lock. Listeners receive
    bytes, not pointers into the arena. A client that has just connected gets its first message through
    `Notifier.snapshot`, which takes the notifier's producer lock (`SetProducerLocker`): the arena's for the arena's
    notifiers, the display registry's for a display's own;
- the access point's status is copied into the arena at the start of each pass (`readAccessPoint`);
- the webhook dispatcher asks which database to use from its own goroutines, because a restore replaces it; it
    gets a pointer that `Unlock` keeps current (`sharedDatabase`).

**Device score changes are queued.** The device manager is called by code that holds the arena's lock (the loop
running the debounce timers, a handler pressing a virtual button) and by code that does not (the transports). If
it called `ApplyScoreChange` directly, taking the lock would freeze the first kind and not taking it would race
with the second. So the arena builds the manager with `DeferScoring`: changes are kept and
`Manager.ApplyScoreChanges` hands them over on the next pass of the loop, at most 10 ms later.

**A restored database.** Restoring a backup closes the event's database and opens the uploaded one as a new
`Arena.Database`, with the lock held. Three parts keep some of the database in memory, and each follows:

- the webhook dispatcher asks for the database every time it uses it (above), and reads its outbox again when it
    is given another one;
- the device manager and the lighting engine are told. `LoadSettings`, which a restore ends with, first settles
    the game and then calls `Manager.Configure` with the database, the field profile and the game, and
    `Engine.SetDatabase(db, game)`. Given the database they already have they do nothing more than a settings save
    did before, so `LoadSettings` calls them every time. A database that one of them cannot read is reported on
    the settings page, as a game that cannot be used is; the manager then changes nothing.

They are told rather than left to ask, because:

- the Devices, Bindings and Lighting pages must show the restored event as soon as the restore has answered, so
    both read the new database before `LoadSettings` returns;
- the arena loop calls the manager a hundred times a second, and must not be the one that notices and goes off
    to read a database;
- the transports call the manager without the arena's lock. A function they could ask would have to return the
    shared copy, which is only brought up to date when the lock is released, after `LoadSettings`.

Neither needs the dispatcher's generation counter. Everything in them that touches the database holds their
`storeMu`, and so does the swap, so nothing begins on one database and ends on the other. What the swap does to
connected devices, stops and faults is under [Devices](#a-replaced-database).

**In the log.** `Warning: the arena was held for N ms by GET /some/page` names whatever held the lock for more
than 50 ms (at most one line per five seconds). `Arena loop iteration took a long time` is about the loop's own
work, measured after it has the lock.

**In tests.** A test that has a server or a worker running is one more goroutine: it uses `web.arena.Do`, or the
helpers in `web/web_test.go` (`locked`, `startTestMatch`, `liveState` and the others), which take the lock
themselves and so must not be called inside `Do`.

**Running the detector on Windows.** It needs a C toolchain. Zig serves as one:
`pip install ziglang` into a virtual environment, then
`CGO_ENABLED=1 CC="<venv>/Scripts/python.exe -m ziglang cc" go test -race -ldflags '-extldflags "-lapi-ms-win-core-synch-l1-2-0 -Wl,--no-dynamicbase"' ./...`

**What the work found**, besides the missing owner: two notifier listeners could send on a channel being closed;
the SCC switch client wrote SSH output from two goroutines into one buffer; a driver station connecting and
another disconnecting could overwrite each other's station; The Blue Alliance client's cache of event names was
written from several requests; and several upstream tests shared variables with their mock servers.

**Limits.**

- `Unlocked` trusts its caller to hold the lock. Called by a goroutine that does not, while another does, it would
    release the other's lock. Every caller in the code holds it; tests on one goroutine hold nothing and are safe.
- The loop still sends to field hardware while it holds the lock, as it always has: team signs over UDP, device
    outputs. Those sends do not wait for an answer.
- The plan's command queue, immutable snapshots for readers and a database writer goroutine were not built. The
    lock gives the same guarantee, one owner at a time, without rewriting every handler.
- A restore is not refused while a match is running. The game then stays until the match is over, as for any
    change of settings, and the devices and bindings are replaced at once (see
    [A replaced database](#a-replaced-database)).

## The API, logins and roles (M4)

**The API.** Version 1 lives under `/api/v1` and is described in [openapi.yaml](openapi.yaml), also served as
`/api/v1/openapi.yaml` and `/api/v1/openapi.json`. Two tests keep the description honest:

- `TestApiRoutesMatchTheDescription` compares it with every `/api/v1` pattern the server registers. The router
    (`routeMux` in `web/route_mux.go`) records each pattern, so a route registered anywhere is seen.
- `TestApiAnswersMatchTheDescription` sends real requests and validates each answer, errors included, against the
    schema the description gives for that status.

**Who a request comes from** (`web/auth.go`). `requestIdentity` reads a token from `Authorization: Bearer <token>`
(`gfms_…` is an API token, `gapp_…` an app's sign-in), or else the login session cookie. A request that sends a token is
judged by the token alone.

**Whether it may proceed.** A role is a set of permissions (`model/permission.go`), and an account can have more.
`userMay(w, r, permissions...)` lets through whoever has any of them; `userIsAdmin` and `userCanRead` are short for the
`settings` and `view` permissions. It answers the request itself when it refuses: a page sends nobody-in-particular to
`/login` and shows a logged-in person a "Not allowed" page (403), while paths under `/api/` get 401 or 403 with a JSON
error. `TestEveryRouteAsksWhoIsThere` walks every registered route, so a new one that forgets to ask fails.

**When logins are on.** `authEnabled` is true once the settings have an admin password, or there is an account and its
maker did not leave the pages open (`FieldInfo.PagesOpen`). While it is false every check passes, as in Cheesy Arena,
with two exceptions: the app is always held to its account's permissions, and accounts, API tokens, the admin password
and the database file are only for an account that manages accounts or the field's own computer
(`mayManageAccounts`). `FieldInfo.OpenReading` lets everybody read while logins are on. What each role opens is in
[accounts.md](accounts.md).

**What stays open** (`web/accounts.go`). A websocket or stream is remembered with what its sender could do when it was
let in. `recheckConnections`, called after each change to accounts and sign-ins, closes those that differ now, and
`withArena` drops a command read just before. Nobody is signed out by time during a match: they may need to stop it.

**The activity log.** `audit` writes who did what; `lockedHandler` writes a line for a signed-in person's change whose
handler said nothing. `galaxiafms.local` is answered by the `discovery` package.

- Every route in the API table (`web/routes_api.go`) only reads, and is wrapped in `readerOnly` unless it is in
    `publicApiPaths` (the clock, health, the description, who am I).
- Displays, rankings, reports, match logs, connection reports and the match review list have no check, so a TV or
    a team's phone needs no login. The one display that controls something, the team E-stop display, opens the same
    way and checks the login of each stop command instead.
- The device routes under `/api/v1/devices` use device tokens and are not part of this.

**Storage** (`model/user.go`):

- `model.User` has a role and a salted PBKDF2-HMAC-SHA256 password hash that carries its own work factor
    (`model.PasswordIterations`, 600,000; tests lower it).
- `model.ApiToken` keeps only a SHA-256 hash of the token and its first characters. The token is shown once, on
    the answer that creates it.
- The settings' admin password still logs in as `admin`, a name no user may take.
- A session stores the username and a hash of its token; the role is looked up on every request, so a changed role or a
    deleted user takes effect at once. The app's ends after 90 days without use, a browser's after 30 days without use, and one made
    from a team E-stop display after 16 hours.

**Guessing passwords** (`web/login_throttle.go`). After ten failed logins from one address within a minute, the
login page answers 429 to that address until the minute has passed. The address is the connection's own; headers
that claim another are not believed. User passwords are also slow to check by design; the settings' admin
password is compared directly, so this limit is what slows guessing it. Guesses at one account from many addresses
wait too, up to 30 seconds and never for good; addresses it has logged in from do not. At most two passwords are
hashed at once, so that logins cannot keep the computer from the match.

**Not locking everyone out.** `checkAdminRemains` refuses any change that would leave logins on with no admin:
turning off, demoting or deleting the last admin, or clearing the admin password
while no user is an admin.

**Templates do not escape.** Pages are rendered with `text/template`, as upstream does. Anything a person typed
must be escaped where it is shown: `{{html .Value}}` in a template, `.text()` in JavaScript.

## Webhooks (M4)

[webhooks.md](webhooks.md) is the guide for receivers; this is how the code is put together.

- **Package `webhook`** does not import `web` or `field`. `webhook.Dispatcher` is `Arena.Webhooks`, built in
    `field/arena_webhooks.go` and started in `Arena.Run`, so a test arena starts no goroutines unless a test calls
    `Start`.
- **From event to delivery.** The dispatcher subscribes to every event on the bus. For each event it writes one
    `model.WebhookDelivery` per enabled webhook whose filters select the type. The record is written before
    anything is sent, so the outbox survives a restart, and the same records are the delivery log.
- **Sending.** A scheduler goroutine starts a request for each due delivery, oldest first:

    - at most one request per webhook at a time, so a receiver that is down cannot hold up the others;
    - at most four requests at once over all webhooks;
    - requests have a 10-second limit and do not follow redirects.

- **Retries.** A failed delivery's next attempt is scheduled by `DefaultBackoff` until its deadline, 24 hours
    after it was queued or resent. The clock, the backoff and the HTTP client are options, which the tests replace.
- **Falling behind.** If the bus drops events for the dispatcher, it reads them back from the bus's memory with
    `Since`. What the bus has also forgotten becomes a `webhook.gap` delivery to every enabled webhook.
- **Limits.** `DefaultMaxPending` (5,000) waiting deliveries per webhook and `DefaultKeepFinished` (500) finished
    ones in the log; older ones are given up or pruned.
- **Locks.** `Dispatcher.mu` guards the webhooks, the outbox in memory and the bookkeeping. Requests are made
    without it. The database is asked for through a function each time, because restoring a backup replaces it.
- **Web.** `web/setup_webhooks.go` holds the two pages and the API, all admin only. The pages are drawn in the
    browser from the API (`static/js/setup_webhooks.js`), so they cannot show anything the API does not.

## Devices (M5)

Field devices are specified in [devices.md](devices.md); this is how the code is put together. The package
`device` holds everything about them and never imports `field`: the arena drives it through the API below and
hands it the state of the match. Nothing in it names a game, a device or a channel.

### Types

| Type | What it is |
|------|------------|
| `device.Manager` | Registry, binding set in force, input processing, outputs, faults, stops. `Arena.Devices`. |
| `device.Manifest`, `Channel` | What a device says it has. `ParseManifest`, `Manifest.Validate`. |
| `device.Reading`, `Status`, `Heartbeat` | Input, status and heartbeat messages (`ParseReading` and so on). |
| `device.Command`, `Segment` | An output command; `nil` clears the output. `Transient` marks a sound: never retained. |
| `device.FieldState` | The `field/state` payload. |
| `device.BindingSet`, `InputBinding`, `Action`, `OutputBinding`, `Look` | Bindings, as YAML: `ParseBindings`, `YAML`. |
| `device.Environment`, `Problem`, `Problems` | What bindings are checked against (`Validate`), and what is wrong. |
| `device.Transport`, `Sink` | A transport carries device messages; the manager is its sink. |
| `device.MqttTransport` | The embedded broker. `Arena.DeviceMqtt`. |
| `device.WsTransport`, `HttpTransport`, `SerialTransport` | The other transports. `Arena.DeviceWebsocket()`, `DeviceHttp()`, `DeviceSerial()`. |
| `device.VirtualTransport`, `VirtualDevice` | Devices inside the FMS. `Arena.DeviceVirtual`. |
| `device.Snapshot`, `StationState` | The state of the field handed to output evaluation. |
| `device.Stops`, `Fault`, `FieldAction` | What devices ask of the arena. |
| `device.Info`, `Presence`, `InputValue`, `Refusal` | A copy of everything known about a device, for the pages. |
| `model.Device`, `FieldProfile`, `BindingSet` | The stored records. A binding set is stored as its YAML. |

`EventSettings` has `FieldProfile` (the profile whose bindings apply, `default` for a new event), `DeviceMqttPort`
(1883) and `DeviceMqttWsPort` (8083); a port of 0 turns that listener off. `DeviceSerialPorts` lists the serial
ports to open, separated by commas (none by default). A record written before devices existed (its profile is
empty) gets the defaults. `GetAllFieldProfiles` creates the `default` profile on first
use; renaming a profile carries its binding sets and the event's choice along; the active one cannot be deleted.

### The manager API

For the pages:

```go
Devices() []Info; Device(id) (Info, bool)
CreateDevice(id, name) (token, error); RegenerateToken(id) (token, error) // The token is returned once.
Approve(id); Block(id); Unblock(id); Delete(id)
SetRequired(id, bool); SetNotes(id, notes); SetName(id, name)
Identify(id); Reboot(id)
Faults() []Fault; Faulted() bool; ClearFaults(id) error; ClearAllFaults() error
Bindings() BindingsState // The set in force, with every problem it has now.
ValidateBindings(set) Problems; SaveBindings(set) (Problems, error)
ExportBindings() ([]byte, error); ImportBindings(yaml) (Problems, error)
Environment() Environment; Profile() string; TransportStatuses() []TransportStatus
```

For the arena, from `LoadSettings` and `refreshGame`:

```go
Configure(Setup{Database, Profile, Game, Stations}) error // All of where it stores and what bindings apply to.
```

The arena only uses `Configure`, so that the manager never has two of the three from one event and the third
from another. `SetGame(game, stations)`, `SetProfile(profile)` and `SetDatabase(db)` change one of them and are
what the tests use.

For the arena, from its loop:

```go
SetMatch(MatchInfo)                          // Every pass: running, phase, grace phase, whether scoring takes input.
Tick(now)                                    // Every pass: debounce timers and the heartbeat watchdog.
ApplyScoreChanges()                          // Every pass: the score changes of inputs since the last one.
TakeFieldActions() []FieldAction; ReportFieldAction(action, err)
Stops() Stops; StartConditions() []string
UpdatePlc(plc); UpdateOutputs(*Snapshot)     // Every fifth pass: twenty times a second.
```

`Arena.Update` calls `updateDevices` before `handlePlcInputOutput`, so that a device stop acts in the same pass, and
`updateDeviceOutputs` after the live values are recomputed. Field actions run on the arena goroutine:
`start_match`, `abort_match`, `field_reset` and `volunteers` call the arena's own methods; `commit` and
`next_match` call the handlers the web layer registers with `Arena.SetFieldActionHandler(action, func() error)`,
on a worker goroutine, one at a time, because committing writes a database backup and may talk to The Blue
Alliance. The worker holds the arena's lock while a handler runs, as the router does for a page's handler, and
the handler lets go of it around what it waits for. An error from any of them is a refusal on the device that
asked. Device stops are merged in
`handlePlcInputOutput`: with a PLC, a station is stopped if either stops it, and either's field stop aborts the
match; without one, every station goes through `handleTeamStop` with its device stops, or none, so that a stop made
from a team E-stop display is released at the same points as with a PLC. An event with neither device stops nor
software stops behaves exactly as before. `getStartMatchConditions` appends `StartConditions()`. The arena records
`match.start`, `match.end`, `match.abort`, `phase.<id>.start`, `phase.<id>.end`, `cue.<id>` and `score.posted`
(from `PublishMatchCommitted`) for the next snapshot. The transports start in `Arena.Run`, so a test arena never
opens a port; `LoadSettings` configures the manager and restarts the broker if its ports changed while it runs.

### Threading

- `Manager.mu` guards the registry, the compiled bindings and their state, the outputs, the faults and the field
    action queue. Nothing slow happens under it: score changes, bus events, sends to transports and database writes
    are collected while it is held and carried out once it is released (`deferredWork`, run by `Manager.unlock`).
- Everything that reads or writes the database holds `storeMu`, which is taken before `mu` and never while `mu`
    is held: storing a device (`Manager.save`), deleting one, reading and saving a binding set, and replacing the
    database. Each write stores the record as it is in memory at that moment, so writes cannot land out of order.
    The arena loop never writes: transports (a new pending device, a counter total, going offline) and the pages
    do. Deferred work may store devices, so code that holds `storeMu` releases it before it runs that work
    (`unlockStore`).
- Transports call the `Sink` methods from their own goroutines, in the order each device's messages arrived (MQTT
    hands every message to the manager on the publishing client's goroutine).
- Score changes go to `Arena.ApplyScoreChange`. In the arena the manager is built with `DeferScoring`: it keeps
    them in a queue of its own (`scoreMu`) and the arena loop hands them over with `ApplyScoreChanges` on its next
    pass, so the manager never calls into the arena from a transport's goroutine or from under the arena's lock.
    Without `DeferScoring` (the manager's own tests) each change is applied on the goroutine that caused it. A
    refused change takes `mu` again to record the refusal.
- Lock order: the arena's lock, then `storeMu`, then `Manager.mu`, then the arena's `scoreMutex` (output
    expressions run through `Snapshot.Eval`, which takes it). The arena never calls the manager while it holds
    `scoreMutex`, and the manager never takes the arena's lock.
- Sending never blocks: `SendOutput`, `SendCommand`, `SendField` and `AccessChanged` return at once. The MQTT
    transport queues messages in an outbox drained by a goroutine of its own; outputs coalesce per topic, so the
    latest command of a channel is never lost; device commands and sounds queue in order up to a limit. A
    disconnection it makes runs on a goroutine of its own.
- The MQTT transport's `presenceMu` is held while a connection is recorded and reported, so that `Online` and
    `Offline` reach the manager in the order they happened even when a device reconnects before its old connection
    is seen to go; only a device's current connection counts.
- The WebSocket transport has a reader goroutine per connection (the HTTP handler) and a writer, using the MQTT
    outbox type, and its own `presenceMu`, as for MQTT. HTTP waits run on the request goroutines. The serial
    transport has one goroutine that opens and retries ports and sends the clock, and a reader and a writer per port;
    a per-port lock keeps what the manager hears about a device in order, whether it comes from the port or from an
    access change.
- The PLC is read on the arena goroutine (`UpdatePlc`), where the arena reads it anyway.

### Automations

`automation` ([automation.md](automation.md)) runs on the arena's loop, after the outputs of the bindings and the Lighting
page (`Manager.OnOutputTick`). A run borrows the outputs it uses and returns them, so what drove them before shows
again. What it asks of the arena (load the next match, signal the volunteers) is done after the engine's lock is
released, in the same pass. A panic in it is caught: the automations stop, their outputs go back, and the match goes on.

`Compile` turns the YAML into a program and lists what is wrong; an automation with a mistake is left out, not the whole
set. `DryRun` plays the compiled program against a manager of its own with virtual devices and a clock that it moves, so
that it takes the same code as a real match. `field/arena_automation.go` is what the arena gives it.

Lock order: the arena's, `storeMu`, the engine's `mu`, `Manager.mu`, `scoreMutex`.

### Moving parts and borrowed outputs

`device/motion.go`. A device keeps two commands per output: `base`, what the binding or claimant that drives it wants,
and `outputs`, what is in force. `sendOutput` records the first; `applyOutput` works out the second and is the only
place that sends it. What is asked of a channel is a person's hand (`HoldMoving`) first, then what borrowed it
(`BorrowOutput`, on top of its driver until `ReturnOutput`), then `base`. `guard` then keeps a moving part still when it
must be. The arena reports what stops all movement on every pass (`Arena.updateMotionStop`), right after
`handlePlcInputOutput`; this path runs no expression and touches no database.

### A replaced database

Restoring a backup gives the manager another database while devices are connected and a match may be loaded.
`Manager.Configure` (`device/manager_database.go`) is given the database, the field profile and the game. It
reads the new database's devices and the binding set of that profile and game, and then, in one step under
`mu`, replaces the registry and puts that binding set in force. These are the rules, and why.

**Devices.**

| The device is | What happens |
|---------------|--------------|
| in the new database | It is what that database says: state, token, name, notes, required. Its connections, last inputs, outputs and heartbeat are kept. |
| connected, and not in the new database | It becomes pending again, as a new device would, and is stored. It keeps the token it connected with, which approving it pins. `device.pending` is published. |
| neither | It is forgotten and its outputs are cleared. |
| only in the new database | It is there, offline. |

- A database knows who is approved, and the manager knows who is connected. Neither overrules the other: a
    connection does not make a device approved, and a restore does not disconnect a device that may stay.
- A connected device keeps the manifest it sent, which is newer than a backup's, and the new database is told.
- A counter's running total is that of whoever heard the device last: the manager if the device is connected or
    was last seen by it, otherwise the backup. Going back to an older total would count the difference again, in
    the middle of a match.
- A device whose state or token is no longer what it connected with is reported to the transports
    (`AccessChanged`), which make it connect again. One whose pinned token is another now is refused when it does.
- The PLC is not stored and stays as it is.

**Stops and faults.** A restore must not let go of a stop.

- The level of a stop binding that is unchanged is carried over; a new or changed one is read again from what
    its channel last reported. This is what saving a binding set has always done.
- Faults are kept. A fault stays on its stop binding if the restored set has that binding, by id. If the restored
    set has the stop under another id, on the same channel of the same device, the fault is latched on that
    binding with the reason and time it had (`restoreFaults`). Only a fault whose channel is bound to no stop at
    all in the restored set goes, and `device.fault_cleared` is published for it: there is no stop left to hold.
- A device that was approved and no longer is (pending again, blocked, or forgotten) gets a fault on every stop
    bound to it, as blocking it does. Nothing it reports counts any more, so its stops are held until an operator
    has approved it and cleared them.

**One step.** The restored event may use another field profile and another game. The manager is given all
three together and reads the binding set once, for the profile and the game now in use. A set put in force on
the way, such as the old game's in the new database, would drop the faults of the stops it does not have. For
this, `LoadSettings` settles the game before it configures the devices, and `refreshGame` passes the database
and the profile along with a new game. With a match on the field the game stays until the match is over, as for
any change of settings; the manager then gets the new database with the game still being played.

**A database that cannot be read** changes nothing in the manager: not the devices, and not the profile or the
game, so the bindings in force keep their stops and faults. The error is shown on the settings page, and the
next `LoadSettings` tries again.

**In between.** The old database is closed a moment before the manager is given the new one. A device stored in
that moment is logged as `Failed to store device`; nothing is lost, because the registry in memory is what is
carried over, and what changed is stored in the new database.

### Plugging in

- **A transport** implements `device.Transport` and is added with `AddTransport`; the WebSocket, HTTP and serial
    ones are created in `field/arena_device_transports.go` the first time settings load, and found again with
    `Manager.Transport(name)`. When
    a device connects it calls `Authenticate` (or `AuthenticateLocal`, without a token) and then `Online`; it decodes
    messages with `ParseManifest`, `ParseStatus`, `ParseReading` and `ParseHeartbeat`, hands them to `Manifest`,
    `Status`, `Input` and `Heartbeat`, reports what it cannot read with `Malformed`, and calls `Offline` when the
    device goes. `OutputsOf(id)` is what to send a device that connects; `Access(id)` is what it may do now;
    `AccessChanged` asks the transport to make the device reconnect, or drop it. A transport that implements
    `StatusReporter` says how it is doing on the Devices page.
- **The Lighting engine** claims the output channels of its fixtures with `ClaimOutputs(owner, refs)` (refused
    for a channel the bindings drive; a binding to a claimed channel is refused in turn), registers
    `OnOutputTick(func(*Snapshot))`, which runs on the arena goroutine after the bindings are evaluated, and sends with
    `DriveOutput(owner, ref, command)`, which like the bindings only sends what changed. `ReleaseOutputs(owner)`
    clears its channels.
- **The pages** use the manager API, `Arena.DeviceVirtual.Connect(manifest)` for virtual devices, and the
    `device.*` bus events.
- The broker library (mochi-mqtt) is only used in `device/mqtt_mochi.go` and `device/mqtt_ws.go`, behind the
    `broker` interface. Replacing it means writing those again. `mochiBroker.Repair` works around a race in its
    session takeover that can leave a reconnected device deaf. The serial library (`go.bug.st/serial`) is only used
    in `device/serial_transport*.go`; without cgo on macOS it lists port names only.
- Tests speak MQTT through `device/mqtttest`, a minimal MQTT 3.1.1 client, rather than a client library, so that
    `go.mod` gains only the broker.

### Lighting

Package `lighting` drives the fixtures set on the Lighting page ([devices.md](devices.md#the-lighting-page)).

- **Wiring.** `Arena.Lighting` (`field/arena_lighting.go`) hooks `OnOutputTick`. The arena supplies `FieldInfo`
    (field stop, teams ready, awards) on its goroutine, and the winner comes from the bus's `match.committed`.
- **The countdown** reaches the engine as the snapshot's clock state `countdown` and the device events
    `countdown.beat`, `countdown.go` and `countdown.cancel`, which it turns into the moments `countdown`,
    `countdown_beat` and `countdown_go`. Output ticks come every 50 ms, so a beat reaches a fixture within that
    of its moment; a device that needs to be closer reads `t0` from `field/state`.
- **Compiling.** Configurations compile once per change of game, profile, configuration or manifest, in a
    background reload. The tick holds the outputs as they are until the reload is done.
- **Locks.** `storeMu` (database writes and reloads, never taken by the tick), then `Engine.mu`. The manager is
    never called with `mu` held. The tick does no I/O; expressions run through `Snapshot.Eval`, guarded by
    `recover`.
- **Storage.** `model.LightingFixture` and `model.LightingScenes`, keyed by profile id. Deleting a profile
    deletes its lighting.
- **A replaced database.** `Engine.SetDatabase(db, game)` swaps the database under `storeMu` and reloads before
    it returns, rather than at the next tick, so that the page shows the restored lighting at once. The claim
    that ends every reload lets go of, and clears, the fixtures the new database does not have. The arena calls it
    after the device manager has the database and the game is settled, because lighting is compiled against the
    manager's devices and claims channels around its bindings.
- **Expressions** see what bindings see, through `device.OutputRoots` and `Manager.OutputExtraRoots`.
- **The page's feed** is a WebSocket: the engine pushes what every fixture shows when it changes, and the browser
    animates it with `LedPatterns` on the server's clock.
