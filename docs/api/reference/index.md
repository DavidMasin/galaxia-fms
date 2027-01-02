---
title: "API reference"
description: "Every route of the Galaxia FMS API, with what to send and what comes back."
---

<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->

# API reference

Every route of the version 1 API: 242 of them. The pages are written from
[openapi.yaml](https://github.com/Galaxia5987/galaxia-fms/blob/main/docs/openapi.yaml), which a test of the FMS compares with the routes it really
has. A running FMS gives out the same file at `/api/v1/openapi.yaml` and `/api/v1/openapi.json`, for a
program that makes a client from it.

Start with [The API](../index.md) for the address, signing in and errors.

## The server

[The server](server.md): the clock, health, this description as a file, who a request comes from, the field's name and the roles.

| Route | What it does |
|---|---|
| `GET /api/v1/time` | The server's clock |
| `GET /api/v1/health` | Whether the server is up and what it is doing |
| `GET /api/v1/openapi.yaml` | This description |
| `GET /api/v1/openapi.json` | This description, as JSON |
| `GET /api/v1/auth` | Whether logins are needed, and who this request comes from |
| `GET /api/v1/field` | Which field this is |
| `PATCH /api/v1/field` | Name the field, and choose what needs a login |
| `GET /api/v1/roles` | What each role may do |
| `GET /api/v1/setup/phone_notices` | How notices on phones are set up |
| `POST /api/v1/setup/phone_notices/wifi` | Set the names of the field's Wi-Fi networks |
| `POST /api/v1/setup/phone_notices/key` | Put in the key for Apple's push service |
| `DELETE /api/v1/setup/phone_notices/key` | Forget the key, and what Apple knows the phones by |
| `POST /api/v1/setup/phone_notices/try` | Have Apple show the line on every phone that asked for it |

## Matches, teams and results

[Matches, teams and results](matches.md): the match on the field, running it, the schedule, rankings, teams, exports and stops.

| Route | What it does |
|---|---|
| `GET /api/v1/match` | The match on the field now |
| `GET /api/v1/matches` | The matches of one type, with their results |
| `GET /api/v1/matches/{id}` | One match with its full result and audit log |
| `GET /api/v1/rankings` | Qualification rankings |
| `GET /api/v1/teams` | The teams at the event |
| `POST /api/v1/teams` | Add a team |
| `GET /api/v1/alliances` | Playoff alliances |
| `GET /api/v1/exports/{file}` | Download matches, scores, rankings or the audit log |
| `GET /api/v1/match_logs` | What the robots did between two moments |
| `GET /api/v1/diagnostics/connection/{matchId}/{stationId}` | How well a robot stayed connected through a match |
| `GET /api/v1/app/live` | Everything about the match, live |
| `POST /api/v1/stop` | Stop the match or a robot |
| `POST /api/v1/match/{command}` | Run a match |
| `POST /api/v1/backup` | Save a copy of the database |
| `PATCH /api/v1/teams/{id}` | Change a team |
| `DELETE /api/v1/teams/{id}` | Take a team off the list |

## Events and the journal

[Events and the journal](events.md): what happened on the field, asked for or streamed.

| Route | What it does |
|---|---|
| `GET /api/v1/events` | Events after a sequence number |
| `GET /api/v1/events/stream` | Live events as Server-Sent Events |
| `GET /api/v1/events/ws` | Live events over a WebSocket |
| `GET /api/v1/journal` | The days the event journal has a file for |
| `GET /api/v1/journal/{day}` | The events of one day |

## Games

[Games](games.md): the active game and the game definitions.

| Route | What it does |
|---|---|
| `GET /api/v1/game` | The active game |
| `GET /api/v1/games` | Every game in the games folder, valid or not |
| `GET /api/v1/games/{id}` | One game's definition |
| `PUT /api/v1/games/{id}` | Save a game definition |
| `POST /api/v1/games/validate` | Check a game definition without saving it |
| `POST /api/v1/games/score` | Score a raw state with a game, in a sandbox |

## Sign-in, accounts and invites

[Sign-in, accounts and invites](sign-in.md): signing an app in, accounts, invites and the record of who did what.

| Route | What it does |
|---|---|
| `POST /api/v1/auth/login` | Sign an app in |
| `POST /api/v1/auth/setup` | Make the field's first account, an admin |
| `POST /api/v1/auth/invite` | What an invite is for |
| `POST /api/v1/auth/join` | Make an account with an invite, and sign in |
| `POST /api/v1/auth/request` | Ask for an account, which an admin approves |
| `POST /api/v1/auth/logout` | Sign out |
| `POST /api/v1/auth/profile` | Change the name of the own account |
| `POST /api/v1/auth/password` | Change the own password |
| `GET /api/v1/auth/sessions` | Where the own account is signed in |
| `DELETE /api/v1/auth/sessions/{id}` | Sign the own account out on one device |
| `GET /api/v1/auth/devices` | The devices somebody is signed in on, with what they may do |
| `POST /api/v1/auth/web-session` | An address that opens one of the FMS pages signed in |
| `GET /api/v1/accounts` | Every account |
| `POST /api/v1/accounts` | Make an account |
| `PATCH /api/v1/accounts/{id}` | Change, turn off or approve an account |
| `DELETE /api/v1/accounts/{id}` | Delete an account |
| `POST /api/v1/accounts/{id}/password` | Give an account a new password |
| `GET /api/v1/accounts/{id}/sessions` | Where an account is signed in |
| `DELETE /api/v1/accounts/{id}/sessions/{session}` | Sign an account out on one device |
| `GET /api/v1/invites` | The invites that can still be used |
| `POST /api/v1/invites` | Make an invite |
| `DELETE /api/v1/invites/{id}` | Withdraw an invite |
| `GET /api/v1/audit` | Who did what, newest first |
| `POST /api/v1/accounts/{id}/extend` | Give an account that ends more time |
| `POST /api/v1/invites/team` | Make an invite for each name on a list |

## Who can reach what

[Who can reach what](access.md): the devices and computers on the field's network, and what each can reach.

| Route | What it does |
|---|---|
| `GET /api/v1/access` | Who can reach what |
| `PATCH /api/v1/access/devices/{mac}` | Change what a device can reach |
| `POST /api/v1/access/robot` | Set the robot up for its own list, or switch the list on or off |
| `POST /api/v1/access/try` | Try whether one computer can open another now |
| `POST /api/v1/access/asking/{key}` | Let a computer that asks in, or take it off the list |
| `GET /api/v1/computers` | Computers that ask to work on the robot, and those that were let in |
| `POST /api/v1/computers/{key}` | Let a computer in to the robot, refuse it, or take it off |
| `GET /api/v1/access/ending` | What ends soon and concerns whoever asks |
| `POST /api/v1/computers/{key}/extend` | Give a computer that was let in more time at the robot |
| `GET /api/v1/join` | Where a new computer starts, for a QR code |

## Field devices

[Field devices](devices.md): field devices, their jobs, firmware and moving parts.

| Route | What it does |
|---|---|
| `GET /api/v1/devices/ws` | The WebSocket connection of a field device |
| `PUT /api/v1/devices/{id}/manifest` | A field device announces or updates its manifest |
| `POST /api/v1/devices/{id}/in/{ch}` | A field device reports one input |
| `GET /api/v1/devices/{id}/out` | A field device asks what its outputs should show |
| `GET /api/v1/devices` | Every field device and how it is doing |
| `GET /api/v1/devices/{id}` | One device, with what happened to it lately |
| `PATCH /api/v1/devices/{id}` | Change what people say about a device |
| `DELETE /api/v1/devices/{id}` | Take a device's jobs away and forget it |
| `POST /api/v1/devices/{id}/approve` | Let a waiting device in |
| `POST /api/v1/devices/{id}/block` | Refuse a device from now on |
| `POST /api/v1/devices/{id}/unblock` | Let a blocked device wait to be let in again |
| `POST /api/v1/devices/{id}/identify` | Make a device blink |
| `POST /api/v1/devices/{id}/restart` | Restart a device |
| `POST /api/v1/devices/{id}/clear-faults` | Clear the faults of a stop device |
| `POST /api/v1/devices/{id}/accept-key` | Accept the new key of a device that was erased |
| `POST /api/v1/devices/{id}/update` | Ask a device to load a firmware file |
| `POST /api/v1/devices/{id}/copy` | Give a device the jobs of another one |
| `GET /api/v1/devices/{id}/replacement/{new}` | Which channel of a new device would take over from which one of this device |
| `POST /api/v1/devices/{id}/replacement/{new}` | Let a new device take over from this one, which is then forgotten |
| `GET /api/v1/devices/{id}/channels/{channel}/jobs` | The jobs a channel can have in the active game |
| `PUT /api/v1/devices/{id}/channels/{channel}/job` | Give a channel a job, in place of the one it has |
| `DELETE /api/v1/devices/{id}/channels/{channel}/job` | Take a channel's job away |
| `POST /api/v1/devices/{id}/channels/{channel}/show` | Make an output show itself for four seconds |
| `POST /api/v1/devices/{id}/channels/{channel}/move` | Move a moving part while a person holds a button |
| `POST /api/v1/devices/{id}/channels/{channel}/checked` | Store whether a channel worked when a person tried it |
| `POST /api/v1/device-check` | Start trying devices by hand |
| `DELETE /api/v1/device-check` | End it |
| `POST /api/v1/device-motion/allow` | Let the moving parts move again |
| `POST /api/v1/device-motion/stop` | Stop every moving part |
| `GET /api/v1/device-kits` | The ready-made devices somebody can build |
| `GET /api/v1/device-firmware` | The stored firmware files |
| `GET /api/v1/device-firmware/{file}` | A firmware file, as a device fetches it |
| `PUT /api/v1/device-firmware/{file}` | Store a firmware file |
| `DELETE /api/v1/device-firmware/{file}` | Delete a firmware file |

## Automations and the field's outputs

[Automations and the field's outputs](automations.md): what the field does by itself, and switching its outputs off.

| Route | What it does |
|---|---|
| `GET /api/v1/automations` | What the field does by itself, and how it stands |
| `GET /api/v1/automations/log` | What the automations did lately, newest first |
| `POST /api/v1/automations/pause` | Pause every automation |
| `POST /api/v1/automations/resume` | Let the automations go on |
| `POST /api/v1/automations/{id}/run` | Start an automation |
| `POST /api/v1/automations/{id}/end` | End an automation that is running |
| `POST /api/v1/automations/{id}/on` | Switch an automation on |
| `POST /api/v1/automations/{id}/off` | Switch an automation off |
| `POST /api/v1/field_control/outputs` | Switch every output off, or let them work again |
| `POST /api/v1/field_control/signal` | Tell the people around the field |
| `POST /api/v1/field_control/dismiss` | Put a message away |
| `POST /api/v1/field_control/checks/{id}/ignore` | Ignore a field check for this match |

## Driver practice

[Driver practice](practice.md): practice runs, drills and what the field is used for.

| Route | What it does |
|---|---|
| `GET /api/v1/practice` | How driver practice stands |
| `POST /api/v1/practice/setup` | Set what is practised |
| `POST /api/v1/practice/start` | Start the run |
| `POST /api/v1/practice/stop` | End the run |
| `POST /api/v1/practice/next` | Make the next run ready |
| `POST /api/v1/practice/mark` | Mark this moment of the run |
| `DELETE /api/v1/practice/mark` | Take the last mark back |
| `GET /api/v1/practice/runs` | The practice runs there have been, the latest first |
| `PATCH /api/v1/practice/runs/{id}` | Correct the driver or the note of a run |
| `DELETE /api/v1/practice/runs/{id}` | Delete a run |
| `GET /api/v1/field-use` | What the field is used for |
| `PUT /api/v1/field-use` | Choose what the field is used for |
| `GET /api/v1/practice/drills` | The drills, and the field's sensors and lamps that one can use |
| `POST /api/v1/practice/drills` | Make a drill, or change one |
| `DELETE /api/v1/practice/drills/{id}` | Take a drill off the list; its runs stay |
| `POST /api/v1/practice/drills/{id}/restore` | Bring a drill back that was taken off the list |
| `GET /api/v1/practice/progress` | How a driver does over time |
| `GET /api/v1/practice/runs.csv` | The practice runs as a table for a spreadsheet, the latest first |

## The Programming page

[The Programming page](programming.md): sensors, outputs and stopwatches for the people who write the robot's code.

| Route | What it does |
|---|---|
| `GET /api/v1/bench` | The field devices as the people who program the robot use them |
| `POST /api/v1/bench/robot` | Share the sensors with the robot, or stop that |
| `POST /api/v1/bench/outputs/{device}/{channel}` | Switch an output by hand |
| `POST /api/v1/bench/outputs/{device}/{channel}/robot` | Let robot code switch an output, or stop that |
| `POST /api/v1/bench/outputs/{device}/{channel}/nothing_moves` | Say that nothing moves on an output |
| `POST /api/v1/bench/zero` | Set the counts to zero |
| `POST /api/v1/bench/stopwatches` | Add or change a stopwatch |
| `DELETE /api/v1/bench/stopwatches/{id}` | Delete a stopwatch |
| `POST /api/v1/bench/stopwatches/{id}/clear` | Forget the runs of a stopwatch |
| `GET /api/v1/bench/history` | The last seconds of some sensors |
| `POST /api/v1/bench/trying` | Say what is tried now |
| `GET /api/v1/bench/measurements/{id}` | A measurement with everything it gave |
| `GET /api/v1/bench/measurements/{id}/results.csv` | The results of a measurement as a table |
| `DELETE /api/v1/bench/measurements/{id}/results` | Delete all results of a measurement |
| `POST /api/v1/bench/measurements/{id}/results/{result}` | Leave a result out, or count it again |
| `POST /api/v1/bench/measurements/{id}/test` | Start a test, or end it |

## The robot and its batteries

[The robot and its batteries](robot.md): the robot's values, recordings, code and batteries.

| Route | What it does |
|---|---|
| `GET /api/v1/robot` | The robot as it says it is |
| `GET /api/v1/robot/values` | The robot's values now |
| `GET /api/v1/robot/history` | The last seconds of some values |
| `POST /api/v1/robot/marks` | Mark a moment of the recording |
| `POST /api/v1/robot/record` | Record by hand, or end it |
| `POST /api/v1/robot/holder` | Say who has the robot |
| `GET /api/v1/robot/recordings` | The recordings, newest first |
| `GET /api/v1/robot/recordings/{id}` | One recording |
| `PATCH /api/v1/robot/recordings/{id}` | Say how a recording went |
| `DELETE /api/v1/robot/recordings/{id}` | Delete a recording |
| `GET /api/v1/robot/recordings/{id}/values` | What is in a recording |
| `GET /api/v1/robot/recordings/{id}/series` | Values of a recording over time |
| `GET /api/v1/robot/recordings/{id}/log.wpilog` | The recording as WPILib's log file |
| `GET /api/v1/robot/recordings/{id}/log.csv` | Values of a recording as a table |
| `GET /api/v1/robot/settings` | Which robot is read and what is watched |
| `PATCH /api/v1/robot/settings` | Change what is watched |
| `GET /api/v1/robot/code` | Which code runs on the robot |
| `GET /api/v1/robot/code/journal` | Which code ran on the robot, newest first |
| `PATCH /api/v1/robot/code/journal/{id}` | Write a note to an entry |
| `GET /api/v1/robot/tonight` | The evening with the robot |
| `GET /api/v1/batteries` | The robot's batteries |
| `POST /api/v1/batteries` | Add a battery |
| `POST /api/v1/batteries/current` | Say which battery is in the robot |
| `GET /api/v1/batteries/uses` | The recordings of which nobody said the battery, newest first |
| `PATCH /api/v1/batteries/uses/{recording}` | Say which battery a recording was made with |
| `GET /api/v1/batteries/{id}` | One battery and what it did, newest first |
| `PATCH /api/v1/batteries/{id}` | Change a battery |
| `DELETE /api/v1/batteries/{id}` | Delete a battery |
| `GET /api/v1/robot/check` | What is wrong with the robot, and what to do |
| `GET /api/v1/robot/connection` | The connection to the robot over the last hours |
| `GET /api/v1/robot/own-logs` | How the robot's own logs are fetched |
| `PATCH /api/v1/robot/own-logs` | Change how the robot's own logs are fetched |
| `POST /api/v1/robot/own-logs/check` | Sign in to the robot and list its logs |
| `GET /api/v1/robot/recordings/{id}/own.wpilog` | The robot's own log of a recording |
| `POST /api/v1/robot/recordings/{id}/own-log` | Fetch the robot's own log of a recording, or try once more |

## Cameras

[Cameras](cameras.md): the field's cameras.

| Route | What it does |
|---|---|
| `GET /api/v1/cameras` | The field's cameras and their recordings |
| `POST /api/v1/cameras` | Report cameras |
| `GET /api/v1/cameras/{address}/{name}/picture` | The newest picture of a camera |

## Webhooks

[Webhooks](webhooks.md): adding webhooks and reading their delivery log.

| Route | What it does |
|---|---|
| `GET /api/v1/webhooks` | The webhooks, without their secrets |
| `POST /api/v1/webhooks` | Add a webhook |
| `GET /api/v1/webhooks/{id}` | One webhook, with its secret |
| `PUT /api/v1/webhooks/{id}` | Change a webhook |
| `DELETE /api/v1/webhooks/{id}` | Delete a webhook, its outbox and its delivery log |
| `POST /api/v1/webhooks/{id}/secret` | Give a webhook a new random secret |
| `POST /api/v1/webhooks/{id}/test` | Send a test delivery |
| `GET /api/v1/webhooks/{id}/deliveries` | The delivery log of a webhook, newest first |
| `POST /api/v1/webhooks/{id}/deliveries/{deliveryId}/resend` | Send a delivery again |

## Notices

[Notices](notices.md): the list of what somebody at the field should know now.

| Route | What it does |
|---|---|
| `GET /api/v1/notices` | What somebody at the field should know now |
| `POST /api/v1/notices/seen` | Remember that an account has looked at the notices |
| `GET /api/v1/notices/ws` | The notices as they come |
| `GET /api/v1/notices/phone` | How this field can tell the phone that asks while its app is closed |
| `POST /api/v1/notices/phone` | Give the field the phone's push token |
| `DELETE /api/v1/notices/phone` | Tell this phone nothing more while its app is closed |
| `POST /api/v1/notices/phone/key` | Get a token that can only listen to `/api/v1/notices/ws` |

## Galaxia Field

[Galaxia Field](field-app.md): a fixed list of routes that the FMS passes on to Galaxia Field.

| Route | What it does |
|---|---|
| `GET /api/v1/field-app/state` | The field app's GET /api/state |
| `GET /api/v1/field-app/events` | The field app's GET /api/events |
| `GET /api/v1/field-app/timer` | The field app's GET /api/timer |
| `POST /api/v1/field-app/timer` | The field app's POST /api/timer |
| `GET /api/v1/field-app/plan/{mode}` | The field app's GET /api/plan/{mode} |
| `GET /api/v1/field-app/preflight/{mode}` | The field app's GET /api/preflight/{mode} |
| `GET /api/v1/field-app/health` | The field app's GET /api/health |
| `GET /api/v1/field-app/network` | The field app's GET /api/network |
| `POST /api/v1/field-app/mode` | The field app's POST /api/mode |
| `POST /api/v1/field-app/cancel` | The field app's POST /api/cancel |
| `POST /api/v1/field-app/confirm` | The field app's POST /api/confirm |
| `POST /api/v1/field-app/dismiss` | The field app's POST /api/dismiss |
| `POST /api/v1/field-app/undo` | The field app's POST /api/undo |
| `POST /api/v1/field-app/fix/{mode}/{fix}` | The field app's POST /api/fix/{mode}/{fix} |
| `POST /api/v1/field-app/health/reset` | The field app's POST /api/health/reset |
| `POST /api/v1/field-app/switch/identify` | The field app's POST /api/switch/identify |
| `GET /api/v1/field-app/radio` | The field app's GET /api/radio |
| `POST /api/v1/field-app/radio/robot/check` | The field app's POST /api/radio/robot/check |
| `POST /api/v1/field-app/radio/robot/program` | The field app's POST /api/radio/robot/program |
| `POST /api/v1/field-app/radio/galaxia` | The field app's POST /api/radio/galaxia |
| `POST /api/v1/field-app/radio/field` | The field app's POST /api/radio/field |
| `GET /api/v1/field-app/automation` | The field app's GET /api/automation |
| `POST /api/v1/field-app/automation/preview` | The field app's POST /api/automation/preview |
| `POST /api/v1/field-app/automation/add` | The field app's POST /api/automation/add |
| `POST /api/v1/field-app/automation/remove` | The field app's POST /api/automation/remove |
| `PUT /api/v1/field-app/network/port/{port}` | The field app's PUT /api/network/port/{port} |
| `PUT /api/v1/field-app/network/device/{mac}` | The field app's PUT /api/network/device/{mac} |
| `POST /api/v1/field-app/network/apply` | The field app's POST /api/network/apply |
| `POST /api/v1/field-app/network/confirm` | The field app's POST /api/network/confirm |
| `GET /api/v1/field-app/internet/steps` | The field app's GET /api/internet/steps |
| `POST /api/v1/field-app/internet` | The field app's POST /api/internet |
| `POST /api/v1/field-app/internet/check` | The field app's POST /api/internet/check |
| `POST /api/v1/field-app/internet/fix/{fix}` | The field app's POST /api/internet/fix/{fix} |
