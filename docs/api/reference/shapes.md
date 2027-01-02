---
title: "API: shapes"
description: "The objects that the routes of the Galaxia FMS API send and take, field by field."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API: shapes

Objects that several routes send or take. `[]` in a field's name stands for each item of a list, and `*` for
each name of an object.

## Access

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `signInRequired` | boolean | yes |  |
| `openReading` | boolean | yes |  |
| `address` | string | yes | Of whoever asks |
| `clock` | string | yes | What the field computer's clock shows; ends go by it |
| `columns` | list of [FieldRef](shapes.md#fieldref) | yes | Permissions worth a column |
| `people` | list of [Account](shapes.md#account) with more | yes |  |
| `people[].rolePermissions` | [Permissions](shapes.md#permissions) | yes |  |
| `people[].devices` | list of string | yes | Signed in on |
| `people[].can` | string | yes | What the account can do, in words |
| `programs` | list of object | yes | API tokens |
| `programs[].id` | integer | yes |  |
| `programs[].name` | string | yes |  |
| `programs[].role` | [Role](shapes.md#role) | yes |  |
| `programs[].roleName` | string | yes |  |
| `programs[].lastUsedAt` | time or null | yes |  |
| `notes` | list of object | yes | What is worth a look |
| `notes[].text` | string | yes |  |
| `notes[].link` | string | yes | The page to change it on, or empty |
| `devicesError` | string | yes | Why network is null |
| `network` | null or [AccessNetwork](shapes.md#accessnetwork) | yes |  |

## AccessDevice

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `mac` | string | yes |  |
| `ip` | string | yes |  |
| `name` | string | yes |  |
| `kind` | string | yes |  |
| `detail` | string |  |  |
| `vendor` | string |  |  |
| `port` | integer |  |  |
| `wireless` | boolean |  |  |
| `online` | boolean | yes |  |
| `person` | string |  | Who is signed in on it |
| `wifiOnly` | boolean |  |  |
| `changed` | boolean |  | It has choices of its own |
| `endsAt` | string | yes | When those end by themselves, or empty for never |
| `can` | string | yes | All of it in words, or empty for the field's own |
| `skipsSignIn` | boolean |  |  |
| `fixed` | string | yes | Why nothing can be chosen about it, or empty |
| `needed` | string | yes | Why it cannot be kept out of Galaxia and the field app, or empty |
| `reach` | list of object | yes |  |
| `reach[].thing` | string | yes |  |
| `reach[].level` | one of `yes`, `no`, `asks`, `open` | yes | open is not held back by anything |
| `reach[].text` | string | yes |  |
| `reach[].choice` | string | yes |  |
| `reach[].fromPort` | integer | yes | The switch port whose rule decides it, or 0 |
| `reach[].limit` | string | yes | What it does not hold against |
| `openedBy` | object or null | yes | Who may open this computer, and whether that holds |
| `openedBy.computers` | one of empty, `none`, `chosen` | yes |  |
| `openedBy.from` | list of string | yes |  |
| `openedBy.state` | one of `enforced`, `waiting`, `not_possible` | yes |  |
| `openedBy.why` | string | yes |  |
| `openedBy.setup` | string | yes |  |
| `openedBy.guarded` | boolean | yes |  |
| `openedBy.asking` | boolean | yes |  |
| `openedBy.code` | string | yes |  |
| `openedBy.key` | string | yes |  |
| `openedBy.tried` | list of object | yes |  |
| `openedBy.weak` | list of string | yes | Chosen computers without a guard, known only by an address that can be copied |
| `keptOutBy` | list of string | yes | The computers it cannot open |

## AccessEnding

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `kind` | one of `computer`, `account` | yes |  |
| `id` | string | yes | The computer's key or the account's id |
| `name` | string | yes |  |
| `at` | time | yes |  |
| `latest` | time | yes |  |
| `over` | boolean | yes |  |
| `asked` | boolean | yes |  |
| `mine` | boolean | yes |  |
| `mayExtend` | boolean | yes | Whether whoever asks may give it more time |
| `text` | string | yes |  |

## AccessNetwork

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `things` | list of object | yes |  |
| `things[].id` | string | yes | galaxia, field, robot, cameras, share, internet or computers |
| `things[].name` | string | yes |  |
| `things[].choices` | list of object | yes | Empty when it is not decided device by device |
| `things[].choices[].value` | string | yes |  |
| `things[].choices[].name` | string | yes |  |
| `things[].choices[].closes` | boolean | yes | It keeps the device out |
| `things[].choices[].old` | boolean | yes | Kept where it was chosen before and refused for others |
| `presets` | list of object | yes |  |
| `presets[].id` | string | yes |  |
| `presets[].name` | string | yes |  |
| `presets[].text` | string | yes |  |
| `presets[].things` | object of string | yes |  |
| `presets[].closes` | boolean | yes |  |
| `devices` | list of [AccessDevice](shapes.md#accessdevice) | yes |  |
| `asking` | list of object | yes | Computers that wait to be let in |
| `asking[].kind` | string | yes | guard, to be guarded, or station, for a driver station app |
| `asking[].key` | string | yes |  |
| `asking[].name` | string | yes |  |
| `asking[].mac` | string | yes |  |
| `asking[].address` | string | yes |  |
| `asking[].code` | string | yes | Must be the one on that computer's screen |
| `robot` | object or null |  | The robot's own list, or null from a field app that does not know it. The thing "robot" has choices only while its state is ready |
| `robot.state` | one of `closed`, `notAsked`, `asking`, `team`, `unreachable`, `login`, `hostkey`, `prepare`, `ready` | yes | closed is not now, because of the mode or a match |
| `robot.on` | boolean |  |  |
| `robot.text` | string | yes | The state in plain words |
| `robot.actions` | list of string | yes | What POST /access/robot takes now |
| `robot.checked` | time or null | yes | When the robot said so |
| `stations` | list of object | yes | Driver station apps that may change the field by their own key |
| `stations[].key` | string | yes |  |
| `stations[].name` | string | yes |  |
| `stations[].nameNow` | string |  | What it calls itself now, if that is another name |
| `stations[].state` | string | yes |  |
| `stations[].code` | string |  |  |
| `stations[].here` | boolean | yes | It runs now |
| `stations[].address` | string | yes |  |
| `stations[].mac` | string |  |  |
| `stations[].byAddress` | boolean | yes | Its address lets it change the field, too |
| `stations[].addressRule` | boolean |  |  |
| `stations[].works` | boolean |  |  |
| `signInPage` | boolean | yes |  |
| `simulated` | boolean | yes |  |
| `problems` | list of string or null | yes |  |

## Account

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes | 0 for the login of the admin password in the settings |
| `username` | string | yes |  |
| `name` | string | yes | What people call them |
| `role` | [Role](shapes.md#role) | yes |  |
| `roleName` | string | yes |  |
| `team` | integer | yes | 0 for none |
| `extra` | [Permissions](shapes.md#permissions) | yes |  |
| `withheld` | list of string | yes | Permissions of the role that this account does not get |
| `permissions` | [Permissions](shapes.md#permissions) | yes |  |
| `disabled` | boolean | yes |  |
| `pending` | boolean | yes | Waits for an admin to approve it |
| `createdAt` | time or null | yes |  |
| `lastSeenAt` | time or null | yes |  |
| `endsAt` | time or null | yes | When it stops by itself |
| `ended` | boolean | yes | That time is over, so nobody can sign in with it |

## AuditEntry

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |
| `at` | time | yes |  |
| `who` | string | yes |  |
| `role` | string | yes |  |
| `device` | string | yes |  |
| `address` | string | yes |  |
| `action` | string | yes |  |
| `detail` | string | yes |  |
| `ok` | boolean | yes | false if it was refused |

## Batteries

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `team` | integer | yes | Whose robot is read; 0 if that is not known |
| `current` | object or null | yes | The battery in the robot, or null if nobody said |
| `current.battery` | string | yes |  |
| `current.name` | string | yes |  |
| `current.since` | time | yes |  |
| `current.by` | string | yes |  |
| `current.seconds` | number | yes | That the robot was enabled with it since then |
| `current.uses` | integer | yes |  |
| `current.low` | number or null | yes | The lowest voltage since then |
| `question` | object or null | yes |  |
| `question.at` | time | yes |  |
| `question.kind` | one of `which`, `changed` | yes |  |
| `question.words` | string | yes |  |
| `question.before` | number or null | yes | The voltage before the robot was off |
| `question.now` | number | yes |  |
| `question.guess` | string | yes | The battery it probably is, or empty |
| `advice` | object | yes |  |
| `advice.level` | one of empty, `soon`, `now` | yes | Empty if the battery can stay |
| `advice.words` | string | yes |  |
| `advice.since` | time or null | yes |  |
| `next` | object or null | yes |  |
| `next.battery` | string | yes |  |
| `next.name` | string | yes |  |
| `next.words` | string | yes |  |
| `unassigned` | integer | yes | Recordings of which nobody said the battery |
| `batteries` | list of [Battery](shapes.md#battery) | yes |  |
| `manage` | boolean | yes | Whoever asks may delete a battery |

## Battery

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `name` | string | yes |  |
| `note` | string | yes |  |
| `bought` | string | yes | The month, as 2025-01, or empty |
| `team` | integer | yes |  |
| `aside` | boolean | yes | Not to be taken for now |
| `retired` | boolean | yes |  |
| `chargedAt` | time or null | yes | When somebody last said that it is full |
| `inRobot` | boolean | yes |  |
| `restingSince` | time or null | yes | When it came out of the robot |
| `lastUsed` | time or null | yes |  |
| `uses` | integer | yes | Recordings made with it |
| `seconds` | number | yes | That the robot was enabled with it |
| `low` | number or null | yes | The lowest voltage it ever had |
| `load` | number or null | yes | Its usual voltage under load |
| `drop` | number or null | yes | How far its voltage usually goes down under load |
| `milliOhm` | number or null | yes | Only if the robot publishes its total current |
| `tired` | object | yes |  |
| `tired.level` | one of `unknown`, `good`, `tired`, `retire` | yes |  |
| `tired.words` | string | yes |  |
| `tired.ratio` | number or null | yes | To the best battery that this robot had; 1 is as good |
| `tired.from` | one of empty, `voltage`, `current` | yes | What the estimate rests on |

## BatteryUse

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `recording` | string | yes | The id of the recording |
| `battery` | string | yes | Empty if nobody said |
| `byHand` | boolean | yes |  |
| `team` | integer | yes |  |
| `started` | time | yes |  |
| `seconds` | number | yes | That the robot was enabled |
| `start` | number or null | yes |  |
| `low` | number or null | yes |  |
| `load` | number or null | yes | It was at or below this for a twentieth of the time |
| `milliOhm` | number or null | yes |  |

## Bench

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `now` | time | yes |  |
| `profile` | string | yes |  |
| `inMatch` | boolean | yes | The outputs belong to the match |
| `stop` | string | yes | Why the field is stopped, or nothing |
| `robot` | object | yes |  |
| `robot.on` | boolean | yes |  |
| `robot.connected` | boolean | yes |  |
| `robot.address` | string | yes |  |
| `robot.problem` | string | yes |  |
| `robot.refused` | list of object | yes | What robot code asked for and did not get, newest first |
| `robot.refused[].time` | time | yes |  |
| `robot.refused[].text` | string | yes |  |
| `robot.missing` | list of object | yes | What robot code says it uses and the field does not have |
| `robot.missing[].name` | string | yes |  |
| `robot.missing[].words` | string | yes |  |
| `sensors` | list of object | yes |  |
| `sensors[].device` | string | yes |  |
| `sensors[].channel` | string | yes |  |
| `sensors[].deviceName` | string | yes |  |
| `sensors[].name` | string | yes |  |
| `sensors[].type` | string | yes |  |
| `sensors[].unit` | string | yes |  |
| `sensors[].safety` | boolean | yes | Part of a stop. On means that all is well |
| `sensors[].online` | boolean | yes |  |
| `sensors[].value` | anything | yes | A number or a text; null while it is not known |
| `sensors[].since` | time or null | yes |  |
| `sensors[].count` | integer or null | yes | How often it turned on since the counts were set to zero |
| `sensors[].lastOnSec` | number or null | yes | How long it was last on |
| `sensors[].topic` | string | yes | Where robot code reads it |
| `outputs` | list of object | yes |  |
| `outputs[].device` | string | yes |  |
| `outputs[].channel` | string | yes |  |
| `outputs[].deviceName` | string | yes |  |
| `outputs[].name` | string | yes |  |
| `outputs[].type` | string | yes |  |
| `outputs[].online` | boolean | yes |  |
| `outputs[].shows` | object or null | yes | What the device is told now |
| `outputs[].byHand` | boolean | yes |  |
| `outputs[].until` | time or null | yes |  |
| `outputs[].robot` | boolean | yes | Robot code may switch it |
| `outputs[].robotAsks` | anything | yes | What robot code asks for now, or null |
| `outputs[].problem` | string | yes |  |
| `outputs[].nothingMoves` | boolean or null | yes | False keeps it off here until somebody is sure. null for what cannot drive a motor |
| `outputs[].topic` | string | yes | Where robot code asks for it |
| `trying` | string | yes | What the programmers say they try now |
| `measurements` | list of [BenchMeasurement](shapes.md#benchmeasurement) | yes | Every kind of them with what is kept. Empty for who may not see the robot |
| `stopwatches` | list of [BenchStopwatch](shapes.md#benchstopwatch) with more | yes | Only those that measure a time, with their runs since Galaxia started |
| `stopwatches[].startText` | string | yes |  |
| `stopwatches[].stopText` | string | yes |  |
| `stopwatches[].since` | time or null | yes | When the run that is going on began |
| `stopwatches[].count` | integer | yes |  |
| `stopwatches[].last` | number or null | yes | Seconds |
| `stopwatches[].best` | number or null | yes |  |
| `stopwatches[].average` | number or null | yes |  |
| `stopwatches[].spread` | number or null | yes | The standard deviation |
| `stopwatches[].runs` | list of object | yes | Newest first |
| `stopwatches[].runs[].at` | time | yes |  |
| `stopwatches[].runs[].seconds` | number | yes |  |
| `stopwatches[].note` | string | yes | Why the last run did not count |
| `triggers` | list of [BenchTrigger](shapes.md#benchtrigger) with more | yes | The moments that a stopwatch can go by now |
| `triggers[].text` | string | yes |  |

## BenchCode

The program on the robot, as it says itself

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `version` | string | yes |  |
| `branch` | string | yes |  |
| `changed` | boolean | yes | With changes that were not committed |
| `built` | string | yes |  |
| `started` | time or null | yes | When it was first seen, for one that says no version |

## BenchMeasurement

It is [BenchStopwatch](shapes.md#benchstopwatch) with more.

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `unit` | one of `s`, `times`, `m/s` | yes |  |
| `startText` | string | yes |  |
| `stopText` | string | yes |  |
| `since` | time or null | yes | When the one that is going on began |
| `counted` | integer or null | yes | So far, of a count that is going on |
| `last` | number or null | yes |  |
| `lastExact` | number or null | yes | How far off it may be |
| `higherIsBetter` | boolean | yes |  |
| `note` | string | yes | Why the last one did not count |
| `test` | object or null | yes | A test that is going on |
| `test.left` | integer | yes |  |
| `test.done` | integer | yes |  |
| `test.missed` | integer | yes |  |
| `test.lampOn` | boolean | yes |  |
| `verdict` | object | yes |  |
| `verdict.state` | one of `better`, `worse`, `same`, `few`, `none` | yes |  |
| `verdict.words` | string | yes |  |
| `groups` | list of object | yes | The results by the code on the robot and by what was tried, newest first |
| `groups[].key` | string | yes |  |
| `groups[].code` | [BenchCode](shapes.md#benchcode) | yes |  |
| `groups[].trying` | string | yes |  |
| `groups[].words` | string | yes |  |
| `groups[].from` | time | yes |  |
| `groups[].to` | time | yes |  |
| `groups[].count` | integer | yes |  |
| `groups[].missed` | integer | yes |  |
| `groups[].best` | number or null | yes |  |
| `groups[].average` | number or null | yes |  |
| `groups[].spread` | number or null | yes | The standard deviation |

## BenchResults

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `measurement` | [BenchMeasurement](shapes.md#benchmeasurement) | yes |  |
| `mayChange` | boolean | yes |  |
| `results` | list of object | yes | Newest first |
| `results[].id` | integer | yes |  |
| `results[].at` | time | yes |  |
| `results[].value` | number | yes |  |
| `results[].exact` | number | yes | How far off it may be |
| `results[].missed` | boolean | yes |  |
| `results[].leftOut` | boolean | yes |  |
| `results[].code` | [BenchCode](shapes.md#benchcode) | yes |  |
| `results[].trying` | string | yes |  |
| `results[].recording` | string | yes | The robot's recording it is in, or nothing |
| `results[].group` | string | yes | The key of the group it belongs to |

## BenchStopwatch

A measurement. At first there were only stopwatches, which measure a time

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string |  |  |
| `name` | string | yes |  |
| `start` | [BenchTrigger](shapes.md#benchtrigger) |  |  |
| `stop` | [BenchTrigger](shapes.md#benchtrigger) | yes |  |
| `longestSec` | number |  | A longer run does not count. 0 stands for 60 |
| `kind` | one of empty, `time`, `count`, `speed`, `test` |  | time (or nothing) is from start to stop; count is how often stop happens within windowSec after start; speed is from start to stop, distanceM apart; test is from when a lamp goes on to stop, times times |
| `windowSec` | number |  |  |
| `distanceM` | number |  |  |
| `lamp` | string |  | The output of a test, as device/channel |
| `show` | string |  | What it shows, in the words of robot code. Nothing stands for on, or green |
| `times` | integer |  | 1 to 100 |
| `pauseSec` | number |  | Before each time, a third longer or shorter by chance |

## BenchTrigger

A moment. The device is one of the field, "robot" (with the channel enabled, auto, teleop or disabled) or "mark" (with the name of a mark that robot code sets under /Galaxia/Mark/)

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `device` | string | yes |  |
| `channel` | string | yes |  |
| `off` | boolean |  | When it turns off, not on |

## CameraReport

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `computer` | string |  |  |
| `recorder` | boolean |  | This computer records matches |
| `recording` | boolean |  |  |
| `problem` | string |  | Why it does not record, for example |
| `usedBytes` | integer |  | What its recordings take |
| `freeBytes` | integer |  |  |
| `clockAhead` | number |  | Seconds that the FMS's clock is ahead of this computer's |
| `doglog` | object |  | How it goes with DogLog; missing where the camera program knows nothing of it |
| `doglog.connected` | boolean | yes |  |
| `doglog.storage` | string |  | What the team calls its storage |
| `doglog.waiting` | integer | yes | Recordings that are not in DogLog yet |
| `doglog.problem` | string |  |  |
| `light` | object |  | What the recording light on that computer says (camera/watch.go). Missing from a camera program that has none |
| `light.state` | string |  | recording, saving, ready, wrong, off or none |
| `light.recording` | boolean |  | A film grows on the disk now, whatever else is wrong |
| `light.level` | string |  |  |
| `light.text` | string |  | The line that the light shows |
| `light.title` | string |  |  |
| `light.cameras` | integer |  | That are being recorded, or could be |
| `light.expected` | integer |  | That should be there |
| `light.saved` | object or null |  | What became of the last film; for some seconds after it |
| `light.saved.id` | string |  |  |
| `light.saved.text` | string |  |  |
| `light.saved.whole` | boolean |  |  |
| `light.problems` | list of object |  | What is wrong, at most 40 |
| `light.problems[].code` | string |  | gone, no\_video, black, dark, frozen, late, film\_stuck, no\_film, disk, no\_cameras, doglog; more may come |
| `light.problems[].camera` | string |  |  |
| `light.problems[].level` | string |  | warn, or info for what does the films no harm |
| `light.problems[].short` | string |  |  |
| `light.problems[].text` | string |  |  |
| `light.problems[].do` | string |  | What to do about it |
| `cameras` | list of object | yes |  |
| `cameras[].name` | string | yes | Pattern `^[a-z0-9][a-z0-9-]{0,29}$` |
| `cameras[].label` | string |  | What people call it |
| `cameras[].from` | string |  | The address of the computer that it is plugged into |
| `cameras[].computer` | string |  |  |
| `cameras[].last_seen` | time |  |  |
| `cameras[].width` | integer |  |  |
| `cameras[].height` | integer |  |  |
| `cameras[].live` | boolean | yes |  |
| `cameras[].video` | boolean |  | It sends live video, and not only pictures |
| `cameras[].state` | string |  | live, off when somebody turned it off, or what is wrong |
| `cameras[].problem` | string |  |  |
| `cameras[].warning` | string |  | What does not go well though it is live, such as a late video |
| `cameras[].check` | string |  | Why somebody should look whether it still sees what it should |
| `recordings` | list of object | yes | The newest first |
| `recordings[].id` | string | yes |  |
| `recordings[].kind` | string | yes | match (practice too), enable (a robot enabled outside of one), hand or clip |
| `recordings[].match` | string | yes |  |
| `recordings[].matchId` | integer |  | 0 for a test match and what is not of a match |
| `recordings[].started` | time | yes |  |
| `recordings[].seconds` | number | yes |  |
| `recordings[].goingOn` | boolean | yes |  |
| `recordings[].cameras` | list of string | yes |  |
| `recordings[].fouls` | integer |  |  |
| `recordings[].robotLog` | boolean |  | The robots' match logs are kept beside the film |
| `recordings[].robotData` | boolean |  | The values that the robot told of itself are kept beside the film |
| `recordings[].robots` | list of string |  | The robot's own recordings (/api/v1/robot/recordings) whose values those are |
| `recordings[].run` | integer |  | The practice run it is of; missing without one |
| `recordings[].kept` | boolean |  | Somebody marked it, so that it is never deleted by itself |
| `recordings[].doglog` | object |  | Its run in DogLog; missing without one |
| `recordings[].doglog.state` | one of `off`, `waiting`, `copying`, `registered`, `problem` | yes |  |
| `recordings[].doglog.run` | string |  | The run's name in DogLog |
| `recordings[].doglog.link` | string |  | Opens the run in DogLog Studio, for who is in the team there |
| `recordings[].doglog.problem` | string |  |  |

## ComputerEnding

There from a quarter of an hour before a computer's time ends

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `at` | time | yes |  |
| `latest` | time | yes | When it ends whatever the robot does |
| `over` | boolean | yes | Its time is over, and it keeps the robot until that is disabled |
| `seen` | boolean | yes | The warning was on the computer's own screen |
| `asked` | boolean | yes | Somebody at the computer asked for more time |
| `text` | string | yes |  |

## Computers

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `more` | integer | yes | How many more wait than waiting shows. With ?code= the one whose screen shows the code is found |
| `short` | string | yes | The page by its short name, such as http://join.local; empty while that does not answer |
| `programs` | list of object | yes | The programs that new computers get, to compare |
| `programs[].system` | string | yes |  |
| `programs[].file` | string | yes |  |
| `programs[].sum` | string | yes | SHA-256 |
| `waiting` | list of object | yes | The first few of those that ask, the longest waiting first, with one from every address before the second of any |
| `waiting[].key` | string | yes |  |
| `waiting[].name` | string | yes | What the computer calls itself; anybody can choose any name |
| `waiting[].address` | string | yes |  |
| `waiting[].code` | string | yes | To compare with the one on that computer's own screen |
| `waiting[].wants` | list of string | yes | robot: put code on the robot and drive it. field\_mode: switch the field's mode, for a driver station |
| `waiting[].text` | string | yes | What the yes gives, in words |
| `waiting[].since` | time | yes |  |
| `waiting[].sameName` | boolean | yes | Another one asks under the same name |
| `waiting[].sameCode` | boolean | yes | Another one shows the same code; neither is let in |
| `waiting[].station` | boolean | yes | It has the driver station app, so its time does not end |
| `waiting[].mayLetIn` | boolean | yes | Whether whoever asks may let this one in |
| `waiting[].why` | string | yes | Why not, or empty |
| `computers` | list of object | yes | Those that were let in |
| `computers[].key` | string | yes |  |
| `computers[].name` | string | yes |  |
| `computers[].here` | boolean | yes |  |
| `computers[].robot` | boolean | yes | It said a moment ago that the robot answers it |
| `computers[].address` | string | yes |  |
| `computers[].robotAddress` | string | yes | Its address on the robot's network |
| `computers[].list` | string | yes | on, off (the robot's list holds nobody back), waiting (not on it yet), or empty |
| `computers[].until` | time or null | yes |  |
| `computers[].station` | boolean | yes |  |
| `computers[].state` | string | yes | How it stands, in words |
| `computers[].owner` | string | yes | The username of whose own it is, or empty |
| `computers[].ownerName` | string | yes |  |
| `computers[].ending` | [ComputerEnding](shapes.md#computerending) or null | yes |  |
| `people` | list of object | yes | The accounts a computer can be the own one of |
| `people[].username` | string | yes |  |
| `people[].name` | string | yes |  |
| `ownLaptops` | object | yes | How long the admin has somebody's own laptop remembered |
| `ownLaptops.id` | one of empty, `week`, `month`, `season`, `always` | yes |  |
| `ownLaptops.name` | string | yes |  |
| `noEnd` | boolean | yes | Whether whoever asks may let one in without an end or for longer than a week |
| `page` | string | yes | The page a new computer opens; empty when the field app does not have the program |
| `sum` | string | yes | The SHA-256 of that program |
| `free` | string | yes | A free address on the robot's network, for a computer set up by hand |
| `simulated` | boolean | yes |  |

## Device

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `name` | string | yes |  |
| `place` | string | yes |  |
| `notes` | string | yes |  |
| `state` | one of `pending`, `approved`, `blocked` | yes |  |
| `online` | boolean | yes |  |
| `required` | boolean | yes |  |
| `builtIn` | boolean | yes | The PLC |
| `virtual` | boolean | yes | It is simulated by the FMS |
| `kind` | string | yes | The ready-made design it is built from |
| `board` | string | yes |  |
| `firmware` | string | yes |  |
| `canUpdate` | boolean | yes | It can load firmware over the network |
| `lastSeen` | time or null | yes |  |
| `mapX` | number or null | yes |  |
| `mapY` | number or null | yes |  |
| `health` | object | yes |  |
| `health.level` | [HealthLevel](shapes.md#healthlevel) | yes |  |
| `health.items` | list of object | yes | What to know about it, the worst first |
| `health.items[].level` | [HealthLevel](shapes.md#healthlevel) | yes |  |
| `health.items[].code` | string | yes |  |
| `health.items[].text` | string | yes |  |
| `health.items[].fix` | string |  | What to do about it |
| `channels` | list of object | yes |  |
| `channels[].id` | string | yes |  |
| `channels[].name` | string | yes |  |
| `channels[].dir` | one of `in`, `out` | yes |  |
| `channels[].type` | string | yes |  |
| `channels[].unit` | string | yes |  |
| `channels[].safety` | boolean | yes | It is a stop circuit |
| `channels[].moving` | boolean | yes | It moves something |
| `channels[].value` | anything | yes | The last reading of an input, or null |
| `channels[].showing` | object or null | yes | The command an output shows |
| `channels[].job` | object or null | yes |  |
| `channels[].job.channel` | string | yes |  |
| `channels[].job.job` | string | yes | custom for rules written by hand on the Bindings page |
| `channels[].job.text` | string | yes | What it does, as a sentence |
| `channels[].job.answers` | object | yes |  |
| `channels[].job.bindings` | list of string | yes |  |
| `channels[].job.problems` | list of string |  |  |
| `channels[].check` | object or null | yes |  |
| `channels[].check.ok` | boolean | yes |  |
| `channels[].check.time` | time | yes |  |
| `channels[].checking` | one of empty, `waiting`, `half`, `ok`, `failed` | yes |  |

## DeviceAnswer

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `device` | [Device](shapes.md#device) | yes |  |
| `history` | list of object | yes | What happened to it since the FMS started, oldest first |
| `history[].time` | time | yes |  |
| `history[].kind` | string | yes |  |
| `history[].text` | string | yes |  |

## DeviceJob

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `group` | one of `score`, `match`, `stop`, `show` | yes |  |
| `icon` | string | yes | The name of a Bootstrap icon |
| `title` | string | yes |  |
| `about` | string | yes |  |
| `warning` | string |  |  |
| `suggested` | boolean | yes | The device says that the channel is made for it |
| `questions` | list of object | yes |  |
| `questions[].id` | string | yes |  |
| `questions[].kind` | one of `choice`, `many`, `number`, `text`, `yes_no`, `calibrate` | yes | calibrate gives the answers scale and offset |
| `questions[].label` | string | yes |  |
| `questions[].help` | string |  |  |
| `questions[].optional` | boolean |  |  |
| `questions[].default` | anything |  |  |
| `questions[].onDemand` | boolean |  | Asked only if a chosen option lists it in needs |
| `questions[].options` | list of object |  |  |
| `questions[].options[].id` | string | yes |  |
| `questions[].options[].name` | string | yes |  |
| `questions[].options[].needs` | list of string |  |  |

## DeviceList

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `summary` | object | yes |  |
| `summary.total` | integer | yes | Devices that were let in |
| `summary.online` | integer | yes | Those that are connected |
| `summary.attention` | integer | yes | Those with a problem or a warning |
| `summary.waiting` | integer | yes | Devices that wait to be let in |
| `devices` | list of [Device](shapes.md#device) | yes |  |
| `motion` | [DeviceMotion](shapes.md#devicemotion) | yes |  |

## DeviceMotion

Whether the parts that move something may move

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `parts` | integer | yes | How many moving parts there are |
| `lock` | object or null | yes | Why all of them are kept still until somebody allows them to move, or null |
| `lock.reason` | string | yes |  |
| `lock.since` | time | yes |  |
| `lock.active` | boolean | yes | The cause is still there, so that they cannot be allowed to move yet |

## Diagnostic

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `severity` | one of `error`, `warning` | yes |  |
| `path` | string |  |  |
| `line` | integer |  |  |
| `column` | integer |  |  |
| `message` | string | yes |  |

## Drill

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `record` | integer |  |  |
| `id` | string |  | It stays the same when the name changes; empty for a new drill |
| `name` | string | yes | At most 40 characters |
| `kind` | one of `cycles`, `fastest`, `targets`, `endurance` | yes | cycles and endurance: as many as fit in the time; fastest: goal cycles, as fast as possible; targets: to goal targets, each called at random after the one before |
| `seconds` | integer | yes | How long it lasts, or after how long one with a goal is given up |
| `goal` | integer |  | 0 for the kinds that end by the clock |
| `counter` | [DrillInput](shapes.md#drillinput) |  |  |
| `quietSec` | number |  | How long the sensor counts nothing after a cycle |
| `targets` | list of object |  |  |
| `targets[].name` | string | yes | At most 20 characters |
| `targets[].sensor` | [DrillInput](shapes.md#drillinput) |  |  |
| `targets[].lamp` | object |  | An output that is lit with the target; an empty device for none |
| `targets[].lamp.device` | string |  |  |
| `targets[].lamp.channel` | string |  |  |
| `version` | integer |  | Results are compared only within one version |
| `part` | string |  | What to give /practice/setup |
| `words` | string |  |  |

## DrillChannel

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `device` | string | yes |  |
| `channel` | string | yes |  |
| `name` | string | yes |  |
| `type` | string | yes |  |
| `online` | boolean | yes |  |
| `problem` | string | yes | Why it cannot be chosen now, or empty |

## DrillInput

A sensor of a field device; an empty device when a person presses

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `device` | string |  |  |
| `channel` | string |  |  |
| `off` | boolean |  | It counts when the sensor turns off, not on |

## Event

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `seq` | integer | yes | Zero for stream notices such as stream.gap |
| `time` | time | yes |  |
| `type` | string | yes | Dotted, most general first: match.phase\_changed, score.changed, device.online |
| `match` | string |  |  |
| `run` | string |  |  |
| `data` | anything |  |  |

## Field

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes | Random; stays the same for this field |
| `name` | string | yes |  |
| `version` | string | yes |  |
| `api` | integer | yes |  |
| `event` | string | yes |  |
| `signInRequired` | boolean | yes | Whether the FMS's own pages need a login |
| `openReading` | boolean | yes | Whether what only shows the event is open without one |
| `hasAccounts` | boolean | yes |  |
| `canSetUp` | boolean | yes | Nobody has an account yet |
| `canRequest` | boolean | yes |  |
| `fieldApp` | boolean | yes |  |

## FieldControl

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `game` | string | yes |  |
| `profile` | string | yes | The field profile in force |
| `revision` | integer | yes | Changes when what is set up does |
| `paused` | boolean | yes |  |
| `broken` | string |  | Why the automations stopped working; matches go on without them |
| `loadError` | string |  |  |
| `stop` | string |  | The stop that is pressed now |
| `lock` | null or object | yes | Why moving parts are kept still until somebody allows them to move (/device-motion/allow) |
| `lock.reason` | string | yes |  |
| `lock.since` | time | yes |  |
| `lock.active` | boolean | yes | Its cause is still there, so it cannot be lifted yet |
| `outputsOff` | boolean | yes |  |
| `movingParts` | list of object | yes | Hold one with /devices/{device}/channels/{channel}/move |
| `movingParts[].device` | string | yes |  |
| `movingParts[].channel` | string | yes |  |
| `movingParts[].name` | string | yes |  |
| `movingParts[].type` | string | yes |  |
| `movingParts[].during` | one of `match`, `any` | yes |  |
| `movingParts[].onStop` | one of `off`, `hold` | yes |  |
| `movingParts[].maxOnMs` | integer | yes |  |
| `movingParts[].online` | boolean | yes |  |
| `movingParts[].moving` | boolean | yes |  |
| `movingParts[].level` | number | yes |  |
| `movingParts[].held` | boolean | yes |  |
| `movingParts[].blocked` | string |  | Why it is kept still although something asks it to move |
| `movingParts[].noTimeout` | boolean | yes | Its board does not turn it off by itself, so only a person moves it |
| `heldOutputs` | list of object |  | The outputs that something asks to be on and that the FMS keeps off or still. An older FMS does not say |
| `heldOutputs[].device` | string | yes |  |
| `heldOutputs[].deviceName` | string | yes |  |
| `heldOutputs[].channel` | string | yes |  |
| `heldOutputs[].name` | string | yes |  |
| `heldOutputs[].reason` | string | yes | In words |
| `automations` | list of object | yes |  |
| `automations[].id` | string | yes |  |
| `automations[].name` | string | yes |  |
| `automations[].off` | boolean | yes |  |
| `automations[].button` | boolean | yes | Offer a button for it |
| `automations[].broken` | boolean | yes | It has mistakes and does not run |
| `automations[].running` | boolean | yes |  |
| `automations[].step` | integer |  |  |
| `automations[].steps` | integer | yes |  |
| `automations[].count` | integer | yes |  |
| `automations[].lastTime` | time |  |  |
| `automations[].lastText` | string |  |  |
| `automations[].failed` | boolean | yes |  |
| `automations[].when` | string | yes | In words |
| `automations[].conditions` | list of string | yes |  |
| `automations[].does` | list of string | yes | Its steps in words |
| `automations[].moves` | boolean | yes | It moves something |
| `checks` | list of object | yes |  |
| `checks[].id` | string | yes |  |
| `checks[].name` | string | yes |  |
| `checks[].ok` | boolean | yes |  |
| `checks[].problem` | string |  |  |
| `checks[].onlyWarn` | boolean | yes | It does not keep a match from starting |
| `checks[].ignored` | boolean | yes |  |
| `notices` | list of object | yes |  |
| `notices[].seq` | integer | yes |  |
| `notices[].time` | time | yes |  |
| `notices[].text` | string | yes |  |
| `notices[].warning` | boolean | yes |  |
| `matchState` | string | yes |  |
| `match` | string | yes |  |
| `volunteers` | boolean | yes | Volunteers may enter |
| `safeToEnter` | boolean | yes |  |

## FieldRef

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `name` | string | yes |  |

## FieldUse

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `use` | one of `programming`, `practice`, `event` | yes | Nobody chose yet, then event with a qualification schedule and programming without |
| `chosen` | boolean | yes | Somebody chose it |

## FirmwareFile

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `name` | string | yes |  |
| `size` | integer | yes |  |
| `added` | time | yes |  |
| `version` | string | yes |  |
| `project` | string | yes |  |

## GameDocument

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `yaml` | string | yes |  |
| `valid` | boolean | yes |  |
| `saved` | boolean |  |  |
| `diagnostics` | list of [Diagnostic](shapes.md#diagnostic) | yes |  |
| `view` | null or [GameView](shapes.md#gameview) |  |  |

## GameView

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `name` | string | yes |  |
| `hash` | string |  |  |
| `allianceSize` | integer |  |  |
| `alliances` | list of object | yes |  |
| `alliances[].id` | string |  |  |
| `alliances[].name` | string |  |  |
| `alliances[].short` | string |  |  |
| `alliances[].color` | string |  |  |
| `alliances[].ds` | string |  |  |
| `stations` | list of string | yes |  |
| `phases` | list of object | yes |  |
| `elements` | list of object | yes |  |

## HealthLevel

It is one of `good`, `note`, `warning`, `problem`.

## Invite

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |
| `role` | [Role](shapes.md#role) | yes |  |
| `roleName` | string | yes |  |
| `team` | integer | yes |  |
| `extra` | [Permissions](shapes.md#permissions) | yes |  |
| `name` | string | yes |  |
| `uses` | integer | yes |  |
| `maxUses` | integer | yes |  |
| `createdBy` | string | yes |  |
| `expiresAt` | time | yes |  |
| `endsAt` | time or null | yes | When the accounts made with it stop |

## JoinStart

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `field` | string | yes |  |
| `team` | integer | yes |  |
| `page` | string | yes | The page's address, for the QR code |
| `short` | string | yes | Its short name for typing, such as http://join.local; empty while that does not answer |
| `ready` | boolean | yes | The field computer has the program for new computers |
| `waits` | string | yes | Why nobody gets to the robot now, such as FMS mode, or empty |

## MatchState

countdown is the time between Start being pressed and the match beginning; a match without a countdown passes through it in a moment.

It is one of `pre_match`, `countdown`, `in_match`, `post_match`, `timeout`, `post_timeout`, `unknown`.

## MatchSummary

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |
| `type` | one of `Test`, `Practice`, `Qualification`, `Playoff` | yes |  |
| `typeOrder` | integer | yes |  |
| `shortName` | string | yes |  |
| `longName` | string | yes |  |
| `time` | time |  |  |
| `startedAt` | time or null |  |  |
| `status` | one of `scheduled`, `hidden`, `complete`, `unknown` | yes |  |
| `teams` | object of list of integer | yes | Alliance id to team numbers by robot position, zero where empty |
| `result` | null or object |  |  |
| `result.gameId` | string | yes |  |
| `result.playNumber` | integer |  |  |
| `result.winner` | string | yes | Alliance id, or empty for a tie |
| `result.tiebreak` | string |  |  |
| `result.scores` | object of number | yes |  |

## Notice

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes | Grows with each one that is told |
| `key` | string | yes | What it is about, such as robot.battery |
| `kind` | string | yes | computer, robot, battery, code, device, access, disk, camera or field\_app; more may come |
| `level` | one of `info`, `warning`, `problem` | yes |  |
| `title` | string | yes |  |
| `text` | string | yes |  |
| `page` | string | yes | The FMS's page to look at, or empty |
| `at` | time | yes |  |
| `overAt` | time or null | yes | Null while it is still so |
| `count` | integer | yes | How often it came back within a short time |

## Notices

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `now` | time | yes |  |
| `seen` | integer | yes | The newest one this account has looked at, on any screen; 0 without an account |
| `notices` | list of [Notice](shapes.md#notice) | yes |  |

## Permissions

What may be done; /roles describes each

It is list of string.

## PhoneNotices

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `apple` | boolean | yes | Whether the field tells phones through Apple |
| `wifi` | list of string | yes | The Wi-Fi networks on which the phone can listen itself |
| `listens` | boolean | yes | Whether this phone has a token for that |

## PhoneNoticesSetup

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `wifi` | list of string | yes |  |
| `hasKey` | boolean | yes |  |
| `keyId` | string | yes |  |
| `teamId` | string | yes |  |
| `sentAt` | time or null | yes | When Apple last took a message |
| `problem` | string | yes | What went wrong with the last message, or empty |
| `applePhones` | integer | yes |  |
| `listeningPhones` | integer | yes |  |

## Practice

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `active` | boolean | yes | Practice is on the field |
| `state` | one of `idle`, `busy`, `waiting`, `ready`, `countdown`, `running`, `over` | yes | idle: no team was set yet, or another match waits on the field. busy: another match is going on or its result is open. waiting: see waitingFor. over: the last run ended, and the next can be started |
| `onField` | string | yes | The name of the match on the field |
| `robotsHeld` | boolean | yes | False while the driver stations are in control: the run is then a clock and a record, it enables and stops no robot, and no robot has to be connected |
| `teams` | object of integer | yes | Team number by station |
| `stations` | list of string | yes | The stations that this game has |
| `part` | string | yes |  |
| `driver` | string | yes |  |
| `freeMinutes` | integer | yes |  |
| `maxFreeMinutes` | integer | yes |  |
| `parts` | list of object | yes |  |
| `parts[].id` | string | yes | match, auto, driving, free, phase: and the id of a phase, or drill: and one of a drill |
| `parts[].name` | string | yes |  |
| `parts[].seconds` | number | yes | At most: a drill with a goal ends when it is reached |
| `parts[].robots` | string | yes | The robot mode it starts with |
| `parts[].drill` | object |  | Only of a drill |
| `parts[].drill.kind` | one of `cycles`, `fastest`, `targets`, `endurance` | yes |  |
| `parts[].drill.goal` | one of `count`, `time` | yes | What the result is: a count, or a time, of which less is better |
| `parts[].drill.presses` | integer | yes | How many cycles or targets end it, or 0 |
| `parts[].drill.counts` | one of `press`, `sensor` | yes |  |
| `parts[].drill.words` | string | yes |  |
| `waitingFor` | list of string | yes | Why the run cannot start |
| `runId` | integer | yes | The run that is going on, or 0 |
| `phase` | string | yes | The name of the phase that is on |
| `remainingSec` | number | yes | Left of what the clock shows |
| `runSec` | number | yes | Left of the run |
| `elapsedSec` | number | yes |  |
| `startedAt` | time or null | yes |  |
| `startsInSec` | number |  | Until the start during the countdown |
| `drill` | object or null |  | How the chosen drill goes, null for a part of the match. In a drill a mark is a cycle or a target |
| `drill.kind` | string | yes |  |
| `drill.count` | integer | yes |  |
| `drill.goal` | integer | yes | 0 when only the clock ends it |
| `drill.target` | object or null | yes | Where to drive to now |
| `drill.target.name` | string | yes |  |
| `drill.target.number` | integer | yes | Its place in the drill, from 1 |
| `drill.target.since` | number | yes | Seconds since the start of the run |
| `drill.last` | number | yes | Seconds that the last cycle or target took |
| `drill.problem` | string | yes | What does not work, such as a sensor that is not connected |
| `marks` | list of number | yes | Seconds since the start of the run |
| `score` | object of number | yes | By alliance |
| `drivers` | list of string | yes | Names of late runs |
| `lastRun` | [PracticeRun](shapes.md#practicerun) or null | yes |  |
| `robots` | list of object | yes |  |
| `robots[].station` | string | yes |  |
| `robots[].team` | integer | yes |  |
| `robots[].connected` | boolean | yes | False also when Galaxia cannot know, see robotsHeld |
| `robots[].stopped` | boolean | yes | By an E-stop or A-stop of the field |

## PracticeProgress

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `drivers` | list of object | yes |  |
| `drivers[].name` | string | yes |  |
| `drivers[].runs` | integer | yes |  |
| `drivers[].last` | time | yes |  |
| `driver` | string | yes |  |
| `runs` | integer | yes |  |
| `seconds` | number | yes |  |
| `days` | integer | yes | On how many days they drove |
| `exercises` | list of object | yes |  |
| `exercises[].id` | string | yes | As the part of a run |
| `exercises[].name` | string | yes |  |
| `exercises[].unit` | string | yes |  |
| `exercises[].better` | one of `more`, `less` | yes |  |
| `exercises[].count` | integer | yes |  |
| `exercises[].earlier` | integer | yes | Results from before the drill was changed, which are left out |
| `exercises[].best` | [PracticeResult](shapes.md#practiceresult) | yes |  |
| `exercises[].typical` | [PracticeResult](shapes.md#practiceresult) | yes | The one in the middle |
| `exercises[].recent` | [PracticeResult](shapes.md#practiceresult) | yes | The one in the middle of the last few |
| `exercises[].trend` | one of empty, `better`, `same`, `worse` | yes |  |
| `exercises[].points` | list of object | yes | The oldest first |
| `exercises[].points[].runId` | integer | yes |  |
| `exercises[].points[].at` | time | yes |  |
| `exercises[].points[].value` | number | yes |  |
| `exercises[].points[].text` | string | yes |  |
| `exercises[].points[].best` | boolean | yes | The best until then |

## PracticeResult

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `value` | number | yes |  |
| `unit` | one of `cycles`, `seconds` |  |  |
| `better` | one of `more`, `less` |  |  |
| `text` | string | yes | In words, such as 14 cycles |
| `runId` | integer |  | The run it is from |

## PracticeRun

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |
| `startedAt` | time | yes |  |
| `driver` | string | yes |  |
| `note` | string | yes |  |
| `teams` | object of integer | yes | Team number by station |
| `game` | string | yes |  |
| `part` | string | yes |  |
| `partName` | string | yes |  |
| `seconds` | number | yes | How long it ran |
| `running` | boolean | yes | It is going on, so its figures are not final |
| `robotsHeld` | boolean | yes | False: a clock only, the driver stations enabled the robots |
| `plannedSeconds` | number | yes |  |
| `stopped` | boolean | yes | It was ended before its time |
| `score` | object of number | yes | By alliance |
| `minBattery` | number | yes | Lowest voltage seen, 0 without a reading |
| `linkLostSec` | number | yes | How long a robot was not connected |
| `marks` | list of number | yes | Seconds since the start |
| `drill` | object |  | The drill it was, as it stood then |
| `drill.id` | string | yes |  |
| `drill.version` | integer | yes |  |
| `drill.kind` | string | yes |  |
| `drill.name` | string | yes |  |
| `drill.goal` | integer | yes |  |
| `drill.finished` | boolean | yes | Played to its end, so that it has a result |
| `drill.targets` | list of object | yes |  |
| `drill.targets[].name` | string | yes |  |
| `drill.targets[].lit` | number | yes | Seconds since the start |
| `drill.targets[].seconds` | number | yes | From then until the robot was there |
| `result` | [PracticeResult](shapes.md#practiceresult) |  |  |
| `best` | [PracticeResult](shapes.md#practiceresult) |  | The driver's best before this run |
| `standing` | object |  |  |
| `standing.best` | boolean | yes | A personal best |
| `standing.words` | string | yes | What to say at the end of the run |

## Robot

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `team` | integer | yes | 0 when no robot is chosen |
| `teamFrom` | one of empty, `chosen`, `team_list`, `field_app` | yes | Somebody chose the team, it is the only one on the team list, or the field app has it for normal mode |
| `address` | string | yes |  |
| `connected` | boolean | yes |  |
| `age` | number or null | yes | Seconds since the robot last said anything |
| `problem` | string | yes | Why nothing is read |
| `resting` | boolean | yes | The robot is left alone while a match of a tournament runs |
| `enabled` | boolean or null | yes | null when it is not known |
| `mode` | one of empty, `auto`, `teleop`, `test` | yes |  |
| `eStop` | boolean | yes |  |
| `battery` | number or null | yes | Volts |
| `batteryAge` | number or null | yes |  |
| `code` | [RobotCode](shapes.md#robotcode) or null | yes |  |
| `alerts` | list of object | yes |  |
| `alerts[].level` | one of `error`, `warning`, `info` | yes |  |
| `alerts[].text` | string | yes |  |
| `alerts[].since` | time | yes |  |
| `console` | list of object | yes |  |
| `console[].time` | time | yes |  |
| `console[].text` | string | yes |  |
| `limits` | list of object | yes |  |
| `limits[].id` | string | yes |  |
| `limits[].name` | string | yes |  |
| `limits[].topic` | string | yes |  |
| `limits[].kind` | one of `above`, `below`, `on`, `off` | yes |  |
| `limits[].value` | number | yes |  |
| `limits[].now` | number or boolean or string or null | yes |  |
| `limits[].over` | boolean | yes | The value is beyond the limit |
| `pins` | list of string | yes |  |
| `recording` | [RobotRecording](shapes.md#robotrecording) or null | yes | The one going on |
| `newest` | [RobotRecording](shapes.md#robotrecording) or null | yes | The last to end |
| `holder` | object or null | yes |  |
| `holder.name` | string | yes |  |
| `holder.note` | string | yes |  |
| `holder.since` | time | yes |  |
| `manage` | boolean | yes | Whoever asks may choose the robot and delete recordings |

## RobotCheck

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `at` | time | yes |  |
| `team` | integer | yes |  |
| `state` | one of `ok`, `warn`, `bad`, empty | yes | That of the worst line, or empty if nothing was looked at |
| `words` | string | yes |  |
| `lines` | list of object | yes |  |
| `lines[].id` | string | yes | Such as battery. More may come: show one you do not know by its name |
| `lines[].name` | string | yes |  |
| `lines[].state` | one of `ok`, `warn`, `bad` | yes |  |
| `lines[].words` | string | yes |  |
| `lines[].fix` | string | yes | What to do, empty when it is ok |
| `lines[].quote` | string | yes | What the robot's program itself said, or empty. Show it as plain text |
| `notKnown` | list of object | yes |  |
| `notKnown[].id` | string | yes |  |
| `notKnown[].name` | string | yes |  |
| `notKnown[].words` | string | yes |  |
| `notKnown[].fix` | string | yes |  |

## RobotCode

What the robot's program says of itself, as WPILib's version file has it

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `project` | string | yes |  |
| `version` | string | yes | The Git commit, shortened |
| `branch` | string | yes |  |
| `changed` | boolean | yes | Built with changes that were not committed |
| `built` | string | yes |  |
| `changedTold` | boolean |  | The program said whether it had such changes. Missing when it did not, and changed then says nothing |

## RobotCodeEntry

One code on the robot, from its first start until other code started

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `team` | integer | yes |  |
| `at` | time | yes | When it started first |
| `kind` | one of `new`, `first`, `unknown` | yes | Other code than before, the first one seen, or a start that may be new code or a restart |
| `words` | string | yes | The kind in words for people |
| `running` | boolean | yes |  |
| `project` | string | yes |  |
| `version` | string | yes |  |
| `branch` | string | yes |  |
| `changed` | boolean | yes | Built with changes that were not committed |
| `built` | string | yes |  |
| `message` | string | yes |  |
| `builtBy` | string | yes | As the code says, no proof of who |
| `builtOn` | string | yes | As the code says, no proof of where |
| `computers` | list of string or null | yes | Those let in to the robot and there when it started, any of which may have put it there. Null when that is not known or not for this account |
| `holder` | string | yes | Who had the robot then |
| `starts` | list of time | yes |  |
| `sameAs` | string | yes | An earlier entry with the same code, or empty |
| `note` | string | yes |  |
| `by` | string | yes | Who wrote the note |
| `runs` | list of object | yes |  |
| `runs[].id` | string | yes |  |
| `runs[].driver` | string | yes |  |
| `recordings` | list of object | yes | Newest first |
| `recordings[].id` | string | yes |  |
| `recordings[].started` | time | yes |  |
| `recordings[].seconds` | number | yes |  |
| `recordings[].title` | string | yes |  |
| `recordings[].result` | string | yes |  |
| `recordings[].driver` | string | yes |  |
| `secondsDriven` | number | yes | How long the robot was enabled in the recordings |
| `batteryLow` | number or null | yes |  |
| `compare` | string | yes | The page that compares its newest recording with the code before, or empty |

## RobotEvening

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `day` | string | yes |  |
| `from` | time | yes |  |
| `to` | time | yes |  |
| `code` | list of [RobotCodeEntry](shapes.md#robotcodeentry) | yes |  |
| `starts` | integer | yes | How often the robot's program started |
| `codes` | integer | yes | How many of the entries surely were new code |
| `enables` | integer | yes |  |
| `secondsDriven` | number | yes |  |
| `fromRecordings` | boolean | yes | Enables and time are from the recordings, which leave out short ones |
| `battery` | object or null | yes |  |
| `battery.volts` | number | yes |  |
| `battery.recording` | string | yes |  |
| `battery.started` | time | yes |  |
| `faults` | list of object | yes |  |
| `faults[].level` | one of `error`, `warning` | yes |  |
| `faults[].text` | string | yes |  |
| `faults[].count` | integer | yes |  |
| `faults[].first` | time | yes |  |
| `recordings` | integer | yes |  |
| `notes` | list of object | yes |  |
| `notes[].recording` | string | yes |  |
| `notes[].started` | time | yes |  |
| `notes[].title` | string | yes |  |
| `notes[].note` | string | yes |  |
| `notes[].result` | string | yes |  |
| `practice` | list of object | yes |  |
| `practice[].driver` | string | yes |  |
| `practice[].runs` | integer | yes |  |
| `letIn` | list of object or null | yes | Computers let in to the robot in Galaxia; null for an account that may not see it |
| `letIn[].at` | time | yes |  |
| `letIn[].text` | string | yes |  |
| `letIn[].by` | string | yes |  |

## RobotLinkPoint

What is not known is null.

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `at` | time | yes |  |
| `team` | integer | yes |  |
| `state` | one of `connected`, `silent`, `away`, `resting` | yes |  |
| `delayMs` | number or null | yes | To the robot, through its program, and back, as a rule |
| `worstMs` | number or null | yes |  |
| `asked` | integer | yes | Times that the robot was asked |
| `late` | integer | yes | Answers that took more than 100 ms |
| `signalDb` | integer or null | yes | The lowest above the noise, says the field's radio |
| `rxMbps` | number or null | yes | The speed of the link, not what is used |
| `txMbps` | number or null | yes |  |
| `usedMbps` | number or null | yes |  |
| `lost` | integer or null | yes | Packets, which only FMS mode counts |
| `battery` | number or null | yes | The lowest |
| `enabled` | boolean or null | yes |  |
| `started` | boolean | yes | The robot's program started |

## RobotOwnLogs

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `on` | boolean | yes |  |
| `user` | string | yes |  |
| `hasPassword` | boolean | yes |  |
| `port` | integer | yes |  |
| `mostBytes` | integer | yes |  |
| `waiting` | integer | yes | How many recordings wait for the robot's own log |
| `copying` | string | yes | The recording whose log is being fetched, or empty |
| `done` | integer | yes | Bytes fetched of it |
| `of` | integer | yes |  |
| `holds` | string | yes | Why nothing is fetched now, or empty |
| `problem` | string | yes | What went wrong the last time, or empty |
| `checkedAt` | time or null | yes |  |
| `signedInAs` | string | yes |  |
| `files` | list of object | yes | The newest logs on the robot |
| `files[].folder` | string | yes |  |
| `files[].name` | string | yes |  |
| `files[].bytes` | integer | yes |  |
| `files[].modified` | time | yes | By the robot's clock |

## RobotRecording

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes |  |
| `team` | integer | yes |  |
| `started` | time | yes |  |
| `seconds` | number | yes |  |
| `goingOn` | boolean | yes |  |
| `run` | string | yes | The first practice run that went on in it, or empty |
| `driver` | string | yes | Who drove in that run |
| `runs` | list of string | yes | All practice runs that went on in it |
| `match` | string | yes |  |
| `byHand` | boolean | yes |  |
| `modes` | list of object | yes |  |
| `modes[].mode` | one of `auto`, `teleop`, `test`, `disabled`, empty | yes |  |
| `modes[].at` | number | yes |  |
| `end` | one of empty, `disabled`, `e_stop`, `lost`, `restarted`, `split`, `by_hand`, `interrupted` | yes |  |
| `title` | string | yes |  |
| `note` | string | yes |  |
| `result` | one of empty, `good`, `bad` | yes |  |
| `starred` | boolean | yes |  |
| `code` | [RobotCode](shapes.md#robotcode) or null | yes |  |
| `batteryStart` | number or null | yes |  |
| `batteryLow` | number or null | yes |  |
| `alerts` | list of object | yes |  |
| `alerts[].level` | string | yes |  |
| `alerts[].text` | string | yes |  |
| `alerts[].at` | number | yes |  |
| `limits` | list of object | yes |  |
| `limits[].name` | string | yes |  |
| `limits[].topic` | string | yes |  |
| `limits[].at` | number | yes |  |
| `limits[].worst` | number | yes |  |
| `limits[].seconds` | number | yes | How long it was beyond the limit |
| `marks` | list of object | yes |  |
| `marks[].at` | number | yes |  |
| `marks[].text` | string | yes |  |
| `marks[].by` | string | yes |  |
| `fieldMarks` | list of object | yes | What the field's own sensors saw |
| `fieldMarks[].at` | number | yes |  |
| `fieldMarks[].text` | string | yes |  |
| `fieldMarks[].source` | string | yes |  |
| `fieldMarks[].exactMs` | number | yes | How far off the moment may be |
| `batteryTopic` | string | yes | The value that says the voltage over time, or empty |
| `incomplete` | boolean | yes | Some values are missing, as the disk was too slow |
| `bytes` | integer | yes |  |
| `startUs` | integer | yes | The start by the robot's clock, which the log's times are in |
| `ownLog` | object |  | The log that the robot itself wrote. Left out when it was never wanted |
| `ownLog.state` | one of `waiting`, `copying`, `ready`, `none` | yes |  |
| `ownLog.bytes` | integer | yes |  |
| `ownLog.problem` | string | yes | Why there is none |
| `ownLog.sure` | boolean | yes | The log has the robot enabled at the recording's start; otherwise only the clocks agree |
| `timing` | object or null |  | How the robot's clock lies on the FMS's, null in recordings from before it was measured |
| `timing.startedAt` | time |  | When the robot's clock showed startUs |
| `timing.withinMs` | number |  | How far that can be off |

## RobotSeries

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `name` | string | yes |  |
| `kind` | string | yes |  |
| `unit` | string | yes |  |
| `times` | list of number | yes | Seconds, before now in a history |
| `values` | list of number or boolean or string or null | yes |  |

## RobotSettings

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `team` | integer |  | 0 for the field's only team |
| `address` | string |  | Empty for the team's usual address |
| `record` | boolean |  | Record each time the robot is enabled |
| `mostBytes` | integer |  |  |
| `pins` | list of string |  |  |
| `limits` | list of object |  |  |
| `limits[].id` | string |  |  |
| `limits[].name` | string |  |  |
| `limits[].topic` | string | yes |  |
| `limits[].kind` | one of `above`, `below`, `on`, `off` | yes |  |
| `limits[].value` | number |  |  |

## Role

It is one of `admin`, `mentor`, `programmer`, `driver`, `operator`, `technician`, `scorer`, `referee`, `team`, `read-only`.

## ScoreChange

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `seq` | integer | yes |  |
| `time` | time | yes |  |
| `phase` | string |  |  |
| `match_time` | number |  |  |
| `alliance` | string |  |  |
| `robot` | integer |  |  |
| `element` | string | yes |  |
| `op` | string | yes |  |
| `value` | anything |  |  |
| `rule` | string |  |  |
| `bucket` | string |  |  |
| `reverts` | integer |  |  |
| `source` | object | yes |  |
| `source.kind` | one of `device`, `scorer`, `referee`, `admin`, `rule`, `api` | yes |  |
| `source.id` | string |  |  |
| `source.name` | string |  |  |
| `source.confidence` | number |  |  |

## SignedInDevice

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `address` | string | yes |  |
| `username` | string | yes |  |
| `name` | string | yes |  |
| `role` | [Role](shapes.md#role) | yes |  |
| `team` | integer | yes |  |
| `permissions` | [Permissions](shapes.md#permissions) | yes |  |
| `lastSeenAt` | time or null | yes |  |

## SignIn

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |
| `device` | string | yes |  |
| `app` | boolean | yes | The app rather than a browser |
| `address` | string | yes |  |
| `createdAt` | time or null | yes |  |
| `lastSeenAt` | time or null | yes |  |
| `current` | boolean | yes | The one this request came with |

## TeamChanges

What to set; what is left out stays as it is. A new team needs its number as id.

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer |  |  |
| `nickname` | string |  |  |
| `name` | string |  |  |
| `city` | string |  |  |
| `stateProv` | string |  |  |
| `country` | string |  |  |
| `schoolName` | string |  |  |
| `robotName` | string |  |  |
| `rookieYear` | integer |  |  |

## Webhook

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | integer | yes |  |
| `name` | string | yes |  |
| `url` | string | yes |  |
| `events` | list of string | yes | Event types or prefixes; "\*" alone is every event |
| `enabled` | boolean | yes |  |
| `secret` | string |  | Only in answers about one webhook |
| `createdAt` | time | yes |  |
| `updatedAt` | time | yes |  |
| `pending` | integer | yes | Deliveries waiting to be sent |
| `lastDelivery` | null or [WebhookDelivery](shapes.md#webhookdelivery) | yes |  |

## WebhookChanges

What to set. On a new webhook, url is required; name defaults to the host of the URL, events to the default selection, enabled to true and secret to a new random one.

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `name` | string |  | At most 100 characters |
| `url` | string |  | An http or https address. At most 2000 characters |
| `events` | list of string |  |  |
| `enabled` | boolean |  |  |
| `secret` | string |  | At most 200 characters |

## WebhookDelivery

| Field | Type | Always there | Meaning |
|---|---|---|---|
| `id` | string | yes | The X-Galaxia-Delivery header |
| `webhook` | integer | yes |  |
| `event` | string | yes |  |
| `seq` | integer | yes | The sequence number of the event, or 0 for a test |
| `status` | one of `pending`, `sending`, `succeeded`, `failed` | yes |  |
| `manual` | boolean | yes | A test or a resend |
| `attempts` | integer | yes |  |
| `createdAt` | time | yes |  |
| `lastAttemptAt` | time or null |  |  |
| `nextAttemptAt` | time or null |  |  |
| `deadline` | time or null |  | When retrying stops |
| `responseCode` | integer | yes | The last HTTP status, or 0 when there was no answer |
| `latencyMs` | integer | yes |  |
| `error` | string | yes |  |
| `responseBody` | string |  | The start of the last answer of the receiver |
| `body` | string |  | The JSON that is sent |
| `history` | list of object | yes |  |
| `history[].time` | time | yes |  |
| `history[].responseCode` | integer | yes |  |
| `history[].latencyMs` | integer | yes |  |
| `history[].error` | string | yes |  |
