---
title: Edit games in the FMS
description: The page Setup, Games of Galaxia FMS - change a game, see its mistakes while you type, and score a test match.
---

# Edit games in the FMS

**Setup → Games** shows every game on the field computer. Change one there, see mistakes while you type, and try its points
without a match. This page is for whoever looks after the game; you need to be signed in as an administrator if your field
uses accounts.

![The page Setup, Games with a new game whose line 25 is marked red, and under it the message that there is no phase telop](../images/games/editor-error.png)

## Change a game

1. Open **Setup → Games** and press the game in the list.
2. Change the text under **Definition**. A moment after you stop typing, the badge beside the name says **Valid, not saved**
   or **Has errors**.
3. Each error is listed under the text. Press it to jump to its line.
4. Press **Save**. It works only when there is no error, so a broken game never replaces a working one. **Revert** brings
   back what was saved last.

> [!TIP]
> In a file longer than the box, the line numbers at the left do not move with the text. Press the message instead of
> looking for the number.

## Make a new game

1. Press **New game** and give it an id: lowercase letters, digits and dashes, such as `my-game`.
2. The box now has a small game that already works: two alliances, autonomous, a pause, teleop, and one thing to score.
3. Change it, and press **Save**. Nothing is stored before that.

## Play a test match

The tab **Test match** scores what you click, with no field and no clock. It also works before you save.

![The tab Test match of My First Game: red has 4 balls in autonomous and 18 in teleop, blue has one foul, and the table shows that red wins with 29 points](../images/games/test-match.png)

- Press **+** and **−** for what each alliance did. The result under it changes at once: each row of the score, the ranking
  points, and the winner.
- **Event parameters** are tried here without changing the event's own.
- **Playoff match** applies the tiebreakers.
- **Clock** chooses a phase and the seconds into it, for values that depend on the time, such as "the goal is open".
- **Reset** clears it.

Nothing you do here is stored. To keep an example and run it again after each change, write a
[worked example](testing-rules.md).

## When a change takes effect

- If the game you save is the one the field plays, the new version is used from the next match. A match that has started
  is finished, scored and committed with the version it started with.
- **Results that are posted do not change.** Each is kept with the version of the game it was played with.
- The scoring and referee tablets follow by themselves.

## Edit the files instead

Each game is a folder with a `game.yaml` in it. The FMS looks at the folder every two seconds and takes in what changed.

| How Galaxia runs | The games folder |
|------------------|------------------|
| Installed on Windows | `C:\ProgramData\Galaxia\games` |
| From a folder | `games` in the folder you start it from |

On an installed Galaxia, Windows lets only the person who installed it and administrators into that folder. Use the page,
or keep the files in a folder of your own and paste the finished game into the page.

The page shows `game.yaml` only. `tests.yaml`, with the worked examples, is a file you edit yourself.

There is no button to delete a game. Delete its folder; the games that are not chosen do no harm.

A [backup](../backup.md) of the field contains the games you added or changed.

## If it does not work

| What you see | What to do |
|--------------|------------|
| **Save** stays grey | There is an error, or nothing was changed |
| `the file says id "a", but it is being saved as "b"` | The line `id:` must be the id you gave the game |
| `found character that cannot start any token` | There is a tab in the file. YAML wants spaces |
| `additional properties 'scop' not allowed` | A key is misspelled. [Every key](keys.md) |
| `has no property "bals" (did you mean "balls"?)` | An expression reads a name that the game does not have |
| The game is in the list on **Setup → Settings** but "(cannot be selected)" | Only games with two alliances of at most three robots can be chosen |
