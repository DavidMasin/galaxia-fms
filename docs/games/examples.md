---
title: The example games
description: The four games that come with Galaxia FMS, what each one shows, and how to choose, copy and change one.
---

# The example games

Galaxia comes with four games. This page is for choosing one to play, or one to copy from. They are already on your field
computer: nothing has to be downloaded.

> [!NOTE]
> These files are not official FIRST products. Their rules are written in this project's own words, so read the game manual
> before you rely on a detail.

| Game | Phases | Elements | Match | Worked examples | Can be chosen for the field |
|------|--------|----------|-------|-----------------|-----------------------------|
| [Ball Count](#ball-count) | 3 | 1 | 2:17 | 4 | yes |
| [Reefscape](#reefscape) | 3 | 78 | 2:33 | 31 | yes |
| [Rebuilt-style](#rebuilt-style) | 8 | 4 | 2:43 | 15 | yes |
| [Orbital Rush](#orbital-rush) | 5 | 20 | 2:05 | 10 | no, it has three alliances |

## Choose a game

1. Open **Setup → Settings** and the tab **Game**.
2. Choose the game in the list **Game**. Its parameters, if it has any, appear under it.
3. Press **Save All Settings**.

The scoring panels in the menu **Panels** are now those of the new game. If a match is running, the change waits until
that match is committed.

## Ball Count

**Read it first.** Robots score balls, two points each in autonomous and one in teleop. One foul, one ranking point rule.

Copy from it: the shape of a whole file, and a match of autonomous, a pause and teleop.

[game.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/ball-count/game.yaml) ·
[tests.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/ball-count/tests.yaml)

## Reefscape

**The 2025 FRC game, written from its manual alone** as an exercise for kickoff day.

Copy from it:

- many places to score, each filled or empty, drawn as a grid of buttons (`ui.row` and `ui.column`);
- what was scored in autonomous and is still there at the end (a [latch](../game-definition.md#triggers));
- a foul that gives the other alliance a ranking point;
- a ranking point that gets easier when both alliances cooperate;
- several scoring panels for one alliance.

It has no section for The Blue Alliance, because the names that site wants are not in the manual.

[game.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/reefscape/game.yaml) ·
[tests.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/reefscape/tests.yaml) ·
[how it was written](../milestones/kickoff-2025.md)

## Rebuilt-style

**A game modelled on the 2026 FRC game.** It is the one Galaxia starts with when no game was chosen.

Copy from it:

- teleop divided into shifts, in which a goal counts only for one alliance;
- a question answered once in the match, by a coin flip if need be (`triggers` and `pick`);
- a message to the robots (`ds_game_data`);
- ranking points whose thresholds an event can change (`params`);
- near side and far side scorers;
- the score breakdown for The Blue Alliance (`tba`).

[game.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/rebuilt-style/game.yaml) ·
[tests.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/rebuilt-style/tests.yaml)

## Orbital Rush

**An invented game that shows what the file can say**, with a comment at each part. Three alliances of two robots, so it
cannot be chosen for the field. Play it on **Setup → Games**, tab **Test match**.

Copy from it: timers, numbers such as a weight, multipliers, cards, elements that belong to the whole field, and values for
lights and displays (`live`).

[game.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/orbital-rush/game.yaml) ·
[tests.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/games/orbital-rush/tests.yaml)

## Make one your own

Do not change an example itself: an example that you changed no longer gets the corrections of a new Galaxia version.
Copy it instead:

1. Open **Setup → Games**, press the example, and copy its whole text.
2. Press **New game**, give it an id such as `our-reefscape`, and paste the text over what is there.
3. Change the line `id:` to the id you gave, and `name:` to a name that tells the two apart.
4. Press **Save**.

Next: [edit it in the FMS](editor.md), or [write your first game](first-game.md) to understand each part.
