---
title: Test a rule before a match does
description: Write worked examples for a Galaxia game in tests.yaml, run them in a second, and read what a failed one says.
---

# Test a rule before a match does

This page is for whoever writes a game file. A worked example is a small match on paper: "red scored this, blue scored
that, so the score must be this". Galaxia plays all of them in a second and tells you which ones come out differently.

You need a `game.yaml` and a terminal. [Write your first game](first-game.md#before-you-start) shows how to open one in
the folder that holds your games, and how to make `galaxia-fms` known to it. The commands below are for the game of that
tutorial, `my-first-game`.

## Write one

Beside `game.yaml`, in the same folder, make a file `tests.yaml`:

```yaml
cases:
  - name: Auto balls are worth double
    state:
      red: { balls: { auto: 3, teleop: 10 } }
      blue: { balls: { teleop: 15 } }
    expect:
      winner: red
      red: { score: 16 }
      blue: { score: 15 }
```

`state` is what happened on the field. `expect` is what must come out. Only what you write under `expect` is checked.

**Work the numbers out by hand from the game manual, before you run it.** If you copy the number that the program gives you,
the example only says that the program agrees with itself.

## Run them

```bash
galaxia-fms game test my-first-game
```

```text
  pass  my-first-game: Auto balls are worth double
```

A failed one says what came out and what you wanted:

```text
  FAIL  my-first-game: Auto balls are worth double
          red.score: got 16, want 13
1 failed
```

Then either the rule in `game.yaml` is wrong, or your sum is. Read the manual again before you change either.

## How to write what happened

| You want to say | Write under the alliance |
|-----------------|--------------------------|
| 3 balls in autonomous, 10 in teleop (a counter) | `balls: { auto: 3, teleop: 10 }` |
| The beacon is lit (a boolean) | `beacon: true` |
| The shield was set to full in teleop (an enum with a phase) | `shield: { value: full, phase: teleop }` |
| Held for 12.5 seconds (a timer) | `hold: 12.5` |
| What each robot did, in the order of their stations | `robots: [{ climb: high }, { climb: low }, {}]` |
| The third robot did not play | `robots: [{}, {}, { bypassed: true }]` |
| Two fouls were called **against** this alliance | `fouls: [foul, foul]` |
| The robot in station 1 got a yellow card | `cards: { 1: yellow }` |

What belongs to the whole field goes under `field:` beside `red:` and `blue:`. To try another value of a parameter write
`params: { bonus_threshold: 10 }` beside `state:`, with `1` and `0` for on and off. `playoff: true` applies the playoff
tiebreakers. The [reference](../game-definition.md#worked-examples) has one example with everything in it.

## Which examples to write

One for each rule that somebody could get wrong. These find most mistakes:

- **Nothing happened.** A tie, no points, and the ranking points of a tie.
- **Just under and just at each threshold.** 19 balls and 20 balls, when 20 give a ranking point.
- **The same thing in autonomous and in teleop.**
- **A foul.** The points go to the other alliance.
- **The loser gets a bonus ranking point.** It must not depend on winning.
- **A robot that did not play**, for a rule that says "all robots".
- **A tie in a playoff match**, one example for each tiebreaker.
- **Every example the manual itself works out.**

The 2025 game has [31 of them](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/reefscape/tests.yaml).

## What an example cannot find

An example starts from the end: what was scored, and in which phase. It does not run the clock. So it does not try:

- **triggers**: write the value that the trigger would have set;
- **who may press what, and when** (`edit` and `phases`);
- **sounds, the countdown, and what the screens look like**;
- **values under `live`**. Use the clock in the editor's [Test match](editor.md#play-a-test-match) for those.

Play one whole match for these, as in the [last step of the tutorial](first-game.md#8-play-a-match).

## If it does not work

| What you see | What it means |
|--------------|---------------|
| `nothing to run` | There is no file `tests.yaml` beside `game.yaml` |
| `state of red: there is no element "bals"` | The id under `state` is not one of the game's elements |
| `balls is a counter; write its counts per phase` | Write `{ auto: 2, teleop: 5 }`, not one number |
| `red.scor is not something a case can check` | `expect` knows `score`, `result`, `foul_points`, `points`, `breakdown`, `values`, `rp`, `rp_total` and `stats` |
| ``cannot unmarshal !!bool `true` into float64`` | A parameter under `params` is `1` or `0`, not `true` or `false` |
| An example passes that should fail | Look at the word `expect`. A misspelled one, such as `expects`, checks nothing and passes |

## One match without an example

`game score` shows the whole result of one state, as the final score screen would:

```bash
galaxia-fms game score my-first-game state.yaml
```

The file has the same form, with `state:` at the top. The [tutorial](first-game.md#7-see-one-whole-score) shows its output.
