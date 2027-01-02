---
title: Every key of a game definition
description: Every key a Galaxia game.yaml may have, what it takes and which ones are required, made from the schema.
---

# Every key of a game definition

Every key that `game.yaml` may have, for looking one up quickly. What each one means is in the
[reference](../game-definition.md). A key that is not here is refused: `additional properties '...' not allowed`.

- `[ ]` stands for the entries of a list and `<id>` for a name you choose.
- An **id** is lowercase letters, digits and `_`. It starts with a letter and has at most 40 characters.
- An **expression** is a formula, such as `"own.balls.total >= 20"` ([how to write one](../game-definition.md#expressions)).
- A cue needs exactly one of `at`, `remaining` and `elapsed`. A derived value needs `expr` or `points`, not both. A key of
  `ranking.order` needs `expr` or `random`, not both. A trigger's `on` has exactly one entry. An `enum` element needs
  `options`.

## The top of the file

| Key | Takes | Required |
|-----|-------|----------|
| `schema` | `1` | yes |
| `id` | lowercase letters, digits and `-`, a letter first, at most 40 | yes |
| `name` | text | yes |
| `version` | text |  |
| `description` | text |  |

## alliances

Required.

| Key | Takes | Required |
|-----|-------|----------|
| `alliances.size` | whole number, 1 to 4 | yes |
| `alliances.list` | list, 1 to 4 entries | yes |
| `alliances.list[ ].id` | id | yes |
| `alliances.list[ ].name` | text | yes |
| `alliances.list[ ].short` | one capital letter | yes |
| `alliances.list[ ].color` | colour such as `"#d32f2f"` | yes |
| `alliances.list[ ].ds` | `red`, `blue` |  |

## params

| Key | Takes | Required |
|-----|-------|----------|
| `params.<id>` | section |  |
| `params.<id>.name` | text |  |
| `params.<id>.type` | `int`, `number`, `bool` |  |
| `params.<id>.default` | number or true or false | yes |
| `params.<id>.min` | number |  |
| `params.<id>.max` | number |  |

## match

Required.

| Key | Takes | Required |
|-----|-------|----------|
| `match.countdown` | section |  |
| `match.countdown.enabled` | true or false |  |
| `match.countdown.voice` | text |  |
| `match.countdown.beats` | whole number, 0 to 10 |  |
| `match.countdown.quick_beats` | whole number, 0 to 10 |  |
| `match.phases` | list | yes |
| `match.phases[ ].id` | id | yes |
| `match.phases[ ].name` | text |  |
| `match.phases[ ].duration` | number, more than 0 | yes |
| `match.phases[ ].robots` | `auto`, `teleop`, `disabled` | yes |
| `match.phases[ ].cues` | list |  |
| `match.phases[ ].cues[ ].id` | id |  |
| `match.phases[ ].cues[ ].at` | `start`, `end` |  |
| `match.phases[ ].cues[ ].remaining` | number, 0 or more |  |
| `match.phases[ ].cues[ ].elapsed` | number, 0 or more |  |
| `match.phases[ ].cues[ ].sound` | text |  |
| `match.score_grace` | number, 0 or more |  |
| `match.ds_game_data` | expression |  |

## elements

| Key | Takes | Required |
|-----|-------|----------|
| `elements[ ].id` | id | yes |
| `elements[ ].name` | text |  |
| `elements[ ].type` | `counter`, `boolean`, `enum`, `timer`, `number` | yes |
| `elements[ ].scope` | `alliance`, `robot`, `field` | yes |
| `elements[ ].min` | number |  |
| `elements[ ].max` | number |  |
| `elements[ ].step` | number, more than 0 |  |
| `elements[ ].unit` | text |  |
| `elements[ ].initial` | number or true or false or text |  |
| `elements[ ].options` | list |  |
| `elements[ ].options[ ].id` | id | yes |
| `elements[ ].options[ ].name` | text |  |
| `elements[ ].options[ ].points` | number, or points for each phase |  |
| `elements[ ].points` | number, points for each phase, or `{ expr: ... }` |  |
| `elements[ ].edit` | list of `device`, `scorer`, `referee` |  |
| `elements[ ].phases` | list of id |  |
| `elements[ ].cycle` | true or false |  |
| `elements[ ].ui` | section |  |
| `elements[ ].ui.group` | text |  |
| `elements[ ].ui.widget` | `stepper`, `toggle`, `buttons`, `select`, `timer`, `slider`, `input` |  |
| `elements[ ].ui.order` | number |  |
| `elements[ ].ui.hidden` | true or false |  |
| `elements[ ].ui.row` | text |  |
| `elements[ ].ui.column` | text |  |

## fouls

| Key | Takes | Required |
|-----|-------|----------|
| `fouls.types` | list |  |
| `fouls.types[ ].id` | id | yes |
| `fouls.types[ ].name` | text |  |
| `fouls.types[ ].points` | number, 0 or more | yes |
| `fouls.types[ ].to` | `opponents`, `none` |  |
| `fouls.rules` | list |  |
| `fouls.rules[ ].id` | text | yes |
| `fouls.rules[ ].name` | text |  |
| `fouls.rules[ ].text` | text |  |
| `fouls.rules[ ].foul` | id | yes |

## cards

| Key | Takes | Required |
|-----|-------|----------|
| `cards[ ].id` | id | yes |
| `cards[ ].name` | text |  |
| `cards[ ].color` | colour such as `"#d32f2f"` |  |
| `cards[ ].second_becomes` | id |  |
| `cards[ ].disqualifies` | true or false |  |

## derived

| Key | Takes | Required |
|-----|-------|----------|
| `derived[ ].id` | id | yes |
| `derived[ ].name` | text |  |
| `derived[ ].scope` | `alliance`, `field` | yes |
| `derived[ ].expr` | expression |  |
| `derived[ ].points` | expression |  |

## triggers

| Key | Takes | Required |
|-----|-------|----------|
| `triggers[ ].on` | section | yes |
| `triggers[ ].on.phase_start` | id |  |
| `triggers[ ].on.phase_end` | id |  |
| `triggers[ ].on.cue` | id |  |
| `triggers[ ].set` | section | yes |
| `triggers[ ].set.element` | id | yes |
| `triggers[ ].set.value` | expression | yes |

## live

| Key | Takes | Required |
|-----|-------|----------|
| `live[ ].id` | id | yes |
| `live[ ].name` | text |  |
| `live[ ].scope` | `alliance`, `field` | yes |
| `live[ ].expr` | expression | yes |

## breakdown

| Key | Takes | Required |
|-----|-------|----------|
| `breakdown[ ].id` | id | yes |
| `breakdown[ ].name` | text |  |
| `breakdown[ ].expr` | expression | yes |

## ranking

| Key | Takes | Required |
|-----|-------|----------|
| `ranking.points` | list |  |
| `ranking.points[ ].id` | id | yes |
| `ranking.points[ ].name` | text |  |
| `ranking.points[ ].expr` | expression | yes |
| `ranking.stats` | list |  |
| `ranking.stats[ ].id` | id | yes |
| `ranking.stats[ ].name` | text |  |
| `ranking.stats[ ].expr` | expression | yes |
| `ranking.order` | list |  |
| `ranking.order[ ].name` | text |  |
| `ranking.order[ ].expr` | expression |  |
| `ranking.order[ ].dir` | `desc`, `asc` |  |
| `ranking.order[ ].decimals` | whole number, 0 to 4 |  |
| `ranking.order[ ].random` | `true` |  |

## playoff

| Key | Takes | Required |
|-----|-------|----------|
| `playoff.tiebreakers` | list |  |
| `playoff.tiebreakers[ ].name` | text | yes |
| `playoff.tiebreakers[ ].expr` | expression | yes |

## layout

| Key | Takes | Required |
|-----|-------|----------|
| `layout.scoring_panels` | list |  |
| `layout.scoring_panels[ ].id` | id | yes |
| `layout.scoring_panels[ ].name` | text |  |
| `layout.scoring_panels[ ].alliances` | list of id |  |
| `layout.scoring_panels[ ].groups` | list of text |  |
| `layout.audience` | section |  |
| `layout.audience.live` | list of text |  |
| `layout.audience.indicators` | list of id |  |
| `layout.team_sign` | expression |  |

## tba

| Key | Takes | Required |
|-----|-------|----------|
| `tba.year` | whole number |  |
| `tba.breakdown` | section |  |
| `tba.breakdown.<id>` | expression |  |

This page is made from
[`gamedef/game.schema.json`](https://github.com/Galaxia5987/galaxia-fms/blob/main/gamedef/game.schema.json) by
`docs/games/.make-keys.py`. `galaxia-fms game schema` prints the same schema, for editors that check YAML while you type.
