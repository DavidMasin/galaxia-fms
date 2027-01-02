---
title: Kickoff day, from the game manual to a running field
description: The order of work that turns a new FRC game manual into a game Galaxia FMS can run, as a checklist.
---

# Kickoff day: from the game manual to a running field

This page is for the two or three people who will make your field run the new FRC game. It is the order of work, with what
to read in the manual for each step. At the end your field plays the match, and the tablets and screens count it.

The order comes from an exercise: the 2025 game was written for Galaxia
[from its manual alone](../milestones/kickoff-2025.md). Nobody has done it on a real kickoff day yet.

> [!NOTE]
> **Tried in simulation only.** The 2025 game was played in the real program with no robot and no sensors. Tell us how your
> kickoff went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## How much work it is

Nobody timed the exercise, so there is no honest number of hours here. This is what the 2025 game took, for you to compare
the new game with:

| Part | How much of it |
|------|----------------|
| Manual sections read | Five: the field, the match, the scoring, the violations, and the tournament |
| Elements | 78. 72 of them are two entries for each of 36 places; only 6 are anything else |
| Foul rules for the referee's list | 40 |
| Worked examples | 31 |
| Changes to Galaxia itself | 5, which every game can use since then |

**You do not need all of it to play.** The first four steps give a field that runs the match, and everything after them can
come on the next days.

## Before kickoff

- [ ] Install the [latest Galaxia](https://github.com/Galaxia5987/galaxia-fms/releases/latest) and play one match of an
  [example game](examples.md).
- [ ] Do the tutorial: [Write your first game](first-game.md). It teaches everything that steps 1 to 4 need.
- [ ] Decide who writes the file, and who reads the manual aloud and checks.

## The day, step by step

### 1. Read before you write

- [ ] Read the sections on the field, the match, the scoring and the violations once, without writing YAML.
- [ ] Write a list of **everything that can give points**, and for each: does one robot, one alliance or the whole field
  do it? Is it a count, a yes or no, a choice, or a time? Does it matter when it happened?

That list is your `elements`. Getting it right saves the most work.

### 2. The match clock

- [ ] Press **New game** on **Setup → Games**.
- [ ] Write the phases: their lengths, and pauses in which the robots are off.
- [ ] Add the sounds the manual lists, and `score_grace`, the seconds in which something still counts after a phase ends.

> [!WARNING]
> From here on, **Start match** makes real robots drive. Keep people off the field, and keep the Driver Station's own stop and
> the robot's main breaker within reach. Stops that go through the FMS are an extra stop, not the only one. Read
> [Running matches](../running-matches.md) first.

Save and choose the game. **Your drivers can already drive the real match times.**

### 3. What can be scored

- [ ] One element for each line of your list, with the points from the manual's table.
- [ ] Give each element `phases`, the phases in which it can be scored. Without it, what a scorer presses in the pause after
  autonomous is counted for the pause, and earns nothing there.
- [ ] Put `edit: [device, scorer]` on everything a sensor could count one day.

### 4. Who wins

- [ ] The foul types and their points.
- [ ] The rows of the final score, under `breakdown`.
- [ ] The ranking point for a win and for a tie.

**Now play one match** with somebody at each scoring panel. This is a field that works. Let the drivers have it while you
go on.

### 5. The rules that are easy to get wrong

- [ ] Bonuses and conditions, as `derived` values.
- [ ] The other ranking points. Make each threshold that an event may change a parameter.
- [ ] A worked example for each rule, [worked out by hand](testing-rules.md) from the manual before you run it.

### 6. What the referees need

- [ ] The list of rules under `fouls: rules:`, in your own words.
- [ ] Cards.
- [ ] A foul type of its own for a violation that gives more than points, such as a ranking point.

### 7. Rankings and playoffs

Only if you will run a tournament.

- [ ] The ranking order and its tiebreakers.
- [ ] The playoff tiebreakers, with one worked example each.

### 8. The screens

- [ ] The scoring panels: who sees what. Two scorers for one alliance each get a panel with their `groups`.
- [ ] What the audience sees beside the score.

### 9. Sensors and lights

> [!WARNING]
> A binding can also move things. Before you connect anything that moves, clear the field around it and keep its power switch
> within reach.

The game file does not say which sensors your field has. Connect them on **Setup → Bindings**
([how](../devices.md#bindings)). The 2025 report has
[an example](../milestones/kickoff-2025.md#wiring-the-field) for a counting sensor, a switch and a light strip.

## From the manual to the file

| The manual says | The file says |
|-----------------|---------------|
| "Autonomous is 15 seconds" | a phase with `robots: auto` |
| "3 seconds for scoring" between two periods | a phase with `robots: disabled`, and `score_grace` |
| "2 points each" | `points: 2` |
| "4 points in autonomous, 2 in teleop" | `points: { auto: 4, teleop: 2 }` |
| A robot parks, climbs low or climbs high | an `enum` with `scope: robot` |
| A grid of places, each filled or empty | a `boolean` for each place, with `row` and `column` |
| "If at least 20 ..." | a parameter, and an expression that compares with it |
| "If both alliances ..." | a derived value with `scope: field` |
| "Scored in autonomous and still there at the end" | a [latch](../game-definition.md#triggers) |
| "The alliance with more points in autonomous ..." | a trigger at the end of autonomous, which may flip a coin |
| The field tells the robots something | `ds_game_data` |

Each has an example in the [reference](../game-definition.md) or in an [example game](examples.md).

## When the rules change

Team Updates will change the manual. Then:

1. Change the worked example first, so that it says what the new rule says. Run it: it must fail.
2. Change `game.yaml` until it passes, and run all the others too.
3. Save. Results that are already posted keep the rules they were played with.

## What a game file cannot say

Found while writing the 2025 game, and still so:

- whether the match is a qualification or a playoff match;
- that a foul takes points from one robot rather than from its alliance. The scorer corrects that robot by hand;
- anything by the clock once the match has ended.

If the new game needs something else that the file cannot say, [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).
Write what the rule is. Until then, let the scorer enter the result of that rule by hand, as an element of its own.

## Where to go next

- Run the first matches with your drivers: [Driver practice](../practice.md).
- Run matches with other teams: [Running matches](../running-matches.md).
- Count with sensors instead of people: [Your first sensor](../tutorial-first-sensor.md).
- Look up what a game file can say: [the reference](../game-definition.md).
