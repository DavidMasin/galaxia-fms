---
title: Write your first game
description: A tutorial from an empty file to a match played on Galaxia FMS, in eight steps, with what you should see at each one.
---

# Write your first game

You write a small game here and play a match of it. It is for anybody who can edit a text file; you do not need a robot, a
field or any programming. Every step ends with a check, and you see here what the check printed for us.

The game: robots score balls. A ball is worth two points in autonomous and one in teleop. A foul gives the other alliance
three points. An alliance with 20 balls gets a bonus ranking point.

> [!NOTE]
> **Tried in simulation only.** The steps were done with Galaxia 1.6.1 on Linux, with no robot on the field. The commands for
> Windows were not run.

## Before you start

You need a computer with Galaxia FMS, [installed](../installing.md) or unpacked from the
[latest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest). It does not have to be the field computer.

1. Make a folder for your games, such as `games` in your documents. In it make a folder `my-first-game`. The name of that
   folder is the **id** of the game.
2. Open a terminal in `games`. On Windows: open the folder in the File Explorer, type `powershell` in the address bar and
   press Enter.
3. Tell the terminal where Galaxia is, so that `galaxia-fms` is enough from now on. Put your own version in place of
   `1.6.1`, and your own folder if you unpacked Galaxia yourself:

    Windows (PowerShell), when Galaxia is installed:

    ```powershell
    Set-Alias galaxia-fms "C:\Program Files\Galaxia\versions\1.6.1\galaxia-fms.exe"
    ```

    Linux or macOS, when you unpacked it in your home folder:

    ```bash
    alias galaxia-fms="$HOME/galaxia-fms/galaxia-fms"
    ```

These commands only read your files. They do not start the field and change nothing in a Galaxia that runs.

> [!TIP]
> You can do everything here without a terminal too, on the page **Setup → Games**. It checks the file while you type.
> Only the worked examples of step 5 need the terminal. See [Edit games in the FMS](editor.md).

## 1. Say what the game is called

Make the file `my-first-game/game.yaml` with any text editor, and write:

```yaml
schema: 1
id: my-first-game
name: My First Game
version: "1.0"
description: Robots score balls. A ball in autonomous is worth two points, in teleop one.
```

Check it:

```bash
galaxia-fms game validate my-first-game
```

```text
my-first-game/game.yaml: error: line 1: missing properties 'alliances', 'match'
```

That is right: a game needs at least its alliances and its match. Every message names the line to look at. On Windows the
path has a `\` in it.

> [!IMPORTANT]
> In YAML the spaces at the start of a line have a meaning: they say what belongs to what. Use spaces, never the Tab key,
> and keep them exactly as they are here.

## 2. Two alliances and a match

Add this under what you have:

```yaml
alliances:
  size: 3
  list:
    - { id: red, name: Red, short: R, color: "#d32f2f" }
    - { id: blue, name: Blue, short: B, color: "#1565c0" }

match:
  countdown: { enabled: true, voice: drivers_behind_lines, beats: 3 }
  phases:
    - id: auto
      name: Autonomous
      duration: 15
      robots: auto
      cues:
        - { at: start, sound: match_start }
        - { at: end, sound: phase_end }
    - { id: pause, name: Pause, duration: 2, robots: disabled }
    - id: teleop
      name: Teleop
      duration: 120
      robots: teleop
      cues:
        - { at: start, sound: resume }
        - { remaining: 20, sound: warning, id: endgame }
        - { at: end, sound: match_end }
  score_grace: 2
```

Check again with the same command:

```text
my-first-game/game.yaml: ok (My First Game: 2 alliances of 3, 3 phases, 0 elements, 2:17)
```

Two alliances of three robots, and a match of 15 seconds, a pause of 2, and 120 seconds: 2 minutes and 17 seconds. `cues` are
the sounds. `score_grace` is how many seconds after autonomous a sensor may still report a ball for it.

This game can be played already. Nobody can score in it yet.

## 3. Something to score, and a foul

```yaml
elements:
  - id: balls
    name: Balls
    type: counter
    scope: alliance
    points: { auto: 2, teleop: 1 }
    edit: [device, scorer]
    phases: [auto, teleop]
    cycle: true

fouls:
  types:
    - { id: foul, name: Foul, points: 3 }
```

- `type: counter` counts. `scope: alliance` means that there is one count for each alliance.
- `points` has a value for each phase.
- `edit` says who may change it during the match: a sensor (`device`) and the person with the scoring tablet (`scorer`).
- `phases` says when it can be scored. The pause is not in the list, so a ball that the scorer enters in the pause is
  counted for autonomous. Without this line it would be counted for the pause, and earn nothing.
- The foul gives its 3 points to the other alliance.

```text
my-first-game/game.yaml: ok (My First Game: 2 alliances of 3, 3 phases, 1 elements, 2:17)
```

## 4. The rows of the final score

```yaml
breakdown:
  - { id: auto_points, name: Auto, expr: "own.phase_points.bals.auto" }
  - { id: teleop_points, name: Teleop, expr: "own.phase_points.balls.teleop" }
  - { id: foul_points, name: Fouls, expr: "own.foul_points" }
```

There is a mistake in it, on purpose. The check finds it:

```text
my-first-game/game.yaml: error: line 49 (/breakdown/0/expr): in expression "own.phase_points.bals.auto": "own.phase_points" has no property "bals" (did you mean "balls"?)
```

Correct `bals` to `balls` in that line, and check again:

```text
my-first-game/game.yaml: ok (My First Game: 2 alliances of 3, 3 phases, 1 elements, 2:17)
```

What stands in quotation marks after `expr:` is an **expression**, a small formula. `own` is the alliance whose score is being
worked out. Galaxia checks every name in it when it reads the file, not in the middle of a match.

These rows are for showing. The score itself is always all the points together.

## 5. Check the points with an example

The file is correct, but is the game? Make a second file, `my-first-game/tests.yaml`, with a match worked out by hand. Here
we made a mistake ourselves and forgot that balls in autonomous count double:

```yaml
cases:
  - name: Auto balls are worth double
    state:
      red: { balls: { auto: 3, teleop: 10 } }
      blue: { balls: { teleop: 15 } }
    expect:
      winner: red
      red: { score: 13 }
      blue: { score: 15 }
```

```bash
galaxia-fms game test my-first-game
```

```text
  FAIL  my-first-game: Auto balls are worth double
          red.score: got 16, want 13
1 failed
```

3 balls in autonomous are 6 points, and 10 in teleop are 10. The game is right and our sum was wrong. Change `13` to `16`, and
add an example for the foul at the end of the file:

```yaml
  - name: Fouls give points to the other alliance
    state:
      red: { balls: { teleop: 5 }, fouls: [foul, foul] }
      blue: { balls: { teleop: 2 } }
    expect:
      winner: blue
      red: { score: 5, foul_points: 0 }
      blue: { score: 8, foul_points: 6 }
```

```text
  pass  my-first-game: Auto balls are worth double
  pass  my-first-game: Fouls give points to the other alliance
```

Blue scored 2 and got 6 from red's two fouls. More about this in [Test a rule](testing-rules.md).

## 6. Ranking points, with a number that an event can change

Add this to `game.yaml`:

```yaml
params:
  bonus_threshold: { name: Balls for the bonus ranking point, type: int, default: 20, min: 1 }

ranking:
  points:
    - { id: win, name: Win, expr: "result == 'win' ? 2 : result == 'tie' ? 1 : 0" }
    - { id: bonus, name: Ball bonus, expr: "own.balls.total >= params.bonus_threshold" }
  stats:
    - { id: match_points, name: Match points, expr: "own.score - own.foul_points" }
  order:
    - { name: Ranking score, expr: "rp / played", decimals: 2 }
    - { name: Avg match points, expr: "match_points / played", decimals: 1 }
    - { random: true }
```

- A win is 2 ranking points, a tie 1, a loss 0. The bonus is 1 when its condition is true.
- The 20 is a **parameter**. An event can change it on the settings page, without touching the file.
- `order` is how teams are ranked: first by ranking points for each match played, then by points, then by a coin flip.

And three examples at the end of `tests.yaml`, one just under the limit and one exactly at it:

```yaml
  - name: Nineteen balls are not enough for the bonus
    state:
      red: { balls: { auto: 4, teleop: 15 } }
    expect:
      red: { rp: { win: 2, bonus: 0 }, rp_total: 2 }

  - name: Twenty balls give the bonus, also to the loser
    state:
      red: { balls: { teleop: 20 } }
      blue: { balls: { auto: 15 } }
    expect:
      winner: blue
      red: { rp: { win: 0, bonus: 1 }, rp_total: 1 }

  - name: The event can lower the threshold
    params: { bonus_threshold: 10 }
    state:
      red: { balls: { teleop: 10 } }
    expect:
      red: { rp: { bonus: 1 } }
```

```text
  pass  my-first-game: Auto balls are worth double
  pass  my-first-game: Fouls give points to the other alliance
  pass  my-first-game: Nineteen balls are not enough for the bonus
  pass  my-first-game: Twenty balls give the bonus, also to the loser
  pass  my-first-game: The event can lower the threshold
```

## 7. See one whole score

To see everything a match gives, write a file `state.yaml` beside the folder `my-first-game`:

```yaml
state:
  red: { balls: { auto: 4, teleop: 18 } }
  blue: { balls: { auto: 2, teleop: 9 }, fouls: [foul] }
```

```bash
galaxia-fms game score my-first-game state.yaml
```

```text
                                     Red        Blue
Auto                                   8           4
Teleop                                18           9
Fouls                                  3           0
Score                                 29          13
Result                               win        loss
RP: Win                                2           0
RP: Ball bonus                         1           0
Ranking points                         3           0

Red wins.
```

## 8. Play a match

Now on a running Galaxia FMS. Nobody has to be on the field.

1. Open **Setup → Games**, press **New game** and give it the id `my-first-game`.
2. Delete what is in the box, paste your whole `game.yaml`, and press **Save**. The badge says **Valid**.
3. Open **Setup → Settings**, tab **Game**. Choose **My First Game** and press **Save All Settings**. Your parameter is there
   too:

    ![The tab Game of the settings with My First Game chosen and the field for the number of balls for the bonus ranking point](../images/games/choose-game.png)

4. Open these three pages, each in a tab of its own or on a tablet: **Panels → Red**, **Panels → Blue** and **Panels → Head
   referee**. Open **Displays → Audience** too. You made none of these pages: they come from your file.
5. Open **Tournament → Match play**. Press **Bypass** at each of the six stations, because no robot is there. The line under the
   buttons says **Ready to start.**
6. Press **Start match**. After the countdown, press **+** on the scoring panels, and a foul on the referee's.

![The scoring panel of the red alliance in teleop, with 22 balls and a list of recent changes, each with an Undo button](../images/games/scoring-panel.png)

![The head referee's panel with a foul called against blue, and both alliances' points beside it](../images/games/referee-panel.png)

When the match is over, press **Commit** on both scoring panels and then **Commit and post** on Match play. If somebody has
not committed yet, such as the head referee, it says who, and you press **Commit and post** once more. The audience display
shows the final score, with the rows you wrote in step 4. We entered the balls and the foul of step 7, and got the same
29 to 13:

![The final score on the audience display: red wins with 29 points against 13, with rows for auto, teleop and fouls](../images/games/final-score.png)

> [!WARNING]
> With a real robot on the field, **Start match** makes it drive. Keep people away from it, and keep the Driver Station's own
> stop and the robot's main breaker within reach. Read [Running matches](../running-matches.md) first.

## The whole file

<details markdown="1">
<summary>game.yaml</summary>

```yaml
schema: 1
id: my-first-game
name: My First Game
version: "1.0"
description: Robots score balls. A ball in autonomous is worth two points, in teleop one.

alliances:
  size: 3
  list:
    - { id: red, name: Red, short: R, color: "#d32f2f" }
    - { id: blue, name: Blue, short: B, color: "#1565c0" }

params:
  bonus_threshold: { name: Balls for the bonus ranking point, type: int, default: 20, min: 1 }

match:
  countdown: { enabled: true, voice: drivers_behind_lines, beats: 3 }
  phases:
    - id: auto
      name: Autonomous
      duration: 15
      robots: auto
      cues:
        - { at: start, sound: match_start }
        - { at: end, sound: phase_end }
    - { id: pause, name: Pause, duration: 2, robots: disabled }
    - id: teleop
      name: Teleop
      duration: 120
      robots: teleop
      cues:
        - { at: start, sound: resume }
        - { remaining: 20, sound: warning, id: endgame }
        - { at: end, sound: match_end }
  score_grace: 2

elements:
  - id: balls
    name: Balls
    type: counter
    scope: alliance
    points: { auto: 2, teleop: 1 }
    edit: [device, scorer]
    phases: [auto, teleop]
    cycle: true

fouls:
  types:
    - { id: foul, name: Foul, points: 3 }

breakdown:
  - { id: auto_points, name: Auto, expr: "own.phase_points.balls.auto" }
  - { id: teleop_points, name: Teleop, expr: "own.phase_points.balls.teleop" }
  - { id: foul_points, name: Fouls, expr: "own.foul_points" }

ranking:
  points:
    - { id: win, name: Win, expr: "result == 'win' ? 2 : result == 'tie' ? 1 : 0" }
    - { id: bonus, name: Ball bonus, expr: "own.balls.total >= params.bonus_threshold" }
  stats:
    - { id: match_points, name: Match points, expr: "own.score - own.foul_points" }
  order:
    - { name: Ranking score, expr: "rp / played", decimals: 2 }
    - { name: Avg match points, expr: "match_points / played", decimals: 1 }
    - { random: true }
```

</details>

<details markdown="1">
<summary>tests.yaml</summary>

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

  - name: Fouls give points to the other alliance
    state:
      red: { balls: { teleop: 5 }, fouls: [foul, foul] }
      blue: { balls: { teleop: 2 } }
    expect:
      winner: blue
      red: { score: 5, foul_points: 0 }
      blue: { score: 8, foul_points: 6 }

  - name: Nineteen balls are not enough for the bonus
    state:
      red: { balls: { auto: 4, teleop: 15 } }
    expect:
      red: { rp: { win: 2, bonus: 0 }, rp_total: 2 }

  - name: Twenty balls give the bonus, also to the loser
    state:
      red: { balls: { teleop: 20 } }
      blue: { balls: { auto: 15 } }
    expect:
      winner: blue
      red: { rp: { win: 0, bonus: 1 }, rp_total: 1 }

  - name: The event can lower the threshold
    params: { bonus_threshold: 10 }
    state:
      red: { balls: { teleop: 10 } }
    expect:
      red: { rp: { bonus: 1 } }
```

</details>

## If it does not work

| What you see | What to do |
|--------------|------------|
| `the file is empty` | Save the file in your editor first |
| `found character that cannot start any token` | There is a tab at the start of that line. Use spaces |
| `missing property 'scope'` and `additional properties 'scop' not allowed` | One key is misspelled. Both messages mean it |
| `there is no phase "telop"` | The name is not one of the phases in step 2 |
| `id "other" must match the directory name "my-first-game"` | The folder's name and the line `id:` must be the same |
| A sound is not heard | A sound's name is not checked. The names are in the [reference](../game-definition.md#match) |
| **Start match** stays grey | The line under it says what it waits for. A station without a robot must be bypassed |

## Where to go next

- Write the real thing: [Kickoff day](kickoff-day.md).
- See how a real FRC game is written: [The example games](examples.md).
- Count the balls with a sensor: [Your first sensor](../tutorial-first-sensor.md).
- Everything a game file can say: [the reference](../game-definition.md).
