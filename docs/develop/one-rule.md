---
title: The one rule that matters most
description: No name of a particular game may appear in the code of Galaxia FMS. Why, with an example of the wrong and the right way.
---

# The one rule that matters most

**No game-specific name may appear in the code.** Galaxia FMS runs any game from a file, and this rule is what keeps that
true. This page is for everybody who changes the code. It shows what the rule means with an example.

## What the rule says

In Go, in the templates, in JavaScript and in CSS there is no scoring element, match phase, foul or ranking point of any
particular game. All of that comes from the game file, `games/<id>/game.yaml`.

The only exception is a test that loads one of the example games on purpose.

## Why

FRC has a new game each January. In Cheesy Arena, which Galaxia is built on, a new game means new code: the score, the panels,
the displays and the rankings. In Galaxia it means a new file, which a team can write on kickoff day without touching
the program. One `if` with a game's name in it breaks that for everybody whose game is another one.

## An example

Say that a game has a lamp, and lighting it is worth 5 points.

**Wrong: the code knows the lamp.**

```go
// In the score
if score.LampLit {
	points += 5
}
```

```html
<!-- On the scoring panel -->
<button onclick="toggleLamp()">Lamp lit</button>
```

This needs a field in the score, a button, a message, a column in the match review and a new release. Next year all of it has to
go again.

**Right: the game file knows the lamp.** A few lines under `elements`:

```yaml
  - id: lamp
    name: Lamp lit
    type: boolean
    scope: alliance
    points: 5
    edit: [scorer]
```

The code knows only what a `boolean` element is. So the scoring panel draws a button for it, the score counts it and the match
review lists it, and none of them knows the word "lamp".

Try it: copy `games/ball-count` to `games/my-game`, change `id` to `my-game`, add these lines after the element `balls`, and check the file:

```
./galaxia-fms game validate games/my-game
```

It answers with `ok` and the number of elements, now 2. Delete the folder again when you are done.

## How to keep to it

| You want to | Do this |
|-------------|---------|
| Show a name or a colour in the browser | Take it from `GameView` in `static/js/game_view.js`, such as `GameView.elementsFor("alliance")` or `GameView.phase(id)` |
| Know whether robots drive by themselves now | Ask the phase for its `robots` value (`auto`, `teleop` or `disabled`), not for its name |
| Count points for something new | Write an expression in the game file |
| Do something the game file cannot say yet | Add a general ability to `gamedef/` and `scoring/`, named after what it does and not after the game that needs it first. Describe it in [the game file reference](../game-definition.md) |
| Test a rule of one game | Write it in that game's `tests.yaml` |

No test searches the code for such words, so whoever reads a change has to look for them.

## Next

- [Game files, the full reference](../game-definition.md)
- [The 2025 game from its manual alone](../milestones/kickoff-2025.md): what the rule was worth on a try, and the five general
    abilities that the engine needed for it.
- [How the score is made from the file](../architecture.md#live-score-m3b)
