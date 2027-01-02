---
title: A game is a file
description: In Galaxia FMS a game is one text file. What is in it, what the FMS makes of it, and where to start with your own.
---

# A game is a file

This page is for the person who has to make Galaxia run a game: this year's FRC game, an old one, or one your team made
up. It says what a game file holds, what the FMS makes of it, and which page to read next.

Galaxia has no game built into its program. Each game is one text file, `game.yaml`, in a folder of its own. Choose
another game and the match clock, the scoring tablets, the referee's tablet, the screens and the rankings all follow. You
write no code.

> [!NOTE]
> **Tried in simulation only.** The 2025 example and the game of the tutorial were played in the real program with no robot on
> the field. We know of no event with real robots that used them. Tell us how it went:
> [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## What is in the file, and what comes out

```mermaid
flowchart LR
  subgraph file["game.yaml"]
    phases["Phases<br>how long, what the robots do"]
    elements["Elements<br>what can be scored, and points"]
    fouls["Fouls and cards"]
    rules["Derived values<br>bonuses and conditions"]
    ranking["Ranking points<br>and ranking order"]
  end
  subgraph fms["What Galaxia makes of it"]
    clock["Match clock, sounds,<br>robots on and off"]
    scorer["Scoring panels"]
    referee["Referee panel"]
    score["Score, computed again<br>after every change"]
    displays["Audience and<br>other displays"]
    standings["Standings"]
  end
  phases --> clock
  elements --> scorer
  fouls --> referee
  scorer --> score
  referee --> score
  rules --> score
  score --> displays
  score --> standings
  ranking --> standings
```

| Word | What it means | In the 2025 example |
|------|---------------|---------------------|
| **Alliance** | A side of the match, with its colour | Red and blue, three robots each |
| **Phase** | A part of the match, with its length and what the robots may do | Autonomous, a pause, teleop |
| **Element** | One thing that is scored: a count, a yes or no, a choice, a time or a number | The algae in the processor |
| **Foul** | What a referee can call, and the points it gives to the other side | A minor and a major foul |
| **Derived value** | Something worked out from the elements | Did both alliances cooperate? |
| **Ranking point** | What a team collects over its matches besides winning | Enough coral on every level |

Galaxia stores only what happened, such as "three balls in autonomous". Every score is worked out again from that, so a
correction after the match puts points, ranking points and standings right by itself.

## Which games can be played

- **Two alliances of one, two or three robots** can be chosen for the field. That is every FRC game of recent years.
- The file may describe one to four alliances of up to four robots. Galaxia checks and scores such a game, and you can play
  it in the editor's **Test match**, but it cannot be chosen for the field yet. It is listed as "(cannot be selected)".

## Where to start

| You want to | Read |
|-------------|------|
| Learn it, in about 70 lines of YAML | [Write your first game](first-game.md) |
| Get the new FRC game running on kickoff day | [Kickoff day](kickoff-day.md) |
| Start from a game that exists | [The example games](examples.md) |
| Be sure that the points are right | [Test a rule](testing-rules.md) |
| Change a game on the field computer | [Edit games in the FMS](editor.md) |
| Look up a key | [Every key](keys.md), or the [full reference](../game-definition.md) |
| Connect a sensor or a light to an element | [Bindings](../devices.md#bindings) |
