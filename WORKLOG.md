# Galaxia FMS work log

A running record of the work on Galaxia FMS: what was done, why, what was checked, and what is left. Newest
entries are at the bottom. Times are Israel time, from the development laptop.

- The plan and its decisions: [docs/PLAN.md](docs/PLAN.md)
- How a match runs in code: [docs/architecture.md](docs/architecture.md)
- Writing a game: [docs/game-definition.md](docs/game-definition.md)
- Per-milestone reports: [docs/milestones/](docs/milestones/)

## Before this log started (2026-11-12 to 2026-11-13)

A summary of the work done before David asked for a log.

**Setup**
- Installed Go 1.27.4 with winget into `C:\Program Files\Go`.
- Windows Smart App Control blocks `gofmt.exe` and sometimes freshly built test binaries. Formatting uses
  `go run cmd/gofmt` instead. The setting itself was left alone.
- GitHub Actions cannot run: GitHub reports the account is locked for a billing issue. Only David can clear it,
  from github.com → Settings → Billing and plans. Until then all testing is local.

**Decisions (D1-D10 in docs/PLAN.md)**
- Work on `main` of the fork, renamed to `DavidMasin/galaxia-fms`. The previous fork content is kept on the branch
  `legacy/community-2026`. Only the radio configuration change was carried over from it.
- The game definition schema and the device protocol in the plan were approved as drafted.
- Expressions use `expr-lang/expr`.
- Both alliance formats: the official 2 x 3 with brackets, and 1-4 alliances of 1-4 robots without brackets.
- A dedicated Lighting page for LEDs (David: "very important").

**Milestone 1 (on main):** fork reset and rename, notice file, line endings, modernised CI workflow, the
"radio only" network setting.

**Milestone 2 (on main):** the game engine (`gamedef`, `rules`, `scoring`), the three example games with worked
examples, the `galaxia-fms game validate|test|score|schema` commands, the game definition reference.

**Milestone 3, first part (on main):** the event bus, the game registry with hot reload, and the browser game
editor with a test-match sandbox (Setup → Games).

**Milestone 3, second part (local branch `wip/m3b-core`, not merged yet)**
- The arena runs matches from the selected game: phases, cues, sounds, triggers, game data to robots.
- Live scoring through audited changes with undo; results stored with a copy of the game they were played with.
- Scoring and referee panels generated from the game; match review editor with the audit log.
- Every display renders from the game.
- Rankings and The Blue Alliance breakdown follow the game.
- The hard-coded `game` and `led` packages are deleted.
- All Go tests pass. A browser check was half done: starting a match, scoring, undo, the audience overlay and the
  referee panel worked. Seen but not yet investigated: the "Autonomous winner" buttons on the scoring panel did not
  show a selection during teleop.

---

## 2026-11-13 17:13 - Work log started; devices move ahead of the API

**Asked:** David chose to build the device framework next, before the API milestone, and asked for everything to
be documented in a log file in the FMS folder.

**Decided**
- This file, `WORKLOG.md` in the repository root, is that log. It is committed with the code, so it is also
  backed up on GitHub.
- Milestone order is now: finish milestone 3, then devices (milestone 5) and firmware (milestone 6), then the API
  (milestone 4), then the rest.
- Running three- and four-alliance games on the field (the planned "milestone 3c", generic alliances and
  stations) moves to after the device work. Reason: it is a large change to the match record, schedule generator
  and network code, and electronics matter more for the tent field. The device framework is written against
  alliance ids and robot positions, so it will not need changing when that work lands.

**Next:** finish the milestone 3 browser check, starting with the autonomous winner display.

## 2026-11-13 17:17 - Milestone 3 browser check, part 2

**Found:** David is running the FMS himself (galaxia-fms.exe on port 8080, using the repository's event.db). To test
without disturbing it, a second copy has to run on the same laptop.

**Done:** three startup options, so a second copy can run alongside:
- `-port` sets the web port (default 8080).
- `-db` sets the event database file (default `./event.db`).
- `-server-ip` sets the address the driver station listeners bind to (default 10.0.100.5). This brings back the
  `-serverIP` option from David's old fork under the new naming.

Failing to serve the web interface is now fatal instead of leaving a running field that nobody can operate.
The test copy runs with `-port 8090 -server-ip 127.0.0.2` and a scratch database outside the repository.

**Checked in the browser (rebuilt-style game, test match, all stations bypassed):**
- Scoring panel, red near side: 3 fuel scored in autonomous. When teleop began, the game's rule set
  "Autonomous winner = Red". It appears in the panel's change list, and the Red button is shown selected.
  The earlier suspicion that this display was broken was wrong: the first check read the wrong attribute.
- Referee panel: a major foul called against red appears in the foul list, with the rule choices filtered to
  major-foul rules. Blue's score rose by 15, and Match Play's breakdown shows Fouls 15 for blue.
- Commit & Post on the test match: the audience final-score screen showed the game's breakdown rows (Auto fuel,
  Auto tower, Teleop fuel, Endgame tower, Fouls, Total) with red 3, blue 15 and WINNER on blue. Measured at
  1920x1080, the centre logo sits between the two scores and clears the rows.
- Practice match: created six teams and a practice schedule, played P1 with 4 fuel and a level 3 climb, aborted
  and committed it. It was stored with 5 changes, a copy of its game, and red winning 34-0.
- Match Review → Edit on P1: the audit log listed all 5 changes, with team numbers. Undoing the climb dropped red
  to 4. Setting blue's Shift 1 fuel to 50 and saving made blue the winner, 50-4. Both corrections are in the log
  with source "admin: Match review" and phase "post".
- Switched the active game to ball-count in Settings. Match Play picked up the new game straight away, the
  scoring panels became "red" and "blue", and P1's review page still showed its own game.

## 2026-11-13 17:25 - Milestone 3 finished

**Fixed while checking**
- The four logo images on the displays and in printed reports were the 2026 game's artwork. They are replaced by
  a neutral Galaxia logo with the same sizes, drawn by `tools/brand/make_logos.py` (Pillow, Segoe UI), so they
  can be regenerated.
- The audit log called an undo record "Undo" in its state column, next to a "Redo" button. It now says
  "Reverses #N".

**Checked:** `go test ./...` passes in every package; `game test` passes all 29 examples.

**Written:** [docs/milestones/03-generated-panels-and-displays.md](docs/milestones/03-generated-panels-and-displays.md),
the README (status, startup options).

**Next:** merge `wip/m3b-core` into `main` and push, then start the device framework.

## 2026-11-13 17:30 - Milestone 3 merged; device framework started

**Done:** `wip/m3b-core` fast-forwarded into `main` and pushed (`959314d`). The local branch was deleted after
the merge.

**Written:** [docs/devices.md](docs/devices.md), the device reference and the specification for milestones 5 and
6. It follows the protocol approved in the plan, with two additions:
- LED strip commands may carry segments, each with its own pattern, so one strip can show several things.
- The PLC appears as a read-only device. Its station stops, field stop and "FTA ready" switch stay wired into the
  arena code exactly as in Cheesy Arena, because they are the primary safety path and are already proven. Only
  new devices go through bindings.

**Decided**
- Field actions from devices (start, abort, stops, commit) are queued and run on the arena's own loop, not on the
  network threads, so a button press can never race the match clock.
- Device tokens are stored as SHA-256 hashes. They are long random strings, so a slow password hash adds nothing.
- An unknown device that connects is held as "pending" and may only announce itself. Approving it pins the token
  it presented. A device can also be created first on the Devices page, with a generated token.

**Started, in parallel**
- The device framework core: registry, embedded MQTT broker, virtual devices, bindings, safety watchdog, and the
  arena integration.
- The firmware SDKs (Arduino/PlatformIO for ESP32, MicroPython for Pico W, Python for Raspberry Pi), nine example
  sketches with wiring, and the "add your first sensor" tutorial. These go in `sdk/`, `examples/` and
  `docs/tutorial-first-sensor.md`.

**Next, after the core lands:** the Lighting engine and page, the Devices and Bindings pages, the virtual device
page, and the WebSocket, HTTP and serial transports.

## 2026-11-13 18:18 - Countdown audio made (milestone 9 work, done early)

**Why now:** the device work is running in the background and the audio does not touch any of the same files.

**Done**
- Installed Piper 1.8.0 (offline text-to-speech) in an isolated Python environment outside the repository, and
  downloaded the `en_US-ljspeech-high` voice. Its model card says the dataset is public domain and the model was
  trained from scratch, so audio made with it can ship in the repository. Piper itself (GPL) is not shipped.
- Wrote `tools/audio/make_countdown_audio.py`. It speaks "Drivers, behind the lines", "Three!", "Two!", "One!"
  and "Go!", puts the voice in a light room reverb, and synthesises a hit under each number (heavier towards
  "Go!"), a shockwave on "Go!", and a 3-second riser that ends on "Go!".
- Output: `static/audio/countdown/` (intro, 3, 2, 1, go, riser), plus `countdown.json` describing when each one
  is played relative to its beat, and a README with the sources.

**Checked:** every beat file starts within 0.2 ms of its first sample, peaks at -1 dBFS, and contains no invalid
samples. The riser is exactly 3.00 s. Waveform plots look as intended.

**Not checked:** how it sounds. I cannot listen; David should, once the countdown plays in milestone 9. All the
files can be replaced with recordings.

## 2026-11-13 18:26 - Countdown animation built (milestone 9 work, done early)

**Done:** the match-start countdown as a standalone module, so the displays can use it once the server side
exists. It touches none of the files the device work was changing.
- `static/js/countdown.js` and `static/css/countdown.css`. The sequence is "DRIVERS BEHIND THE LINES", then 3, 2
  and 1 slamming in with trailing copies for motion blur and a glow. A ring empties clockwise through each beat.
  The two alliance colours close in from the sides on every beat and meet on "GO!", with a camera pulse on each
  beat. On "GO!" there is a white flash, three shockwaves and a 260-particle burst, then "GO!" shrinks into the
  match timer.
- Every frame is computed from the shared clock ("milliseconds until GO"), never from a frame count. Displays
  therefore agree on the beat, and a dropped frame catches up instead of drifting.
- Sounds are scheduled on the Web Audio clock, mapped with the audio hardware's own timestamp. A per-display audio
  latency offset is supported, and a sound more than 0.25 s late is skipped rather than played out of time.
- There is a transparent version for OBS, and a light renderer (no particles, no blur copies). The light
  renderer switches on by itself if the first 30 frames run slow, or can be forced.
- An abort fades everything out in 0.2 s and stops the sound.
- `static/countdown_preview.html` plays it on its own with sound, colour, transparency, light-renderer and
  latency controls, and reports frame times.

**Checked**
- Frames captured in headless Chrome at 1920x1080 at eleven moments, and in the transparent version. Adjusted
  after looking at them: a stronger backdrop, thinner shockwaves, the ring now empties clockwise, and "GO!"
  reaches the timer earlier.
- Live run in headless Chrome at 1920x1080: average frame 16.9 ms (60 fps), 95th percentile 16.9 ms, 3 frames
  over 20 ms out of about 420 (at start-up). Script time per frame: 95th percentile 1.4 ms.

**Not checked:** the frame rate on the real field PC and TV with a GPU, and the sound. The in-app browser pane
cannot measure it while the app window is in the background. Open
`http://<fms>:8080/static/countdown_preview.html` on the display hardware to see the numbers.

## 2026-11-13 18:30 - Device framework core landed; pages and transports started

**Landed:** the core, in four commits (`ecfd7a8` … `decdb44`), pushed with the countdown.
- The new `device` package: manifests, the device registry (pending, approved, blocked), tokens, and the
  embedded MQTT broker (mochi-mqtt v2.7.9) with per-device logins and topic permissions.
- Virtual devices, the PLC shown as a read-only device, input and output bindings, and the safety watchdog.
- Device stops merged with the PLC stops, and device start conditions.
- New tables for devices, field profiles and binding sets; new settings for the broker ports.

**Checked by me:** formatting is clean, `go vet` is clean, and `go test ./...` passes in all 14 packages
(the `device` package is about 7,500 lines with its tests). No game- or device-specific names appear in the device
package code.

**Worth knowing from the core's report**
- A counter's first total only sets a starting point. Devices send their total once after announcing themselves,
  so nothing is double-counted after a restart of either side.
- Approving, blocking or re-tokening a connected device deliberately drops its connection, so it reconnects with
  its new rights. That reconnection does not count as a safety fault.
- The broker library has known session-takeover bugs. A test reconnects the same device 40 times in a row
  without hanging.
- The FMS now starts its MQTT broker on ports 1883 and 8083. A second test copy on the same laptop must use other
  ports, set in its own settings.

**Added by me:** exact LED pattern definitions in [docs/devices.md](docs/devices.md) ("Pattern definitions"), and
`static/js/led_patterns.js`, which draws them in the browser. 14 checks of it pass. The SDK work was told about
the definitions and the other details the core settled, so physical strips, previews and virtual devices match.

**Started, in parallel**, each on separate files:
- the Lighting engine and page;
- the Devices, Bindings and virtual device pages, plus a `galaxia-fms device sim` command and the commit and
  next-match device actions;
- the WebSocket, HTTP and USB serial transports.

Each page got its own route file and its menu entry beforehand, so the three cannot overwrite each other.

## 2026-11-13 18:55 - Firmware SDKs landed (milestone 6); API started (milestone 4)

**Landed, commit `85549ef`: SDKs, examples and tutorial**
- `sdk/arduino`: ESP32 over Wi-Fi or Ethernet, built on arduino-mqtt 2.5.3, ArduinoJson 7.4.3 and Adafruit
  NeoPixel 1.15.5 (versions checked against the PlatformIO registry).
- `sdk/micropython`: Pico W and Pico 2 W, on mqtt_as 0.8.5 and MicroPython 1.29.
- `sdk/python`: the `galaxia-device` package, on paho-mqtt 2.2.
- Nine examples with wiring diagrams, parts lists and the binding to make: beam-break counter, arcade button,
  limit switch, stack light, LED strip, E-stop box, match timer, load cell, RFID reader.
- `docs/tutorial-first-sensor.md`.

What the SDK work reported checking:
- Python SDK: 85 tests; MicroPython: 15 tests under CPython with hardware stand-ins.
- Arduino library: 151 native checks.
- LED drawing matches `static/js/led_patterns.js` on all 87 shared reference cases.
- All 12 sketches build for esp32dev with strict warnings.

I checked that the folders contain only sources (no build output, 94 files, under 700 KB).

The new SDK and example code is MIT licensed, so teams can reuse it in their own robots and fixtures. The FMS
itself stays under Team 254's licence.

**Not verified:** nothing has run on a real ESP32 or Pico yet, or against the FMS's own broker. That is the first
thing to try with hardware.

**Protocol gaps the SDK work had to decide on**, to settle in the spec:
- whether the `seq` counter is per device or per channel;
- which clock `ts` is in;
- the unit of `up` (taken as seconds);
- what happens when several commands carry future `at` times.

**Started milestone 4, the API (on my own files, while the device pages are being built)**
- Read API under `/api/v1`: time, health, the active game, the current match (with clock and live score),
  matches with results, one match with its full audit log, rankings with the game's columns, teams, alliances.
- Team Wi-Fi keys and FTA notes are deliberately left out of the public teams list.
- The event stream: `/api/v1/events` to poll, `/api/v1/events/stream` for Server-Sent Events (resumes after a
  reconnect), and `/api/v1/events/ws`. A `stream.gap` notice says when events were lost, so a client knows to
  reload rather than silently miss something.
- `docs/openapi.yaml` (OpenAPI 3.1) describes every v1 route. A test fails if a route is undescribed or the
  description lists one that does not exist.
- 9 new tests pass. Not committed yet: they hook into the same route registration as the device pages, which are
  still being written.

## 2026-11-13 19:00 - Exports, win probability and The Blue Alliance check (milestones 4 and 10, early)

Done on files no other job is touching, while the device pages are being built.

**Exports** (`web/api_exports.go`, not committed yet; same reason as the rest of the API):
`/api/v1/exports/{matches,scores,rankings,audit}.{csv,json}`, optionally filtered by `?type=`.
- Game-specific columns come from the game each match was played with. In `scores.csv` they are named
  `breakdown.<row>`, `points.<element>` and `rp.<id>`.
- The audit export lists every score change: time, phase, the phase it was credited to, source, and the
  confidence a device reported.
- Its test found a wrong expectation in the test itself, not in the code: blue's 20 tower points beat red's
  12 fuel.

**Win probability** (`predict`, commit `5a33db9`; not shown on any screen yet)
- Before a match: Statbotics' own formula for two alliances. For three or four alliances, the chance of
  having the highest of independent normal scores, computed numerically. The two-alliance case of that
  calculation is checked against the exact formula.
- During a match: score so far plus the share of each alliance's rating still to come, with a spread that
  shrinks as time runs out.
- Ratings come from a Statbotics-compatible URL and are cached in a file, so predictions work offline after one
  fetch. Both shapes Statbotics has used for its rating field are accepted; it changed in June 2026.
- 6 tests, including fetching from a fake server, then working offline from the cache.

**The Blue Alliance check** (commit `1fba4a5`)
- The Blue Alliance rejects a whole publish for a single breakdown key it does not know. Before publishing, each
  game's mapping is now checked against the official keys for its year, kept as data in `partner/tbakeys/`
  (2026's 38 keys come from upstream).
- Unknown keys, a missing year, more than two alliances, or a mapping that fails to evaluate block the publish
  with a message saying exactly why. Keys left unmapped are a warning.
- Result for the examples:
  - `rebuilt-style` passes with one warning (some official keys unmapped);
  - `ball-count` publishes scores without a breakdown;
  - `orbital-rush` (three alliances) cannot be published.

## 2026-11-13 19:15 - USB, WebSocket and HTTP devices; connection reports; team QR codes

**Transports** (milestone 5, commit `5d13d8c`). Devices can now also connect three other ways besides MQTT:
- **WebSocket** at `/api/v1/devices/ws`.
- **HTTP** with long polling under `/api/v1/devices/{id}/...`.
- **USB serial**, with ports chosen on the new page `/setup/devices/serial`.

How they behave:
- All three authenticate, take over and go offline the same way MQTT does.
- Approving, blocking or deleting a device takes effect on an open connection.
- A serial port that is unplugged is retried every second, so plugging the board back in reconnects it.
- The serial library is `go.bug.st/serial` v1.8.0 (BSD-3).

Tests and documentation:
- Serial is tested with in-memory port pairs; no real board was tried yet.
- The rules each transport added are now in `docs/devices.md`; the threading is in `docs/architecture.md`.

**Connection reports** (milestone 8, early; committed with the API in `d5557de`). Package `diag` turns a team's
match log into a report:
- whether and when the robot lost its connection;
- battery low points (brownout risk below 7 V) and when they happened;
- estimated packet loss, from 50 packets a second;
- round-trip times and radio signal-to-noise;
- a verdict of good, watch or poor, with findings in plain sentences.

Where it shows:
- On each match log page, above the charts.
- At `/api/v1/diagnostics/connection/{match}/{station}` (in `docs/openapi.yaml`).
- `/reports/connection/team/{team}` always leads to the team's latest match.
- 3 tests for the analysis; 2 for the routes.

**Team QR codes on the field monitor.** With `?qr=true` (a new display option, also on the Displays page and
in the Displays menu), each team box shows a QR code in its corner. Scanning it opens the team's latest
connection report. The address is per team, so the code stays valid as matches go by. Checked in the browser
with four teams loaded; the team numbers stay readable.

**Offline first:**
- Chart.js 4.6.1, used by the match log page, is now served from `static/js/lib` instead of a CDN, so the page
  works on a field network without internet.
- qrcode-generator 2.0.4 is vendored the same way.
- Both are MIT licensed.

## 2026-11-13 19:16 - Device pages: Devices, Bindings, Virtual devices, and `device sim`

Built by a helper agent; reviewed and committed by me. The five-minute flow from the plan now works end to end
in a browser: a virtual counter appears as pending, Approve, a binding saved in a few clicks, and a +1 in
autonomous makes the score 2 on Match Play.

The pages:
- **Setup → Devices**:
  - devices waiting for approval come first, with a big Approve button;
  - every device's connection, health, live inputs, outputs as they show now, faults and its last refusal;
  - Add device shows the token once, with a snippet for each SDK;
  - outputs can be tested by hand unless a binding or the Lighting page drives them.
- **Setup → Bindings**: cards that read as sentences, or YAML. The FMS checks the set about 300 ms after each
  change, and a set with errors cannot be saved.
- **Virtual devices**: seven templates, clickable inputs, live outputs.
- **`galaxia-fms device sim`**: a device from a terminal, over MQTT.
- **Match Play**: a "Device faults" panel with a clear button. The `commit` and `next_match` field actions now
  work; `next_match` is refused while a played match waits to be committed.

My review:
- Removed a game element name from a comment in `setup_bindings.js`. The rule is that no game is named in
  browser code.
- Linked the USB serial page from the Devices page.
- The agent reported that the SDKs draw pulse and chase differently from the browser. I checked all three SDKs
  against `led_patterns.js` and the spec: they match, and the note came from an older copy.

**Settings → Field Devices** (new): the two MQTT broker ports can now be set on the Settings page instead of only
in the database.
- 0 turns a listener off.
- Both ports are checked before anything changes.
- A form without the fields keeps the ports as they are. Without this, an old form or script would save 0 and
  turn the broker off.
- 1 new test.

Checks:
- `go build ./...`, vet and `go test -count=1 ./...` pass in all 18 packages.
- Each of the three commits was built, vetted and tested on its own, from an export of the index.
- The OpenAPI consistency test was checked by renaming one route in the spec. It failed both ways: the route
  missing from the spec, and the spec entry with no route. Restoring the spec made it pass again.

## 2026-11-13 19:26 - The Lighting page (milestone 5): LEDs configured from the browser

The place to configure LEDs that David asked for is done: **Setup → Lighting**. It was built by a helper agent;
I reviewed it, closed the two gaps it left, and checked it in a browser.

What it does:
- **Fixtures**: any LED strip, light, relay or dimmer output of an approved device. Each has an optional
  alliance, a brightness limit, a reversed direction, and segments you make by dragging along a picture of the
  strip.
- **Scenes**: a grid of field moments (E-stop, device fault, each cue and phase of the game, score posted, match
  over, field reset, volunteers, teams ready, awards, idle) by fixture and segment.
  - Each cell is a look: off, solid, blink, pulse, chase, rainbow or progress.
  - Colours can be fixed, the LEDs' alliance, or the winner.
  - A look can have a condition, an expression on the live match.
  - An empty cell falls through to the next moment down, shown faded.
- **Live** shows what every fixture shows now. **Preview** shows any moment without touching the field. **Test
  on the field** shows a moment on the real hardware for 10 seconds. **Identify** blinks one fixture.
- A new fixture starts with useful scenes:
  - the alliance colour during the match;
  - green on field reset and purple for volunteers;
  - red blinking on E-stop and orange blinking on a fault;
  - white at idle.
- Export and import as YAML, per field profile.

The engine (package `lighting`) runs on the arena's output tick at 20 Hz and sends only what changed. It does
not take channels that bindings drive, and bindings cannot take its channels.

Browser check on a second copy (port 8090, scratch database):
- I made a virtual 30-LED strip and a stack light and approved both.
- I added the strip as a fixture with a red and a blue segment, made by dragging.
- I set a cell to pulse in the winner's colour. A misspelt condition was refused with its error shown in the
  cell editor.
- I played a whole test match. "Now" followed it: teams ready (after bypassing every station), autonomous,
  teleop, the endgame cue for 2 s, teleop, match over, then score posted for 10 s after committing, then idle.
- During autonomous the virtual strip itself received two segments in the game's alliance colours, so the
  engine drives the device, not only the page.
- Test on the field turned the strip red and blinking for 10 seconds.
- At tablet width the page still works.

What I changed in review:
- **Choosing the active field profile** (a gap: nothing in the UI could). Settings → Field Devices now has a
  Field Profile box: type an existing name to switch to it, or a new name to make a new, empty profile. 1 new
  test. In the browser check, I used it to make and switch to a "tent" profile.
- **Deleting a field profile** now deletes its lighting too, instead of leaving it orphaned. Test extended.
- **A clearer error.** A condition using `own` or `opp` on LEDs without an alliance now says to give the fixture
  or segment an alliance first, instead of only "unknown name". Tested.
- Removed a game-style id from a code comment.
- The test copy's device broker had taken ports 1883 and 8083, which would have blocked David's own FMS. I moved
  it to 18840/18841 with the new Settings fields. The broker moved without a restart, and 1883 and 8083 are free.

Known limits, written in `docs/devices.md`:
- Theme colours are not offered yet; they come with milestone 9.
- With `reverse` set, chase and rainbow still run in the device's own direction.
- The countdown moments arrive with the countdown.

## 2026-11-13 19:35 - Milestones 5 and 6 finished: acceptance checks, reports, SDK CI job

**The third acceptance check of milestone 5, in a browser.** I made a virtual E-stop box, approved it and bound it
to station R1, then started a match. Switching its heartbeat off during autonomous:
- E-stopped R1;
- made Match Play list "no heartbeat for 1.0 seconds" within 2.5 s;
- turned the lighting to its E-stop scene.

With the heartbeat back on, "Clear device faults" cleared it. All three of the plan's checks for milestone 5 have
now passed in a browser.

**Protocol details settled in `docs/devices.md`:**
- `seq` is one counter per device, across all its input channels.
- `ts` is in field-clock milliseconds and is informational.
- `up` is in seconds.
- Several future `at` times queue in order, and a new command replaces those due at or after it.

This is what the FMS and the SDKs already do. The one difference between the SDKs, 32 queued commands in Python
against 8 elsewhere, is documented.

**CI** gains a job for the SDKs:
- the Python, MicroPython and Arduino test suites;
- a strict ESP32 build of every example;
- the action versions checked against GitHub: setup-python v7, cache v6, ArduinoJson tag v7.4.3.

It cannot run until the account's billing lock is cleared. Locally, all three suites pass again: 85, 15 and 151
checks.

**Reports:** [docs/milestones/05-devices.md](docs/milestones/05-devices.md) and
[docs/milestones/06-sdks.md](docs/milestones/06-sdks.md). The README now describes the device features.

**Next:** milestone 4's remaining pieces (users and roles, API tokens, webhooks), then the countdown on the field
(milestone 9).

## 2026-11-21 21:29 - Users, roles, API tokens and webhooks (milestone 4)

Work resumed after a week. David stopped the session mid-task on 2026-11-13; that also stopped the helper agent
that was building webhooks, and a stopped agent cannot be resumed. I finished its work myself, starting from the
files it left. No new agent was started.

**Logins, roles and API tokens** (mine)
- Logins stay **off** until the settings have an admin password or a user exists. Until then every page is open,
  as before.
- **Setup → Users and API Tokens** (new page) adds users with a role, changes roles and passwords, and makes and
  revokes API tokens.
- Four roles:
  - admin: everything;
  - scorer: scoring panels and match review edits;
  - referee: the referee panel;
  - read-only: every API read.
- Displays, rankings, reports, match logs and the match review list stay open, so a TV or a team's phone that
  scans a QR code needs no login.
- **Passwords** are stored as salted PBKDF2-HMAC-SHA256 hashes, 600,000 rounds. **API tokens** are stored only as
  a SHA-256 hash, and the token is shown once.
- **The API** now needs a login or a token while logins are on, and answers 401 or 403 in JSON instead of
  redirecting to the login page. The clock, health, the description and a new "who am I" route
  (`/api/v1/auth`) stay open.
- **Lockout guards.** The FMS refuses to make a first user that is not an admin, to demote or delete the last
  admin, or to clear the admin password while no user is an admin.
- The login cookie is now `HttpOnly` and `SameSite=Lax`, the login page only redirects to this server, and there
  is a Log out link. The navigation bar shows who is logged in.
- One deviation from the plan: committing a match stays with the admin on Match Play. The plan listed "commit"
  under scorer; splitting Match Play by role is a bigger change than this milestone needed.

**Webhooks**
- Kept from the agent after reading it: package `webhook` (the dispatcher with its outbox in the database), its
  storage, the arena wiring, the API handlers and 15 tests.
- Written by me: the Webhooks page and the delivery log page, their script and styles, handler tests, the
  description in `docs/openapi.yaml`, and `docs/webhooks.md`.
- Each delivery is a signed POST: `X-Galaxia-Signature` is an HMAC-SHA256 of the timestamp, a full stop and the
  body. Failures are retried with growing waits for 24 hours, about 33 attempts, then kept in the log with a
  Resend button.
- Two fixes in what the agent left:
  - A test of the backoff overflowed its own arithmetic and failed. The code was right; the test now caps the
    doubling as the code does.
  - The test's "computed independently in Python" signature really matches: I recomputed it in Python and in
    Node.
- One mistake of my own, caught by reading the code against my text: I had written that a disabled webhook still
  queues events. It does not; only deliveries already waiting are held. Page, script and guide corrected.

**The API description is now enforced two ways**
- Every `/api/v1` route the server registers, wherever it is registered, must be in `docs/openapi.yaml`, and the
  reverse. The router now records its routes for this. This found four device routes missing from the
  description; they are described now.
- A new test sends about 60 real requests and validates each answer against the schema given for its status.
  I checked that it can fail: with a required field added to one schema and a type changed in another, it
  reported both. `/api/v1/openapi.json` serves the description as JSON.

**A flaky test fixed.** `TestAllianceStationDisplayWebsocket` assumed the clock message is among the first three
after a match starts. It failed about one run in six, and on every cold start during this work. It now waits for
the message it needs. Six cold starts in a row pass.

**Checks**
- Formatting and vet are clean. `go test -count=1 ./...` passes in all 19 packages; the signed-delivery test
  passed 8 runs in a row.
- In a browser, on the test copy (port 8090, scratch database):
  - Making the first admin turned logins on and logged me in as that user.
  - A scorer was sent to the login page, came back to the scoring panel, and got "Not allowed" on Settings.
  - A read-only token read the API (200), was refused changes (403), and without it the API said 401.
  - A token name containing HTML was shown as text.
  - Two webhooks, one to a Python receiver and one to a Node receiver, both running the code printed in
    `docs/webhooks.md`. Both verified the signatures of a test event and of a match (started, three phase
    changes, aborted), and both refused a forged and an unsigned delivery with 401.
  - With the Python receiver stopped, the log showed "Retrying, no answer" with a countdown. After restarting it,
    Resend delivered on the third attempt, and the details listed all three.
- The scratch database had been reset during the week, so the test copy briefly took broker ports 1883 and 8083
  again. I moved it to 18840/18841 at once. David's FMS was not running at the time.

**Not done in milestone 4 at that point:** the on-disk event journal. It is in the next entry.

## 2026-11-21 21:42 - The event journal; milestone 4 finished

Commits `8ed3390` (the webhook dispatcher) and `52bd768` (logins, pages, checked API description) are pushed.

**The journal** (the last piece of milestone 4)
- Every event is appended to a file as one JSON object per line: one file per day, in a `journal` folder beside
  the database, named by the FMS computer's own date.
- It starts when the arena starts running, first writing what the bus still remembers, so the whole run is there.
  Events reach the file within a second. 30 days are kept.
- If it ever falls behind, it reads the missed events back from the bus's memory. Anything the bus has also
  forgotten is marked with a `journal.gap` line instead of silently missing.
- A new event, `system.started`, is published once per run. Sequence numbers begin again with each run, and this
  is how a reader of the journal, the event stream or a webhook can tell.
- `GET /api/v1/journal` lists the days and `GET /api/v1/journal/{day}` downloads one.
- The repo's `.gitignore` now ignores `/journal`, since David's own copy will write there.

**The API description, tightened again**
- Every operation that needs a login or token now lists its 401 answer, and the admin ones their 403. A small
  script added them (63 lines); running it twice changes nothing.
- The conformance test now sends about 80 requests, including each read route without a token.
- My first version of that check opened the live event stream with a valid token and hung, because a stream never
  ends. I stopped the run and left the two streams out of that one check.

**Checks**
- Journal tests, 3 runs in a row:
  - a file per day;
  - catching up after starting late;
  - the gap line;
  - pruning (only journal files are deleted);
  - a folder that cannot be created;
  - refusing anything that is not a date as a file name.
- A journal test first failed for a good reason: only the callers prevented writing an event twice. The write
  itself now refuses a repeat.
- `go test ./...` passes in all 19 packages; formatting and vet are clean.
- On the test copy: after a restart, today's file held the run's three events, ending with `system.started`, and
  downloaded through the API. The folder was beside the scratch database, not in the repo.

**Report:** [docs/milestones/04-events-api.md](docs/milestones/04-events-api.md), with what the API does not do
yet stated plainly (it reads, and manages games and webhooks; it does not run a match).

**Next:** milestone 9's countdown on the field, or milestone 7's practice modes.

## 2026-11-21 21:45 - Correction: CI has been running since 13 November

**What I got wrong.** Several entries and reports above say GitHub Actions cannot run because of a billing lock on
the account. That was true until 2026-11-13 at 17:30 Israel time, when David cleared the lock. I never checked
again, so the entry of 2026-11-13 19:35 and the reports for milestones 4 and 6 repeated it after it had stopped
being true. I found out today by listing the runs of this repository rather than assuming.

**What is actually true**
- The first successful run was for commit `a764ddb` on 2026-11-13. Every push since has passed.
- That includes the SDK job from its first run (commit `2674d16`): the Python, MicroPython and Arduino test
  suites and a strict ESP32 build of every example, on Linux. So milestone 6's check, "every example builds in
  CI", was met on 13 November.
- Today's commits `8ed3390` and `52bd768` passed: formatting, vet, build, every test and four cross-compiles.
  For `99b4b47`, build and tests have passed and the SDK job was still running when I wrote this.
- One trap: `gh run list` in this folder shows the upstream Cheesy Arena repository's runs unless it is told
  `--repo DavidMasin/galaxia-fms`.

**Corrected:** the reports for milestones 4 and 6. Milestones 1 and 2, which were right when written, have a dated
note. This log is left as it was written, with this entry beside it.

**New: a race detector job in CI.** The detector needs a C compiler, which this laptop lacks, so the threading of
the device framework, the lighting engine, the webhook dispatcher and the journal has only been reasoned about.
The Linux runner has one. The job runs `go test -race ./...` on its own, so the plain test job stays as fast as
it was. Its first result goes in the next entry.

## 2026-11-21 21:50 - The race detector's first run, and a brake on password guessing

**CI results.** The runs for `99b4b47` and `c897c54` finished: formatting, vet, build, every test, four
cross-compiles and the SDK job all passed on Linux. The new race detector job failed, which is what it was added
to find out.

**What the race detector found: 47 reports, 37 distinct pairs of places, in four packages.**
- **Clean:** everything built in milestones 4, 5 and 6 that runs on several goroutines: the device framework, the
  lighting engine, the webhook dispatcher, the event bus and its journal, and storage.
- **Not clean:** `field`, `web`, `websocket` and `network`, all inherited from Cheesy Arena. Two kinds:
  1. The arena's state has no single owner. Its loop and the web handlers, the driver station listeners and the
     field-action worker all read and write the match state, the stations and the display modes with no lock.
     Only the live score has one.
  2. Some upstream tests share variables with their own mock servers.
- Why it matters: these have not been seen to misbehave, which is why upstream runs this way. But they are
  undefined behaviour in Go, and the fields involved include the ones that enable and stop robots.
- The plan had an "arena command queue" in milestone 3 for exactly this. It was never built, and no report said
  so. That is a gap in my milestone 3 report.
- Written up in `docs/architecture.md` under "Known data races".

**CI is now honest about it rather than red.** The race job has two steps:
- required: every package except those four, so new packages are covered without being listed;
- reported but not required: the four inherited packages, until the arena has one owner.

**A brake on password guessing.** The login page had none, and the settings' admin password is compared
instantly. After ten failed logins from one address within a minute, that address now gets 429 until the minute
passes. A header claiming another address is not believed. Tested, including the wait ending and a successful
login wiping the slate.

**One race of my own, fixed before CI saw it:** a journal test moved a shared clock variable while the journal's
goroutine read it. The test's clock now has a lock.

**Next, my recommendation:** give the arena one owner (the command queue) before building more on top of it. It
touches every web handler that changes a match, so it is a milestone-sized change.

## 2026-11-21 21:57 - CI green with the reworked race job; the arena fix sized

**CI for `dca2f6e`: every job passed.** I read the race job's log rather than trust its green tick, because a
step that is allowed to fail shows as passed either way:
- the required step passed for all 15 packages with tests outside the four inherited ones;
- the reporting step still found the inherited races: 41 reports in 29 pairs this run, against 47 in 37 on the
  first. The count varies from run to run, as races do.

**How big the arena fix is.** Web handlers call 40 different arena methods from 85 places, and read arena fields
directly in a few hundred more (settings, the game, the current match). The contained way to give the arena one
owner is one arena lock, taken by each pass of the loop and by each of those entry points, rather than a queue.
The tests that poke arena fields while a test server runs would need the same lock.

**Milestone 3's report** now says the command queue was not built. It should have said so from the start.

**Stopped here.** The test copy and both receivers are stopped; nothing of mine is left listening.

## 2026-11-21 23:06 - The arena has one owner: every package is free of data races

David chose to fix the arena's data races before the countdown. Done with one arena lock, as sized in the last
entry. The race detector, run four times over, reports nothing in any package. Written up in
`docs/architecture.md` under "The arena's lock".

**The rule.** Whoever touches the arena's state holds `Arena.Lock`: each pass of the loop, each web handler, the
driver station listeners, the timers. Nothing waits on a browser, the network or a long computation while holding
it; code that must wait lets go with `Arena.Unlocked` and checks again afterwards.

**What was built, layer by layer.**
- `websocket`: a notifier's message is encoded when it is sent, by the sender, so listeners get bytes rather than
  pointers into the arena. A websocket can hold back its writes (`Hold`, `Release`) so that nothing is written to
  a slow browser under the lock. Closing a listener and sending to it can no longer collide.
- `plc`, `network`: the PLC, the access point and the switches each have a lock for their status; their network
  traffic happens outside it.
- `field`: the lock itself (`field/arena_lock.go`); the driver station listeners, the periodic tasks, delayed
  work, the game file watcher, the field-action worker and the audience display automation take it; the bus and
  the webhook dispatcher read copies that `Unlock` keeps current.
- `web`: the router runs every handler with the lock held. The request body is read first and the answer is sent
  after the lock is released. A websocket handler lets go when it takes the connection over, then locks per
  message. Streams (events, journal, database download) let go once they have what they need. Five routes are
  unlocked on purpose: the four device transport endpoints and the database restore, whose upload can be large.
- Waiting moved off the lock: The Blue Alliance, Nexus, password hashing and checking, schedule generation,
  writing a PDF out, database backups, asking Windows for its addresses.

**Faults found on the way.**
- Mine, in the uncommitted first half of this work: a debounced device input is committed by the device
  manager's timers, which the arena loop runs. The manager then called back into the arena, which would have
  tried to take the lock the loop already held and frozen the field. Device score changes are now queued by the
  manager and applied by the loop on its next pass (10 ms at most). Tested in both packages.
- Inherited: the SCC switch client wrote SSH output from two goroutines into one buffer; two driver station
  goroutines could overwrite each other's station; The Blue Alliance client's event name cache was written from
  several requests at once; the field testing page built a PLC message without the PLC's lock.
- Committing a match and loading the next one let go of the lock in the middle (backup, Nexus). A second commit
  or load in that gap is now refused with a message instead of running inside the first. `LoadMatch` asks Nexus
  before it changes anything, so the field is never half loaded while Nexus answers.

**Found and not fixed.** After restoring a database, the device manager and the lighting engine keep using the
old one: the restored event's devices, bindings and lighting are not loaded, and saving them fails, until the FMS
is restarted. This is from milestones 5 and 6, not from this work. It is in the limits in `architecture.md`.

**New in the log.** `Warning: the arena was held for N ms by GET /page` names whatever keeps the lock longer than
50 ms. The older "Arena loop iteration took a long time" now measures the loop's own work only.

**Tests.** New: the router wrapper (lock held during a handler, released on a panic, on streaming and on a
websocket upgrade; a body over 10 MB refused), the match flow guard, deferred device scoring, a debounced input
scored from the loop. The shared web test helpers take the lock; five tests that read the arena while their
server ran now take their turn.

**The race detector runs on this laptop now.** It needs a C toolchain, and Zig serves: `pip install ziglang` in a
virtual environment, then
`CGO_ENABLED=1 CC="<venv>/Scripts/python.exe -m ziglang cc" go test -race -ldflags '-extldflags "-lapi-ms-win-core-synch-l1-2-0 -Wl,--no-dynamicbase"' ./...`.
The first flag supplies `WaitOnAddress`; the second turns off address randomisation, which the detector's runtime
needs on Windows.

**Checked in a browser** on the test copy (port 8090, its own database, broker ports 18840 and 18841; nothing of
David's was running or touched):
- a full match with the ball-count game: bypassed all stations, started, scored from the red scoring panel in
  autonomous and teleop, undid one change, committed after the end. Final Score came up and the next match loaded;
- 78 page and API requests during a running match: all answered, most in under 10 ms, the clock kept running, and
  the log had no warning of either kind;
- a virtual counter and a debounced virtual plate bound to the score: both scored in a running match;
- the audience display followed the match (TELEOP 1:57, blue 6).

**CI.** The race job is one step again: `go test -race ./...`, required for every package.

**Commands run.** `go build`, `go vet` (three analyzers off as before), `go run cmd/gofmt -l .` (clean),
`go test ./...` (19 packages pass), `galaxia-fms game validate games`, `galaxia-fms game test games`, and the race
detector as above: once over everything, four times over the six packages changed, twice more over everything on
the final code.

## 2026-11-21 23:16 - CI for the arena lock: every job passed, the race job on all packages

Commit `58265d7`, run 44950045156. All seven jobs passed. I read the race job's log as well as its result: it ran
`go test -race ./...` on Linux, all 19 packages with tests passed, and the log has no data race report. This is
the first run in which the detector is required for `field`, `web`, `websocket` and `network`.

Proposed as a separate task, not started: making the device manager and the lighting engine follow a restored
database (see the previous entry, "Found and not fixed").

Nothing of mine is left running: the test copy is stopped and its ports are free.

**Next:** the countdown on the field (milestone 9), which David put after this.

## 2026-11-22 10:42 - The device manager and the lighting engine follow a restored database

Branch `claude/ecstatic-lalande-5168fa`, not pushed and not merged. This is the task proposed at the end of the
previous entry.

**What was wrong.** Restoring a backup (Setup → Settings) opens the uploaded file as a new `Arena.Database`. The
device manager and the lighting engine kept the database they were built with. After a restore the Devices,
Bindings and Lighting pages still showed the old event, and saving anything answered "database not open", until
the FMS was restarted.

**How it works now.** `LoadSettings`, which every restore ends with, settles the game and then gives both of
them the database: `Manager.Configure` with the database, the field profile and the game, and
`Engine.SetDatabase(db, game)`. With the database they already have, nothing changes. With another one they read
it before returning, so the pages show the restored event as soon as the restore has answered. No restart.

**Decisions.** They are written up in `docs/architecture.md` ("A restored database" under the arena's lock, "A
replaced database" under Devices) and for operators in `docs/devices.md` ("Restoring a backup").
- *Told, not asking.* The webhook dispatcher asks for the database each time it uses it. I did not copy that:
  the pages must show the restored event at once, the arena loop must not be what notices and reads a database,
  and the transports run without the arena's lock, where the shared copy of the pointer is not yet current.
- *No generation counter.* Everything in the manager and the engine that touches the database holds their
  `storeMu`, and so does the swap. Loading and saving a binding set did not hold it before; they do now.
- *Devices.* One the backup has is what the backup says, and keeps its connections, inputs, outputs and
  heartbeat. A connected one the backup does not have is pending again, with the token it connected with. One
  that is neither is forgotten. A device whose state or token changed is reported to the transports, which make
  it reconnect.
- *Counters.* The running total is that of whoever heard the device last, which is the manager for a connected
  device. Taking the backup's older total would have scored the difference a second time.
- *Stops and faults.* Nothing is reset. A stop level is carried over or read again from the channel's last
  value. A fault stays on its binding, or moves to the binding that reads the same channel if the backup has the
  stop under another id. A fault goes only when the backup binds that channel to no stop, and
  `device.fault_cleared` is published. A device that loses its approval in the restore faults every stop bound
  to it, as blocking does.
- *One step.* The manager gets the database, the profile and the game together and reads the binding set once.
  For this `LoadSettings` now configures the devices after the game is settled, not before, and `refreshGame`
  passes the database and the profile along with a new game. The arena no longer calls `SetGame` or `SetProfile`.
- *Errors.* A database the manager cannot read changes nothing in it, and the settings page says so.

**Two things I got wrong on the way and changed.**
- My first version passed only the profile with the database, and left the game to change in a second step. A
  restore that also selects another game would then have put the old game's bindings from the new database in
  force for a moment, and dropped latched faults. I found it while writing the docs, not from a test.
- For a database that cannot be read, I first kept the old database but took the new profile. A test I wrote for
  it showed that this drops a fault as well. Now nothing changes.

**Tests.** New, in four packages:
- `device`: reading from and writing to the new database with the old one closed; six kinds of connected and
  stored devices in one restore, with what the transports were told; counters, connected and offline; stops and
  faults in six cases, one of them a restore that changes the game; a database that cannot be read; and a swap
  back and forth while a device reports, the loop ticks and a page saves.
- `lighting`: the restored lighting in force without a tick, the old fixture cleared, saving to the new
  database; a database with no lighting; a swap while a page reads and reloads.
- `web`: `TestSetupSettingsRestoreDbDevicesBindingsAndLighting` uploads a backup through the real handler, then
  reads and saves through the three pages' own requests.
- `field`: `TestLoadSettingsWithAnotherDatabase` swaps in the database of an event with another game and another
  profile, and checks the devices, the bindings and the lighting the arena ends up with.

With the arena wired as it was before (the profile and the game, never the database), the `web` and `field`
tests both fail with the old symptoms: the old devices, and "database not open". I checked that on the final
code and put the wiring back; the diff was identical afterwards.

One of my new tests was wrong at first: it expected a note written by a background goroutine to be in the final
database, which depends on timing. It failed once in a full run. It now writes the note after the goroutines
have stopped.

**Commands run**, all on the final code:
- `go build`, `go vet -composites=false -hostport=false -structtag=false ./...`, `go run cmd/gofmt -l .` (no
  output), `go test ./...`: all 19 packages with tests pass.
- `go test -race ./...` with Zig as the C toolchain, as in `architecture.md`: 19 packages pass, no data race
  reported. I added the `field` test after that run, and ran the detector on `field` again: it passes, no race.
- The new tests of `device` and `lighting` 30 times over and the `web` one 10 times, before the last two changes.
- `galaxia-fms game validate games` (3 ok) and `galaxia-fms game test games` (29 pass).

Not done: nothing was pushed, so CI has not run on this. I did not try it in a browser; the web test goes
through the same handler and the same page requests.

**Found and not fixed.**
- `replaceDatabase` assigns the result of `OpenDatabase` straight to `Arena.Database`. If opening the restored
  file failed at that point, after the old file was removed, the arena would be left with no database. The file
  has been opened once already as a check, so this is unlikely.
- A restore is not refused while a match is running. It is now in the limits in `architecture.md`.
- A fault names the device its binding had when it latched. If a binding keeps its id and is moved to another
  device while faulted, the fault still names the old one. This is from milestone 5 and is the same after
  `SaveBindings`.

## 2026-11-22 11:03 - The countdown on the field (milestone 9, first part)

David answered "Yes, countdown". Built the server side of the countdown and joined it to the animation and sound
made on 2026-11-13. Report: [docs/milestones/09-countdown.md](docs/milestones/09-countdown.md).

**Decisions I made**
- The transitional `StartMatch` state became a real `Countdown` state. Pressing Start fixes the moment the match
  will start; the arena loop starts the match, and enables the robots, in the pass that reaches that moment. A
  match without a countdown passes through the state in one pass, as it always did.
- The loop shortens its sleep when the start is less than a period away, so the start is not up to 10 ms late.
- The bookkeeping that touches files (team logs) moved from Start to the start of the match, after the enable
  packet. The database write stays at Start, with the match's start time put back if the start is called off.
- A team's E-stop during the countdown calls the start off, as a field stop and Abort do.
- The event setting is `CountdownMode`: as the game says (the default, so existing events get the countdown),
  quick, or off. The test arena turns it off so that tests need not wait six seconds.
- Displays measure the server's clock over `GET /api/v1/time` (now answered without the arena's lock, and with
  microseconds), not over their WebSocket: display sockets only send.
- Devices learn the moment from `field/state` (`t0`, `beats`), not from a new topic.
- Lighting got three moments (`countdown`, `countdown_beat`, `countdown_go`) and starting looks for them.
- The API's state name `starting` is now `countdown`.

**Found by measuring, and fixed**
- The in-app browser draws about one frame a second while its pane is hidden, so it cannot time anything. I
  installed `puppeteer-core` in the scratchpad and drove headless Chrome 158 (with the graphics card) instead.
- "GO!" held a frame for about 0.22 s on every countdown: the browser drew the large glowing text afresh. The
  numerals are now drawn once into bitmaps and only moved, scaled and faded.
- The first countdown after a page load stalled for about 0.6 s in its first beat on first-time work. A display
  now plays one countdown invisibly when it loads.
- Switching the countdown's layers in held a frame for 0.2 to 0.45 s on the audience display. The layers now stay
  in place, faded out, and the two full-screen gradients are drawn at a twentieth of the size and stretched.

**Measured** (this laptop, headless Chrome at 1920×1080, real audience display of a test copy)
- The arena loop started the match a median 0.67 ms after its moment over 13 starts; worst 4.8 ms while two
  browser windows were drawing in software.
- In tests, a driver station on the same computer heard "enabled" 0.5 to 1.1 ms after the moment, never before.
- Second countdown with three displays open: 411 frames a window, 99% within 18.8 ms, longest 19.3 ms. Headless
  Chrome paces an empty page at 17.9 ms a frame, so this is the rate the browser allows, not 60 a second.
- Two windows' clocks agreed within 0.43 ms; their first frame after a beat differed by at most 13 ms.

**Checked in a browser** on the test copy (port 8090, its own database, broker ports 18840 and 18841; nothing of
David's was running or touched): countdowns to the start on the audience display and the alliance station
display, a start called off with Abort and started again, the API's `countdown` during it, the new section on
the settings page. Pictures of several moments looked as intended after the changes.

**Not checked:** the sound (I cannot listen; the start cue's sound and "GO!" play together with the example
games), a real screen at 60 frames a second, OBS, devices on hardware.

**Also changed:** CI runs the browser-code tests under Node. `sdk/python` and `sdk/micropython` give `t0` and
`beats` on the field state.

**Commands run.** `go build`, `go vet` (three analyzers off as before), `go run cmd/gofmt -l` on the packages
(clean), `go test ./...` (19 packages pass), `node --test` on the two browser test files (13 pass),
`pytest sdk/python` (85 pass) and `sdk/micropython/tests` (15 pass), `galaxia-fms game validate games`,
`galaxia-fms game test games`, and the race detector over every package.

Nothing of mine is left running: the test copy is stopped and its ports are free.

**Left of milestone 9:** OBS automation, camera recording, theming.

## 2026-11-22 11:13 - CI for the countdown: every job passed

Commits `8e274eb` (the countdown), `5926f70` (SDKs) and `de56f01` (browser tests in CI), run 45006017161. All
seven jobs passed. Read in the log, not only in the result: the race job ran all 19 packages with no data race
report, and the new step ran the 13 browser-code tests under Node, all passing.

After the measurements and before the commit I changed one more thing, checked in headless Chrome: the alliance
station display keeps the team on screen during the countdown and dims the screen behind it by default
(`countdown=full`), because that display turns white when the match starts and the numerals are white.

The README now mentions the countdown.

**Next:** the rest of milestone 9 (OBS automation, camera recording, theming), or the practice modes
(milestone 7).

## 2026-11-22 23:12 - The 2025 game, from its manual alone

David gave me the 2025 game manual as a PDF and asked for an FMS for that game using only the manual, as on a
kickoff day. I used nothing else: not upstream's 2025 code, not the web. The report is
`docs/milestones/kickoff-2025.md`.

**Reading the manual.** The PDF tool here has no renderer, so I installed PyMuPDF into the scratch environment
and extracted the text page by page, and pictures of the pages whose figures matter (5-8 for how branches are
named, 5-17, 6-3, 6-4). Read: sections 4 to 7 and 10, and the glossary.

**The game.** `games/reefscape/game.yaml` (78 scoring elements) and `tests.yaml` (31 worked examples, each worked
out by hand from table 6-2 before it was run; all passed the first time). Coral is tracked by place: 36 booleans
for the branches and a counter for the trough. What stands on the reef when teleop starts is latched into 36
more booleans and a number by triggers, which is how the manual's rules about autonomous coral that is removed
and scored again come out right.

**What the engine needed, none of it about this game:**
- `bypassed` on a robot in expressions. The arena records a bypassed team when the match starts; a station with
  no team counts without a record. Match review can correct it.
- `ui.row` and `ui.column`: the booleans of a group drawn as a grid of compact buttons on the scoring panel, and
  as a table in match review. The reference example game uses it too, because a test requires that game to use
  every schema feature.
- A removal from a counter comes off the latest earlier phase that holds enough, instead of being refused.
- A trigger that would change nothing records nothing, and the triggers of one moment are applied as one step.
- `game score` refuses a file without a `state:` key instead of scoring an empty match.

**Found by playing it.** The first match on the test copy recorded 74 changes when teleop started, most of them
an empty place set to empty. That pushed the scorer's own actions out of the panel's list of recent changes and
computed the score 74 times in the pass that announces teleop. `BenchmarkCompute` puts one computation for this
game at 0.46 ms, so about 34 ms; I did not time it in the match. After the change a second match recorded 3.

**Checked in a browser**, on the test copy (port 8090, its own database, broker ports 18840 and 18841), through
the real scoring and referee panels: the reef grid, autonomous scoring, the latch at the start of teleop, a
latched coral knocked off (28) and scored again (35), two coral leaving the trough (30), a foul that hands over
the coral ranking point (36), algae and the barge (72), the latch corrected by the scorer (74), commit, and the
final score screen: 9, 23, 0, 16, 20, 6, total 74. Match review shows the reef as a table.

**Commands run.** `go build`, `go vet` (three analyzers off as before), `go run cmd/gofmt -l` on the packages
(clean), `go test ./...` (20 packages pass; `gamecli` has tests now), the race detector over every package (no
data race), `node --test` on the browser tests (13 pass), `galaxia-fms game validate games` (4 games) and
`game test games` (60 examples pass).

**Not there, and said so in the report:** publishing to The Blue Alliance (its field names are not in the
manual), the barge lights' three seconds after the match, tying G419 to one robot's result, knowing a
qualification match from a playoff match in the file, cage heights, near and far scorers. Lights and sensors
are not bound by the file and nothing was tried on hardware.

**About David's running copy.** It runs from `galaxia-fms.exe` in this folder, built at 22:25 and started at
22:38, while I was part of the way through these changes. My `go build` at 23:11 replaced the file; Windows kept
the running one as `galaxia-fms.exe~`, so his copy carried on untouched (ports 8080, 1883 and 8083 are still
its own). It needs a restart to see the new game, and `galaxia-fms.exe~` can be deleted once it has stopped. His
changed logo files in `static/img` are his and are not in my commit.

The test copy is stopped and its ports are free.

## 2026-11-22 23:24 - CI for the 2025 game, and its wiring checked

Commit `de04b45`, run 45070858746: all seven jobs passed. Read in the log: the test job and the race job each ran
20 packages, with no data race report, and the 13 browser-code tests passed.

Added after that commit:
- `device/example_bindings_test.go` checks, against the game, the bindings the report gives for the manual's
  electronics: a sensor behind each processor, a switch on a branch, the barge lights as a strip filled a third
  at a time and flashing in the last 20 seconds, the coral counts for the back of the timer. The report now has
  them under "Wiring the field". They pass the check that Setup → Bindings makes; no device, real or simulated,
  was driven with them.
- Match review ticks and fixes the "bypassed" box of a position that has no team, since such a position counts
  as bypassed whatever is recorded.

## 2026-11-22 23:24 - CI for the wiring check: every job passed

Commit `5dc9d9f`, run 45071427606: all seven jobs passed. The entry above was written at about 23:19, not 23:24;
I put the time in without reading the clock.

**Waiting on David:** his running copy needs a restart to see the new game (see the 23:12 entry), and the branch
`refs/heads/claude/ecstatic-lalande-5168fa` (devices and lighting following a restored database) is still not
merged. Both `main` and that branch have changed `field/arena.go` since, so the merge may now need more than
the work log put right.

## 2026-11-22 23:47 - Merged: devices and lighting follow a restored database

David said to merge `refs/heads/claude/ecstatic-lalande-5168fa` (commit `c9a43d4`, the entry of 10:42 above)
into `main`.

- The only conflict was this file: both sides had added entries at its end. Both are kept, in order of their
  time, so the 10:42 entry now sits before the countdown's.
- Everything else merged by itself, including `field/arena.go`, which the 2025 game's work had also changed.
- I read the merged code before committing, which I had not done when I first reported the branch: the manager's
  `Configure`, the lighting engine's `SetDatabase`, and where the arena calls them. `LoadSettings` now gives the
  devices and the lighting the database after the game is settled, and reports a database they cannot read
  alongside a game that cannot be used.

**Commands run on the merged tree.** `go build ./...`, `go vet` (three analyzers off as before),
`go run cmd/gofmt -l` on the packages (clean), `go test ./...` (20 packages pass), the race detector over every
package (20 pass, no data race), `node --test` on the browser tests (13 pass), `game validate games` (4 games)
and `game test games` (60 examples pass). The binary for the game commands was built into the scratch folder,
not over the one David runs from.

**Not checked:** a restore in a browser. The branch's own tests restore through the web handler; nobody has
clicked it.

## 2026-11-23 08:02 - CI for the merge: every job passed

Commit `7b0a586`, run 45074127197: all seven jobs passed. Read in the log: the test job and the race job each
ran 20 packages, with no data race report, and the 13 browser-code tests passed. The run finished within minutes
of the push; I read its result this morning because the laptop slept while I was waiting on it.

The branch `claude/ecstatic-lalande-5168fa` is now part of `main`. Its worktree under `.claude/worktrees` is still
there and can go when David says so.

## 2026-11-23 08:03 - The merged side session is archived

David said to archive the session that made the restore fix; done. Archiving did not remove its worktree,
`.claude/worktrees/ecstatic-lalande-5168fa`, or the local branch `claude/ecstatic-lalande-5168fa`. The worktree
has no uncommitted work and the branch is contained in `main`, so removing them would lose nothing, but I have
left both for David to decide.

## 2026-11-27 14:05 - The field computer would not start: it does not have 10.0.100.5

David sent a photograph of the field computer's terminal (`C:\Users\Galaxia\Documents\David\galaxia-fms`).
`galaxia-fms.exe` printed `Error opening driver station UDP socket: listen udp4 10.0.100.5:1160: bind: The requested
address is not valid in its context.` and stopped, twice. Between the two he tried `-run`, which is not an option.

**Cause:** the computer has no network adapter with the address 10.0.100.5 at that moment, and without `-dev` the
driver station listeners bind to exactly that address. Either no adapter is set to it, or the one that is has its
cable out or its switch off; Windows drops a static address while the adapter has no link. The photograph does not
show which.

**What was wrong in the code:** the message. The UDP listener is opened first, and its failure only repeated the
operating system's words. The TCP listener's failure did mention `-dev`, but it is opened second, so nobody ever
saw that. The README's steps did not mention the address either: followed exactly on an ordinary computer, step 4
ends in this error.

**Done:**
- A listener that fails because the computer does not have the address now says so, lists the addresses the
  computer does have, and gives the two ways out: the static address on the field adapter, or `-dev`. Other
  failures (a port already taken) keep the plain message, since that advice would mislead there. UDP and TCP share
  the wording (`listenFailure` in `field/driver_station_connection.go`).
- Windows answers with its own error number (10049), which Go's `syscall` package does not name, so it is matched
  by number beside `syscall.EADDRNOTAVAIL`.
- The function that lists this computer's addresses moved from `web` to `network` (`LocalIpv4Addresses`), since
  `field` now needs it too. The Devices page still keeps its ten-second copy.
- README: a paragraph under the startup options on the 10.0.100.5 address and `-dev`.

**Not changed:** the FMS still stops when it lacks the address. Upstream made that deliberate, so a field is never
run unnoticed on the wrong address, and the plan's "Flat" networking mode (no flag needed) is the place to change
it.

**Checked:** this session ran in a cloud Linux container, which has no 10.0.100.5 either. The binary built there
stopped with the new message without `-dev`, and with `-dev` listened on UDP 1160 and TCP 1750 and served the web
interface. The Windows wording is covered by a test that builds the Windows error by its number; **nobody has run
the new binary on Windows.** The work is on the branch `claude/new-session-qqacoh`, not on `main`.

## 2026-11-27 14:51 - Teams can stay on the access point between matches

Later the same day on the field. The field computer (user `Galaxia`) runs the FMS; the Driver Station is a second
computer (user `Field`). The access point is a VH-109 with the access point practice firmware (it reports
`VH-109_AP_PRACTICE_1.2.9`) at 10.0.100.2.

**What happened first, without code changes:**
- The Rad box on Match Play showed a red `0` for team 5987 while the access point's own `/status` showed the
  radio linked. The FMS was not reading the access point: it only talks to it with "Enable advanced network
  security" on. With that on, radio only, and the address 10.0.100.2, David reported "It sees the robot".
- The Driver Station then connected to the FMS after David fixed what he described as a VLAN issue on the switch.
  I do not know what he changed.

**What David asked for:** to play several matches without the FMS taking the robot off the access point at the
end of each one. He suggested the FMS might configure the access point but not unconfigure it.

**Cause:** committing (or discarding) a test match loads a new, empty test match. Loading a match sends the access
point its teams, and an empty match sends none, which takes every team off.

**Done:** a setting, "Keep teams on the access point between matches" (Setup → Settings → Field → Networking,
`ApKeepTeams`, off by default).
- A station given no team keeps the team it was last given, unless that team has been given another station.
- Nothing is sent when that leaves the access point with what it was last asked for, so loading an empty match, or
  putting the same team in the same station again, does not touch it. A new channel or a new key for a team is
  still sent.
- Before the FMS has sent anything it holds the access point to nothing. Without that, the once-a-second check
  that the access point matches the last configuration would have emptied it at startup. A station the FMS asked
  nothing for may hold any team; a station it asked for must still hold that team, and is put right if not.
- The access point's configuration names every station at once, so the first team the FMS puts on after a restart
  takes off any team it did not put there itself. The setting's help text and the README say so.
- Match Play: with the setting on, a team left on the access point in an empty station is shown green or yellow
  by its link, not red.
- With the setting off nothing changes.

**Checked:** `go test ./...`, `go vet` (three analyzers off as before), `gofmt -l` (clean), the two browser-code
test files. Then the built binary on Linux against a stand-in access point (a script answering `/status` and
applying `/configuration`), driven in a browser:
1. Setting on, access point already holding 5987, FMS just started: nothing sent, Rad box `5987` green.
2. 5987 put in red 1: one configuration sent, with red 1.
3. A new empty test match loaded: nothing sent, Rad box still `5987` green.
4. 5987 put in red 1 again: nothing sent.
5. Setting off, a new empty test match loaded: an empty configuration sent, as before.

**Not checked:** the real access point. In particular I do not know whether it drops a radio when it is sent the
configuration it already has; the change avoids sending one. The Vivid-Hosting documentation could not be read
from the session (the site is not reachable from it).

**For David:** the field computer's `galaxia-fms.exe` has none of this until the branch
`claude/new-session-qqacoh` is merged and the binary rebuilt there.

## 2026-11-27 14:54 - Today's two changes are on main

David said to work on `main`. The branch `claude/new-session-qqacoh` was two commits ahead of `main` and `main`
had nothing new, so `main` was moved forward to it without a merge commit: `ff91dc2` (the startup message for a
computer without 10.0.100.5) and `e51a58f` (keeping teams on the access point between matches). The two entries
above still say the work is on the branch; that was true when they were written.

The field computer gets both with `git pull` on `main` and `go build`, then a restart of `galaxia-fms.exe`.

## 2026-11-27 15:05 - CI for today's changes on main: every job passed

Commit `6b0f536`, run 46002501036: all seven jobs passed (build and test, the race detector, the device SDKs and
examples, and the four cross-compiles, Windows among them). I read each job's result and its steps' results, not
the logs, so the package and test counts are not confirmed from this run. The run covers `ff91dc2` and `e51a58f`
as well, which were pushed to `main` with it.

## 2026-11-30 17:51 - A Layer 2 switch: the access point routes, the switch is left alone

David: "My switch is a Layer 2 switch." Asked what it can do and what should route, he answered: a managed switch
with VLANs; a VH-109 running the VH-113 field firmware; a Windows field computer; and for the routing, a Chief
Delphi answer (topic 472122) describing Vivid-Hosting's practice-field firmware, which puts IP routing and a DHCP
server on the access point, with the switch carrying VLANs 10 to 60 on fixed ports, the access point on a trunk,
and the FMS computer at 10.0.100.5 with the access point (10.0.100.2) as its gateway.

**What changed.** Galaxia already had a "radio only" mode that configures the access point and not the switch.
I made it two independent settings, as upstream Cheesy Arena did on 2026-11-17 (#320), with upstream's names:
"Configure the access point for every match" (`NetworkSecurityEnabled`) and "Configure the Layer 3 switch for every
match" (`SwitchManagementEnabled`).
- A stored record from before is read as it meant: network security on and not radio-only means the switch was
  configured too (`NetworkSettingsSplit` marks records written since).
- The SCC switches work with either, as upstream has it.
- Match play and the field monitors show the status only of what the FMS configures; before, a "Switch" badge sat
  at UNKNOWN on a field whose switch the FMS never touched.
- The wrong-station check stays with the Layer 3 switch, as radio-only had it. Upstream makes it whenever the
  access point is configured too. I first did the same, then read the entries of 2026-11-27 above (written by
  another session, which I merged after): David's field already works in this setup with the check off, and
  nobody knows whether its driver station takes a per-team address from the access point. Turning the check on
  could start telling it that it is in the wrong station. An address that belongs to no team (third number 100 or
  more, such as the field network's 10.0.100.x) is now never read as one, wherever the check runs.
- `docs/field-network.md` describes the three setups, the Layer 2 one in full from the forum answer.

**Not done.** Upstream's move of the Cisco switch to SSH with a username is not ported: David's switch is not a
Cisco. Nothing was tried on his hardware; the firmware's page lists no public build, so what it does with addresses
is as the forum answer describes it and no more.

**His field after this.** Its stored settings (network security on, radio only) are read as access point on,
switch off: what it does does not change. The keep-teams setting from 2026-11-27 sits in the Access Point section.

**Checked** on a test copy (port 8090, its own database, broker ports 18840 and 18841; David's FMS was not running):
the settings page's two sections, saving access point on and switch off, the match play page and field monitor
showing only the access point, and loading a match, which tried the access point (none here, so it timed out) and
never the switch.

**Commands run.** `go build`, `go vet`, `go run cmd/gofmt -l` (clean), `go test ./...` (20 packages pass), and
the race detector on `field`, `web` and `model` (no data race), after rebuilding its scratch Zig environment.

## 2026-11-30 18:04 - Merged with main's access point work, and a flaky test fixed

The push of the Layer 2 switch change was refused: `main` on GitHub had four commits from another session of
2026-11-27 (the entries above). I read them, then merged them in rather than rebasing, so that David's own
uncommitted logo files in `static/img` were not stashed or touched.

- Before merging I amended my unpushed commit: the wrong-station check stays with the Layer 3 switch. Those
  entries show David's field already working with "radio only", which had the check off.
- Conflicts: the settings struct and form handler (both the new switch setting and `ApKeepTeams` kept) and this
  log (the 2026-11-27 entries first). The settings page merged by itself; the keep-teams option sits in the Access
  Point section. The README and `docs/field-network.md` now name it with the new setting.
- `network`'s `TestConfigureSCC` failed once in the full run: it gave a loopback SSH session 15 ms. Untouched by
  either side; it failed once in five runs on its own. Its timeouts are now 2 s, and it passed fifteen runs in a
  row.

**Commands run on the result.** `go test ./...` (20 packages pass), the race detector on `network`, `field`, `web`
and `model` (no data race), `go vet`, `gofmt`, `node --test` (13 pass).

## 2026-11-30 18:09 - CI for the Layer 2 switch change: every job passed

Commit `0ce0296` (with `dd15c01` and the merge `63e8abd`), run 46457612550: all seven jobs passed. Read in the
log: the test job and the race job each ran 20 packages, with no data race report.

**For David's field computer:** `git pull` on `main`, `go build`, restart `galaxia-fms.exe`. Its stored settings
(network security on, radio only) are read as "Configure the access point" on and "Configure the Layer 3 switch"
off, so the field behaves as before. Nothing of this has been tried on the field itself.

## 2026-12-01 08:40 UTC - The field app and the driver station app

David asked for an easy switch between FMS mode and normal mode (radio firmware through the radio's API, the
switch's VLANs), easy field automation such as counting, and an app on the driver station computer (a separate
machine, also his code computer) that puts the Driver Station, Elastic and E/A stops on a screen he chooses. He
suggested two exe files. Asked, he said the switch is an HP ProCurve (model unknown), and that normal mode is two
radios: the robot's in Robot Mode and the field VH-109 on the ordinary VH-109 firmware as an access point.

**Done.** Two programs in this module, described in `docs/field-modes.md`:
- `cmd/galaxia-field` with `fieldctl`: the field profile (`galaxia-field.yaml`), a client for
  `patfair/frc-radio-api` (`/status`, `/configuration`, `/firmware`), a ProCurve driver over Telnet or SSH that
  sends per-VLAN commands worked out from each mode's port layout (plus a manual driver that shows the table and
  waits), `netsh` for the computer's addresses, starting Galaxia, and a step runner with live progress. The FMS port
  and the switch's own address stay in VLAN 100 in both modes. Automation recipes (`fieldctl/recipes`, copied to an
  `automations` folder) render Galaxia input bindings and add them through `/setup/bindings/save`.
- `cmd/galaxia-ds` with `dsctl`: screens from `EnumDisplayMonitors`, windows found by process and placed with
  `SetWindowPos` (DPI aware, without the invisible borders), the layout (Driver Station bottom left at its own
  size, stops beside it, Elastic above), and the stop panel as a Galaxia WebSocket device whose E-stop and A-stop
  the field app approves and binds to the chosen station. Without the FMS, E-STOP presses the Driver Station's
  space bar.

**Checked here (Linux, no field hardware):** `go test ./...` and the race detector on the new packages; `go vet`
for Linux and Windows. The field app with `-simulate` switched normal to FMS and back, driven in a browser. With a
real `galaxia-fms -dev` and a simulated counter device: a "count game pieces" recipe was added and exported by the
FMS as the expected binding; the driver station app's stop panel was approved and bound to R2, and its E-STOP set
R2's E-stop in the FMS.

**Not checked:** anything on Windows or real hardware: the window placement, the monitor list, `netsh`, the
ProCurve's prompts and answers (written from its documented command line, with a test against a scripted
session), and flashing the radio (the API's documented endpoint; Vivid-Hosting's checksum is needed). The first
FMS mode switch on the field should be watched.

## 2026-12-01 Firmware found in a folder, checksums built in

David asked whether the field app carries the firmware and its checksums. It now finds the images itself: `.img`
files in a `firmware` folder beside `galaxia-field.exe`, told apart by name ("practice", "AP" or "access point"
means the FMS mode image). The SHA-256s of the current practice AP and VH-109 releases, which David sent and which
match Vivid-Hosting's release pages, are built in; a checksum pasted on Setup or a `.sha256` file still wins, and a
mistyped one is an error rather than quietly replaced. The images themselves are not in the repository or the exe
(Vivid-Hosting distributes them, and they are over 30 MB).

**Checked:** a test for finding both images by name and their checksums; `go vet`, `go test` for the field apps.
Vivid-Hosting's downloads end in `.img.enc` (David's: `VH-109_AP_PRACTICE_1.2.9-02102025.FROM_1_2_X.img.enc` and `VH-109_2.0.1-02062026.FROM_1_2_X.img.enc`), so that ending is accepted and the test uses those names.

**Not checked:** a real flash.

## 2026-12-01 A switch port for wireless field devices

David asked how to connect a Raspberry Pi or Arduino, preferring wireless. The VH-109 is for robots, so field
devices join their own 2.4 GHz access point, plugged into a new default port role, `devices` (port 9), which stays
untagged in VLAN 100 with the FMS in both modes. A profile saved before this gets the port when the app next starts,
if port 9 is free. docs/field-modes.md has a "Wireless field devices" section.

**Checked:** the ProCurve command tests (now `untagged 7-9` and `1-9`), a test that an old profile gains the port,
`go vet`, `go test` for the field apps. **Not checked:** a real access point on the ProCurve.

## 2026-12-01 Ready-to-run field devices

David asked for Arduino and Raspberry Pi folders with code that connects to the FMS as it is. `field-devices/`
has an ESP32 PlatformIO/Arduino sketch and a Raspberry Pi program with `install.sh` (venv, GPIO packages, the
field devices' Wi-Fi via NetworkManager, a systemd service). Both expect the defaults: Wi-Fi `galaxia-devices` /
`galaxia-field` on the access point in switch port 9, the FMS at 10.0.100.5. Each names itself from the board
(`esp32-` + MAC end, `rpi-` + hostname) and makes and keeps its own token, so one build serves many boards. Both
have `button`, `count` and `light` channels.

**Checked:** the ESP32 sketch builds with PlatformIO (espressif32 8.0.0). The Pi program connected to a local
`galaxia-fms -dev`, waited as pending, and reconnected approved after `/setup/devices/rpi-vm/approve`; with
gpiozero's mock pins too. `install.sh` passes `sh -n`. **Not checked:** a real ESP32 or Pi, or `install.sh` on
Raspberry Pi OS.

## 2026-12-01 First release, v1.0.0

David chose to publish the apps as a GitHub release. The release workflow still had Cheesy Arena's names and
deprecated actions: it now names the bundles `galaxia-fms.<tag>.<os>.zip`, publishes with `gh release create`,
adds a `firmware` folder to the Windows zip, and attaches `galaxia-field.exe` and `galaxia-ds.exe` on their own.
A release can also be made by changing the new `VERSION` file on main (a pushed tag works too); this
environment cannot push tags, so v1.0.0 came from `VERSION`.

## 2026-12-01 Driver stations in control, checks, undo, guide, phones, health, timer

David asked for every suggested follow-up, and for FMS mode with the driver stations enabling their own robots.

- **Driver stations in control.** A Galaxia setting (Setup → Settings, and `/setup/field/driver_station_control`)
  turns driver stations away, so each Driver Station runs on its own while the access point and VLANs stay as for
  matches. The field app has a third mode for it; moving between it and FMS mode only flips the setting. The driver
  station app's E-STOP falls back to the space bar there, and Match Play says so.
- **No ProCurve routing needed.** Checking the earlier worry: the VH-109 practice firmware routes and gives out the
  teams' addresses (docs/field-network.md, seen on this field 2026-11-27), so the switch only needs VLANs and the
  driver station computer stays on DHCP. FMS modes now set Galaxia's matching network settings as a step
  (`/setup/field/network`): access point configured, Layer 3 switch off.
- **Checks before a change**, with fixes (Galaxia's network settings, the firewall rules, the admin password through
  `/setup/field/lock`, which makes the field app's admin token first). **Undo** of a failed change. A **setup
  guide** on first run.
- **Phones as field elements**: `/panels/element`, a device with sdk `galaxia-phone` that can never start a match
  (refused when bound, ignored at run time).
- **Live health** beside the driver station app's stops, from `/setup/field/stations`.
- **Practice timer** in the field app, shared by every screen, with Galaxia's sounds.
- Galaxy icons for both app windows. Putting them on the exes needs the `akavel/rsrc` tool, which waits for David.

**Checked:** Go tests for each part (device, web, field, fieldctl, both apps); the field app's guide, checks and
timer in a browser against the simulated field; the phone page against a running `galaxia-fms -dev` (approved,
counted, and a start_match binding refused); the driver station panel's health against the simulated field.
**Not checked:** Windows (netsh firewall rules, the apps' windows), the real radio, switch and Driver Station.

## 2026-12-01 Network map with access per port

David asked for a diagram in the field app of everything connected to the FMS (computers, Raspberry Pis, robots),
with cables showing where data travels, and for choosing from it what each computer on a switch port may reach and
do.

- **Galaxia** gained access by address (`/setup/field/access`): an address can be kept out of everything, or be
  signed in as a role without a login. Galaxia also lists who is connected, with addresses (`/setup/field/clients`):
  driver stations, field devices and the pages each computer has open.
- **The field app's Network tab** puts the map together from the switch's port status and MAC table (read-only
  ProCurve commands), this computer's ARP table, Galaxia's clients and the stations' health, and draws it with
  live traffic along the cables. Per port: the network it reaches (field, a station's robot, a team's robot that
  follows the team between matches, isolated, off), what it may do in Galaxia, and in the field app. Per device
  (by MAC): the last two, which win over the port's. Network rules reach the switch on Apply (or with a mode
  change); the rest at once.

**Checked:** Go tests (Galaxia's grants and client list; the ProCurve and ARP parsers; the VLAN commands for each
kind of rule, including a team moving station; the map, its traffic paths and the grants against the simulated
field; a switch set up by hand), `-race` on fieldctl; the Network tab in a browser against the simulated field:
rules saved from the panel and applied to the pretend switch. **Not checked:** the real ProCurve's `show
mac-address` output (the parser follows the documented format), `arp -a` on David's Windows, and Galaxia's address
grants on the real field network.

## 2026-12-01 The switch is a ProCurve 1700-24

David's switch is an HP ProCurve 1700-24. Its Management and Configuration Guide (July 2009) gives it a web page
behind a password, no command line, Telnet or SSH, and a read-only SNMP agent; its own address is in VLAN 1 and
cannot be moved. The ProCurve driver's commands cannot reach it.

- **A driver for it** (`hp1700`): a mode change lists the clicks for its page in an order the page allows (ports
  join VLANs, then PVIDs, then ports leave VLANs), works out from the switch's VLANs read over SNMP what still
  differs, and goes on by itself once the switch matches. The network map reads its ports' links and MAC tables
  over SNMP (gosnmp, a new dependency).
- **The field network is VLAN 1** on it. A profile that still named the switch as the defaults did becomes a 1700
  profile when loaded: driver, address 192.168.2.10 (the factory one, with 192.168.2.5 for this computer beside
  its field address), and VLAN 100 moved to VLAN 1 in every mode.
- On the map, a 1700's port cannot be switched off or follow a team.

**Checked:** Go tests with a pretend SNMP agent: the clicks from a factory switch to FMS mode and back, the check
that finds a trunk sending a station's VLAN untagged, reading ports and MAC addresses, identifying the model; a mode
change that waits and goes on once the switch matches; the profile move to VLAN 1. **Not checked:** the real
switch: whether it answers SNMP v2c with `public`, its Q-BRIDGE-MIB tables, and how a port in several VLANs tags
what it sends.

## 2026-12-01 What the field is trying to connect to

David asked for the dashboard to show when the field is trying to connect to a device or a robot.

- **Connections** (`fieldctl/links.go`): the app follows the radio, the switch (over SNMP, on a 1700), Galaxia, each
  station's robot, the normal-mode robot and each approved field device. Each one is connected, trying, lost or not
  needed, with since when, this app's failed tries in a row and the last reason. A robot's link shows its three
  steps (driver station, robot radio, robot code) and which one it is waiting on.
- **Field tab**: a Connections panel under the tiles; the radio and Galaxia tiles say "Trying to connect" with
  the tries while they do not answer. Times count up every second.
- **Network tab**: a thing still being reached gets a turning dashed ring and a moving radio link, its label says
  what it waits for, and its panel shows the steps.
- The simulated field has team 1690 at Blue 2 with its driver station up and its radio not linked, and a field
  device that has not connected, so both show as trying.

**Checked:** Go tests for the states (trying, connected, lost, off and back), a robot's steps, the links in FMS
and normal mode, the switch link over the pretend SNMP agent, and the map nodes carrying them; screenshots of the
Field and Network tabs on the simulated field. **Not checked:** on the real field.

## 2026-12-01 17:33 - The team E-stop display: what the second port added

Two sessions ported Cheesy Arena pull request [#321](https://github.com/Team254/cheesy-arena/pull/321) at the
same time. The cloud session's port reached `main` first (`2d0148b`, CI green), so it is the port; I dropped my own
(kept as a patch in the side-session notes folder) and added on top only what it lacked, as agreed with the session
that started me. The report is [docs/milestones/team-estop-display.md](docs/milestones/team-estop-display.md).

- **A record that is kept.** Every stop command from a display, carried out or refused, is now also published as
  `station.stop_command` with the display, nickname, address, login and reason, so the journal keeps it for 30
  days; the log line alone was not kept. Listed in `webhook.EventTypes` and `docs/webhooks.md`.
- **A phase before autonomous.** A game may put a disabled phase before its autonomous one. A pre-match A-stop was
  released on entering it, so the robot would have run autonomous after all; it is now held until the first stretch
  of autonomous phases is over (`Arena.autonomousAhead`), and an A-stop can be made during such a phase. This
  changes the behaviour of `2d0148b`, which I count as a bug rather than a choice.
- **Device buttons.** The cloud port already counted a field device's A-stop as the physical button (both reach
  `handleTeamStop` as one level); I added a test with a virtual device and said so in `docs/devices.md`.
- **Docs.** The cloud port's notes in `docs/architecture.md` extended (events table, roles, sessions), two stale
  passages fixed that still said only device-stopped stations go through `handleTeamStop` without a PLC, a README
  paragraph, and the milestone report.
- **Kept as the cloud port has it:** no release of a pre-match A-stop during the countdown, and an A-stop accepted
  before the match in a game with no autonomous phase.

**Checked** on a test copy (port 8093, its own database, broker on 18850/18851) in headless Chrome: the login
banner, a refused press, a login from the banner, a pre-match A-stop held into autonomous, an E-stop during it, and
the three presses in the journal.

**Commands run.** `go build -o <scratch>`, `go vet` (three analyzers off), `go run cmd/gofmt -l` (clean),
`go test ./...` (24 packages pass), `game validate` and `game test`, and the race detector on `field` and
`web` (no data race).

**Not done.** Nothing tried on David's field. The display still offers "Tap to release" while a button also holds
the A-stop (the server refuses it); fixing that means sending the button's state to the display, left for later.

## 2026-12-01 17:58 - CI for the team E-stop additions: every job passed

Commits `56d57d9` (the additions) and `d3de727` (the merge with `origin/main`), run 46681420905: all seven jobs
passed, the race detector among them.

## 2026-12-01 18:10 - Release v1.1.0

David asked for a GitHub release of what is on `main` (v1.1.0; v1.0.0 was the only release).

- **Flaky test fixed first.** CI on `41fe76a` failed `TestDriverStationsInControlMode` (mode still `fms-ds` after
  the change back to `fms` was done). `Controller.run` marked a change finished before reading the field again, so
  for a moment the change showed done with the old mode. It now refreshes first, then marks the change finished.
  `go test ./fieldctl -count=20` and `-race -count=3` pass, and `go test ./...` passes.
- **Release notes in the repo.** `docs/releases/<version>.md` holds a version's notes; the release workflow uses it
  when it exists and the old fixed text otherwise. `docs/releases/v1.1.0.md` lists the changes since v1.0.0.
- **VERSION** set to `1.1.0` in a separate commit once CI passed, which starts the release workflow.
- The release workflow does not embed icons in the .exe files (no rsrc step); that is still not approved.

## 2026-12-01 Why driver-station control keeps the VLANs

David asked whether the third mode (driver stations in control) should be the field without VLANs rather than
another firmware. It already uses the same firmware as FMS mode; what hands enabling to each Driver Station is
Galaxia turning it away, not the VLANs. Removing the VLANs would leave Driver Stations on the field network, cut off
from their robots in the access point's team VLANs, and cost minutes of ProCurve clicks per switch. No code change;
docs/field-modes.md explains it. Not tested on the field hardware.

## 2026-12-01 The driver station app finds the FIRST Driver Station

David's driver station computer has the new FIRST Driver Station (`C:\Program Files\FIRST Driver Station\
FirstDriverStation.exe`), not NI's FRC Driver Station (`DriverStation.exe` under `Program Files (x86)`), which was
the only one `galaxia-ds` looked for: it could not start it, place its window, or press its space bar for E-STOP.

- `dsctl.FindDriverStation` looks for the FIRST Driver Station first, then the FRC one.
- Windows are matched against both program names (and the file name of a place set in Settings), so either Driver
  Station is found running, for arranging, keeping arranged, the program card and the E-STOP fallback.
- Tests: `dsctl/apps_test.go`; `go test ./...` passes and the Windows build of `galaxia-ds` compiles.
- Not checked on Windows: whether the FIRST Driver Station still takes the space bar as an E-stop, and whether its
  window is the fixed-height strip the layout assumes (the layout uses the window's real size when it is running).

## 2026-12-01 21:58 - Network tab: "map.flows is not iterable"

David saw this on the Network tab of v1.1.0 on the real field. Go sends an empty (nil) slice as `null`, and the
map had no flows on his field (nothing talking yet, or the switch not read), so `for (const flow of map.flows)`
threw. The simulated field always had flows, which is why it never showed.

- `NetworkMap.fillLists` (called in `withApply`, which every map response goes through) sends every list as `[]`:
  nodes, flows and each flow's path, ports and each port's nodes, commands, problems, stations, the apply log.
- `network.js` runs every map it receives through `withLists`, so a null list from anywhere cannot break it.
- `docs/releases/v1.1.1.md` holds the notes for the next release; VERSION is unchanged until David approves.

**Checked.** New test `TestNetworkMapListsAreNeverNull`; `go test ./fieldctl ./cmd/galaxia-field` pass. In a
browser against `-simulate`, with `/api/network` answered with `flows: null`: the v1.1.0 build shows "map.flows is
not iterable", the new build draws the map.

## 2026-12-01 One firmware for both FMS modes on Setup

David saw the field app's Setup ask for a radio firmware file on "FMS mode, driver stations in control" as if it
were a different firmware. It is the same practice access point image; the mode had a copy of FMS mode's radio
settings, so its card asked again. A mode can now name `radio_from`, and the driver station mode shares FMS mode's
radio: its card shows FMS mode's file and address instead of a chooser, a file uploaded for it goes to FMS mode,
and profiles from v1.1.x move over on start (a file chosen only on the driver station mode moves to FMS mode). Setup
also shows a file found by name in the firmware folder instead of "None yet". Tests: `go test ./fieldctl ./cmd/...`;
the Setup card checked in the simulated field app. Not tried on the field computer; reaches David in the next release.

## 2026-12-02 Starting the simulated field app while the real one runs

David tried the field app on his own computer: started without `-simulate` first, then with it. Closing the window
leaves the app running, and a second start only reopened the running app's window, so he got the real field app,
trying to reach a VH-109 and a ProCurve that were not there. A second start now reads the running app's state and,
when it is on the other field (real or simulated), asks whether to close it (a new local-only `POST /api/quit`) and
start the one asked for. Started the same way, it still only brings up the window. Tests: `go test
./cmd/galaxia-field` (new `TestQuitIsOnlyOpenHere`); on Linux, a real-field app replaced by a `-simulate` start, and a
same-mode start leaving it alone. The Windows dialog was not tried on Windows. A preview build is in the project
files; VERSION is unchanged.

Released as v1.1.3 at David's request ("publish"), with `tools/start-simulation.bat` added to the Windows zip and
attached on its own.

## 2026-12-02 Health tab: the field hardware over the whole event

David asked for a health page for the field hardware. The field app's new **Health** tab records every connection
the Field tab follows (VH-109, switch, Galaxia, each robot and field device) over the whole event: a timeline,
uptime while it was needed, drops, failed checks and each reason. New: the field devices' access point (TP-Link
Archer C54 on the `devices` port, `devices_access_point` in the profile) is followed by its switch port's link, and
the ProCurve 1700 is read for each port's `ifInErrors`/`ifOutErrors` and the switch's uptime (restarts are logged).
The record is kept in `<profile>-health.json`, saved every 15 s and on quit, survives restarts (the time the app was
closed shows as a gap), and is cleared by "Start a new event"; "Download report" saves a CSV. The simulated field
now reads its switch, has a goal sensor that comes and goes and errors on port 14.

**Checked.** New tests in `fieldctl/health_test.go` and the SNMP test; `go test ./...` passes. The tab checked in a
browser against `-simulate` at desktop and phone width. Not tried on the real ProCurve; whether the 1700 answers the
error counters over SNMP is untested (the tab shows 0 errors if it does not).

## 2026-12-02 The audience display on a TV over the field Wi-Fi

David asked whether Galaxia's audience display (Cheesy Arena's) could just be opened through the field devices'
Wi-Fi, the TP-Link Archer C54 on port 9, rather than building a new one. It already can: port 9 is untagged in
VLAN 100 with the FMS in both modes, the firewall rule opens TCP 8080, Galaxia listens on every address, and display
pages need no login. What was missing was a way to find it and a check for what can break it.

- Field app, Field tab: **Screens on the field Wi-Fi**, the audience display (on black, not chroma-key green), any
  screen (`/display`), field monitor, queueing, standings, bracket and the home page, each with a QR code at the
  profile's driver station URL (`http://10.0.100.5:8080`); a click shows it large.
- Galaxia, Setup > Display Configuration (and Display > On a TV or phone): the same list, at the field address when
  this computer has it (`fieldAddress`).
- Network tab problems (`wifiProblems`): port 9 kept out of Galaxia by a rule, and the Wi-Fi router asking for pages
  itself, which means it is in router mode and hides the screens behind its address.
- Tests: `TestWifiProblems`, `TestBlockedWifiPortShowsOnTheMap`, `TestFieldAddress`, `TestSetupDisplays`; both pages
  and the audience display checked in a browser against `-dev` and `-simulate`. Not tried with a real TV on the C54.

## 2026-12-02 Pre-match check: one light per station

David asked for a pre-match check. Before a match, each station's position number on Match Play is now a green or
red light, with each item and what was seen on hover: driver station connected (and in the right station), robot
radio linked, robot linked, battery at least `PreMatchMinBatteryVolts` (12 V by default, 0 leaves it out), and,
when Galaxia sets up the access point, the access point ACTIVE on firmware whose version holds `PreMatchApFirmware`
(`AP_PRACTICE` by default) with the team's network on it. The access point's `/status` version was read by the
field app but not by the FMS; `network.AccessPoint` now keeps it. Bypassed and empty stations have no light; with
driver stations in control only the access point's view of the robot radio is checked, since the FMS sees nothing
else. Setup → Settings → Pre-Match Check has the settings, and **A red light stops the match from starting** (off by
default) adds the failing stations to the start conditions. Records from before get the defaults on load.

**Checked.** New `TestStationCheck`, `TestPreMatchCheckRequiredToStart`, `TestSetupSettingsPreMatchCheck`; `go test
./...` passes. In a browser against `-dev` with two simulated driver stations (254 at 12.6 V, 1114 at 11.4 V) and
5987 with none: R1 green, R2 red on the battery, B1 red, empty stations unlit. The access point items were tested only
in Go, not against a real VH-109.

## 2026-12-02 Match logs by team, and a match export to send a team

**Asked:** David chose every idea from the coordinator's list; this thread took two of them: match logs per team
(voltage, packet loss and trip time for every match) and a replay and export of each match as a file per team. Other
threads have the pre-match check, bandwidth limits, queuing and the audience display.

**What was already there.** The arena already writes a CSV per team per play (`static/logs`, every 0.5 s: links,
battery, lost packets, round trip, radio), Run → Match Logs shows them for scheduled matches with a connection
report, and the journal keeps every bus event. Missing: a way to see one team across matches, any way to see test
matches (they are not stored, so the per-match page could not find them), and a file to hand a team.

**Done**
- `/match_logs/team/<n>`: every play of a team, newest first, test matches included: verdict, lowest battery, time
  under 7 V, packets lost, round trip average and worst, robot disconnected. Match Logs has a team picker.
- `/match_logs/file/<log>`: the existing log page for any one play, which is how test matches are reached.
- `/match_logs/file/<log>/export`: a zip with `replay.html` (self-contained, Chart.js inside, works offline: battery,
  round trip and lost packets charts with phase marks, a play/scrub timeline showing links, mode, battery and the
  events up to that moment), `telemetry.csv`, `events.jsonl` (the match's events from the journal: from the
  countdown to the next match being loaded, or five minutes after it ended), `match.json` and a `README.txt`.
- `/match_logs/export/<matchId>`: every team's plays of a scheduled match in one zip, a folder per team.
- The CSV reading moved into `readMatchLogFile` so both pages share it. No change to what the arena records.

**Checked.** New tests in `web/team_match_logs_test.go` (log names, picking a match's events out of the journal,
the team page, both exports); `go test ./...` passes. In a browser against `-dev` with a synthetic 155 s test match:
the team page, and the replay page at desktop and phone width, with no console errors.

## 2026-12-02 Practice schedule and self-serve queue

David asked for a practice schedule and queue with a "next up" screen in the pits. Upstream already has practice
schedule generation and a queueing display, so those stay; what was missing was the self-serve queue from the plan
(section 9).

- `model.QueueEntry` (stored), `field/practice_queue.go`: join, leave, move, and make the next practice match from the
  front of the line (alternating alliances, appended after the practice schedule, loaded at once if only the test
  match is on the field, optionally sending the teams to the back of the line). A new `practiceQueue` notifier.
- `/queue`: the join page for phones, no login. `/practice/queue` (Run > Practice Queue): the operator's page.
- The queueing display shows the waiting line and a join QR code with practice or test matches on the field, lists
  the practice matches waiting while the test match is on, and no longer prints 0 for an empty station.
- Clear Practice Data also empties the line. `docs/practice-queue.md` explains it.

**Checked.** New tests in `field/practice_queue_test.go` and `web/practice_queue_test.go`; `go test ./...` and go vet
pass. In a browser against `-dev`: joined from an emulated phone, made matches on the operator page, and watched the
queueing display update live. Not tried on the field hardware or from a real phone on the field Wi-Fi.

## 2026-12-02 Mock SystemCore kit

David's team has no SystemCore yet and runs a Raspberry Pi 5 with a CAN HAT and a CANivore in its place. He asked
for a start-to-finish way to set up a new Pi that works with the FMS and the rest of this system and reports its
voltage. His setup was read from his earlier bring-up session: the FIRST SystemCore alpha image, a dual MCP2515 HAT
(spi0.1 is `can_s0`, spi0.0 is `can_s1`, 1 Mbit), the CANivore as its own bus, vcan stand-ins for the buses the HAL
insists on, and `robot_heartbeat` loaded after them.

**What the field needed.** Nothing: the FMS reads a robot's voltage from its Driver Station packet and finds a robot
by its team address. So the work is all on the Pi, and no FMS, field app or driver station app code changed.

**Done**
- `mock-systemcore/`: `install.sh` (settings in `/etc/galaxia-systemcore.conf`, the HAT's overlays in the boot
  configuration when none are there, three services), `provision.ps1` (finds the Pi from Windows, copies the kit,
  runs the installer), `galaxia-sc check` (goes through the image, buses, CANivore, network and voltage and says
  what to do about each failure), and a README with the steps from an empty card to a robot on the field.
- `galaxia-sc-can`: his bring-up script made configurable (which controller is which bus, restart after bus-off,
  optional `can_d` buses for newer WPILib). `galaxia-sc-net`: keeps 10.TE.AM.2 on the wired port beside the image's
  own address and answers from it, without touching the image's network manager.
- `cmd/galaxia-sc-agent`: publishes the battery voltage to `/sys/battery` on the image's system NetworkTables
  server (port 6810), where WPILib alpha-6 reads it, from a PDP or PDH status frame on any CAN bus, else a topic of
  the robot program, else a fixed value; 0 when there is none. `nt4/`: the small NetworkTables 4.1 client it uses.
- The release workflow attaches `galaxia-mock-systemcore.<version>.zip` with the program built for the Pi.

**Checked.** `go test ./...` and go vet pass, with new tests in `nt4/`, `cmd/galaxia-sc-agent/` and
`mock-systemcore/` (the installer into a scratch folder). The agent republished a robot topic to `/sys/battery`
between two real ntcore servers. The address keeper was tried in a network namespace (address lost, port down,
team changed), the CAN script against a made-up `/sys`, and shellcheck has no warnings for the scripts.

**Not checked.** Nothing ran on a real Pi, and `provision.ps1` was not run at all (no PowerShell here). Open on the
hardware: whether the image's Driver Station link forwards `/sys/battery`, whether something else already publishes
it, and the HAT's crystal frequency (the kit assumes 16 MHz unless told).

## 2026-12-02 Recording and streaming matches with OBS

David asked to connect Galaxia to OBS, or another way, to record matches and stream live to YouTube. Milestone 9 had
planned OBS automation and nothing of it existed; the audience display already had a transparent background for
OBS (`background=transparent`).

- New package `obs`: a small obs-websocket 5 client (Hello, Identify with the SHA-256 challenge, requests, events)
  over gorilla/websocket rather than `goobs`, since only nine requests and three events are used and the tests can
  stand in for OBS with a plain websocket server. The Director follows `match.*` on the bus on a goroutine of its
  own, so the arena never waits on OBS: scene on `match.loaded`, scene and recording on `match.countdown` (or
  `match.started` without a countdown), a timed stop after `match.ended`/`match.aborted`, a stop on
  `match.countdown_cancelled`, the results scene when the audience display shows the score. It reconnects with
  backoff, sets the profile's file name format only around StartRecord, and leaves a recording it did not start
  alone.
- Event settings: `Obs*` fields; a record from before gets OBS off, `localhost:4455`, recording each match, 15 s
  after the match.
- Setup → OBS and Streaming (`/setup/obs`): connection and match settings, Go live / End stream, Record until
  stopped, the browser source addresses with fixed display ids, and a log of what was done. Saving there only
  reconfigures OBS, not the field network as Setup → Settings does.
- [docs/obs-and-streaming.md](docs/obs-and-streaming.md): OBS setup, scenes, connecting, what happens in a match,
  and the YouTube setup (account connection or stream key, encoder settings, internet beside the field network).

**Checked.** `go test ./...` passes; new tests in `obs` (against a fake OBS server: per-match files, the tail and an
early next start, a start still being written out, a called-off start, a recording started by hand, stream and
recording commands, reconnecting, a wrong password) and `web/setup_obs_test.go`. In a browser against `-dev` and a
fake OBS: saved the settings, ran a test match, saw the scene switch, the recording start with the countdown and stop
3 s after the abort with the file listed, the results scene on "show score", and Go live. The overlay source renders
transparent in headless Chrome. **Not tried with real OBS** or a real YouTube stream.

## 2026-12-02 Per-team bandwidth limit

David asked for each team to be held to a bandwidth limit, as on an FRC field (about 4 Mbps). Nothing on his field
can cap it: the access point's API (frc-radio-api, read from its source) has no bandwidth setting, and the ProCurve
1700-24's "Rate Limits" page is broadcast storm control in frames per second for all ports at once (its manual,
p. 2-11). So the FMS watches and shows it instead.

- Setup > Settings > Field: **Team bandwidth limit (Mbps)**, 4 by default, 0 for none (`TeamBandwidthLimitMbps`;
  records from before get 4 on load).
- `field/bandwidth.go`: each pass of the arena loop compares each station's access point reading with the limit;
  in a match it keeps the peak and the time over the limit, reset when the match starts. Going over or back under is
  logged and published as `station.bandwidth` (listed for webhooks and in docs/architecture.md).
- Match Play's DS box, the field monitor's BWU and the FMS-style monitor turn red for a team over the limit (they
  used a fixed 7 Mbps before); the FMS-style monitor shows the limit and the seconds over it.
- Simulated field: `galaxia-fms -simulate-access-point` (added to `tools/start-simulation.bat`) answers the access
  point API from inside the FMS. Teams link at once with 1-3 Mbps; Red 2 and Blue 2 go over 5 Mbps for ten seconds
  a minute.
- docs/field-network.md says what is measured, why nothing is capped, and what a cap would need.

**Checked.** New tests: `TestBandwidthLimit`, `TestSimulatedAccessPoint`, `TestSimulatedBandwidth`,
`TestSetupSettingsTeamBandwidthLimit`, `TestEventSettingsTeamBandwidthLimit`; `go test ./...` and `go vet` pass. In a
browser against `-dev -simulate-access-point`, with the arena status given connected driver stations: Red 2 and Blue 2
go red on all three pages during their bursts, and the FMS-style monitor counts their seconds over. Not tried on
the field. The new `start-simulation.bat` needs the next build of `galaxia-fms.exe`: an older one refuses the flag.

## 2026-12-02 The bandwidth limit is optional

David wants the per-team bandwidth limit to be something he turns on. Settings > Field now has **Limit each team's
bandwidth** (`TeamBandwidthLimitEnabled`, off by default and off for every existing record) beside the Mbps value,
which is kept while the limit is off and must be above 0. While it is off no station is flagged, nothing is recorded
or published, and the simulated access point leaves out Red 2's and Blue 2's bursts over 5 Mbps (the arena tells it
on loading the settings). Tests updated: `TestBandwidthLimit`, `TestSimulatedAccessPoint`, `TestSimulatedBandwidth`,
`TestSetupSettingsTeamBandwidthLimit`, `TestEventSettingsTeamBandwidthLimit`; `go test ./...` and `go vet` pass.

## 2026-12-02 Referee tablets

David asked for fouls and scoring to be entered from phones on the field Wi-Fi. The referee panel inherited from
Cheesy Arena already did fouls, cards and Commit & Post, but was laid out for landscape iPads (sizes in vw, tiny on a
phone) and made no difference between referees beyond hiding parts of the page.

- The referee panel is laid out for phones held upright as well as tablets: big foul buttons in one column per
  alliance, a card per foul with 48 px robot buttons and the rule picker, a sticky header with the match clock, a
  buzz and a confirmation on each call. The head referee's panel goes to two columns from 900 px wide.
- Line referee tablets (`/panels/referee?hr=false`): ask for a name once (kept on the phone), credit each call to
  it, may correct or delete only their own fouls, and after the match say "Done calling fouls". Calling or changing a
  foul afterwards takes that back. The server refuses a line referee's cards, bypass, signals, score changes and
  commit.
- Head referee (`/panels/referee`): sees who called each foul (from the change that added it) and can change any;
  a Review and commit box shows each alliance's score with its breakdown, the fouls called and the cards; badges for
  the scoring panels and the line referees; Commit & Post lists who is not done before committing anyway. Match Play
  also shows a line referee badge when any are open. Line referees never hold up the commit or the stack light.
- QR codes: the field app's "Screens on the field Wi-Fi" has Head referee and Line referee; Setup > Displays has
  them and one per scoring panel of the game, and says when a login is needed.
- The Panel menu says "Line Referee"; the line referee's home-screen manifest opens the line referee panel, and
  neither is locked to landscape any more.

**Checked.** New tests `TestRefereePanelLineReferees`, `TestRefereePanelRole`, more in `TestSetupDisplays`;
`go test ./...`, `go vet` and gofmt pass. In headless Chromium against `-dev`: two line referees (iPhone 13 and
Pixel 7 sizes) and a head referee on a 1180 px tablet through a test match: the name prompt, calls credited by name,
only one's own fouls editable, Done, the head referee's review and badges, and the commit confirmation listing who
is not done. Not tried on real phones on the field Wi-Fi.

## 2026-12-08 Review of the whole system, mode switching first

David asked for a check of everything, mainly how the field moves between modes. Read: all of `fieldctl/` and
`cmd/galaxia-field/` (the controller, the plan's steps, the radio, firmware, switch drivers, preflight, the network
map's Apply, the server), the driver station app's use of the field's state and its stop panel, and Galaxia's side
of driver station control (`web/setup_field.go`, `field/driver_station_connection.go`). The rest was checked by
running it: gofmt, `go vet` (also with every analyzer on for the packages written for Galaxia), `go test -race
./...`, and every GET page of `galaxia-fms -dev`; the practice queue's public join, the match log file pages and the
device WebSocket's keep-alive were read for what they accept.

**Fixed (all in the field app unless said)**
- A mode change could start in the middle of a match and flash the radio or move the VLANs under six robots.
  Galaxia's `/setup/field/status` now says `matchRunning` (countdown or in match); the field app shows it as the
  mode's blocker and refuses the change. Running the current mode again stays allowed.
- Blockers were only shown on the page: `Start` did not check them, so the driver station app, or a page a few
  seconds behind, could start a change that set the address, had David click through the switch's VLANs, and only
  then failed for a missing firmware file. `start` refuses now, before anything is touched (Undo too).
- A missing firmware file blocked FMS mode <-> FMS mode with the driver stations in control, which never flash.
  The blocker is skipped when the radio already runs the mode's firmware.
- The switch step trusted the mode it remembered setting over the switch: going between two modes with the same
  VLANs was skipped even if the switch no longer had them. A switch the app can read is read first. Done pressed
  while it still reads differently is logged in the step.
- A mode change could start while the Network tab's Apply was sending the switch another layout (the other way
  round was already refused).
- Cancel pressed after the last step had finished (during the final look at the field) marked a finished change
  "cancelled" and offered to put it back.
- Done pressed with nothing waiting stayed in a queue of four; a fifth press hung its request for good, and an old
  press could answer a later step. It is dropped now.
- Setup and firmware uploads are refused while a change runs (the steps hold the profile as it was).
- `StopFms` (a mode with `fms: stop`; none of the default modes) asked Galaxia to close and reported success
  whatever happened; started without a window it never closed. It now waits, ends it, and fails if it still answers.
  `StartFms` stops waiting when the change is cancelled.
- The page offered "Fix it in Setup" for every blocker; only for a firmware one now.
- `TestDirectorRecordsEachMatch` (OBS) failed now and then under the race detector: it read the scene list a moment
  before the first read of OBS came back. The fixture waits for it. No bug in the director.

**Found, not changed**
- The field profile is one struct shared by the watch loops and the Setup handlers without a lock; saving Setup
  swaps it in place while a loop may be reading it. Rare, local only, and a crash would need bad luck; a proper fix
  is a lock or a copy per save.
- In normal mode `radioMatches` takes any ordinary firmware as normal mode, so the field shows Normal mode even if
  the field radio is in robot radio mode rather than access point mode (running the mode again puts it right).
- Printing a PDF report holds the arena for about 170 ms (logged by the arena itself); avoid it during a match.
- No key is set on the field app by default, so any computer on the field network can ask for a mode change
  (documented; the Network tab or a key closes it).

**Checked.** New tests: `TestModeChangeRefusedDuringMatch`, `TestModeChangeRefusedWithoutFirmware`,
`TestConfirmWithNothingWaitingDoesNotPileUp`, `TestModeChangeRefusedWhileNetworkIsApplied`,
`TestSwitchReadBeatsRememberedMode`, `TestSetupIsNotSavedDuringAModeChange`, `TestFieldStatusMatchRunning`.
Not tried on the field: none of this was run against the real VH-109 or the ProCurve.

## 2026-12-07 A start button that lets the match start

David asked for an option where a device or button must be pressed before a match can start.

- Settings > Field has **Require the start button** (`StartGateEnabled`, off by default and for existing records).
  While it is on, "the start button on the field has not been pressed" is a start condition, so Start Match stays
  off until it is pressed. Match Play shows a Start Button badge (Not pressed / Pressed) while it is on.
- The button is any field device input bound to the new field action `start_gate` ("let the match start (start
  button)" on the Bindings page, or the field app's new "Ready-to-start button" recipe). It starts nothing itself.
  The ready-made ESP32 and Pi devices in `field-devices/` work as it, with their `button` channel; so does a phone's
  hold button on `/panels/element` (a phone still cannot start a match). A device bound to `start_match` counts as a
  press first and then starts the match.
- A press counts only before a match, for the loaded match: starting the match (the countdown) uses it up, and
  loading or resetting a match takes it back. Outside that, or with the option off, a press is refused on the device.
- Output bindings see `start_gate.on` and `start_gate.pressed`, so a lamp in the button can light while it waits.

**Checked.** New tests `TestStartGate`, `TestStartGateDevices` (field), `TestSetupSettingsStartGate` (web),
`TestStartGateRecipe` (fieldctl); `go test ./...`, `go vet` and gofmt pass. In headless Chromium against `-dev`:
turned on in Settings, a virtual device's button bound to `start_gate`, Start Match off until the button was pressed,
on after, and the badge back to Not pressed once the match started. Not tried with a physical button on the field.

## 2026-12-07 The three Windows programs are desktop apps

David said the apps looked like a web browser and asked for real desktop apps. The field and driver station apps
opened Edge in app mode (Edge's title bar, icon and menu), and Galaxia FMS opened nothing: a console and a browser tab.

- New package `desktop/`: a native window per page on Windows, drawn by WebView2 through `github.com/jchv/go-webview2`
  (pure Go, so the cross-build from Linux still works without cgo). Each app's own icon, title and taskbar entry; no
  browser bar or tabs. Browser data goes to `%LocalAppData%\Galaxia\<program>`. Without the WebView2 runtime it falls
  back to Edge or Chrome app mode (moved here from `fieldctl/appwindow.go`).
- **Galaxia FMS** opens its own window (1440x900, centred) once its web server answers; `-no-window` keeps it
  without. Started by a double-click, the field app or `start-simulation.bat`, it lets go of its console and logs to
  `galaxia-fms.log` beside the database; from a Command Prompt it keeps logging there, and `game ...` is unchanged.
- **Closing** a main window closes its program after a Yes/No question (the title bar X and Alt+F4 only; the field
  app's `taskkill` of Galaxia FMS is not asked). The question says when a match or a mode change is running.
  Before this, the field and driver station apps ran on with no window after it closed.
- **A second start** brings the open window to the front.
- Driver station app: the stop panel and the Identify screens are native windows too (the panel keeps its title,
  so arranging finds it as before).
- **Icons and names in the .exe files**: `tools/winres` (a module of its own) writes `rsrc_windows_amd64.syso` for each
  program from `tools/winres/icons/` (field and DS icons from the project files; a new FMS icon, a sun with a red and a
  blue orbit, in place of Cheesy Arena's logo), with the product name, version and a per-monitor DPI manifest. The
  release workflow runs it before building. `start-simulation.bat` no longer opens a browser tab for Galaxia FMS.

**Checked:** `go test ./...`, `go vet` (also with `GOOS=windows` for the new code), gofmt; the three Windows builds
carry the icon, version and manifest resources (read back with pefile). **Not checked:** the windows themselves on
Windows (no Windows here); David is trying the builds.

## 2026-12-08 OBS setup guide inside the app

David asked for the OBS and streaming instructions in the application, so an operator at the field does not need the
docs folder.

- New page **Setup → OBS and Streaming → Setup guide** (`/setup/obs/guide`, `templates/setup_obs_guide.html`): the
  whole of `docs/obs-and-streaming.md` (setting up OBS, scenes and sources, connecting Galaxia, what happens in a
  match, streaming to YouTube, internet on the field network, other ways to record), with a contents list beside it
  and links back to the OBS page, Display Configuration and Webhooks. The OBS page has a **Setup guide** button next
  to its title, and its introduction links there instead of naming the docs file.
- The doc says the guide is also in the app; the two are to be changed together.

**Checked:** `go test ./...`, `go vet`, gofmt; both pages in a browser against `-dev`.

## 2026-12-09 Audit: fixes found by running everything

David asked for a look over the repo and fixes. Build, vet, gofmt and `go test ./...` (also with `-race`) were already
clean, so the search was by staticcheck and the shadow analyzer, a headless crawl of every page of Galaxia FMS and of
the field and driver station apps, a whole practice match from the queue to Commit & Post, and simulated mode changes.

- **Load Match could fail silently.** In the match play websocket, `loadMatch` for a real match declared a new `err`,
  so an error from `LoadMatch` (a match started while the Nexus lineup was fetched, a database error) never reached
  the operator. Now it is shown. Test `TestMatchPlayLoadMatchReportsFailure`, which hangs without the fix.
- **The simulated field now has the 1700-24.** With the ProCurve 1700 driver (David's switch, and the default for a new
  profile), `-simulate` still pretended to be a command-line ProCurve 2810 and "sent" 37 commands. It now acts like
  the 1700: the change shows the clicks for the switch's page and waits, a pretend person makes them about 15 seconds
  later, and the app reads them back as it would over SNMP. Test `TestSimulatedHP1700IsSetByHand`.
- **Backup Teams report before alliance selection** answered "Internal server error". It is in the Report menu all
  event, so it now answers 409 with "available once alliances have been selected". Test
  `TestBackupsReportBeforeAllianceSelection`.
- **Every page logged a console error** ("unload is not allowed"): the websocket library closed its socket on
  `unload`, which Chrome no longer allows. It uses `pagehide` now.

**Checked:** `go test ./...`, `go vet`, gofmt, the Windows build; the crawl again (no console errors left but the
Twitch display's own); a simulated change to FMS mode waited at the switch step and went on once the VLANs read right.
Not found broken: the practice match flow, the start gate, referee and queue pages, the field and DS app pages.

## 2026-12-09 Audit, second pass

David asked for a deeper look. Besides reading code, this pass ran the device SDK suites (Python, MicroPython, the
Arduino library on the host), shellcheck over the mock SystemCore kit and the Pi device, and the device tests
hundreds of times over with the race detector.

- **A device that connected again at once could miss its outputs** (and was why main's race-detector job failed
  after the first audit). When a device's connection closed, the broker library told the transport before it
  cleaned up, and the clean-up removes the client from its list by id: a device back in that moment (as one is,
  right after it is approved, or on flaky Wi-Fi) was removed with it, and what was published until the
  housekeeping repaired it a second later was lost. Outputs go out only when they change, so a lamp could stay wrong
  until its next change. A new connection now waits up to 250 ms for that clean-up; the housekeeping's repair also
  catches a client missing from the list and sends it its retained outputs again. `TestMqttDevice` failed 17 times
  in 400 runs before and passed 300 of 300 after; new test `TestMqttRepairResendsRetainedOutputs`.
- **Driver station stop panel**: after the link to the FMS dropped, the panel kept the dead connection, and its
  hello was written outside the lock that every other write takes. It now lets the connection go and writes under
  the lock. New test `TestStopPanelThroughFms` (the panel's first).
- **Match Play timeouts**: a timeout of zero, negative or absurd length is refused ("from 1 second to 24 hours")
  rather than ending at once.

**Looked at and found sound:** escaping of what anyone on the network can type (practice queue notes, line referee
names, device names), the field app's and the DS app's guards against other web pages, the mock SystemCore scripts,
the practice queue, the start gate, the countdown and abort paths.
**Checked:** `go test ./...`, `-race` on the changed packages, `go vet`, gofmt, the Windows build.

## 2026-12-09 Mock SystemCore: one-step setup from the image, and the voltage's way to the field

David asked to give an image file "or whatever you need" and have the Pi come out configured, and how the voltage
reaches the Driver Station.

**Done**
- `cmd/galaxia-sc-setup` (`galaxia-sc-setup.exe` in releases, and in the kit's zip): takes the FIRST SystemCore
  image (`.img`, or packed as `.xz`, `.gz`, `.zip`) or the boot drive of a card it was written to, plus the team
  number and the HAT's crystal, asked for when not given. It writes a copy of the image (the original is never
  changed) whose boot partition has a `galaxia` folder with the kit, the answers (`setup.txt`) and a script, and
  `cmdline.txt` words (`systemd.run=`, as Raspberry Pi Imager uses) that make the Pi run the script once at its
  first start. The program carries the kit and the voltage program inside. Writing into the image's FAT partition
  is its own small code (`fat.go`: FAT16 and FAT32, short names only), since no ready partition is at hand on
  Windows.
- `mock-systemcore/firstboot.sh`: that script. It takes the words out of `cmdline.txt` first, installs the kit with
  `install.sh`, logs to `galaxia/setup.log` on the card, and has the next start leave `galaxia-sc check` as
  `galaxia/check.txt` there, so the result is readable on any computer without logging in to the Pi.
- Voltage: `galaxia-sc check` now names who reads `/sys/battery` (NetworkTables lists a topic's readers) and warns
  when nothing does, which is the test of whether the image's Driver Station link passes it on. And a fallback in
  the arena (`field/robot_voltage.go`): when a linked robot's Driver Station reports 0 V, the FMS reads
  `/sys/battery` from the robot itself at 10.TE.AM.2:6810. It connects only then and hangs up when not needed.
- `nt4.NewTestServer` moved out of the client's test file so that the field's test can use it.

**Checked.** `go test ./...`, go vet and gofmt pass. New tests: the FAT code on FAT16 and FAT32 volumes (write,
replace, folder growth, full volume), each checked with `fsck.fat` where it is installed; images with an MBR and
with a GPT; packed images; the first-start script run into a scratch folder (with Windows line ends in the
answers, without a HAT, and failing); the arena taking 12.5 V from a stand-in robot. By hand: images made with
`mkfs.fat` and filled with `mtools` (long names, 90 files) were prepared and read back with `mtools`, and the
other files were unchanged; systemd's own generator turned the `cmdline.txt` words into the expected unit; the
check's "read by" against a real ntcore server.

**Not checked.** Still nothing on a real Pi, and not with the real SystemCore image, which could not be downloaded
here: that its boot partition is at `/boot/firmware` or `/boot` and that its systemd honours `systemd.run=` are
assumptions (the fallback is running `setup.sh` by hand, as the README says). The Windows build of the setup
program compiles but was only run on Linux. Whether the FMS computer can reach port 6810 on a robot in FMS mode
depends on the field's routing, which was not tried.

## 2026-12-09 Mock SystemCore: nothing depends on the CANivore's name

David's CANivore is not called `reefmaster` (the name in his earlier bring-up notes) and he does not remember its
name. The kit never used the name, only the README did. The README now tells robot code to use `new CANBus("*")`,
Phoenix 6's way of saying any CANivore, and `galaxia-sc check` (so `check.txt` on the card too) prints what the
plugged-in CANivore tells the Pi over USB: its product text, serial number and CAN interface.

**Checked.** shellcheck, and the check and status commands run on a computer with no CANivore. **Not checked:**
with a CANivore attached, so what its USB product text holds is not known yet.

## 2026-12-09 Mock SystemCore: fitted to the real image

The SystemCore image could be downloaded after all (LimelightVision/systemcore-os-public, 2027.0.0-beta15, the
`cm5` zip), and it is not laid out like a Raspberry Pi OS, which the one-step setup had assumed:

- The card has a small partition that picks the system, a boot partition for each of two systems (A and B) and
  the root file systems behind them. Nothing mounts a boot partition, so `/boot/firmware/galaxia/setup.sh` was
  never going to be there. The `cmdline.txt` words now also mount the partition (its number is known from the
  image, `root=` gives the card's device name) and run the script from `/mnt`. `install.sh` finds the boot
  partition of the running system itself, and the first check mounts it to leave `check.txt`.
- `config.txt` sets up the board's five MCP2518 controllers on SPI1 to SPI3 and I2C1 on pins the HAT uses (GPIO 7,
  8, 9, 10, 11 and 25) and has `dtparam=spi=off`. The installer comments those lines out (`#galaxia#`) before it
  adds the HAT's.
- `limelight_canbusprocess.service` configures can_s0 to can_s4 as real controllers, fails on a virtual bus and
  restarts every 5 s, taking the real buses down each time; `limelight_canbuswatchdog.service` goes with it. The
  installer switches both off (and back on at uninstall). `robot.service` waits 15 s for five buses in state UP,
  which a virtual bus never reports; a drop-in clears that.
- Voltage: `MrcCommDaemon` has only subscribers for numbers and names `/sys/battery`, so it reads that topic, as
  assumed. `limelight_iodaemon` may publish it too; the check names every publisher and says what to do then.

**Checked.** The setup program on the real zip: the prepared boot partition passes `fsck.fat` and its other files
are unchanged. The image's `/etc/systemd` and `config.txt` were copied out and the first start run against them
in a scratch folder; systemd's generator on the image's `cmdline.txt` with the new words. New tests with the
image's `config.txt` lines and services. `go test ./...`, vet, gofmt, shellcheck.

**Not checked.** A start on a real Pi. The 2027.1.0 images David will use could not be found from here (only
beta15 was reachable), so that they are laid out the same is an assumption. What `limelight_iodaemon` and the
other image services do on a Pi without the board's hardware is unknown.

## 2026-12-09 Driver station link in the one-computer simulation

David ran `start-simulation.bat` and Match Play showed team 5987's DS box grey. The FRC and FIRST Driver Stations
look for the FMS at 10.0.100.5 only, and his computer has no such address, so the driver station never connects
(Galaxia with `-dev` listens on every address, but nothing reaches it). `tools/simulation-address.ps1` adds
10.0.100.5 to the adapter with the default route (as administrator, active store only, skip-as-source, /32, DHCP
coexistence turned on where the adapter uses DHCP) and `-Remove` takes it off; `start-simulation.bat` runs it first,
and the release ships it beside the .bat. Not tried on Windows from here.

## 2026-12-09 Robots in "driver stations in control" mode

In the simulated field app, set to FMS mode with the driver stations in control, Robot 5987 showed "Trying to
connect: waiting for team 5987's driver station to connect to Galaxia" and never got further. In that mode Galaxia
turns driver stations away on purpose, so it can never see them, on the real field too. The robots' links are now off
in that mode, with the reason. The simulated field app's map is pretend (it does not see the real Driver Station);
the docs now say to look at Match Play for that. Test: `TestRobotsAreOffWhileDriverStationsAreInControl` (fails
before the change); `go test ./fieldctl ./cmd/...`.

## 2026-12-09 Every status, check and message, in every mode

David asked to go through all the apps for more of the kind of bug found in the simulation today (states that can
never resolve, messages that mislead, assumptions that hold in one mode only). Fixed:

- **Normal mode with Galaxia left running** (field app). Galaxia still had the match loaded, so its teams showed as
  robots waiting for their driver stations for ever, though in normal mode the driver station talks to the robot
  directly. Only stations whose driver station did reach Galaxia are followed in a mode that does not start it. The
  simulated field now reports what the real one does there (the teams with nothing linked).
- **Stops in normal mode** (driver station app). With Galaxia left running, the stop panel sent its E-stop to
  Galaxia, which does not drive the robot in that mode. It now uses the Driver Station's space bar unless that
  station's driver station is connected to Galaxia.
- **Finding the field app** (driver station app). The field computer's beacon goes out from each of its addresses
  (10.0.100.5 and the radio's 192.168.69.5), and the app took one at random. It now keeps the one that answered,
  prefers its own networks, and tries the next when one does not answer. With nothing heard it says to type the
  address: the beacon does not reach a driver station in a station's VLAN.
- **Driver stations in control** (Galaxia, driver station app). A match could never start: every robot counted as
  not connected, as Galaxia turns the driver stations away. A robot now counts once the access point says its
  radio is linked. The stop panel no longer shows Galaxia's "DS not on the FMS / no radio / no robot" there, and
  says why the A-stop is off.
- **Preflight** (field app). The firmware check failed when the radio already ran the mode's firmware, which the
  change does not flash. Galaxia's network settings (which the change sets) and a closed firewall (which the change
  goes through) were "problems that would stop the change"; they are notes now, with their fixes.
- **Field app pages**. The Screens tab read the driver station address under a key the profile does not have, so
  its QR codes always used 10.0.100.5:8080; the guide's port 9 and addresses come from the profile now.

New tests (the first was seen to fail before its change): `TestNoStationRobotsInNormalModeWithGalaxiaLeftRunning`,
`TestStationsInUseKeepsADriverStationThatReachedGalaxiaInNormalMode`, `TestPollFieldFindsTheAddressThatAnswers`,
`TestStopsGoThroughTheFmsOnlyWhereItEnablesTheRobot`, `TestMatchCanStartWithDriverStationsInControl`,
`TestPreflightNeedsNoFirmwareFileForTheFirmwareTheRadioRuns`. gofmt, vet, `go test ./...`, the race detector on
fieldctl, field and the driver station app, the Windows build and the JS tests.

**Not checked.** None of this ran on the real field from here. That a driver station in normal mode never reaches
Galaxia at 10.0.100.5 is how the networks are laid out, not something seen.

## 2026-12-09 Fourth pass: starting Galaxia, the access point, stops that reach no robot

- **Starting Galaxia** (field app). If Galaxia closed as it started, the change waited 30 seconds and said its page
  did not answer. It now says so at once, and when this computer lacks 10.0.100.5 (the address Galaxia listens for
  driver stations on: cable out, switch off) it says that.
- **A hand-set switch the app cannot read** now says once, in the step's log, that only Done goes on.
- **Access point not answering** (Galaxia). Each station kept the last "radio linked" it reported, which the
  pre-match check and, with the driver stations in control, the start conditions go by. Now cleared.
- **Team E-stop display with the driver stations in control** (Galaxia). Its buttons looked armed, but Galaxia's
  stops reach no robot in that mode. Now greyed, with a banner.
- **Driver station app**: a "Stop panel:" problem from FMS mode stayed on screen after moving to a mode whose stops
  do not go through Galaxia. Now cleared.

Tests: `TestStartFmsSaysAtOnceWhenGalaxiaCloses`, `TestStartFmsSaysWhenTheFieldAddressIsMissing`,
`TestGalaxiaServerAddress`, the access point monitoring test, `TestAStopPanelProblemGoesOnceTheStopsLeaveGalaxia`.
gofmt, vet, `go test ./...`, race on fieldctl, network and the driver station app, the Windows build, JS tests.

**Left for David.** Field devices bound to E-stop (an E-stop box) also reach no robot while the driver stations are in
control; the docs say the FMS's stops do nothing then, but nothing on the device itself says so.

## 2026-12-09 Fifth pass: the stop panel's binding

The driver station app's stop panel sent its stops through Galaxia as soon as Galaxia approved it, before the field
app had bound them to the driver station's station. When that binding failed, or the station or the FMS changed,
an E-stop went to Galaxia and reached no robot while the panel said "Stops go through Galaxia FMS to R1". Stops now
go through Galaxia only once the binding is made; until then the E-stop is the Driver Station's space bar and the
panel says it is waiting for Galaxia to bind it. Tests: the stop panel test (approved but unbound is not the FMS
route), `TestJoiningBindsTheStopsAndAgainAfterTheFmsChanges`. gofmt, vet, `go test ./...`, race on dsctl and the
driver station app, the Windows build, JS tests.

## 2026-12-09 Sixth pass: off links and the adapter check

- The field app called every link it does not follow "Not needed now", including a robot whose driver station is in
  control and the devices' Wi-Fi on a switch it cannot read, which are needed. Off links now say "Not watched now",
  beside their reason.
- The adapter preflight said `There is no adapter called ""` when none was chosen; it now says to choose one.

Checks: gofmt, vet, `go test ./...`, race on fieldctl, the Windows build, JS tests. One full run had a failure in
the web package that did not come back in 13 more runs (alone and in full runs); its output was lost, so it is not
known which test it was. The web package is not touched here.

## 2026-12-09 Seventh pass: tests that failed now and then

The web package failure seen once in the sixth pass came back under load: the team E-stop display tests read the
next arenaStatus after a stop and then checked the station, but a status already on its way (a match starting sends
several) could come first. They now wait for the station's stops to change. The product was right. Under load
(other packages' tests running beside it): the web package 30 times at 1, 2 and 4 CPUs, and every other package 10
times at 1 and 4 CPUs, all pass.

## 2026-12-09 Eighth pass: the firewall on the driver station computer

The docs said to let the field app through Windows' firewall on private networks. A field network has no internet,
so Windows usually counts it as public, where such an app is blocked; the driver station app, which listens for the
beacon, has the same problem on its own computer, and its "not found" message did not mention it. The docs now say
to allow public networks too, for both apps, and the message names the firewall. Field device code, the Python
SDK's reconnects and the field app's Galaxia login errors were read and left as they are.

## 2026-12-09 Ninth pass: a robot's stages

In the field app, a robot's stages (driver station, robot radio, robot code) hid everything after the first one not
done, so a robot switched on before its driver station showed its radio as waiting though the field radio had it.
Each stage now shows what it is. Test: `TestRobotStages`. gofmt, vet, `go test ./...`, the Windows build.

## 2026-12-09 Tenth pass: the radio's team on Setup

Emptying the team number on the field app's Setup saved team 0, and normal mode then asked the radio for team 0's
network at the next change, which no robot radio joins. Setup now refuses a team number outside 1 to 25599 and a
WPA key outside 8 to 63 characters (`ValidateEdit`); a profile already on disk is not refused for them, so the app
still starts. Test: `TestValidateTheRadiosTeamNetwork`. The field app's pages were also checked for keys read under
the wrong name (the Screens tab bug of the third pass); none were left.

## 2026-12-09 Eleventh pass: a match started a moment ago

The field app refuses a mode change while a match runs, but went by the match state of its last look at the field,
a few seconds old: a change pressed just after a match started would flash the radio and move the VLANs under its
robots. Starting a change now asks Galaxia at that moment. Test: `TestAMatchStartedSinceTheLastLookStopsAChange`
(fails before the change). gofmt, vet, `go test ./...`, the Windows build.

## 2026-12-09 Twelfth pass: driver station connections

Galaxia read each new driver station connection's first packet on the accepting loop, so a connection to the driver
station port that said nothing (a port scan, a program that is not a Driver Station) held every driver station
behind it for the 5 s read timeout. Each is now read on its own. A lasting error accepting connections or reading
UDP no longer spins a core, and a closed UDP socket ends its loop. Test:
`TestASilentConnectionDoesNotHoldUpDriverStations` (5 s before the change). gofmt, vet, `go test ./...`, race on
field, the Windows build.

## 2026-12-09 Thirteenth pass: lost saves, and a quieter sweep

The driver station app ignored a failed save of the field key: it worked until the app closed and was then gone,
with nothing said. It now says so, and its Clear button shows its errors. Test:
`TestAFieldKeyThatCannotBeSavedIsSaidSo`. Also read and left as they are: Galaxia's driver station TCP reads and
packet sizes, the radio firmware upload's timeouts, the ESP32 SDK's reconnects, and the code for TODO notes (none).
Fewer problems are turning up with each pass.

## 2026-12-09 Fourteenth pass: cancelling while the radio flashes

A mode change cancelled after the radio had taken its new firmware said only "Cancelled.", though the radio goes on
flashing and reboots into it; an undo pressed straight after found no radio and failed. The radio step now says that
it is flashing anyway and to wait about three minutes, and the field app's Cancel asks first while it flashes. Test:
`TestCancelWhileTheRadioFlashesSaysItFlashesAnyway`. gofmt, vet, `go test ./...`, race on fieldctl, the Windows
build.

## 2026-12-09 Fifteenth pass: looks at the field that overlap

The field app looks at the field every few seconds, at the end of a change and after Setup is saved, and these could
overlap: a slower look started earlier could put back the mode it saw over a later one's, so a finished change could
show the old mode for a few seconds. Looks now take turns. No new test (the overlap depends on timing); the fieldctl
and field app tests pass with the race detector. Not changed, noted: Galaxia does not know when the field app is in
the middle of a mode change, so a match can be started on Match Play while the radio flashes; the field app refuses
the other way round.

## 2026-12-09 Sixteenth pass: the simulation's address on the real field

The one-computer simulation adds 10.0.100.5 to the computer it runs on (the driver station computer) until a
restart or `simulation-address.ps1 -Remove`; on the real field that is the FMS computer's address. The driver station
app now warns when it finds the field app on another computer while this one still has the FMS's address. Test:
`TestAddressConflictWithTheFmsComputer`. gofmt, vet, `go test ./...`, the Windows build.

## 2026-12-09 Seventeenth pass: two stop panels on one station

Every driver station app starts on R1, so two left there both stop R1's robot, one of them not its own. When a stop
panel joins, the field app now reports the other driver stations' stop panels bound to that station, and the driver
station app asks for each to be set to the station it plays at. Tests: `TestOtherStopPanelsOnTheSameStation`,
`TestJoiningSaysWhenAnotherStopPanelIsOnTheSameStation`. gofmt, vet, `go test ./...`, the Windows build.

## 2026-12-09 Eighteenth pass: team signs and device lights with the driver stations in control

With the driver stations in control (fms-ds), no driver station reaches Galaxia, yet the team signs still read
"Connect PC" before every match and the field devices' station lights and the event bus never saw a robot
connected. They now go by the robot's radio, as the start conditions already do: the sign reads "No Radio" or
"Ready", and the lights and the bus show the robot connected once its radio is linked. Test:
`TestTeamSign_DriverStationsInControl` (seen failing before the fix). gofmt, vet, `go test ./...`, race on field, the
Windows build. Noted, not changed: the setup save replaces the profile while the controller may read it (rare, on
the field computer only, and refused during a mode change).

## 2026-12-09 Nineteenth pass: a slow page kept an old state

The field app streams its whole state to each open page. A page that fell behind (a phone on weak Wi-Fi) had the
newest states dropped once eight were waiting, so it could keep showing an older one, such as a change still
running, until the next look at the field. A page that has fallen behind now gets the newest state in place of an
older one. Test: `TestASlowListenerGetsTheNewestState` (seen failing before the fix). gofmt, vet, `go test ./...`,
race on fieldctl and the field app, the Windows build.

## 2026-12-09 Twentieth pass: a field app page that stopped listening

A browser tries the field app's live stream again by itself after a dropped connection, but gives up for good when
the answer is not the stream (the app refusing the computer for a while, or anything else answering on its port
during a restart). The page then said "Reconnecting" forever and showed an old state until reloaded. It now starts
over three seconds later. Checked in a browser against the simulation: refused, then back to "Live" once the app
answered again; the page from before the fix stayed on "Reconnecting".

## 2026-12-09 Twenty-first pass: Match Play's driver station banner

Match Play said "Driver stations are in control" only if it was so when the page was loaded. The field app turns
it on and off (fms-ds and back) while the page is open, so the banner could be missing in fms-ds, where the stops
reach no robot, or stay up after. The banner is now always on the page and follows the arena's status. Test:
`TestDriverStationControl` checks it is shown and hidden. gofmt, vet, web and field tests.

## 2026-12-09 Twenty-second pass: the stop panel's A-STOP label

The driver station app's stop panel wrote "Needs FMS mode" under A-STOP while the stops did not go through Galaxia,
but never wrote it back: after the field changed to FMS mode the button was live and still said "Needs FMS mode".
Each button now says again what it does now, a few seconds after the result of a press, and E-STOP says when no
stop is linked. Checked in a browser against the app with the panel's state stubbed: before the fix, "Needs FMS
mode" stayed in FMS mode; after, "Stop autonomous".

## 2026-12-09 Twenty-third pass: a hold that ended still switched

The field app and the driver station app switch modes on a one-second hold. When the mode buttons were drawn again
mid-hold (the radio missing one look, or a change starting from another computer), the button being held left the
page and its fill vanished, but the hold went on out of sight and switched the mode a second later, even if the
button had been let go. A hold now ends when its button leaves the page. Checked in a browser against the
simulation: a full hold still switches; a hold cut by a new drawing switched before the fix and does not now.

## 2026-12-09 Twenty-fourth pass: saves that a power cut could cut short

The field profile (with the radio's, switch's and Galaxia's passwords), the field's health record and the driver
station app's settings (its field key, and the token Galaxia approved its stop panel by) were written over in place,
so a field computer switched off mid-save could be left with half a file. They are now written beside the old file
and swapped in, so the file is always the old one or the new one; should the swap be refused (a virus scanner
holding the file), the file is written in place as before. Test: `TestWriteFileAtomic`. gofmt, vet, fieldctl and
both apps' tests, race on fieldctl, the Windows build.

## 2026-12-09 Twenty-fifth pass: the driver station app closing without a word

The driver station app has no console, and when its settings file did not read (a typo made editing it by hand),
or its port was taken, it ended at once with the reason only in its log: on Windows it just did not open. It now
says why in a message box, as the field app does, and for the settings names the file and what deleting it costs
(approving the stop panel in Galaxia again). Checked by starting it with a broken settings file. vet, dsctl and
app tests, the Windows build.

## 2026-12-09 Twenty-sixth pass: "Connected?" on the team list in fms-ds

Galaxia marks a team as having connected when its robot is linked at a match start, for the team list report's
"Connected?" column. With the driver stations in control it heard from no driver station, so no team was ever
marked. A robot radio linked to the access point now counts there, as it does for starting the match. Test:
`TestSaveTeamHasConnectedWithTheDriverStationsInControl` (seen failing before the fix). gofmt, vet, field and web
tests. Also noted, not changed: Linux builds of the apps (galaxia-ds, galaxia-field, galaxia-fms) are tracked at
the top of the repository; Windows builds them from source, and one of this session's commits (pass 16) updated
the galaxia-ds one by accident.

## 2026-12-09 Twenty-seventh pass: buttons that failed without a word

The field app's setup guide saves on Next, Back and Finish. When the app refused the save (a team number or Wi-Fi
password it does not take), the reason went to Setup's notice, hidden behind the guide, and Next simply did
nothing. The guide now says why and stays on its page. Also made to say their errors: the field app's "Done" on a
switch step set by hand, the Network tab's "I've done it" and its check after Apply on the ProCurve 1700, and the
driver station app's Cancel. Checked in a browser against the simulation with the save refused: before, no word;
after, the reason in red.

## 2026-12-09 Twenty-eighth pass: the mock SystemCore's voltage agent going quiet

The voltage agent logged that it could not reach the SystemCore system server only the first time: after it had
connected, a lost connection and the retries that followed went unlogged, so its log read as if it were still
publishing the battery voltage. It now logs the loss, and the next failure to reconnect. vet, the agent's tests,
the arm64 build. Also run this pass: the whole suite with the race detector, all passing.

## 2026-12-09 Twenty-ninth pass: arranging a minimized or maximized Driver Station

Arranging keeps the FRC Driver Station at its own size and fits Elastic and the stop panel around it, but read that
size before taking the window out of being minimized or maximized: minimized it is a title bar's size, so the
Driver Station was put back as a sliver; maximized it is the whole screen's, so it took half the screen. The
window is now restored before its size is read. vet (Linux and Windows), dsctl and app tests, the Windows build;
not tried on a Windows screen from here, so worth one Arrange with the Driver Station minimized.

## 2026-12-09 Thirtieth pass: robots in fms-ds on the field app

With the driver stations in control, the field app showed every robot as "off" and said Galaxia could not see it,
while Galaxia itself (since the third pass) counts a robot as connected once its radio is linked to the field radio,
and the app had that radio link in hand. The Connections panel, the Network tab and the Health tab now follow each
robot by its radio in that mode: connected once linked, waiting for its radio until then, with a word that the
robot's code and battery show only on its own Driver Station. docs/field-modes.md says so. Test:
`TestRobotsFollowTheirRadioWhileDriverStationsAreInControl`. Found by running the simulated field through normal,
fms, fms-ds and back and reading every status; nothing else there disagreed. gofmt, vet, fieldctl and app tests,
race on fieldctl.

## 2026-12-09 Thirty-first pass: "not as the mode expects"

The field app's "This computer" tile said only "not as the mode expects" when the adapter lacked an address the mode
gives it (the switch's 192.168.2.5, say), without saying which or what to do. It now names the missing addresses
and says that holding "Run the checks again" on the mode sets them. Test: `TestMissingAddresses`; checked on the
simulated field's page. gofmt, vet, fieldctl and field app tests.

## 2026-12-09 Thirty-second pass: "FMS: off" in normal mode

The driver station app showed "FMS: off" in warning colour in normal mode, where Galaxia not running is how it
should be. It now says "off (not used in this mode)" in green there, and keeps the warning for a mode that runs
Galaxia. Checked in a browser: the driver station app against the simulated field in normal mode.

## 2026-12-09 Thirty-third pass: the field app's Galaxia tile in normal mode

As in the driver station app, the field app's Galaxia FMS tile warned "Not running" in normal mode, where that is
expected. It now adds "not used in this mode" and shows no warning there. Checked on the simulated field's page.

## 2026-12-09 Thirty-fourth pass: the switch's last mode, and the simulation writing over it

The field app keeps what it last set the switch to (the mode, and the network rules it sent) in
galaxia-field.state beside its profile. The simulated field, run from the same folder, wrote the same file, so trying
the simulation on the field computer overwrote the real field's record of its switch. The state file is now named
after the profile, as the health record already was: the real field's stays galaxia-field.state, the simulation's
is galaxia-field-simulated.state. Found while checking the "This switch" tile, which also said only "last set to"
a mode: it now warns when that mode's VLANs differ from the current mode's (a change that stopped after the radio,
say) and says how to set them; the two FMS modes share their VLANs and count as the same. Tests:
`TestTheSimulatedFieldKeepsItsOwnState`, `TestSwitchBehind`; checked on the simulated field's page. gofmt, vet,
fieldctl and field app tests, race on fieldctl, the Windows build.

## 2026-12-09 Thirty-fifth pass: the simulation's log in the real field's

Like its switch record before the last pass, the simulated field wrote its log into galaxia-field.log beside the
real field's, so a session of trying things filled the real field's log with pretend radios and switches. The log
is now named after the profile: the real field's stays galaxia-field.log, the simulation's is
galaxia-field-simulated.log. docs/field-modes.md says so. Checked by starting the simulated field; vet, the field
app's tests, the Windows build.

## 2026-12-09 Thirty-sixth pass: the field app's address typed in the driver station app

When the driver station app cannot hear the field app's beacon (a station's own network in FMS mode), it asks for
the field app's address. Typed as "10.0.100.5" it tried port 80 and said the field app did not answer; pasted as
the page's address ("http://10.0.100.5:8770/") it made "http://http://..." and failed the same way. Either form now
works: the scheme and path are dropped and the field app's port 8770 is added when none is given, both when typed in
the app and when written by hand in galaxia-ds.yaml. Test: `TestNormalizeFieldAddress`; checked with the driver
station app given "127.0.0.1" finding the simulated field app. vet, the app's tests, the Windows build.

## 2026-12-09 Thirty-seventh pass: the field address box shows what the app will use

Following the last pass, the driver station app's field address box now shows the address as the app tidied it
("http://10.0.100.5/" saved becomes "10.0.100.5:8770"), so what it will try is on screen. Checked in a browser.
Also run this pass: the web, field and fieldctl tests three times over, all passing.

## 2026-12-09 Thirty-eighth pass: finding the field app without its beacon

The driver station app finds the field app by its UDP beacon, a broadcast that a station's own network in FMS mode
does not pass and that Windows' firewall drops on a public network (the field network, having no internet, usually
is). Then it found nothing until the address was typed in, though the FMS computer is at its usual 10.0.100.5 and a
station's network routes to it. With no beacon heard it now tries 10.0.100.5:8770 itself; if that does not answer
either, it says what it said before, about typing the address and the firewall. Test:
`TestWithNoBeaconTheFmsComputerIsTried`. vet, the app's tests with the race detector, the Windows build.

## 2026-12-09 Thirty-ninth pass: Windows answering in another language

Setting the field computer's addresses read netsh's English messages to tell a harmless "already exists" from a
failure, and "requires elevation" from other errors. A Windows in another language (Hebrew, say) words both
differently, so an extra address the adapter already had failed the step, and a field app not running as
administrator showed netsh's own message rather than how to fix it. Now an address that failed to add counts as
done when the adapter has it, and the app asks Windows whether it runs as administrator instead of reading the
message. vet on Linux and Windows, fieldctl tests, the Windows build; not run against a localized Windows from here.

## 2026-12-09 Fortieth pass: a newer firmware image sent with the old checksum

With no checksum pasted and no `.sha256` beside an image, the app sent the built-in checksum of the release it
knows (practice AP 1.2.9, radio 2.0.1) whatever the image was. A newer image dropped in the firmware folder was
picked first, by name, and sent with the old checksum, which the radio refuses after the upload; the "Radio firmware
file" check called it fine. Now an image whose name gives another release needs its own checksum, and the check
says so before a change starts; of several images the folder search takes the newest one whose checksum is known,
and Setup still names the file it found. Test: `TestFirmwareOfAnotherReleaseNeedsItsChecksum`. gofmt, vet, the
fieldctl and app tests, the Windows build.

## 2026-12-09 Forty-first pass: a timer page opened mid-match played the start sound

The practice timer plays a phase's start sound when it sees the phase begin. A page that opened (or reloaded) while
a match was running, a phone joining in teleop say, took the phase it found as just begun and played its start
sound at that moment; a page that saw a resume partway into a phase did the same. Now a page that first sees the
match more than 1.5 s into a phase stays quiet until the next phase. Checked in the browser against the simulated
field: the page that pressed Start played the start sound, a second page opened 3.5 s in played nothing.

## 2026-12-09 Internet for the field, switched from the field app

David asked for internet on the FMS computer and the field Wi-Fi's tablets and phones, switched on and off in the
field app, with the venue's cable in the switch on VLANs. The venue's cable and the C54's WAN port go on an internet
VLAN (900, ports 23 and 22) in every mode; the C54 goes into router mode with its LAN on the field's addresses
(10.0.100.9), so phones keep reaching Galaxia. The field app turns the FMS computer's internet on and off with two
half-routes to the C54 (10.0.0.0/8 stays pinned to the field radio) and answers the phones' name lookups, passing
them on only while the internet is on and for the phones allowed (Setup, and per device on the Network tab). A port
can be given "The venue's internet" on the Network tab. Turning it on waits for a running match. Setup → Internet has
the steps (ProCurve 1700 clicks, cables, C54 pages) and a test of the switch, routes, router, internet, phones and
field. docs/field-modes.md "Internet for the field". Tests: fieldctl internet_test.go; checked on the simulated
field's page. gofmt, vet (also for Windows), the whole suite, race on fieldctl and the field app.

## 2026-12-09 Forty-second pass: a stop pressed into a link that had silently died

The driver station app's stop panel sends its E-stop and A-stop through Galaxia while it is linked, approved and
bound, and otherwise presses the Driver Station's space bar. It trusted the link until a read failed, which with a
pulled cable or a sleeping FMS computer (no TCP reset) took up to 20 s; a press in that time was written into the
dead socket, reported "sent through Galaxia", and reached nothing. Galaxia sends every device its clock each second,
so now the panel trusts the link only while it has heard from Galaxia in the last 3 s, and drops the link after 3 s
of silence. A press in that window goes to the Driver Station's space bar. Test: `TestStopPanelLetsGoOfAQuietFms`
(an FMS that stops talking with the link still open). dsctl tests with the race detector, five times over.

## 2026-12-09 Forty-third pass: Galaxia with logins on, and no token in the field app

The field app reads Galaxia's devices, bindings and field settings from its /setup/... routes. With logins turned
on, Galaxia sends a request there that has no token it takes to its login page (a redirect, not the 401 its /api/
routes give). The field app followed the redirect and got the login page, so the error read "invalid character '<'
looking for beginning of value" instead of saying to make an API token. Now the field app does not follow
redirects, and a redirect to the login page gives the same message as a 401; with a token set, it says Galaxia did
not take that token. Test: `TestFmsSaysWhenItWantsALogin`. gofmt, vet, fieldctl and field app tests with the race
detector, the Windows build.

## 2026-12-09 Forty-fourth pass: a mode change when Galaxia does not say whether a match is running

Before a mode change the field app asks Galaxia whether a match is under way, since moving the VLANs or flashing
the radio would cut every robot off mid-match. When Galaxia ran but did not answer that (logins on and no token in
the field app, or Galaxia too slow to answer), the field app counted it as no match and let the change go ahead.
Now a change to another mode is refused while Galaxia runs and does not say, with Galaxia's own reason and what to
do (close Galaxia, or fix that). Test: `TestAGalaxiaThatDoesNotSayStopsAChange`. gofmt, vet, fieldctl and app tests
with the race detector, the Windows build.

## 2026-12-09 Forty-fifth pass: console windows flashing up on the field computer

The field app is built without a console (`-H=windowsgui`), so every program it runs without asking Windows to
hide it opens a console window of its own for a moment. The firewall check (two `netsh` runs, each time a mode's
checks run), opening the firewall, and setting the adapter's addresses ran `netsh` that way, so black windows
flashed up, and took the focus, on the FMS computer. They now run hidden, as `arp`, `taskkill` and the internet
commands already did. vet and the build for Windows and Linux, fieldctl tests; not watched on a Windows screen from
here.

## 2026-12-09 Forty-sixth pass: the firewall check read the ports as one string

The "Firewall" check took the field's rules as made only if netsh listed their ports exactly as the app typed them
("8080,8083,1883,8770,1750"). Windows may list a rule's ports in its own order or as a range, and then the check
would warn that the firewall is closed however many times "Open it" was pressed. Now each port is looked for on its
own, in any order or inside a range. Test: `TestFirewallRuleHasPorts`. vet and the build for Windows and Linux,
fieldctl tests; not run against Windows' own netsh from here.

## 2026-12-09 Forty-seventh pass: another web server on Galaxia's port counted as Galaxia

The field app took any answer at Galaxia's address as Galaxia running. On a Windows computer another program often
holds port 8080; then the field app never started Galaxia ("already running"), and every later step failed with
errors about Galaxia's answers. Now only Galaxia's own answers count (its JSON list of games, or its JSON refusal
when logins are on), and starting Galaxia while another program answers there says so: close it, or give Galaxia
another port. Test: `TestProbeFmsKnowsGalaxia`. gofmt, vet, fieldctl tests with the race detector, Windows build.

## 2026-12-09 Forty-eighth pass: the simulated radio's ordinary firmware version

Run through fms, fms-ds and normal on the simulated field, every step done and every link as expected, but in
normal mode the simulated radio said it ran ordinary firmware "1.2.9", the practice access point's release, where
the real field runs the ordinary VH-109 firmware 2.0.1. It now says the release the app knows for that firmware.
fieldctl and field app tests.

## 2026-12-09 Forty-ninth pass: the field key read without the lock in the driver station app

The driver station app polls the field app every 1.5 s and sends the field key with each request, reading it from
the settings without the lock that the page's "field key" save writes it under. A key typed while the field was
polled was a data race (the race detector shows it; at worst a torn read of the key). It is now read under the lock.
Test: `TestTheFieldKeyChangesWhileTheFieldIsPolled`, which fails with the race detector before the fix and passes
after. DS app and dsctl tests with the race detector, vet, the Windows build.

## 2026-12-09 Fiftieth pass: "needs FMS mode" said in FMS mode

A run of the simulated field app and the driver station app, both built with the race detector, through fms,
fms-ds, normal and fms again (mode changes sent from the DS app, field key saves, panel reads, A-stop presses):
no data race in either. It showed one wrong message: with the field in FMS mode but the stop panel not linked to
Galaxia (Galaxia not answering at its driver-station address, or the panel not approved yet), an A-stop answered
"an A-stop needs the field in FMS mode", and the panel's A-stop button said "Needs FMS mode". Now the press says
what is missing (the link, with Galaxia's error, or the approval), and the button says "Waiting for the link to
Galaxia". Test: `TestAnAStopSaysWhyGalaxiaIsNotLinked`; the press and the panel page checked against the
simulated field.

## 2026-12-09 Fifty-first pass: the field's cables, in one table

David asked for a couple of passes on the cabling instructions. What the app said about cables was spread out and
partly wrong: Setup → Switch ports said to keep this computer and the switch "in VLAN 100", while on David's
ProCurve 1700 the field network is VLAN 1 (the Switch card above it said so); the port fields were named "AP", "FMS"
and "DEVICES"; nothing said which port the driver station computers, the radio or this computer go into, except
the devices' Wi-Fi on the guide; and that guide page told an access-point-mode router to hand out addresses even
when Setup → Internet had made it a router. Now:
- `Profile.Wiring()` makes the cabling from the profile: each port, what plugs into it ("Red 1 driver station
  computer", "VH-109 field radio", "This computer", the Wi-Fi's LAN port, and with the internet set up the venue's
  cable and the router's WAN port, plus ports named on the Network tab), and its VLANs in each mode.
- Setup → Switch ports shows it as a table (the card is full width now) with names for the port fields, and the
  first-run guide has a Cables page with the same table.
- Notes under it: other ports are on the field network; the switch's own address is in that VLAN only; in normal
  mode a driver station on DHCP can get the Wi-Fi router's address instead of its team's (give it 10.TE.AM.5).
- The guide's Wi-Fi page says router mode and both cables once the internet is set up.
Test: `TestWiringFollowsTheProfile`. Checked in the browser on the simulated field: the guide page and the Setup
card, no page errors. docs/field-modes.md says where the table is.

## 2026-12-09 Fifty-second pass: the rest of the cabling words

The second wiring pass, against the cable table of the last pass:
- The radio messages said "plugged into the access point port" and "in its port", which could mean either end. They
  now name the switch port from the profile ("is it powered, and its cable in switch port 7?"), in the mode change
  and in the checks.
- The Network tab's map named the stations', radio's, this computer's and the Wi-Fi's ports, but not the internet's
  two: with the internet set up they are now "Venue's internet" and "TP-Link Archer C54 WAN", as the table says.
- docs/field-modes.md: plug one of the Wi-Fi router's LAN ports into port 9 (not "it"), and the note about normal
  mode's station ports sharing the field VLAN.
- The 1700's mode-change clicks and Setup → Internet's steps already name the same ports and VLANs as the table
  (checked against the default and the internet profile); left as they are. Which of the VH-109's own ports the
  switch cable goes into is not said anywhere, and is not guessed here: Vivid-Hosting's port map is the source.
The duplicate station-name helper from the last pass was replaced by the one the map already had. fieldctl and
field app tests, gofmt, vet.

## 2026-12-09 Fifty-third pass: the driver station app says where its cable goes

Following the wiring passes: the driver station app chooses its station (R1 to B3) but said nothing about which
switch port that station is, so at the field the cable was a guess or a walk to the FMS computer's Setup. The field
app's state now carries each station's switch port (`stationPorts`, from the profile), and the DS app shows, under
the station buttons, "Plug this computer's network cable into switch port 6, the B3 driver station port." Checked in
the browser with the simulated field: R2 says port 2, B3 port 6, no page errors. fieldctl and app tests, gofmt, vet.

## 2026-12-09 Fifty-fourth pass: the practice timer's sounds play once

The field app's practice timer (normal mode) played the match's end sound twice at once when the last phase ran
out: once as the phase ended and again as the match finished. Pressing Start also always beeped, even with "Sound
here" unchecked, on top of the first phase's start sound. The end now plays once, and Start only unlocks the page's
audio silently. Checked in the browser against the simulated field with the phases shortened to 1 s: before, the
sounds were start, end, resume, end, end plus a beep; now start, end, resume, end. App tests, node tests, gofmt, vet.

## 2026-12-09 Fifty-fifth pass: a steady robot battery keeps its voltage

When a Driver Station reports 0 V, Galaxia reads the robot's own `/sys/battery` from its SystemCore. It threw that
reading away 2 s after the last value arrived, but NetworkTables only sends a value when it changes (ntcore leaves
out a value equal to the last one), so a battery that held steady showed 0 V in the field and the logs. The reading
now holds while the connection to the robot lasts and is cleared when it ends; the connection's own time checks
notice a robot that goes away. New test: one value and then silence still reads 12.25 V after 2.5 s (it read 0 V
before). Full tests, race on field, gofmt, vet, Windows build.

## 2026-12-09 Fifty-sixth pass: no battery voltage without the robot

When a robot's link dropped while its Driver Station stayed connected (a brownout, a radio dropping), Galaxia kept
the last voltage it had. The field monitor went on showing it, and the match log, the team's logs and the replay's
scrubber recorded that number for every second the robot was gone. The voltage is now 0, which every display and
report already takes as no reading, whenever the Driver Station says the robot is not linked (it already was when
the Driver Station itself went). New test: robot linked at 12 V, then the robot goes and the DS stays: 0 V (12 V
before). Full tests, race on field, gofmt, vet.

## 2026-12-09 Fifty-seventh pass: the driver station app reads a station typed by hand

galaxia-ds.yaml can be edited by hand, and a station written as `r2` (or with spaces) was taken as it was: no
station button lit, the switch-port line named a blue port (it read the first letter as "not R"), and the stop panel
was bound to a station Galaxia does not have. The station is now read as R1 to B3 whatever its case, one that is not
a station falls back to R1, and the app's settings call refuses one with "the station is R1, R2, R3, B1, B2 or B3".
Checked in the browser: a file with `station: r2` shows R2 lit and switch port 2, and is saved back as R2; a POST
with X9 gets 400. New settings test; DS app tests with race, gofmt, vet, Windows build.

## 2026-12-09 Fifty-eighth pass: a robot with no voltage reading did connect

The match connection report (match log, team logs, replay) decided "The robot never connected during the match"
from there being no battery voltage. A robot can be linked with no reading: a Driver Station that reports 0 V and
a robot Galaxia cannot ask (no SystemCore system server). Such a robot got a "poor" verdict and that finding
whatever its link did. The report now goes by whether any sample had the robot linked. New diag test: a healthy
match with every voltage 0 is "good" with no findings (it was "poor" before). Full tests, gofmt, vet.

Also checked this pass, with nothing to fix: the field app's five tabs and the driver station app's page and stop
panel in FMS, FMS with driver stations in control, and normal mode, against the simulated field, for text that
reads "undefined", "NaN" or "null" and for page errors (none).

## 2026-12-09 Fifty-ninth pass: the pre-match check says when there is no battery reading

With a robot linked but no voltage from either the Driver Station or the robot's system server, the pre-match
check's battery item read "0.0 V, needs 12.0 V", as if the battery were flat. It now reads "no reading from the
Driver Station or the robot". It still fails, since a battery nobody can read cannot be passed. Extended the
pre-match check test. Full tests, gofmt, vet.

## 2026-12-09 Sixtieth pass: the displays show no battery reading as "-"

Galaxia's field monitor, FTA field monitor and match play screens wrote "0.0V" (and "Min 0.0") for a station with
no robot, no team, or no voltage reading, which reads like a flat battery. 0 V is no reading everywhere in Galaxia
(the logs, the replay, the connection report, the pre-match check), so these now show "-", as the same displays
already do for bandwidth and trip time with nothing to show. Checked in the browser against Galaxia with an empty
event: both field monitors show "-" (they showed "0.0V"), match play loads, no page errors. Node and web tests.

## 2026-12-09 Sixty-first pass: a steady field's health is not lost when the app stops

The Health tab's record is written every 15 s, but only when something changed, and when the app starts again it
takes the last write as when it stopped. With nothing changing (no link coming or going, and a switch set by hand,
which gives no port reads), the last write could be an hour old, so an hour the field ran fine became an hour of
"the field app was not running", and its uptime was lost. The record is now also written at least once a minute.
New test: an hour of steady Galaxia then a stop counts the hour as up (before: nothing wanted, uptime -1). Full
tests, race on fieldctl, gofmt, vet.

## 2026-12-09 Sixty-second pass: an automation recipe saved as .yml shows up

The Automation tab reads every recipe file in the automations folder, but only files ending in `.yaml`: one saved
as `.yml` (the other usual spelling) was skipped without a word, so the new card simply never appeared. `.yml` is
now read too, and the recipes README says so. New test. fieldctl and app tests, gofmt, vet.

## 2026-12-09 Sixty-third pass: starting the field app does not log every cable coming up

When the field app started again, it marked every switch port down until its first read, and that read then
logged "Link up at 1 Gbps" on the Health tab for every port with a job (radio, this computer, Wi-Fi, each station),
though none of those cables had gone anywhere. The first read after a start now only learns the links; a link that
goes or comes after it is logged as before. New test. fieldctl tests with race, app tests, gofmt, vet.

## 2026-12-09 Sixty-fourth pass: the Health tab draws what is happening now

Each row of the Health tab has a timeline of connected, trying and lost. Go writes the current (still open)
stretch's end as the zero time "0001-01-01", which the page took for a real end, so the stretch going on now was
never drawn: a radio lost for the last ten minutes showed no red at the end of its bar, and every bar stopped at the
last change. The page now treats that as "now", as it already did for the switch's read time. Checked in the
browser against the simulated field: before, each bar's last piece was the previous stretch; now it ends with
"Connected · 10:23 PM–now". App tests.

## 2026-12-09 Sixty-fifth pass: the stop panel says when its station has no team

The driver station app's stop panel lists its station's links from Galaxia. With no team in that station in
Galaxia's match (the usual state before a match is loaded), it said "DS not on the FMS · No radio · No robot", which
sends someone checking cables that are fine. It now says "No team in R2 in Galaxia's match". And a linked robot
with no voltage reading showed "0.0 V" in red; it now says "No battery reading", as Galaxia's own displays do since
PR 72. Checked in the browser with the simulated field in FMS mode (no team loaded): the new line, no page errors.
DS app tests.

Also looked this pass for other pages that take Go's zero time ("0001-01-01") for a real one (as the Health tab
did): the field app's links, change and network pages and Galaxia's device pages handle it; none left.

## 2026-12-09 Sixty-sixth pass: Setup refuses two jobs on one switch port

Setup → Switch ports took any number for each job, so a typo such as Blue 1 on 7 (the radio's port) was saved: each
mode change then set that port's VLANs twice over, the last one winning, and the cable table told David to plug two
cables into port 7. Saving now refuses it with "switch port 7 is given to both Field radio and Blue 1 driver
station", and a negative or out-of-range port number too. A profile already on disk with this still loads, as with
the other Setup-only checks. Tried against the simulated field's /api/profile. New profile test. Full tests, gofmt,
vet.

## 2026-12-09 Sixty-seventh pass: the practice timer explains a field key

With a field key set, the practice timer opened on a phone or another computer without the key showed the clock
but, on Start, popped up "this field has a key: enter it in the driver station app", which means nothing on a
phone that has no such app. It now says "This field has a key. Open the timer from the driver station app's
'Practice timer' link, or on the field computer itself." (that link carries the key). Checked in the browser
against the simulated field with a key, from its network address: without ?key the new message, with it no
message. App tests.

## 2026-12-09 Sixty-eighth pass: binding the stops does not wipe another warning

The driver station app shows one message at the top. When its stop panel joined Galaxia it cleared that message
whatever it was, so the warning that this computer still has the FMS computer's address (left from the simulation,
which keeps driver stations from reaching the FMS) vanished each time and came back on the next poll, flickering.
A successful join now clears only the stop panel's own problem. Extended the join test (it failed before). DS app
tests with race, gofmt, vet. A full `go test -race ./...` this pass was clean too.

## 2026-12-09 Sixty-ninth pass: the driver station app shows both of its warnings

Following the last pass: the warning that this computer has the FMS computer's address and the stop panel's own
problem shared one message, and the usual case has both at once (with that address the panel cannot reach
Galaxia), so the page swapped between them every second. They are now kept apart and shown together. Extended the
join test to read the page's state with both. DS app tests with race, gofmt, vet, Windows build.

## 2026-12-09 Seventieth pass: the radio's password is on Setup, and a refusal says so

The VH-109's API password could only be entered in the first-run guide, though the guide says "Everything here is
also on Setup later": the Setup tab had no place for it. Setup now has a Radio card with it. And when the radio
refused a change for its password, the step failed with "the radio answered 401 Unauthorized: Invalid authorization
token"; it now says "the radio's API has a password: enter it as Radio password on Setup → Radio", or that the
password was refused when one is set. New test against a stand-in radio; Setup checked in the browser (Field |
Switch | Radio | Switch ports | ...). fieldctl and app tests, gofmt, vet.

## 2026-12-09 Seventy-second pass: page names that match Galaxia's menu

Several places sent people to Galaxia pages by names its menu does not have: "Setup > Displays" (the menu says
Setup → Display Configuration) in the field app's Wi-Fi screens card and in docs/field-modes.md, and "Setup → Users"
/ "Setup > Users" (it is Users and API Tokens) in the field app's admin-password dialog, the referee QR page and the
docs. All now use the menu's names. Checked every "Setup → …" and "Settings > …" in the apps, Galaxia's templates
and the docs against templates/base.html's menu and the Settings page's tabs; the rest match. App and web tests.

## 2026-12-09 Seventy-third pass: the simulated field's setup kept its own file

Saving Setup in the field app wrote to galaxia-field.yaml beside the profile, whatever file the profile came from.
In `-simulate` mode (which reads galaxia-field-simulated.yaml) that overwrote the real field's profile with the
simulated one, and with `-profile other.yaml` the save went to the wrong file. The save, and the path Setup shows,
now use the file the profile was read from (new `Profile.Path`). Test: TestTheSimulatedSetupSavesToItsOwnFile, which
fails on the old code. Field app and fieldctl tests, race, Windows build.

## 2026-12-09 Seventy-fourth pass: driver stations do not follow a simulated field

The simulated field app broadcast the same beacon as the real one, so a driver station app anywhere on the field
network could pick a laptop running `-simulate` as its field and bind its stop panel there. The beacon now carries
`simulated`, and the driver station app takes a simulated beacon only from its own computer, so the one-computer
simulation still works (checked: galaxia-ds with no typed address found the local simulator). Test:
TestASimulatedFieldElsewhereIsNotJoined. docs/field-modes.md says so. Driver station apps built before this still
follow any beacon, so rebuild them too.

## 2026-12-09 Seventy-fifth pass: each stop shows until its own release

The stop panel releases a stop sent through Galaxia 1.5 s after the press. That release cleared both the E-stop's
and the A-stop's "pressed" flags, so an A-stop let go hid an E-stop pressed just after it. Each release now clears
only its own. Test: TestEachStopShowsUntilItsOwnRelease (fails on the old code). Also checked this pass: simulate
mode reaches the PC's network only through the simulated hardware (internet routes, DNS relay, firewall, adapter
addresses all skip it); the simulator that stopped at 22:52 left no panic in its log (the sandbox, not the app).

## 2026-12-09 Seventy-sixth pass: the driver station app forgets field apps it no longer hears

The driver station app kept every field app address it had ever heard a beacon from. A field app that was closed,
moved, or a simulation that had ended stayed in the list for good, and could take one of the three addresses tried
on each poll from the field app that was there (its comment said old ones were forgotten; nothing did). An address
is now dropped 15 s after its last beacon (sent every 2 s). Test: TestAFieldNoLongerHeardIsForgotten (fails on the
old code). Also this pass: the Arduino SDK's native tests (151 checks) pass against current ArduinoJson; its timers
are millis()-wrap safe; key and token checks are constant-time.

## 2026-12-09 Seventy-seventh pass: staticcheck over everything

Ran staticcheck (v0.8.2, all SA checks and unused code) on the Linux and the Windows build. Nothing real: deprecated
calls (strings.Title on ASCII names, test-only ioutil/HeaderMap), dead assignments in tests, and one in
dsctl/layout.go, where the narrow-screen branch set the panel's width that the layout then never read (the panel takes
the rest of the row). That line is gone and the comment says so; layout tests pass. Also checked: the stop panels
shared between driver station apps (OtherStopPanels) and the MicroPython SDK's tick arithmetic, which is wrap-safe.

## 2026-12-10 Seventy-eighth to eighty-second passes: a change after a cancelled flash waits for it

Passes 78-81 found nothing to fix: the shadow analyzer, the apps' fetch error handling, access control on every
Galaxia route that changes something (each checks a role or a device token; the queue's join page and the match list
are open on purpose), a crawl of every Galaxia page and of the field and driver station apps in every mode (no
console errors or failed requests beyond downloads and the Twitch stream), and the docs' flags, ports and file names.

Pass 82 cancelled a mode change at each of its steps and tried Undo and the change again after each. All recovered
except one: a change cancelled while the radio flashed. The radio goes on flashing, and a change started at once
either skipped the radio step (the radio still answered with its old firmware for a moment, then came back minutes
later in the other one, with the field app saying the old mode) or waited 20 s and said the radio did not answer
("is it powered?"). The controller now remembers a flash it started, and the next change's radio step waits for it to
come back with that firmware (up to the six minutes a flash may take) before it looks at the radio. The cancelled
step's message now says the next change waits for it. Test: TestUndoWaitsForTheFlashItCancelled (fails on the old
code).

## 2026-12-10 Eighty-third pass: a radio that does not answer is looked for at every address

Cancelled every other mode change (FMS → normal, FMS → FMS with driver stations, normal → FMS with driver stations)
at each step and recovered by Undo and by starting it again. All recovered but one: FMS → normal cancelled while the
radio took its access point settings. The radio reboots at normal mode's address, and an Undo started at once found
no radio, then waited 20 s for it at FMS mode's address only and said it did not answer ("is it powered?"). A radio
that does not answer is now looked for at every mode's address, for up to 90 s (a reboot's length), and the step
goes on from what it finds. Test: TestUndoFindsARadioRebootingAtItsOldAddress (fails on the old code).

## 2026-12-10 Eighty-fourth and eighty-fifth passes: failures at each step; devices end to end; unknown API paths

Pass 84 injected a failure into each hardware operation a mode change uses (address, starting Galaxia, driver
station control, Galaxia's field network, the switch, the radio's upload and its settings) across four changes. Each
change ended as failed with the step's own message, and both Undo and starting it again recovered. Nothing to fix.

Pass 85 ran devices against a running Galaxia: the Python SDK over MQTT (connects, is approved, its counter and
digital inputs reach the Devices page, it gets the field state and clock) and the HTTP transport with curl
(manifest, input, long-polled outputs, a wrong token refused). Both work. It found that a path under /api/ that does
not exist answered 200 with the home page, so a script or device that asked for a wrong one took the page as an
answer. Such a path is now a 404 with a JSON error naming it; other unknown pages still show the home page. Test:
TestAnUnknownApiPathIsNotFound.

## 2026-12-10 Eighty-sixth to eighty-ninth passes: matches end to end, an old database, partner timeouts

Pass 86 bound a device's output to `match_state == 'running'` and ran a real test match (all stations bypassed):
the output followed it over the HTTP transport. Pass 87 ran `go test -race -count=3 ./...` (no flaky tests) and bound
a device input to R1's E-stop: pressing it during the countdown cancelled it ("an emergency stop is active (R1)").
Pass 88 looked for a 141 ms arena pass logged once; three more countdown and E-stop runs did not repeat it (the
container's CPU, most likely).

Pass 89 built Galaxia from 2026-11-23 (5407677), made a database with it (teams, settings, a device, bindings) and
opened it with main: everything is there and every page loads. The crawl found Setup → Team List's refresh from The
Blue Alliance taking over a minute with no internet; the clients for The Blue Alliance and Nexus had no time limit,
so on a venue's half-working internet a Setup page could wait for good, and the publish after each match left a
request waiting behind it. They now share a client that gives up after 20 s. Galaxia itself stayed responsive while
it waited (the TBA calls already run outside the arena's lock). Test: TestAPartnerThatNeverAnswersGivesUp.

## 2026-12-10 Ninetieth pass: outbound connections all have a limit

Went through every connection the apps open to something else. Webhooks, Companion, Blackmagic, the field app's
probes and fetches and the TBA and Nexus clients (since pass 89) all have a time limit. The one without was the
Layer 3 switch's Telnet session (Galaxia's "Configure the Layer 3 switch", off on David's field): a switch that took
the connection and then went silent held the switch's lock for good, and every later team configuration waited
behind it, with the switch shown as "CONFIGURING". A session now has 30 s from connecting to its last line. Test:
TestASwitchThatStopsAnsweringIsGivenUpOn. Also checked: a galaxia-field.yaml saved by the field app of 2026-12-02
(0cc5490) loads in main with the same settings and cable table as a fresh one.

## 2026-12-10 Ninety-first pass: what clients may send

Went through every server the apps run. The field app's, the driver station app's and the device MQTT-over-WebSocket
servers already had a header timeout, and the device WebSocket transport a message limit. Galaxia's own web server
had neither: it was started with http.ListenAndServe, so a client that sent its headers slowly (or never) held a
connection for good, and a page's websocket would read a message of any size into memory. The server now has a 10 s
header timeout, and the pages' websockets refuse a message over 8 MB (their commands are a few hundred bytes).
Test: TestAMessagePastTheLimitIsRefused (fails without the limit).

## 2026-12-10 Ninety-second pass: the driver station listener and the MQTT broker

The driver station TCP listener holds up: each new connection is read on its own goroutine with a read deadline,
packets are checked against the buffer, and short log packets are refused. The MQTT broker had no packet size limit
(mochi's default): a client could announce a packet of up to 256 MB before logging in, and the broker would read it.
It now reads at most 128 KB per packet, room for the 64 KB the WebSocket and HTTP device transports take. Test:
TestTheBrokerRefusesAHugePacket (fails without the limit). The Python SDK (its 81 tests, and live over MQTT against
Galaxia) works as before.

## 2026-12-10 Ninety-third pass: request bodies

Went through every handler that reads a request body. Forms go through net/http's own limit, the database restore
and firmware uploads through multipart files that net/http removes afterwards, and the JSON handlers through
MaxBytesReader, except the two on Setup → OBS and Streaming (settings and commands), which read any size. They now
take at most 1 MB, like the Devices page. Test: TestObsSettingsRefuseAHugeBody (200 before, 400 now).

## 2026-12-10 Ninety-fourth pass: a whole qualification match

Played a qualification match from start to finish in Galaxia dev on a new database: 12 teams, a 6-match schedule
generated and saved, Q1 loaded with every station bypassed, started, scored from the red and blue near-side scoring
panels during the match (6 and 3 auto fuel, an auto tower, 4 red fuel in shift 1 while red's hub was inactive, an
endgame tower), left to run to the end, committed from both panels and with Commit and Post. Red 51, Blue 3: the 4
shift-1 fuel correctly counted 0. The rankings API, the rankings display and the audience display's final score all
show it (3 RP each for the red teams, averages 51 / 6 / 45), with no console errors.

One bug on the way: when generating a schedule, a database error while replacing the schedule blocks was reported
with the wrong variable (the earlier, nil, error), so the page crashed instead of saying what failed. It now passes
the real error. The model has no seam for a failing table from the web tests, so this was checked with a temporary
failure injected into DeleteScheduleBlocksByMatchType: a nil-pointer panic before, a 500 naming the error after.

## 2026-12-10 Ninety-fifth pass: playoffs end to end

Carried on from pass 94's database: a 2-alliance single-elimination playoff, alliance selection started, filled and
finalized, then the finals played from the scoring panels. F1 had a 3-3 tie in autonomous: the game's coin flip gave
blue the autonomous win, so red's fuel in shift 1 counted (red's hub is active in shifts 1 and 3 then), Red 52 Blue 3.
F2 Red 50 Blue 2. F3 was dropped once red had two wins; the bracket SVG and display show "Red Wins 2-0", and the
audience display names alliance 1 Tournament Winner and alliance 2 Finalist. No console errors on the bracket,
audience, match review, match play or alliance selection pages.

One fix: finalizing alliance selection while a match is still on the field (running, or over with its score not yet
committed) saved the alliances and playoff matches but then showed "Failed to load playoff match", which reads as if
finalizing failed. That match now stays loaded, finalizing goes to Match Play as usual, and the first playoff match is
loaded there once the field is free. Test: TestFinalizingWhileAMatchAwaitsItsScoreKeepsThatMatch (200 with the error
before, 303 now).

## 2026-12-10 Ninety-sixth pass: restarts, backup and restore, clearing data

Killed Galaxia (kill -9) in the middle of a practice match with scores entered, and restarted it: the database opens
cleanly, the match is back in the list as not played (to be replayed, as after any field fault), and the score
changes made before the crash are in the event journal (`journal/<date>.jsonl` beside the database). A match whose
score was never committed is likewise replayed; results are stored only on commit. Downloaded a backup from Setup,
cleared the playoffs, restored the backup: matches, results, rankings and alliances all came back the same.

One fix: clearing the playoff data left the bracket in memory as it was, so the bracket display and its SVG still
said "Red Wins 2-0" for the cleared playoffs until Galaxia restarted. Clearing now starts an empty bracket, and the
schedule, rankings and bracket displays are told to refresh after any clear. Test:
TestClearingThePlayoffsClearsTheBracket (fails without the fix); checked live as well.

## 2026-12-10 Ninety-seventh pass: referees, cards, timeouts (nothing to fix)

Played Q2 in Galaxia dev with a head referee panel and a line referee panel ("Ann") connected. The line referee's
major foul on blue and the head referee's minor foul on red counted to the other side (Red 2 fuel + 15 = 17, Blue 5);
the line referee's card was refused ("Only the head referee's panel can do that."), and the card buttons are hidden
on a line referee's panel. A second yellow card on red robot 1 became a red card: that team (103) is disqualified for
the match (0 RP, DQ 1 in the rankings) while its alliance partners keep the win. The audience display's final score
shows the cards as colored marks beside the teams. The head referee's Commit and Post committed the match. A 7-second
timeout counted down on Match Play and the audience display ("Field Break") and returned to pre-match after its
4-second dwell. No console errors on any of these pages. Duplicate rule ids in the game (G418 minor and G418 major)
are by design: a foul names a rule together with its type.

## 2026-12-10 Ninety-eighth pass: a match with a driver station

Played practice match P1 with a small FRC Driver Station emulator (TCP introduction, 10 Hz UDP status packets with
the robot, radio and roboRIO linked and a 12.5 V battery, and a listener for the FMS's control packets) as team 111 in
R1, the other five stations bypassed. Galaxia refused to start with R1 unconnected ("not all robots are connected or
bypassed (R1)"), turned away the Driver Station while its team was not in the loaded match (the Driver Station tries
again), accepted it once P1 was loaded, showed DS, radio, robot and 12.5 V on Match Play, allowed the start, and sent
auto-disabled, auto-enabled, then teleop packets as the phases changed. When the Driver Station quit mid-match, R1
showed no Driver Station and the match carried on to the end.

One fix: each status packet from a Driver Station that has no connection in a station (its team is not in the match
on the field, or it was just turned away) wrote a log line, so one such Driver Station wrote hundreds of lines a minute
(521 in this run; a real one sends more often). The line is now written once a minute per team. Test:
TestAStrayDriverStationIsLoggedOnceAMinute.

## 2026-12-10 Ninety-ninth pass: driver stations waiting for their match

With the Driver Station emulator now sending TCP keepalives once a second, as a real Driver Station does, a Driver
Station that connected before its team's match was loaded never joined: Galaxia told it to wait (status 2, "not in
this match") and then held the connection open for as long as the keepalives came, so the Driver Station had no reason
to introduce itself again, and loading the match did not look at it. Its station stayed empty and the match could not
start until someone restarted that Driver Station. Galaxia now remembers the connections it told to wait, by team, and
closes them when the team is put in a station; the Driver Station reconnects within a second and is taken in (checked
live: rejected at 04:12:18, match loaded, accepted at 04:12:22). Test:
TestADriverStationWaitingForItsMatchIsLetGoWhenItIsLoaded (the connection stayed open before).

Also checked: an A-stop from the team E-stop display before the match is accepted and latched (by design, released
until the match starts), reached the Driver Station in its control packets after it reconnected, and the E-stop is
refused outside a match ("cannot E-stop robot when a match is not in progress"), as before.

## 2026-12-10 Hundredth pass: the newer Driver Station protocol and substitutions (nothing to fix)

The Driver Station emulator learned the newer introduction (packet type 30: its own UDP port and the team number in
ASCII). Connected before P1 was loaded, it was told to wait and then let go and taken in when P1 loaded (the pass 99
fix covers this protocol too), its control packets went to the port it named (1131), and the game data tag arrived
with the autonomous result ("B" after a coin flip) from the transition phase on. Substituting teams in a practice
match moved team 111 from R1 to R2: its Driver Station was disconnected, reconnected within a second, and was given
station R2; the swap was saved to the match. The wrong-station check could not be run live (the sandbox has no way to
add a 10.TE.AM.x address); its address parsing is covered by TestDriverStationTeamIdFromRemoteAddr.

## 2026-12-10 Hundred-and-first pass: field monitor and station displays in a live match (nothing to fix)

With the emulated Driver Station (newer protocol) as team 108 in R1 and the other stations bypassed, watched the FTA
field monitor, R1's alliance station display and R1's team E-stop display through pre-match, a pre-match A-stop and
its release, the countdown, autonomous, and an E-stop from the E-stop display. The field monitor showed 108 green
with RIO and 12.5 V, the other five as BYP once bypassed, the phase and the clock, and E-STP after the E-stop; the
E-stop display showed "AUTONOMOUS E-STOPPED" and the Driver Station's control packets carried the E-stop until the
match was aborted. The radio box stays "----" without an access point to ask, as expected here. The alliance station
display for R1 shows the second alliance's score during the match: R1's screen is the right-hand one of the wall, by
design. No console errors. staticcheck reports only style findings (error string capitals, time.Since).

## 2026-12-10 Hundred-and-second pass: saving the settings page

Drove Setup → Settings in a browser: submitted the form unchanged (all 97 fields came back the same), then changed 53
fields at once (every checkbox, number, select and plain text box that takes free text) and saved: all 53 stuck. Two
fixes on the way:

- A save that was refused part way through still changed the settings Galaxia was running with. The handler wrote
  into the live settings as it read the form, so the fields read before the refusal (the event name, the game
  selection, and more) took effect at once without being saved, and the next save of anything made them permanent.
  Example: event name "Refused" with 99 playoff alliances showed "Number of alliances must be between 2 and 16." and
  the page then said "Refused". The form is now read into a copy; the arena still takes the saved settings from the
  database at the end. The one save allowed during a match, the game selection, still shows at once. Test:
  TestARefusedSettingsSaveChangesNothing.
- A team sign ID that was not a number was quietly saved as no sign. The eight IDs are now checked: empty means no
  sign, otherwise 1 to 254 (the sign is at 10.0.100.<ID>), and anything else is refused with a message naming the
  sign. This is checked before a new field profile would be created, so a refusal leaves nothing behind. Test:
  TestTeamSignIdsAreChecked.

## 2026-12-10 Hundred-and-third pass: other Setup forms

Looked through the other Setup handlers for the two patterns pass 102 found: writing into the live settings before
checking the form (Field, OBS and the serial ports all check first or work on a copy; OBS writes into the live
settings only after its checks), and numbers parsed with the error thrown away. Most of the latter are ids from the
page itself or optional numbers where empty means none (rookie year, award team). One fix: a sponsor slide saved with
the display time box empty was stored as 0 seconds, although the box's placeholder says 10, and 0 or a negative number
was taken as is, so the slideshow had a slide shown for no time. An empty box now means 10 seconds, and a time below
one second is refused with a message. Test: TestASponsorSlideIsShownForSomeTime.

## 2026-12-10 Hundred-and-fourth pass: pages holding ids that are gone

Saving a scheduled break's description after the schedule had been made again (the page still showing the old
breaks) crashed the request: the break was looked up, not found, and used anyway. Checked every handler that looks a
record up by an id the page sent. Teams, users, matches and awards already said "no such ...". Three more did not:
deleting a sponsor slide that another browser had already deleted, and moving a sponsor slide or a lower third that
was gone, crashed the same way. A break that is gone now gets "There is no scheduled break N any more; reload the
page.", a slide already deleted is left as it is, and moving one that is gone says it is gone. Test:
TestPagesWithIdsThatAreGone (a nil-pointer panic before).

## 2026-12-10 Hundred-and-fifth pass: ids and names that are not there

Sent every route that takes an id or a name in its path a number that does not exist and a word that is not a number,
in Galaxia (48 routes) and in the field app (26 API calls with empty, broken, null and list bodies): nothing crashed,
and the field app refused each bad value with a message. In Galaxia, though, a match that does not exist, a scoring
panel position the game does not have, and a match type that is not one ("bogus" in /api/matches, the schedule
reports) were all answered "Internal server error" with status 500 and logged as server errors. handleWebErr now
knows errors that are the request's fault: these answer 404 (400 for a match id that is not a number) with the same
message and no "Internal server error" in front. Test: TestRequestsForThingsThatAreNotThere; four older tests that
expected 500 now expect 404.

## Hundred-and-sixth pass: a broken field-key request wiped the key; stale deletes were 500s (2026-12-10)

- DS app: `POST /api/field-key` ignored a body it could not read and saved an empty key, so any broken or empty request erased the field key. It now answers 400 and keeps the key; `{"key": ""}` still clears it on purpose. Test: TestABrokenFieldKeyRequestKeepsTheSavedKey.
- Galaxia: updating or deleting a record that is gone (for example revoking a token twice from a page left open) was a 500 "Internal server error" and a log line. The model's error now matches `model.ErrRecordNotFound` (same message text), and handleWebErr answers 404 "...; reload the page." Test: the end of TestUsersPageTokens.
- DS app probe of every route with bad bodies: no panics; everything else already answered 4xx. `/api/identify` takes no body, so answering ok is right.

## Hundred-and-seventh pass: more of the request's faults answered as server errors (2026-12-10)

- Answered 400 instead of 500: an avatar asked for with a team that is not a number; an award whose TBA type is not a number, is negative, has a blank name or names a team not at the event (`tournament.ErrInvalidAward`); a match-review edit whose score cannot be read; an undo whose change number is not a number.
- Answered 404 instead of 500: undoing a score change that is not there (a page left open), and reordering a sponsor slide that is gone. Deleting an award that is gone is 404 through last pass's `model.ErrRecordNotFound`.
- Messages are unchanged. Old tests that pinned the 500s now expect 400/404; new test TestFormsThatCannotBeReadAreNotServerErrors.
- Checked and left: the field app's "Done" (confirm) ignores the step id, but only the switch step ever waits, so it cannot confirm the wrong step.

## Hundred-and-eighth pass: a lower third deleted elsewhere lost its edit without a word (2026-12-10)

- Lower thirds page: saving, showing or hiding a lower third that another browser had deleted failed silently (the create refused its old id and the error was dropped), so the text typed vanished on the reload and "show" put an unsaved one on screen. It is now made again as a new lower third, and any save error is shown on the page. Test: TestSavingALowerThirdThatWasDeletedElsewhereKeepsIt.
- The arena's saves of a match's start time and of "team has connected" dropped their errors; they are now logged.
- Left for a later pass: the field app's Galaxia sync when Galaxia goes down mid-change.

## Hundred-and-ninth pass: apps going away mid-change, checked live (2026-12-10)

- Field app (simulate) against a live Galaxia: a normal to FMS mode change ran every step to done; the switch step waited for Done as designed. In simulate the field app uses a pretend Galaxia ("try the app anywhere"), so stopping the real one is not seen there; the real app probes `<url>/api/v1/games` on each check and shows "Galaxia does not answer at …". Left as designed.
- DS app: with the field app stopped it said "the field app at 127.0.0.1:18770 does not answer" within one check and recovered by itself when it came back.
- Found while setting up: Galaxia started outside the repo folder answers 500 "open templates/index.html", as expected for a dev build (the release runs from its own folder). No change.
- No code changes this pass.

## Hundred-and-tenth pass: what the field app says when Galaxia misbehaves; displays that pasted error pages (2026-12-10)

- Field app's Galaxia client (fieldctl/fms.go): Galaxia's pages answer errors as plain text, which was dropped ("Galaxia FMS answered 404 Not Found"); the first line is now shown. An answer that is not JSON (another web server on the port) gave a raw "invalid character '<'"; it now says the answer could not be read and asks whether it is Galaxia of the same version. A request that hangs said "is it running?"; it now says Galaxia did not answer in time. Test: TestGalaxiaProblemsAreSaidPlainly (fails 4 ways on the old code).
- Bracket, announcer and queueing displays and the Match Play list pasted whatever a fetch returned, so an error or (after a login ran out) the login page would appear in the audience bracket or the match list. They now keep what is shown and log the failure. Checked in Chromium: all four pages load their parts with no console errors.

## Hundred-and-eleventh pass: operator pages hid a lost connection (2026-12-10)

- Match Play, the scoring and referee panels, alliance selection, lower thirds, field testing and lighting never showed that their websocket had dropped, and a browser drops what is sent on a closed connection without a word: a scorer's taps or a Start Match click during a drop just vanished. The shared websocket helper now shows a red banner ("Lost the connection to Galaxia; reconnecting. Nothing pressed on this page is sent until this goes away.") 1.5 s after a drop or on a press while down, and removes it on reconnect. Displays (a displayId) and pages with their own connection display are left alone. Checked in Chromium: banner on Match Play and the referee panel with Galaxia stopped, none on the audience display, gone when Galaxia came back.
- DS app: a server that answered the stop panel's connection but refused it was reported as "Galaxia FMS does not answer"; it now says it would not take the panel and what it answered. Something other than the field app at the field address gave a raw JSON error; it now says it is not the field app. Tests: TestAServerThatRefusesThePanelIsNotCalledSilent, TestSomethingElseAtTheFieldAddressIsNamed.

## Hundred-and-twelfth pass: panels after a reconnect, and the apps' own pages (2026-12-10)

- Scoring and referee panels: each (re)connect gets the current game, match, time, realtime score and score changes first (HandleNotifiers writes every notifier's current message before waiting), so a panel shows no stale totals after a drop. Nothing is queued or resent by the client, so a command cannot land twice; since pass 111 a press while down shows the lost-connection banner instead of vanishing.
- Field app page: the event stream shows Live / Reconnecting and starts over when the browser gives up. DS app page: "App not answering" when its own server stops; every button shows a failure as a toast.
- No code changes this pass.

## Hundred-and-thirteenth pass: a device refused for its token said nothing on Setup → Devices (2026-12-10)

- An approved device that connects with another token (an ESP32 flashed again makes a new one) was refused over MQTT, websocket and HTTP with nothing on its row, so it just looked offline. Its row now shows "Last refusal … a connection was refused: the device sent a token that is not the one approved. Give it the token from More > New token, or delete the device and approve it again when it connects.", counted when repeated, and cleared once it connects with the right token. The bus event is limited to one a second as for other refusals. docs/devices.md says so. Test: TestADeviceWithTheWrongTokenSaysWhyOnItsRow.
- Checked: 60 refused connections (bad token over MQTT, bad token and junk over websocket) wrote no log lines; MQTT packets, websocket messages and HTTP bodies all have size limits.

## Hundred-and-fourteenth pass: the start button required with nothing to press it (2026-12-10)

- With "Require the start button" on and no device input bound to start_gate or start_match, Match Play said only "the start button on the field has not been pressed", and nothing ever could press it. It now says "the start button is required (Settings > Field), but no device input is bound to start_gate or start_match (Setup > Bindings)". New `device.Manager.FieldActionBound`. Tests: TestStartGate (unbound), TestStartGateDevices (bound keeps the old wording).
- Checked and left: a press outside pre-match is refused and shown as the device's refusal; a press is an event, so the device going offline after it does not take it back (loading another match or a reset does); a deleted device that connects again comes back as pending, as docs/devices.md says.

## Hundred-and-fifteenth pass: start conditions that wait on hardware that isn't there (2026-12-10)

- A PLC address left in Settings on a field with no PLC blocked every match with only "PLC is not healthy". It now says "PLC is not healthy: it does not answer (Settings > PLC > PLC Address; leave it empty if this field has no PLC)". Test: TestArenaCheckCanStartMatch.
- Checked and left: the other start conditions already name what and where (stations not connected or bypassed with their ids, pre-match check problems per station, stop devices never connected / blocked / waiting for approval / offline, field stop). Team signs, OBS, Blackmagic and the per-team bandwidth limit never block a start; they report on their own pages.

## Hundred-and-sixteenth pass: the field app's preflight, message by message (2026-12-10)

- Two firmware messages said what was wrong but not what to do: "the firmware file … is missing" now adds "put it back, or choose another for <mode> on Setup", and "the checksum … is not a SHA-256" now adds "(64 hex digits): fix it in the mode's radio settings on Setup, or leave it empty to use the built-in one". Test: TestFirmwareProblemsSayWhatToDo.
- Read every other preflight check (firmware, radio, switch, address, Galaxia, Galaxia's field network, admin password, firewall): each failing one already names the problem and the place to fix it, or has a fix button ("Set them now", "Set one"). Firmware is still chosen on Setup on main (the Radio tab of PR #103 is not on main), so the pointers to Setup are right.

## Hundred-and-seventeenth pass: the field app's Network and Health tabs (2026-12-10)

- Ran the field app in simulate and read /api/network and /api/health. Health keeps its history across restarts of the app and shows the time the app was closed as a gap, not as up or down; uptime with nothing needed shows no percentage instead of dividing by zero; counts reset only with the tab's Reset (by design, for a whole event); every time on both tabs is shown in the computer's local time (toLocaleTimeString/DateString), and the CSV export too.
- No code changes this pass.

## Hundred-and-eighteenth pass: CSV reports broken by a quote or a comma (2026-12-10)

- The teams CSV wrapped fields in quotes by hand, so a team name with a quote (`Say "Hi", Team`) split into several fields; the FTA CSV did not quote the notes at all, so a comma or a line break in them broke the row, and it ended with a stray ",," line. A `csvQuoted` template helper now doubles inner quotes, used for every text field of both; the stray line is gone. Test: TestCsvReportsKeepAwkwardTextInOneField (a quote, a comma, a line break, Hebrew; read back with encoding/csv).
- The coupons PDF loaded the game logo from the working folder rather than model.BaseDir like every template; it now uses BaseDir (no change in a normal start, and the report is now tested: TestCouponsPdfReport).
- Probed every CSV and PDF report on an empty event and with odd names: no 500s; the backups reports say they need alliances (409) before alliance selection.

## Hundred-and-nineteenth pass: Hebrew and accented names in the PDF reports (2026-12-10)

- gofpdf draws every line left to right, so with the Arial TTF the reports find on Windows (which has Hebrew letters) a Hebrew team or event name printed backwards. The report PDF wrapper now puts Hebrew in visual order before drawing (each Hebrew run reversed; a line that starts in Hebrew laid out right to left; numbers and Latin keep their order), in CellFormat, MultiCell and Text. Rendered with a Hebrew-capable font and checked by eye: "גלקסיה", "Team גלקסיה (5987)", "גלקסיה 5987", "קבוצה ראשונה" all read correctly.
- Without an Arial TTF (the built-in fonts), UTF-8 was sent as raw bytes, so "Équipe" printed as "Ã‰quipe". Text now goes through gofpdf's cp1252 translator: accented Latin prints right; Hebrew, which that code page lacks, shows as dots.
- Tests: TestHebrewIsDrawnRightToLeft, TestPdfReportsTakeAnyName. The other CSV templates (backups, schedule, rankings) hold only numbers or go through csvLine.

## Hundred-and-twentieth pass: Hebrew names on the pages and displays (2026-12-10)

- Gave team 108 the nickname "גלקסיה (Galaxia)" on a copy of the dev event and screenshotted the rankings display, Setup → Teams and the queueing display in Chromium. The browser's own bidirectional handling lays Hebrew out right to left inside the left-to-right tables, numbers stay in their columns, and nothing overflows. Unlike the PDFs (pass 119), no change is needed.
- Left: a name that is all Hebrew with punctuation at its end (say "גלקסיה!") shows the "!" on the left in these left-to-right tables; `dir="auto"` on each name would fix it but would also right-align those cells, so it is left as is.
- No code changes this pass.

## Hundred-and-twenty-first pass: a scheduled break that started on the wrong match (2026-12-10)

- A scheduled break starts 5 s after the match it comes before is loaded. If the operator loaded another match in those 5 s (a test match, say), the break started anyway, putting the field on a 10-minute "Lunch" with the wrong match. The delayed start now checks the match it was set up for is still the one loaded. Test: TestScheduledBreakStartsOnlyForItsOwnMatch (fails without the check). `scheduledBreakDelaySec` is now a variable so the test need not wait.
- Checked and left: ad-hoc timeouts are limited to 1 s–24 h and only start before a match; match and cycle times are compared as instants, so midnight and DST do not upset them.

## 2026-12-10 A Radio tab for the robot's Wi-Fi

David asked how the radios are configured in each mode and wanted one place for it. Before: normal mode's team
number and 6 GHz key were on Setup's normal mode card, Galaxia kept its own WPA key per team (which FMS mode gives the
field radio), nothing programmed the robot radio, and the access point's 2.4 GHz key had no field at all. Now the
field app has a **Radio** tab: one team number and key (`robot_radio:` in the profile) that normal mode's access
point uses, that each switch to FMS mode gives Galaxia for the team (new `/setup/field/team_wpa_key/{team}` in
Galaxia, which adds a missing team), and that **Program** sends to a robot radio cabled to the field
(`TEAM_ROBOT_RADIO` on its `/configuration`). It checks both radios and Galaxia against the saved key by the radios'
salted key hashes, refuses to program the field radio, and has step-by-step text for each mode and for a visiting
team's radio. The field radio's password and each mode's firmware moved from Setup to the same tab. Normal mode's
"Radio as an access point" step now configures again when the key changed, not only the team. Keys are checked as
the VH-109 takes them (8 to 16 letters and digits). Tests: fieldctl/robotradio_test.go (programmed once, the robot
links in both modes in the simulated field; a new key reaches the access point), TestRadioTab, TestTeamWpaKey;
clicked through in the simulated field app (save a key, give it to the field radio, switch to FMS mode, program).

## 2026-12-11: Radio status read error on the normal-mode VH-109

The field app's Connections panel failed on the VH-109 at 192.168.69.1 with "json: cannot unmarshal string into Go
struct field RadioStatus.channel of type int": the ordinary VH-109 firmware sends `channel` as a string. The radio's
status now takes its numbers (channel, teamNumber, signalNoiseRatio, bandwidthUsedMbps) as JSON numbers or strings;
a string that is not a number (such as "auto") or null reads as 0. Test: fieldctl/radio_test.go.

## 2026-12-11: The field app sets the ProCurve 1700's VLANs through its web page

David asked why the switch VLANs were still set by hand. The 1700-24 has no command line and read-only SNMP, so the
field app now sends the switch's own web forms the way a browser does (fieldctl/hp1700web.go). The pages were read
from David's switch at 10.0.100.3 (read-only; nothing applied): a client-made `seid` cookie, `POST /login.html`,
forms posting to `?session=N` from the page just served, VLANs opened by their place in the VLAN Setup list, member
checkboxes `R<hex(15+port)>`, and VLAN Port Config posting the whole table. A mode change adds ports, sets PVIDs
(VLAN aware, Packet Type All), then removes ports, reads each page back and checks over SNMP; any failure falls back
to the steps by hand. It refuses to take the FMS computer's port off VLAN 1. The default switch address is now
10.0.100.3 (David's), and Setup has the page's password. Tests: fieldctl/hp1700web_test.go (a fake switch that
enforces the session numbers and the page's rules).

## 2026-12-11: Normal mode keeps driver stations off Galaxia

David's FIRST Driver Station showed FMS in normal mode: the driver station PC now has a field address (10.0.100.20)
to reach the field app, so it reached Galaxia, left running from FMS mode, at 10.0.100.5:1750. Switching to normal
mode (any mode that leaves Galaxia as it is) now has a running Galaxia turn driver stations away (its "driver
stations in control" setting), and each field app refresh in such a mode puts it back on if Galaxia was started by
hand. A Galaxia that does not answer only logs it; the mode change still finishes. FMS mode's own step turns the
setting off again. Tests: fieldctl/controller_test.go.

## 2026-12-12: Mock SystemCore: why Tuner X showed no devices on a new card

David's first prepared card showed no CAN devices in Phoenix Tuner X, while his older hand-made card did. From his
July bring-up notes and the image itself: Tuner X gets its device list from the Phoenix diagnostics server inside a
robot program (port 1250), the SystemCore image has none of its own, and a new card has no robot program. The
2027.0.0-beta15 image also has no `canivore_usb` kernel module (his older FIRST alpha card has one), so a CANivore
gets no CAN interface there. Not yet confirmed on his Pi; `setup.log`, `check.txt` and the old card's `config.txt`
were asked for. `galaxia-sc check` has a new part, "Robot program and Phoenix Tuner X" (program deployed, service
running, port 1250, restarts, its last log lines), says when the image lacks the CANivore driver, and
`sudo galaxia-sc report` adds the raw facts (interfaces with counters, kernel messages, modules, USB, logs). A
prepared card's `check.txt` is now that report. README: Tuner X and CANivore rows, `robot.local`.

## 2026-12-17: Normal mode's access point step: "invalid wpaKey24 length: 0"

David's change to normal mode stopped at "Radio as an access point" with the VH-109 answering `400 Bad Request:
invalid configuration: invalid wpaKey24 length: 0 (expecting 8-16)`. The field app sent the access point
configuration with an empty 2.4 GHz key whenever only the 6 GHz key was saved (the Radio tab's robot radio usually
has only that one), and the radio takes no empty key. Programming the robot radio already used the 6 GHz key for
2.4 GHz when none was chosen; the access point (and the radio client itself) now does the same. A profile with no
6 GHz key at all stops at that step with what to enter where, instead of the radio's error. The simulated radio
refuses keys as the real one does. Tests: fieldctl/radio_apkey_test.go.

## 2026-12-17: Mock SystemCore: first results from David's Pi, and a check that misread HAT buses

David's prepared card (image limelightosr-2027.1.0-beta-release, kernel 6.12.121) was read on his PC. The first
start worked: `setup.log` ends in DONE, the HAT's overlays are in boot slot A's `config.txt`, and `check.txt` shows
`can_s0` receiving frames with `oscillator=16000000`, `robot_heartbeat` loaded and `/dev/mrccan` present. No robot
program was on the card (`robot.service` inactive, ports 5810 and 1250 closed), which is why Phoenix Tuner X listed
nothing. His CANivore ("swerveDrive") is seen on USB but gets no CAN interface on this image. `/sys/team` reads 0.
Boot slot B is untouched, so an image update that switches slots loses the HAT settings.

Fixed: `galaxia-sc check` printed "has received up rx=22 frames" and could never warn that a HAT bus had heard
nothing, because the bus kind "CAN HAT" was two words in a line read word by word. The kind is now one word.

## 2026-12-17: Network map: leave out the school Wi-Fi's computers

The field PC is also on the school's Wi-Fi, and the Network tab drew 497 "other computers" (10.10.x.x) from its ARP
table, which holds every network the PC is on. Computers known only from the ARP table are now put on the map only
when they are on a subnet of the field adapter (Setup's network adapter; failing that, the mode's own addresses,
then 10.0.100.0/24). A mask wider than /16 is narrowed to /24 so 10.0.0.0/8 cannot take in 10.10.x.x. What the
switch sees on its ports and who Galaxia says is connected are shown as before. Test:
TestNetworkMapLeavesOutOtherNetworks.

## 2026-12-17: Network map: a laptop with an old school address is placed on its port

David's laptop joined the field devices Wi-Fi (10.0.100.101) and the map drew it twice: once under the Wi-Fi on port
9 as "10.10.10.117", and once under "port not known" with "Its MAC address is not known". The field PC's ARP table
still held the laptop's MAC under its old school Wi-Fi address beside its field one, and the map took whichever came
last, so Galaxia's 10.0.100.101 matched no node. The map now prefers the field address when a MAC has several, and
when Galaxia names an address the ARP table ties it to the MAC (and so the port) the switch saw. Test:
TestNetworkMapPlacesComputerWithAnOldAddress.

## 2026-12-17: Network map: no old addresses, and the devices Wi-Fi drawn from its own MAC

After PR 136 the map still showed two "computers" under the devices Wi-Fi: 10.10.10.117 (David's laptop's school
address) and 10.59.87.23 (the Archer C80's address from a robot radio's DHCP, before it had 10.0.100.9). A device
the switch sees on a port now shows only an address on the field network; an ARP address off it is an old one and is
left out. The devices Wi-Fi is recognized by Setup → Internet's router address (10.0.100.9 by default) as well as by
a TP-Link MAC (a8:29:dc added), so the C80 is the "Field devices Wi-Fi" node itself. Test:
TestNetworkMapLeavesOutOldAddresses.

## 2026-12-17: A shared folder on the field PC, with access chosen on the Network tab

David asked for a network folder on the field PC where he chooses who has access. The Network tab has a **Shared
folder** button that shares a folder (default `C:\Galaxia shared` as `\\10.0.100.5\Galaxia`), and each port and
device rule has a "Shared folder" choice: no access, read, or read and write (a device can be kept out where its port
lets it in). The firewall lets TCP 445 in only from the allowed addresses, refreshed with the map, and Windows' own
SMB-In rules are turned off; read or write comes from two local accounts the app makes, galaxia-read and
galaxia-write. See docs/field-modes.md. Tests: fieldctl/share_test.go. Not yet run on the real field PC.

## 2026-12-19: The internet's guide: connecting the school's cable one step at a time

David asked that connecting the school's internet cable be easy, with everything thought of. The twelve steps and
the separate test became one live guide (the Internet tile's "Set it up", then "Guide and test"): ten lines in the
order of the work, looked at again every five seconds, the first wrong one marked "Do this next" with its steps and,
where the app can, a button (the usual settings, the switch's two ports, turning the internet on). New in what it
finds: the school's cable linked before its ports are apart (unplug it), what the switch hears on the school's side,
the router's WAN MAC for the school's IT (and a note to send them), a school login page (with a button to open it),
a filter that opens https, a wrong clock, and where the school's network is (tracert's second hop). The router's
steps no longer name the C54 alone. See docs/field-modes.md, "The guide". Tests: fieldctl/internet_test.go. Run on
the pretend field only: the C80 is still in access point mode, so nothing of this has met the real school network.

## 2026-12-22: Mock SystemCore: a Robot Signal Light

David asked for RSL support. Read as: the mock SystemCore gets the RSL port a Pi lacks. A new service,
`galaxia-sc-rsl`, drives a light from GPIO 16 (free beside the CAN HAT and in the image's own config.txt) through a
MOSFET or relay board: solid while disabled, blinking while enabled, off without the `robot_heartbeat` module. The
state is `/dev/mrccan/enabledro`, which the real image's `iodaemon` also reads (checked in 2027.0.0-beta17). The
blink rate, 250 ms on and off, is our choice; no source gives the SystemCore's. `sudo galaxia-sc rsl-test` checks the
wiring. Tests: cmd/galaxia-sc-agent/rsl_test.go. Not yet tried on a real Pi.

## 2026-12-17: Mock SystemCore: the HAT's interrupt pins were swapped, and the CANivore needs CTRE's package

Read live on David's Pi. Two causes of "no devices in Tuner X", both now fixed on his card:

- The installer wrote `mcp2515-can0 ... interrupt=25` and `mcp2515-can1 ... interrupt=23`. On his Waveshare 2-CH
  CAN HAT it is the other way round (can0, chip select 0: GPIO 23; can1: GPIO 25). With the pins swapped GPIO 25's
  interrupt fired about 66,000 times a second into the wrong controller's handler and neither bus moved frames.
  After swapping them and restarting, `can_s0` received 262,000 frames in 90 s with no errors and the check read
  12.08 V from the PDH. The installer now writes 23 and 25, and puts right the lines an earlier kit wrote
  (it only touches a block with its own comment; the old file is kept as `config.txt.before-irq-swap`).
- The image has no CANivore driver: CTRE's `canivore-usb` package has to be installed on the card, and exists only
  for some OS builds. David installed it and the CANivore came up as `can2`. README: "The CANivore's driver".

## 2026-12-19: galaxia-sc-setup does the whole card: download, CANivore driver, writing the SD card

David asked for one tool to give other teams for a Pi 5 mock SystemCore. Started with nothing but the team number,
`galaxia-sc-setup.exe` now downloads SystemCore OS 2027.0.0-beta17 (Limelight's `limelightsystemcorebetacm5` zip,
cached in `%LOCALAPPDATA%\Galaxia\sc-setup`) and CTRE's `canivore-usb_1.18_systemcoreos_alphabeta_17.ipk`, puts
the kit and the driver on the image's boot partition, lists the removable disks, writes the chosen one (partition
table last, then read back) and deletes the prepared image. On Windows it relaunches itself as administrator. The
first start installs the driver only when `uname -r` equals the kernel the module was built for (both
6.12.112-v8-16k, checked in the image's `/usr/lib/modules` and the module's vermagic); `setup.log` says what it did.
Includes the HAT interrupt-pin fix (PR 134). `-image`, `-card`, `-no-flash`/`-out`, `-disk`, `-no-canivore` and
`-canivore` cover the other ways. Checked here: the whole run on Linux against the real beta17 zip, written to a
file standing for the card, and its boot partition read back (cmdline.txt, setup.txt with CANIVORE_KERNEL,
canivore.tgz). Not yet run on Windows with a real card: the disk listing, diskpart clean and the raw write.

## 2026-12-24: Network map: the school's computers behind the internet ports are left out

With the school's cable in port 23 the map filled with about 87 of the school's computers. Whatever the switch hears
on the internet's two ports (Setup → Internet, 22 and 23 by default) is now left off the map and out of its counts,
also when an old field address for it is still in the ARP table. The ports still show their link, and clicking one
says why nothing is listed. Test: TestNetworkMapLeavesOutTheVenue.

## 2026-12-24: The robot gets the internet in normal mode

David wants to download things onto the robot. The mock SystemCore kit has a fourth service, galaxia-sc-internet: a
second address on 10.0.100.x (the C80 only shares the internet with those), and a default route and name server that
are there only while the router answers, so FMS mode is left as it was. `galaxia-sc download URL` fetches https
files, which the image's wget and git cannot, with Mozilla's certificate list from the kit. Tests:
mock-systemcore/kit_test.go, and TestInternet there in a network namespace (root on Linux only).

## 2026-12-25: Field cameras that Claude can look through

David wants Claude to see the field through two USB cameras, one on the field PC and one on a Raspberry Pi. New:
galaxia-camera (camera/, cmd/galaxia-camera). Each camera's computer sends a picture a second to the driver station PC,
which keeps the newest and the last two minutes in Documents\field-cameras, a folder Claude can read there. One computer can send several cameras. The cameras
send, rather than being asked, so only one address has to be known and one firewall opened. A silent camera's last
picture is deleted, so an old one is never taken for the field now. See field-devices/camera/README.md. Tests:
camera/camera_test.go, and a run on Linux with a pretend ffmpeg camera. The live
view is H.264 video at 30 pictures a second, after David found pictures too slow; as JPEGs that would have filled the
driver station PC's 100 Mbit/s switch port. The folder still gets one picture a second.

## 2026-12-25: Field cameras: a RealSense as a colour camera

David wants a RealSense as one of the field cameras, without its depth for now. galaxia-camera leaves out the depth and
infrared sensors that Windows lists beside its colour one. Windows only: on a Pi the first of its entries is the depth.
Test: TestOnlyColour, with names as written from memory of a D435i; not yet run with the real camera.

## 2026-12-25: Field cameras: where they are relative to each other

David wants the cameras' places worked out from AprilTags, and has the FRC tags. New: field-devices/camera/positions, a
Python tool. Boards with a tag on each side, so that cameras facing each other share them, stand on the floor at 8 to 12
spots; from those it solves the cameras' places, headings, heights and lenses together. Tests: test_positions.py, a
pretend field with three cameras. FRC tags are read there at 9 m, about 10 cm off with lenses that are not known. Not
yet run with the real cameras.

## 2026-12-25: Field cameras: placed from a person instead of tags

An FRC tag flat on the floor could not be read from David's cameras, and he asked to be recognized himself. New:
person.py beside positions.py. It finds a person who stands still by the difference from the empty field, and solves the
cameras from the feet, the head where it is in the picture, and measured distances and heights. Tests: test_person.py, a
pretend field: with those measured, cameras agree on a floor point to about 10 cm. Run on the real field the same day:
only 7 places were shared by two cameras, which left over 1 m of doubt, so the tape line's crosses were added as points on
the floor (now part of person.py). Result: about 35 cm of doubt at most; two cameras put the same pebbles within 7 cm.
That result came from a separate script on the Galaxia PC; person.py's own version then gave the same within 2 cm.

## 2026-12-25: The robot follows a person and goes where they point

David wants the cameras to know where he and the robot are, and the robot to follow him, go where he points and listen.
New: field-devices/follow, a Python program beside the cameras' receiver, and robot/CameraDrive.kt for the robot. The
robot has no marker, as David does not want one: it is found by matching what moves in the pictures with its odometry,
after a short drive by hand. It drives only while L1 on the controller is held, so a mistake of the cameras ends when a
hand opens. Whoever was in the picture before is looked for by RTMPose alone, because YOLOX loses people whose legs the
robot hides. After a stop an arm has to come down before it counts again. Everything runs on that computer, speech too.
Tests: test_follow.py on a pretend field, and a run of the real programs with a pretend field's video, a photographed
person, speech and NetworkTables. Not tried yet: a real person in the tent, the real robot, a real microphone.

## 2026-12-25: Everybody live on the drawn field

David drew the field and placed the cameras in a page of his own, and wants to see where he is on it in real time. New:
the page /map of the follow program (field-devices/follow/map.html). It has the people already; the page only turns
and shifts their places onto the drawing, by the cameras that are in both. The drawing is pasted in once and kept in
field-map.json beside follow.json. It is a page on that computer because the drawing's own page, on the internet,
cannot reach the cameras, and where people stand should not leave the tent. Tests: test_follow.py, and the page with
pretend people in a browser. Not tried yet: a real person.

## 2026-12-25: The follow program reads gestures when one camera is wrong

David's first walk in the tent: his place was right within about 11 cm, but a raised hand and pointing were missed. The
Pi's camera saw him from behind, cut off, and guessed his arms wrong with fair scores, and all cameras were averaged. Now
the largest group of cameras that agree counts, and arms at a picture's edge are left out. Gestures are also read at
about 3 pictures a second, and on Windows the graphics card is used. Test: test_a_camera_that_guesses_the_arms_wrong.

Later the same day: his raised hand was above the top of both field PC pictures, so there the upper arm alone tells that
it is up (test_a_raised_hand_above_the_picture). The search for objects uses OpenCV instead of numpy (3 times faster,
same result) and runs beside the person finder, as does drawing the page's pictures.

And in the first test with the real robot: whatever stood still for 20 s became a part of the floor, so a waiting robot
was lost and a box that was put down was no longer in the way. Now only bare floor that the robot or a person
hid at the start is taken into the floor. Tests: class Standing.

Later the same evening the robot was drawn 2 m and 28 degrees away from where it stood: the spot it had left was taken
for the robot and pulled the place and the direction along. Now what stays put while the robot drives is never used, a
direction that no longer fits starts the search again, so does a lost robot that is driven on, and a small jump of the
gyro is noticed. The page takes up to 100 corners of the area and says what is wrong with them.

The robot's arm (0.65 m in front of its middle, 0.25 m above the floor) showed up as a thing on the carpet beside the
robot, and the distances to people did not know of it. Now `robot_reach` in follow.json widens every distance, and what
a camera sees where the arm must appear is not an obstacle, unless it was there while the robot was elsewhere.

The first dry run (somebody holds L1, the program only looks) showed four things, all changed: a raised hand cut off at the
top of the picture was missed when the arm was bent; a spot near the edge of the area was refused; one camera alone
misjudged a spot 5 m away by 4 m, so then it asks for a nearer one; and a hand that reached into a second camera's
picture counted as an obstacle.

The second dry run: both hands up were once read as one hand, so it followed instead of stopping. Now any raised hand
stops a robot that drives, and it has to come down before it means anything again. Goals near an inward corner of the
area could end up outside it (`pull_inside`), and the floor under the robot at the start stayed an obstacle when the
robot drove off slowly.

The first drive by the cameras on the floor worked, with two faults. The turning switched on and off, now it starts at 10
degrees, ends at 3 and is evened out. And the robot's drawn place ended 34 cm off: its arm moves the middle of what the
cameras see, and its wheels say 10 to 20% too much way. Now `shape()` in robot.py, the robot's measured outline, corrects
the first, a robot that is seen only partly no longer moves the place, and `learn_scale` learns the second while driving.

## 2026-12-25: One page for the cameras, the map and the follow program

David wants a better page for the cameras; until now the live view (8791), the follow page and the map (8794) were
separate. The receiver's page now has them all: the cameras with one large and zoom, the live map with what each camera
looks at, the follow program's messages and buttons with Stop always at the top, and looking back over the last two
minutes on all cameras and the map at once. The receiver passes on only what the page needs from the follow program,
which stays as it was, its own pages too; its status now also says which way each camera looks. The video goes over
WebSockets (/live/<name>), because a browser opens only six ordinary requests to one address at a time and a seventh
camera, or even the status, would have waited for ever. /view/<name> and /view/all are bare pages for OBS. Tests:
camera_test.go, and the page in a browser with a pretend field's video, people and robot. Not tried yet: the real cameras,
the real follow program, Windows.

A camera that may have been moved has an amber bar on its picture and an amber ring on the map, and *Compare* shows the
picture from before and the one of now in turn. With no camera yet the page says what to plug in and start. Tried with 16
simulated cameras, at the size of a phone, and with the livestream program and a stand-in for OBS.

Four programs around the cameras have a page each now. `camera/static/bar.js` is one bar for all of them, which links the
pages and shows which run; a page takes it with one script line from port 8791. docs/cameras.md is the one guide on top of
the others: what runs where, the first morning, what each warning means, and one name for each thing.

The page was left open for 8 minutes with 4 simulated cameras (memory level at 2 MB), and the camera program was restarted
under it. Each restart kept the players of the removed cameras, as their frame counter went on; they are let go now.

A camera that gets a third of the time it needs looked healthy on the page for seconds at a time: before the camera
program's warning came, and between the video breaking off and the camera being started again, when the last picture stood
there as "1 picture a second". Now the page dims a picture that is more than a second old and says how late it is, on the
tile and at the top, and from 3 seconds on the picture is hidden, until the camera starts again or is well. Tried with an ffmpeg slowed to a third.

## 2026-12-26: Cameras that are easy to add, start by themselves and recover

David asked to automate the cameras, after a day in which each step was done by hand. Now every computer runs one
program (`galaxia-camera`) that is set up once in a page (localhost:8793): it starts at sign-in from its own folder,
finds the receiver by a UDP question (only on 10.0.100.x without asking, and then always the same one by its ID), uses
what is plugged in, and restarts what fails. A hung camera is back in about 6 seconds, before 23. New kinds: network
cameras, the Raspberry Pi's own camera, simulated ones (`galaxia-camera demo`), and phones: they open a page by a QR
code (HTTPS on 8796 with a certificate made on the spot, as browsers ask for it), which encodes H.264 itself. A Pi's
card is made in one step (`card`), and the Pi watches its network, power and itself, as one had dropped off that day
with no trace. The receiver remembers the cameras, with labels, and says why one is missing, also when it is Windows'
own firewall; a camera whose picture shifts, or that turns up on another port, is to be checked, as the measured places
hang on it. The receiver works out how late each video comes from the times in the video, as the computers' clocks
differ (`late.go`), and a USB camera's exposure and focus can be locked (`controls*.go`). The positions are measured in
a page (`positions/measure.py`). Tests: camera/*_test.go, positions/test_measure.py. The start, the restarts and the
stop were tried on a Windows PC with a simulated camera, and a made card on an emulated Pi 3 with the newest Raspberry
Pi OS (ffmpeg's installing was not). Network cameras are found by ONVIF (`onvif.go`, tried with a stand-in only). The
phone's page was tried in Chromium with its test camera. CI now has a Windows job for the packages with files of their
own for Windows, which also opens the firewall for real, and an arm64 job that installs the Pi's program with systemd,
kills it and goes back to the version from before (`pi/test_install.sh`). A Windows job starts, breaks, renews and ends
the whole program there (`test_start.ps1`). A Pi's card can be protected (`pi/check.sh protect`, Raspberry Pi OS' own
overlayroot), so that a pulled plug finds nothing half written; the settings are kept on its first partition.
`TestBadDay` breaks the network and the receiver in every way at once. It showed that the video waited for a connection
that was dead after a pulled cable, for as long as the system went on trying; now it is given up after 5 seconds. With
the processor full, a video could fall a minute behind while it kept coming, as only one that stops was started again;
now its computer starts it again when it is late (`behind` in `late.go`), and a slow network's queue is thrown away.
While that happens the camera is not said to be live: `late_ms` goes on counting from the newest single picture.
Nothing of this has met the real cameras, a real phone, the real Pi or the field PC yet.

## 2026-12-26: the field cameras follow the match

The camera program now follows the match in the FMS (`camera/fms.go`) and records every match from every camera
(`recorder.go`, `mp4.go`, `recordings.go`), with a mark for every phase, score and foul. It asks the FMS twice a second and
reports its cameras every 2 seconds, so the FMS needs no address of it, a restart of either heals by itself, and no
picture leaves that computer. A video is the camera's own H.264 with a new table of contents, not encoded again. The
recorder is one more watcher of the live video, dropped when it falls behind, so a stuck disk cannot slow the
video that the follow program uses (tested).

In the FMS: `GET` and `POST /api/v1/cameras`, the page Run, Cameras, a warning under Start Match when a camera is off,
"Video" on Match Review, the events `camera.offline` and `camera.online`, and `robots` in `/api/v1/match`. In the field app: the
cameras in Health and on the network map.

In normal mode, where the FMS runs no matches, the field app's practice timer starts and ends the recordings
(`practice.go`).

A phone's video is saved the same way; when the phone is turned, a second file goes on (tried in Chromium with its test
camera).

A film's beginning is when its first picture was taken (`taken` in `recorder.go`, by `late.go`), so the cameras are in step
and the marks are right also when a video comes late.

"Mark this moment in the film" on the referee panel is the event `match.marked`; the camera program sets the mark 3 seconds
earlier.

The addresses that the camera program asks let go of the arena's lock before they read or write JSON, so the arena loop
does not wait for them (`camera_load_test.go`).

Tried with three simulated cameras, a real FMS and a shortened match with a foul, not on the real field.

## 2026-12-26: the film and the robots' match log on one time line

The reviewer of the night's camera work proposed it: a click on the battery's graph should bring the film to that moment. The
page is on the camera program (`camera/review.html`, `review.js`, at `/recordings/review`), as the films may be seen only
on the driver station PC. So the logs come to the films: after a match the camera program asks the FMS's new
`GET /api/v1/match_logs?from=&to=` (`web/api_match_logs.go`) and keeps the answer beside the films (`camera/robotlog.go`).
It asks by time and not by match, so clips, recordings by hand and test matches have it too. A log's name has its start only
to the second; the exact one is in the journal. The FMS's clock is compared with this computer's, as for the marks, and
what it was during the match is kept with the recording.

Found on the way: the connection report counted a driver station's whole count of lost packets as lost in the match's
first half second when that count had begun before, as the FMS begins at 0. `LostPackets` in `diag/connection.go` now
leaves out the first count after a break and more than can have been sent. The report also called the radio signal weak (0 dB)
where no access point tells; now that is no data. It is not known whether David's Driver Station counts on between matches.

Tried with three simulated cameras, a real FMS and a program that acts as six driver stations. A battery that fell, a
connection that broke and an emergency stop were on the time line up to 0.4 s after they happened, as a log with a sample
every half second has them. Not tried with a real robot, the real cameras or on Windows.

## 2026-12-26: The driver station app vanished, with an empty log

On the home PC galaxia-ds.exe was gone two minutes after it started, and its log was empty. Two faults, found by
reproducing both signs with the real app under Wine; that the same crash happened at home is likely, not proven. The search for windows kept what it found in one list for the whole app, so the page's
search emptied it under the loop that keeps the windows in place, which crashed the app (`listWindows` in dsctl now
holds a lock and returns its own list; the search for screens had the same fault). And the log went to standard error
before the file; without a console that fails, and the file got nothing. `desktop.StartLog`, for this app and the field
app, writes the file first, and puts what Go says at a crash in it too. dsctl's new test needs Windows (or Wine), so CI
does not run it.

## 2026-12-26: The device MQTT broker closes without a race

The race detector failed once in CI, in a test that had nothing to do with it. The MQTT library counts a connection only
when its own goroutine runs, which can be while Close already waits for the count to reach zero: a data race, and at
worst a panic (`WaitGroup is reused before previous Wait has returned`). The broker now counts connections itself as they
are accepted, and takes none once it closes (`mochiArrivals` in device/mqtt_mochi.go). Test:
TestTheBrokerClosesWhileConnectionsComeAndGo, which failed at once without the fix.

Closing could also hang for good, seen once in CI (TestMqttReconnectLoop, 10 minutes). The library lists a listener's
clients with a lock it takes twice (`Clients.GetByListener` calls `Len`), and a client that leaves in between makes both
wait for ever. The broker now goes through the clients itself (`countedListener.Close`). Test:
TestTheBrokerClosesWhileItsClientsLeave, which hung without the fix.

## 2026-12-26: The FMS goes ahead of other programs on Windows

With the field cameras' programs on the same PC, the arena loop had up to 110 short delays in 15 minutes. At above normal
priority (`priority_windows.go`) it had none, also with the processor full for two minutes, and the cameras lost nothing:
same late times, whole films. Lowering the video's priority instead cost up to a third of a film. One run of each, on one
Windows PC with simulated cameras, with the priority set from outside; not on the field PC.

## 2026-12-26: A page that had just connected could miss a message

`HandleNotifiers` sent the first notifier's state before it listened to the later ones, so a scoring panel could miss a
score change in that moment and had no undo entry for it; the score itself was right. Now it listens to all of them first.
The same fault made the race detector job fail at random in `TestScoringPanelWebsocketBallCount`.

## 2026-12-26: The live map without the pictures' delay

David found the live map laggy. The follow program counted a picture from when it came. Now `Times` in view.py takes
`video_zero` from the camera program's `/cameras.json`, so each picture has the time it was taken. A person's place and
speed go by that time, also with cameras that are not equally late, and the map draws them on to now (`Person.at`, and
`map.html` between two answers). The robot's place uses the time too: what it learns for each camera (`Finder.lag`) is
then only what the camera itself needs. Gestures, the stops and "is this camera still there" go by when pictures come,
as before. In a browser, with somebody pretended who walks 1.2 m/s and pictures 0.25 s late, the dot was 0.02 m off
instead of 0.49 m; when they stop at once it runs on by up to 0.6 m for half a second. Tried with simulated cameras
only. For the robot's distance to people the last measured place counts too (`Brain.step`), as somebody who stops is not
where the map shows them: tried with people who walk 1.5 m/s towards it or away and stop at once. Pictures taken more than
a second ago are not used, and a camera that sends only such counts as silent, so the robot stands.

Arms were read from the pictures that came together, and one camera alone guesses. Two computers' pictures never come
together: half a picture apart, only 60% of pointings were read right in a simulation and 14% gave a wrong spot. Now
`Person.pointing_arms` pairs pictures by when they were taken and waits for the latest camera, up to half a second: 99%
or more right and none wrong, at every offset tried up to 0.2 s. Pairing each camera's newest picture instead gave more
wrong spots while an arm still moved. Raised hands do not wait, as they stop the robot. Without the times all is as before.

## 2026-12-26: The cameras page tested in a browser

CI opens the cameras page in Google Chrome with simulated cameras (`camera/browser/`, Playwright). It checks that the
video of each is on the screen and moves; that a camera whose program is ended by force shows as off, with the reason and
without its last picture, and comes back by itself; that pausing stands still, goes to earlier moments and leads back to
live; that a camera at a third of its speed is dimmed and marked with how late it is, hidden from about 3 seconds on and
while it is started again, and back without a mark, with no mark on the others at any time; that Stop reaches the follow
program, and says in red when it did not; and that Stop is refused from any other origin.
The follow program is a stand-in that takes every order, so what is refused was refused by the receiver. Each check was seen
to fail with that part of the page or the receiver broken on purpose. It found no fault in the page. Not covered: real
cameras, the map, recordings, the stream, other browsers.

## 2026-12-26 (night): livestreaming the field cameras

David asked for OBS integration and an easy livestream of the cameras with things from the FMS and DogLog.

**New: `galaxia-stream`** (`stream/`, `cmd/galaxia-stream/`, guide in [docs/live-stream.md](docs/live-stream.md)). Beside
OBS on the computer with the camera receiver, page on port 8792. It opens OBS and reads its password from OBS's own settings,
makes a scene collection and profile of its own, switches cameras by hand or by movement, plays the last seconds again,
draws the match and values from the robot's NetworkTables, and goes live only after a second question.

**Fixed in `obs/`, also for the FMS:** a match's recording kept OBS's ordinary file name. OBS answers `StartRecord`
before it reads the name, and the person's own name format was already back by then. Seen with OBS 32.2.0; now the
Director waits until OBS records.

**Found:** `SetVideoSettings` over the WebSocket can hang OBS 32.2.0, so the size goes through the profile. Movement
is measured in colour too: a red robot can be exactly as bright as the carpet. DogLog stops publishing while an FMS is
connected unless `withNtPublish(true)` is set.

**Checked** with a real OBS on Linux, simulated cameras and robot, a real FMS, and a stream to the same computer.
Then on Windows with a separate portable OBS 32.2.2, which showed that OBS answers `CreateProfile` before it changes
the profile (the settings went into the person's own one; now it waits, and refuses to write into any other profile),
that recordings made during a stream began up to 8 seconds late, and that a new scene collection has no sound at all.
Again with OBS 33.0.3. Intel's hardware encoder saves little there and put a key frame only every 8 seconds, so x264
stays.
**Later that night:** a short film of each match from the camera receiver's recordings (off until somebody turns it on;
made only while nothing is played, recorded or streamed), and cameras near the robot are preferred while the follow
program knows where it is. Any camera can be kept off the stream; one that joins during a stream, such as a phone,
starts out kept off. **Check everything** tries the pictures, a recording, a replay, the disk and the internet. It found
that OBS puts the page of a camera that is not on air to sleep, so each cut began with up to a second of black: all
cameras now stand beside the canvas in every scene.
**Decided:** OBS records each match only when that is turned on, as the camera program records every camera anyway;
those recordings and the replays have a cap of 20 GB. Only the camera program starts `galaxia-stream.exe` with Windows; it has no autostart of its own.
**Not checked:** the real cameras and robot, the follow program running beside it, YouTube, a film of a real match on Windows.

**2026-12-26, midday: the robot's values no longer lie over a camera.** With all cameras shown they covered part of the
first camera. When the values are on, they now have a column of their own at the left, and the cameras also stay clear
of the match. Checked in OBS 32.2.0 with 2, 3 and 8 simulated cameras. One camera, and one camera with small ones, are
as before: there the values lie over the large picture. With the values off, the cameras fill the whole picture.

## 2026-12-26: The livestream is tried with each new OBS

`galaxia-stream` hangs on details of OBS's versions, so `.github/workflows/obs.yml` runs the newest release on Windows
every day and with each change to the livestream or the cameras. `stream/test_obs.ps1` starts three simulated cameras,
lets `galaxia-stream` open OBS, sets it up, and wants every line of **Check everything** and every layout. If it fails,
`KNOWN_GOOD` in the workflow is tried too, which tells a change in OBS from one here; raise it when a newer one passes.
Nothing goes live. The runner has no graphics card: OBS draws with Windows' software renderer there, so this says
nothing about speed or a hardware encoder. The simulated cameras send small pictures, as OBS otherwise took the whole
processor and they fell out. Tried with a damaged OBS too (without its browser plugin), which it reported.

## 2026-12-26: The cameras page says which way to tilt a camera

David asked for the program to tell him whether to tilt the cameras up or down, to see the most of the field. **Aim the
cameras** does: `camera/static/aim.js` works out from the measured places and the drawn field which tilt sees the most floor, and
`camera/aim.go` reads from the picture how far a camera has been turned since it was measured, so it follows while somebody
turns it. `measure.py` hands its result over when it is saved.

**Decided:** the most floor counts, as asked. Whole people is a choice beside it, as it can want the opposite: with the places
of 12-25 the floor wants all three cameras 3 to 8 degrees further down, whole people want them 4 to 6 degrees up.

**Checked** with simulated cameras that hang where the real ones do, one of them tilted step by step; the angle was right
within 0.3 degrees in the tests, up to 14 degrees.
**Not checked:** the real cameras, a real field's picture, other light.

## 2026-12-26, evening: two tests that failed by chance

Two of the day's failed runs on main were tests, not the program. `TestSerialDevice` went on once the board was
online, a moment before its manifest was taken, so the lamp had no channel yet and its line never came; and its wait
began again with every clock line, so it hung for ten minutes instead of failing. It now waits for the manifest and has
one limit. `test_paho_end_to_end.py` read the board's goodbye from the broker without waiting for it.

**Checked:** the serial tests 300 times in a row (before: one failure in 400), the Python test 8 times.

## 2026-12-26: Ready-made field devices

David asked for electronics that are easy to add to the field. `field-devices/kits/` has 22 devices (stops, lights, clocks,
sensors, a horn, gates), each with a parts list, a wiring drawing and mostly a printable case. One firmware runs on all of
them; `cmd/galaxia-device-setup` loads it over USB, gives the board its job and tries it, also without hardware.

The three SDKs (now 0.2.0) switch outputs off when the FMS is gone. Before, a relay stayed on when the FMS closed.

**Decided for David:** one firmware rather than one for each device; only the original ESP32 (DevKit) and the WT32-ETH01;
settings change only over USB or on the board's own page; both stops have two contacts; a servo stays where it is without the
FMS; nothing loud or moving at the start.
**Checked:** the firmware on a simulated ESP32 against a real FMS, loading through the simulated chip's boot loader, the page
in a browser.
**Not checked:** any real board, Wi-Fi, network cable, LEDs, displays, sensors, motors, the cases. The list is in
`field-devices/kits/README.md`. The firmware image in `firmware/images` adds 0.9 MB each time it is built again.

## 2026-12-26, night: field electronics are easy to add

David asked for this, thinking of every feature he might need. The new page **Setup → Field electronics** adds a device
step by step (find it, see it blink, name and place it, choose its jobs, try it), says in plain words what is wrong
with one and what to do, checks the whole field before an event, replaces a broken board by a new one, copies a
device's jobs to the next station, shows a map, prints labels and updates firmware over the network. The iPhone app
gets the same through `/api/v1/devices`. The technical Devices, Bindings and Lighting pages stay, and show the same
settings.

**Decided:** nothing is let in by itself. Testing an output by hand ends after 30 seconds and is refused in a match;
jobs cannot be changed in a match. During the field check the start and other field buttons do nothing, but stops and
aborts always work. Moving parts are kept still after a stop and after each start of the FMS until a person lets them
move, and a relay never "holds" through a stop. Phones cannot start or stop anything. A replaced device is forgotten. Firmware files are served
without a login, as boards have none. A device's history is kept in memory only.

**Checked** in Chromium at desktop and phone size with simulated devices, and with a stand-in for a board over real
MQTT: found, blinked, given its job, checked, a moving part held and let go, a new key accepted, replaced by another.
**Not checked:** real boards, a real firmware update, a real phone.

## 2026-12-26: Accounts of each field, and the API the app signs in with

David asked for accounts that the field manages, different on each field, for the iPhone app to do everything with.
Setup → Accounts is where they are; [docs/accounts.md](docs/accounts.md) explains them.

**Decided:**
- The first account is made on the field's own computer, or with a code shown there. Anybody on the Wi-Fi could otherwise
  take the field.
- It turns logins on for control and leaves watching open, with a switch to leave everything open as before. Fields that
  have users or an admin password already keep working as they did.
- Seven roles made of permissions. Every role that works on the field may stop robots; a scorer could not before.
- What is open closes when an account loses its access. Nobody is signed out by time during a match.
- The app reaches the field app through the FMS, from a written list of routes, so there is one sign-in.
- Restoring a backup keeps the accounts of the field.
- The FMS answers to `galaxiafms.local` itself (`discovery`), without a new dependency.

- What is secret and not in the database lies in the user's own folder (`secrets`), as Galaxia's folder may be shared on
  the network. The Accounts page warns when the database itself is in a shared folder.

**Known limit:** no HTTPS, so passwords cross the field's Wi-Fi readable to whoever has its password. An iPhone would
have to be told to trust each field.

**Checked:** all tests, the race detector on the parts changed, and the page in Chromium, from the field's computer and
from another address. **Not checked:** a real iPhone, `galaxiafms.local` on Windows and through the C80, and the real field.

## 2026-12-26, night: the guide shows the ready-made devices

**Setup → Field electronics → Add a device → A new, empty board** lists the devices of `field-devices/kits` with what each
needs, and opens `galaxia-device-setup` at the chosen one. `GET /api/v1/device-kits` gives the same to the iPhone app.
**Checked** in Chromium at desktop and phone size. **Not checked:** a real board loaded this way.

## 2026-12-26: Signing in on the field's Wi-Fi, and a way to the robot

David asked that every device can technically reach every device, that people log in with their account to get
permissions, for a way to reach the robot (10.59.87.x) while on 10.0.100.x, and that joining the Wi-Fi leads to a login
page with a "Just use Wifi" button. [docs/access.md](docs/access.md) explains it, with what cannot be enforced.

**Decided:**
- All of it is in the field app and off until switched on. Nothing on the switch, the router or the robot changes.
- The robot is reached through a relay inside the app, never by routing in Windows, and only in normal mode with no
  match running. Driving does not pass.
- Programs that insist on 10.59.87.2 use a WireGuard key made on the page. WireGuard and gVisor's TCP stack are new
  dependencies; the field app grows by a few megabytes.
- SSH to the robot is a permission of its own, which only admins have at first.
- Changing the field from another computer now takes a sign-in, a computer allowed by name, or the field key. Without a
  key, any computer could do it before. A driver station computer that does so today has to be allowed once.
- After the security review: a browser proves who may change the field with its own sign-in and not its address, the
  Network and Health tabs take a sign-in from another computer, and field devices that come later are not sent to the page.
- A device's sign-in never gives it a role on Galaxia's pages; the browser that signed in gets that.

**Checked:** all tests, the race detector on the field app, and the app with the real FMS between Linux network
namespaces (a phone, a laptop, a robot, a router and a driver station): sign-in in Chromium, Wi-Fi only, the robot both
ways with the ordinary WireGuard program, the FMS stopped, a change to FMS mode with connections open, the app killed,
and everything switched off again.
**Not checked:** Windows (addresses, firewall, port 80), a real phone's pop-up, the Archer C80, the real robot.

## 2026-12-26: The field works by itself

David asked to get "everything sorted out about the field automation". Setup → Automation sets up what lights, sounds,
sensors and moving parts do; Run → Field Control is for the person beside the field.
[docs/automation.md](docs/automation.md) explains both. The new package is `automation`.

**Decided:**
- An automation cannot start a match, press the start button, commit a score or let locked parts move. Only a person can.
- A failing field check keeps a match from starting and can be ignored for that match. If the checks themselves cannot
  run, that holds a match back in the same way, rather than letting it start with the gate open.
- In a rehearsal no station can be taken out of bypass, so no robot is enabled by a click.
- Moving parts and checks belong to the field and count in every game; automations belong to their game.
- A part on a board that does not turn itself off without the FMS moves only while a person holds its button.
- The dry run takes the engine's own code with virtual devices, so that what it shows is what will happen.
- Binding a stop to a plain input or a phone now gives a warning, and the field app's stop recipe takes safety channels
  only.

**Found on the way:** two connections on one page shared their handlers (the jQuery WebSocket plugin), so a second feed
on Match Play took the first one's place. Each has its own now, with a test. This jQuery does not copy the fields of
pointer events: use `originalEvent`.

**Checked** with simulated devices in Chromium: a rehearsal match, a button that moves a part, holding and letting go, the
gate opened in a match, stopping, aborting, and the notes on Match Play. **Not checked:** real boards, real motors, a
real tablet, and the start conditions with real robots.

## 2026-12-26: New logos and icons, after the team's own logo

David asked for better logos, taking the logos of team 5987 as inspiration, and for "FMS" on the app icon. The mark is
now a planet drawn as one ring, cut by a tilted orbit, in ink, white and the team's blue (#2999BA, the average of the blue in
the logo on the team's GitHub account). Each program keeps the orbit and has something else in the planet's place: a
radio mast (field app), a joystick (driver station), a camera and a play sign. Pictures of 40 pixels and less are drawn
bolder, and only the FMS keeps the orbit there. Its letters start at 64 pixels.

- `tools/brand/shapes.py` holds the shapes and `make_logos.py` draws everything: the `.ico` files, `icon.svg` of each
  program, the logos in `static/img`, the favicon, the phone app's icons. It needs no Windows font any more: Rubik
  (free licence) is beside it.
- `galaxia-camera.exe` and `galaxia-stream.exe` have an icon, name and version too, and their pages a favicon.
- The favicon, the tablet icon and the picture that closes over the audience display were still Cheesy Arena's.
- The logo display is black, so it shows `galaxia-logo.svg`, in white; the dark logo could not be seen there.

**Decided:** the letters are on the FMS's icon on the computer as well as on the phone. The team's lettering, number and
dedication are not used: this is the program's mark, not the team's.
**Checked:** each icon at 16 to 256 pixels on white, dark and grey; the logo, alliance station and audience displays in Chromium.
**Not checked:** the icons in Windows' own taskbar and Explorer.

## 2026-12-26, evening: A new look for the FMS pages

David asked for a better UI, with team 5987's look as inspiration. `static/css/tokens.css` holds the colours, type and
sizes (`--gx-*`), `static/css/galaxia.css` turns them into Bootstrap's buttons, tables and forms, and every page and
display uses them. A page written with plain Bootstrap classes gets the look by itself.

**Decided:** blue is what can be pressed or is open; solid red is only for stopping robots or a match; a state always has a
word, never colour alone. One main button on a page. The menus are grouped and their names shorter; no page was dropped.
On Match Play the clock and the scores are on top with Start, Commit and Abort under them, always in the same place, and
one line says why a match can't start. The font is Rubik (SIL Open Font License) in place of Futura, also in the bracket.
The chroma-key green, the audience overlay's layout and the referee panel's button places are as they were.

**Checked** in Chromium: 55 pages for browser errors and sideways overflow, at desktop, tablet and phone sizes, and a whole
simulated match (load, bypass, start, foul, abort, commit, final score, bracket) before and after.
**Not checked:** the real tablets, TVs and phones of the field, and driver stations with robots on Match Play.

## 2026-12-26: One look for the field, driver station, camera and stream programs

David asked for a better UI, inspired by team 5987's logo ("Now, it just looks weird"). The pages of the four programs now
share the colours, sizes and font in `look/`, the same as the FMS's own screens: flat, one blue for what can be pressed or
is chosen, red and blue only for alliances, and every state with a word beside its colour. Only the look changed; what the
buttons do did not.

**Decided:** the modes have no colours of their own any more: the one in use is marked "In use now". Drawn icons (Lucide)
stand in place of the emoji. The programs stay dark only. Solid red is only for a stop. A stop that does nothing now is grey
and dashed, with the reason, on the stop panel and on the driver station app's page; on the page it can still be pressed, and
the app then tries. "Go live" is the main button and "End stream" a red outline. The stream's overlay went from amber to the
same blue. It does not load `look/tokens.css`, as `color-scheme` there would make the FMS's display opaque in OBS.
**Checked** in Chromium with the simulated field and cameras: every tab, a whole switch to FMS mode, and both stops accepted
by a running Galaxia FMS.
The Access tab and the sign-in page on the Wi-Fi have the look too; the sign-in page brings the font itself.
**Not checked:** Windows, where the title bar should now be dark too; a real robot; OBS with the new overlay; the follow
program's own pages, which are not restyled. The pictures in `docs/` still show the old look.

## 2026-12-26, night: Setting up a new field step by step

Accounts, devices, automations and the rehearsal each had a page of their own, and nothing said where a new field starts.
Setup → Set up step by step (`web/setup_guide.go`) is the path through them; [docs/new-field.md](docs/new-field.md)
explains it. It adds no other feature: each step ends on the page that was there already.

**Decided:**
- The guide reads from the field what is done, and keeps only what it cannot see: that the name was confirmed, that a
  rehearsal ran to its end, which steps were left out, and whether the home page still offers it.
- A step can be left out, so that a missing phone or board does not hold up the rest.
- Suggested automations never use an output that moves something or a safety channel.
- HTTPS is a pull request of its own (181). The guide shows the check code of its certificate once that is in, and says
  until then that sign-ins can be read on the Wi-Fi.

**Checked** in Chromium, from an empty database to the end of a rehearsal, with a simulated stack light; and with 181 merged
in, a sign-in over HTTPS as the app does it. **Not checked:** a real phone, a real board, a real field.

## 2026-12-26, night: The whole field in one file

Setup → Back up and move makes a file with the accounts, devices, bindings, lights, automations, settings, changed games
and the field app's setup, and restores it on another computer. [docs/backup.md](docs/backup.md) explains it. The new
package is `backup`; `fieldctl/backup.go` has the field app's part.

**Decided:**
- Passwords travel only in a file with a password of its own, locked with it. Tokens, sign-ins, invites and keys never do,
  so phones join again. The camera computers' keys do not travel either: the FMS has none of them.
- The new computer keeps its own field id. What is added to `model.FieldInfo` later travels by itself, unless it is named in
  `notInRecord`; a new setting with Password, Secret or Key in its name is locked by itself.
- A restore replaces and does not mix, part by part, in a copy of the database that is swapped in when all of it went in.
- What was there is copied first, unlocked, on the same computer. Without it, going back would need every password again.
  The newest five are kept, and an upload with passwords in the open is refused.
- The page says which accounts get more rights and what opens to everybody, as a backup may come from somebody else.

**Checked** in Chromium with the FMS and the simulated field app, from one field to a new one and back: the old password and
the old device's token work on the new computer, and the field app has its name and switch password. **Not checked:** the
real field, Windows, a real switch or radio after a restore, and phones joining again.

## 2026-12-26, night: Each camera computer has a key

Until now the receiver took `/picture`, `/video` and `/computer` from every private address: any device on the field's
network could send pictures under a camera's name while the real one's computer was off, or under a new name at any time. Now
each computer signs what it sends with a key of its own (Ed25519, `camera/keys.go`), and a person lets it in once on the cameras page.

**Decided, for David to confirm:** a key for each computer and not one shared key, so that one can be taken back without
touching the others and no secret has to be typed or sent. A person presses *Let it in*, as a computer that lets itself in would let a
stranger in too. Cameras from before go on without a key until their computer is let in with one; also those of the first
program, which left only its `status.json`.
**No clocks:** a Raspberry Pi can start with a wrong one, so what is signed has a word of the receiver's in it that changes
every five minutes, and a number that counts once.
**Left:** a video is signed at its start only. Pictures still travel unencrypted.

**Checked** with the real programs and simulated cameras on a made-up `10.0.100.20`: an old camera computer with the new
receiver, new ones with the old receiver, updating each in turn, and a stranger. The question in a real browser.
**Not checked:** the real field, real cameras, a real Raspberry Pi, Windows.

## 2026-12-26, night: a rehearsal of a whole evening

`go run ./tools/rehearsal` starts the real FMS program in a folder of its own and plays several matches with simulated
devices, a moving stage, automations, driver stations and signed-in people using the app's API. Devices drop out, every
stop is pressed, and the FMS is ended by force and started again. It lists what does not work.

**Found,** both in the automations and fixed there: "Rehearse on the real field" could not start while the start button is
required, and an automation started just after its device came back gave a wrong reason for refusing.
**Added after a fault it had missed:** for a moment after the automations were loaded anew, a match could start with the
field gate open. The rehearsal now tries to start one all the time while automations are saved, the game is changed and
the FMS is started again. Against the FMS without the fix, each of the three fails.
**Checked:** 177 of 177 things are right with the night's pull requests together. An earlier run under the race detector,
without that part, found no data race.
**Good to know:** its test skips itself until the iPhone app's API and the automations are both in.
**Not checked:** real devices, a real robot, the pages in a browser.

## 2026-12-26: Adding teams does not wait for the internet

Adding teams answered with an error and added nothing when The Blue Alliance could not be reached, and took tens of
seconds with slow internet. The numbers are now stored at once and `web/team_info.go` fetches the names afterwards,
trying again (after 5 seconds, then up to 2 minutes apart) until it works. The page says what it is waiting for and shows
the names as they come. Teams without a name are looked up again when the FMS starts.

**Decided:** a fetched detail only fills in what is empty, so what somebody typed meanwhile stays. Numbers already in the
list are skipped instead of stopping the rest. **Refresh Team Data from TBA** still waits and overwrites, as it did.


## 2026-12-26: The iPhone app

David asked for an iOS app that can do everything, looks official, is clean and practical, uses the accounts of the field,
and goes to TestFlight on the account of FRCBOM and Cheesefork. It is in `app/`; [docs/app.md](docs/app.md) has the table
of what it does and what stays on the field's computer.

**Decided:**
- Expo and React Native, like FRCBOM. Bundle id `com.frcbom.galaxiafms`, Expo project `@davidmasin/galaxia-fms`.
- A red stop bar on every screen; the first tap opens a sheet, the second stops. "Stopped" is only said on the answer of
  the field. It is a second stop, and the app says so before anything else.
- Pages that are used once per event open as the FMS's own pages, signed in.
- A field from before accounts can be used without signing in, as its pages can.
- The WPA keys of teams are no longer in the messages that every display gets.
- `/api/v1/stop` and `/api/v1/match/{command}` are requests with an answer, so that the app never says that something
  happened because it was sent. Each is written to the activity log.
- A camera's newest picture goes through the FMS to signed-in admins and field technicians only, because people are on it,
  and only if the camera computer has the FMS's computer among its viewers.
- A backup saved from the app stays on the field's computer: it holds the accounts and passwords.
- Automations can be watched, switched, paused and run once from the app; moving a part by holding a button stays on the
  Field control page.

**Checked:** the tests of the FMS and of the app; the app's browser version against a running FMS with accounts and a
simulated field app: set-up, sign-in, invitations, a match from start to stop, scoring, fouls, field mode, automations with
virtual devices, pretend cameras, and an FMS that goes away during a match. **Not checked:** a real iPhone, the real
field, a real robot, a real camera.

## 2026-12-26, night: encrypted sign-in

Passwords and tokens of the accounts crossed the field's Wi-Fi in plain HTTP. Galaxia now makes a certificate of its own
once, answers HTTPS on the port it always had (`web/https.go` tells the two
apart by the first byte), and puts the certificate's hash in the code a phone scans. The app accepts that certificate and
no other, for requests, websockets and the FMS's pages it shows, through a native module (`app/modules/field-link`).

**Decided:**
- The same port, so that no firewall rule, address or guide changes. Displays, field devices and scripts stay on HTTP.
- The app sends no password or token without encryption, and does not fall back. A typed address is believed the first
  time, with a check code to compare; a known field with another certificate is refused until its code is scanned, and the
  old token is thrown away.
- A stop does not first ask who is there: the certificate alone keeps it from another field.
- Browsers cannot know the certificate, so they warn. The login page offers the HTTPS address and does not force it.
- The key is not in the database, whose backups are passed around, but in `secrets`, named after the field's id.
- After a typed address the password field says that the check code is still to be compared, until a code is scanned.
- The app's requests and websockets use Network.framework, with a small HTTP reader of our own: `URLSession` waits for iOS's
  certificate service, which stood still for three minutes on a new simulator.

## 2026-12-26 and 27, night: the iPhone app tested on simulators

`.github/workflows/iphone.yml` builds the iPhone app on GitHub's Macs and drives it on an iPhone SE, 17, 17 Pro Max and an
iPad, in light and dark, against the real FMS program and a simulated field. It uses the simulator skill David named,
fetched at one commit that was read first. How it works: [app/e2e/README.md](app/e2e/README.md).

**Found by it, and fixed in the app:** a token could reach another field at the same address; the first account was once
stored as "f" for "fta"; "Stopped" went away again after a stop on a slow link; on a new phone nothing connected for
minutes while iOS updated its lists of certificates. For the last one the tests now pause that service on purpose.
**Decided:** it runs only when something in `app/` changes, as it takes about 90 minutes. A failed test fails the run.
**Not checked:** a real iPhone, a real field Wi-Fi, the camera's QR code scan.

## 2026-12-26: Setup programs and an Update button

David copied .exe files by hand. Now `galaxia-field-setup.exe` and `galaxia-ds-setup.exe` install to a folder that is not
shared, take settings and data along, and start the programs with Windows. **Version and updates** in Galaxia Field and
Galaxia Driver Station changes the version and goes back. How it works: `docs/installing.md`.

**Decided:** the older folder is copied, never changed. Nothing is updated without a press, or around a match. A version
that does not start is taken back by itself. Going back keeps today's data.

**Checked** by `tools/installer/test_update.mjs`, with real programs on Linux and on a Windows computer at GitHub: damaged
download, match during the download, program ended in the middle, broken version, no internet, uninstall.
**Not checked:** David's computers, a real sign-in after a restart, Windows' administrator, SmartScreen and firewall
questions, the real field. The button works from the first release made with this workflow; v1.1.3 has no package for it.

## 2026-12-27: The iPhone app's first Connect

On new simulators the first Connect sometimes said that the field does not answer. The app's log had 6 seconds between
iOS's refusal of the certificate, which the app only wanted to see, and the end of that connection, and the connection to
the field came after it. The app now drops that connection without refusing.

**Checked:** the native half on a Mac. **Not checked:** the cause itself, which was read from the log and not reproduced.

## 2026-12-27: The Update button takes only signed releases

David said yes to signing before the first release. `galaxia-sign` makes a key on David's computer and signs a release's list
of checksums there, so getting into the GitHub account is not enough to put a program on the field computers. The
programs carry the public key (`update/signing_keys.txt`). Steps: "Signing a release" in `docs/installing.md`.

**Decided:** the key stays with David, protected by a password (typed, or made up and kept by Windows), and not in GitHub's secrets, which the same account can
use. Without a key in the file the release workflow stops.
David's key was made on the HOME computer on 2026-12-27; its public line is in the file.
**Checked** with real builds: no signature, a stranger's signature, a good one. **Not checked:** `galaxia-sign` on
Windows with a real release, as there is none with the packages yet.

## 2026-12-27, night: Two ways past the accounts closed

A computer made admin by its address on the field app's map could make accounts and change the admin's password, and
addresses are easily taken. It now never manages accounts, tokens, invites, sign-in settings or backups. And a page of
any other website, open on a computer the FMS lets in without a sign-in, could press its buttons; that is now refused.

**Decided:** a stop and what field devices send stay free of the check, and so does anything that brings a token.
**Checked** by tests of every such route. **Not checked:** the real field.

## 2026-12-27: Faults found by trying to break it

Whole evenings, full disks, damaged files, a lost network, large events and nonsense sent to every page. The two that
touch stops: a stop reached the robots with the next regular packet, up to half a second later, and reading the
results of a long event held the arena loop for seconds. **For later:** work that grows with the event does not belong
under the arena's lock (`web/arena_lock.go`); `The arena was held` in the log names who did it.

**Checked** with the rehearsal, simulated driver stations and boards. **Not checked:** the real field, Windows.

## 2026-12-27, night: Moving the field computers to the new programs

The first move from a copied Galaxia to the installed one was tried with the real older programs on a Windows computer at
GitHub (`tools/installer/test_move.mjs`): version 1.1.3 and the programs of 2026-12-26, old and new together, and back.

**Found and fixed:** a new driver station app sent its stops to the space bar instead of Galaxia while the field ran 1.1.3,
which does not say which modes use the FMS. Windows' firewall asks again for every version, as each has a folder of its own, so the setup program now
makes the rule. An older copy that still ran passed for the installed one. A damaged version could not be repaired. Data
that a failing new version had touched stayed so. Ending an update at any step, by force, leaves one whole version.
**Decided:** going back asks whether to keep today's data or take the data from before. Each computer shows the versions of the
others but is updated at that computer, since only the person there can see whether the robot is disabled.
**Not checked:** David's computers, SmartScreen, the administrator's question, a real restart, the real field.

## 2026-12-27: Field devices stop safely, what was left

The gaps S1 to S5 of the 12-26 review were closed in main in their main parts. Tests for each found smaller cases, now
closed: a part or a horn that started because its board came back, an A-stop lifted or the field unmarked; a servo that
travelled when a stop was lifted; relays switched on before it was known that people marked them as moving; a horn's longest
time kept only by its board; an off command overtaken by an on; outputs left on when the FMS closes. The page warns about
a stop on a plain input. Rules: `docs/devices.md`, "Moving parts". Tests: `device/safe_state_test.go`.

Trying the pretended board with its cable out, its power out, restarted and hanging in the middle of a movement
(`field-devices/kits/pretend/movement_test.go`) found one more: after a silence of one to a few seconds the motor, which had
stopped by itself, went on by itself. Every repeat of a command now names its movement (`since`), and a device does not take up
again a movement that it ended. This needs the devices' new programs (firmware 1.0.1); older ones do as before.

**Checked** with simulated devices, and with the Python SDK of today and of before 12-26 over real MQTT. **Not checked:**
real boards, and
the 1.0.1 firmware on an emulator: it was built, and its rules were tested on a PC.
Field Control now names every output that something asks for and the FMS keeps off, with the reason (`device/held_off.go`).

## 2026-12-27: Which computers can open which

David asked that it be easy to say who can reach what, "even between computers". The ProCurve 1700-24 cannot filter one
computer from another inside a VLAN, so the computer that is reached does it: `galaxia-guard` sets its firewall from a rule in the
field app (Network tab, "Who can open this computer"). What can and cannot be blocked: `docs/computers.md`.

The map also tries, from the computer itself, whether one can open another now, and hands the list of who may look at the
cameras to the camera program through the guard on that computer (`-viewers` stays, and adds to it).

**Decided:** off until it is put on a computer and a rule is chosen. The field computer, robot, radio, switch and router
always get in, which the guard itself holds. The last list stays when the field app is closed. A guard follows a field once
the code was confirmed on both sides.
**Checked:** network namespaces on one bridge with real firewalls (`TestComputersOnANetwork`); on Windows, see the pull request.
**Not checked:** David's computers, the real field.

## 2026-12-27: Each driver station is let in once

Until now the driver station app could change the field only by its computer's address, a sign-in on that computer or the
field key. It now has its own key: "Let it in" once on the field app's Access tab, and it may switch the mode from then on.
How it works and what it does not give: `docs/access.md`.

**Decided:** the key stands in for the field key as well; old ways go on until somebody takes them away; stops and
matches never look at the key; no clock is needed, since these computers have no internet.
**Checked:** both programs in simulation, restarted in turn, and each with the other one of main.
**Not checked:** Windows, David's computers, a station's port in FMS mode.

## 2026-12-27, night: Who can reach what

David wants it to be easy to say who can have access to what, also between computers. Setup, "Who can reach what" has every
person, computer, phone and device with what each reaches, and changes it with a press. How it works: `docs/access.md`.

**Decided:** no new store: people stay accounts, devices stay the field app's rules, and the rules there are taken over.
Single permissions can be taken from an account, but never watching or stopping. Being an admin or changing the field's
mode without signing in is not newly given to a device. What cannot be blocked is called "Not blocked".
**Checked** in a browser at computer and phone width against the simulated field, with a played guard.
**Not checked:** the real field, its switch and its computers.

**Also on the page (2026-12-27, night):** driver station apps that ask to be let in, and those that were (PR 196), and a button
that tries whether one computer can open another (PR 190). Checked in a browser with the real driver station app asking
the simulated field app; the try had no computer to reach there.

## 2026-12-28, night: Only the field's own names

A website can let its name lead to the field computer after its page has loaded; the browser then takes the FMS for a
part of that website. The FMS and the field app now refuse every name that somebody on the internet can own.

**Decided:** by kind of name and not by a list, so a computer's own name and Tailscale go on working. Stops, devices and
whatever brings a token are never refused. **Not checked:** the real field.

**Access for one evening (2026-12-27, night, still PR 191)**
- An account, the accounts of an invite, and what is chosen for a device can end by themselves: tonight (5:00 by the
  field computer's clock), in a week, or at a time given over the API. Accounts keep `EndsAt`, a device's rule `until`.
  An ended account cannot sign in and loses what it has open within 10 seconds; it stays in the list. A device is as
  everybody again. An admin's account cannot end, so that nobody is locked out of the field.
- Accounts, Invite someone: three buttons fill the form in for volunteers, a team or visitors tonight. They make nothing
  by themselves. Buttons that switch the sign-in settings for an evening were left out: one press that opens every page
  to everybody is easy to forget.
- The panel of a person or a device starts with what they can do, in words (`can` in `/api/v1/access`).
- From the review: a website's name passed the check with any `Authorization` header. Now only with a token this field
  gave out.
- Checked with tests and in a browser at 1400 and 390 px with the simulated field app. Not tried on the real field. An
  older Galaxia does not know the ends: after going back to one, what was for a time stays.

## 2026-12-27, night: Fewer presses from one match to the next

Walked through a practice session in the real pages as operator, scorer, referee, drive team and audience. A one-robot
test match took typing the team, **Substitute**, five bypasses, start, commit and a question, every time. Now it is two
presses. How it works: `docs/running-matches.md`.

**Decided:**
- Repeating a match bypasses only stations without a team. A team's robot always has to be there or be bypassed by hand.
- Putting a team into an empty station before a match ends that station's bypass.
- The question before a commit counts only open tablets in test and practice matches; official matches ask as before,
  and name who is missing.
- Discarding a test match keeps its teams.
- The practice queue can load the next match itself, off by default; it never starts one.
- Whoever may run matches may add a missing team number from Match Play, as anyone may already queue one.
- Loading a match over a result that is not committed asks first on Match Play, and is refused to the app.
- Refusals on Match Play are a note on the page, as a browser alert held up the page and Abort with it.
- A browser's sign-in ends 30 days after its last use, not after it was made, and a page that was signed out says so.

**Checked:** the Go tests, the rehearsal, and Chromium against the real program with one pretended driver station.
**Not checked:** the real field, its access point and switch, real tablets and station screens.

**Later the same night:** what happens when a tablet's Wi-Fi drops in a match, tried in Chromium through a proxy that
goes silent. The tablet used to notice late, lose the presses, and come back as a second panel that had not committed.
Now it notices within about five seconds, keeps score presses and new fouls, and sends each once when it is back in the
same phase; otherwise it names them. The station screens say what the drive team waits for, and fit screens that are not
1080 pixels high.

**Decided:** kept presses are sent without asking for 30 seconds and only within the phase they were made in; cards,
corrections and commits are never sent late. **Abort** on Match Play is the exception: it is sent again for 30 seconds while the match still runs, and the page says until then that it has not arrived.

## 2026-12-27, night: The apps say what is wrong and what to do

The Field tab begins with what is wrong and the first thing to do about it, with a button where the app can do it
(`fieldctl/problems.go`). The driver station app begins with "Ready to drive": the cable, address, field app, Driver Station,
robot radio, robot computer, robot code and stops, in that order (`cmd/galaxia-ds/check.go`). The faults are the ones met on
the field: a switch at another address, ports set for the other mode, a renamed USB adapter, two field apps, a missing address,
a robot without code. `galaxia-field -simulate -simulate-fault vlans` and the like show them.

**Decided:** looking never changes anything; a fix is a press on the field computer, and is refused around a match when it could
cut robots off. What follows from another fault is not listed. The fixed address of a driver station computer is kept before
the app takes it off. New fields between the apps are optional, so either app may be the older one.

**A fault found on the way:** a mode change on the ProCurve 1700 put every port the app does not place into VLAN 1, so with
no router address on Setup it took ports 22 and 23 out of the school's internet VLAN and joined the two networks. The app now
reads the switch first (`hp1700Plan`): a port in a VLAN it does not set up stays there, and one the field needs stops the change.

**Checked:** every fault in the simulation, old and new versions of the two apps with each other. **Not checked:** the real
switch and radio, and the address buttons on a driver station computer with Windows' administrator question.

## 2026-12-27/28 (night): The cameras and the live stream, easier to run

The camera setup page has one box at its top with the one thing to do next, from an empty computer to **Everything works**. The
cameras page counts the live cameras, and a camera that shows nothing has a button where one can help. The live stream page
says in one line whether one may go live, with what is missing first. More faults have a sentence of their own: a computer on
another network, a USB port with two cameras on it, a camera that keeps stopping, a full disk, and an ffmpeg that a virus
scanner took away, which said "not plugged in" until now.

**Decided:** on a new computer all cameras are ticked and shown. On a laptop none is until somebody presses it, as its own camera
can have any name.
A recording says when a camera was away in the middle of it, and which one. A healthy camera shows only a green dot and its name; the numbers come with the mouse. How matches are recorded did not change.
When the FMS wants a sign-in also for watching, the stream program gets the match through the camera program, which has
the token; it lost the chapters, the title scene and the replay before.
An OBS that is open and waits for an answer in its own window was called closed; the page now says to look at it.
**Checked** with simulated cameras: the new program with the one from main, either of them on the driver station PC, up to letting
the computers in; `camera/browser/` (now with the setup page and the live stream page, whose programs are stood in for).
**Not checked:** real cameras, Windows, a real OBS with these pages, and the new sentences on faults of a real camera.

## 2026-12-27: One handbook for a field evening

`docs/handbook.md` goes from installing the two computers to an evening of matches and closing up, in simple words. The FMS shows
it under **Handbook**, without a login and without internet: the page and its pictures are in the program (`web/handbook.go`,
`docs/docs.go`; goldmark turns the Markdown into HTML).

**Decided:** it describes main; a table at the end says what each open pull request changes, and whoever merges one moves its
line into the text. The other guides are links to GitHub, so they need internet.

**Checked** by doing the steps on the real programs with a simulated field and pretended driver stations. **Not checked:** the real field,
Windows' own questions, a real radio.

## 2026-12-27 (night): The iPhone app's first minutes

David asked to check that the app works the first time. No simulator shows what a real iPhone does first, so the way in
was gone through by reading and trying, and each bad moment now ends in words that say what to do.

- The app finds the field by itself (Bonjour, which the FMS already announces) and goes on looking. Before, it looked once,
  while iOS was still asking whether it may use the local network.
- When nothing answers it says why, as far as the phone can tell: no Wi-Fi, no permission (with the way to Settings), a
  VPN, another Wi-Fi, or a Galaxia that is too old. It goes on by itself once that is put right.
- With a Galaxia from before accounts, such as 1.1.3, it opened a field whose screens stayed empty. It says now that
  Galaxia has to be updated there.
- A password can be looked at while it is typed. A screen opened by a scanned code has a way back.
- A code on a page opened as galaxiafms.local holds the address, as not every access point passes names on.

**Not checked:** a real iPhone. Simulators do not ask about the local network and have no camera.

## 2026-12-27: More in the iPhone app

David asked for more in the app. New: a practice match typed on the phone, robot logs with the battery through a match
(test matches too), correcting a result, adding a field device and choosing what it does, trying all devices by hand,
single permissions for an account, and "Who can reach what" for admins.

**Decided:** nothing here needs a newer Galaxia. The access screen shows only what `/api/v1/access` answers, and its row is
hidden where there is no such answer. A practice match is a test match, so its score is not kept, and empty stations are
bypassed. A correction is refused when somebody else changed the result meanwhile. No match is loaded over one that is
not committed yet, as the field would drop its score without a word. Moving parts are still moved only on the FMS's page.
**Checked** in a browser against a real FMS with pretended robots and devices. **Not checked:** a real iPhone.

## 2026-12-27: The FMS pages fit a phone

Every page made from `base.html`, the panels and the displays were opened at 390 pixels with a full event. Match
review, editing a result, the match logs, Teams and Displays reached past the side. Their rows are now small blocks on
a phone, by CSS at the end of `static/css/galaxia.css`; only the three match log templates changed. The rows of one
log, 18 columns, move in a window of their own instead. Fields no longer
make an iPhone enlarge the page. A new wide table takes `.table-stack` (see the top of that file).

**Decided:** where another pull request of the night changes the template, the CSS finds the table by its links
(`:has`) instead of a new class. Displays are as they were, also on a phone, since the same pages hang on the TVs.
**Checked:** 48 pages at 1440 pixels are the same as before, picture against picture. **Not checked:** a real iPhone.

## 2026-12-27/28 (night): An evening with everything new switched on at once

`tools/rehearsal -network` plays the parts made this night together, each program on a pretended computer with its own address:
sign-in required, the access page changing rights during a match, a driver station let in by key and taken off the list, a
guarded computer, the commands for the next match, and the check against pages of other sites with every program calling.

**Decided:** it is a second evening beside the first one, since it needs root and Linux; it skips nothing of the first. Its robots
measure when an order arrives, so a stop that waits for the next regular packet fails.
**Checked** by breaking the programs in 53 ways, one at a time: 52 made the evening fail, and the list is in the pull request. The one
that got past it is a stream program that is deaf to the match's events, which only OBS would show. **Not checked:** Windows, a real
switch, access point, radio or robot, a real browser, OBS, and the iPhone app.

## 2026-12-24: Driving the robot from home

David asked how someone can drive the robot from home. `galaxia-sc remote on` puts the robot itself on a Tailscale
network with only its team address offered, so a Driver Station at home works with the team number. Off by default,
off after a restart, with a time limit; `drive-from-home.cmd` does it from Windows. Tried between two network namespaces
with a private control server: 200 of 200 Driver Station packets answered from 10.59.87.2, and none after `off`.
Found there: without a route of its own the robot answers from its Tailscale address. Not tried yet: the real robot
and the real 2027 Driver Station.

On the field's internet (the school's wired socket) Tailscale's control server never answers, while the school's Wi-Fi
lets it through, and David says the school agrees to using that. `galaxia-relay.exe` (cmd/galaxia-relay) runs on the
field PC and passes the robot's Tailscale traffic, and nothing else, out through its Wi-Fi; the robot finds it by itself.
Tried in network namespaces with the straight way blocked: 200 of 200 packets answered, none after the relay closed.
Its Windows parts (the adapter choice, the firewall rule) are only compiled, not tried.

## 2026-12-25: Choosing which devices can reach the robot

David wants only the devices he picks to reach the robot, and to see clearly who can. Until now anything on the field
network could, in normal mode. `galaxia-sc access` keeps a list of MAC addresses in the robot's own firewall, off until
switched on, with a one-minute trial so nobody locks themselves out; `robot-access.cmd` is the menu for Windows. Tried
between network namespaces: listed devices get through, others do not, and a removed one is cut off at once. Not tried
on the robot: whether the robot radio passes each device's own MAC address on has to be checked there first.

The school's Wi-Fi turned out to block Tailscale too, so the relay only works over another network (David's phone).

## 2026-12-25: Choosing who can reach the robot in the field app

David wants to choose on the field app rather than in `robot-access.cmd`. The Network tab has a panel, **Who can reach
the robot**: devices nearby with their names from the map, Allow, Remove, and the list on and off. The app signs in to
the robot over SSH, installs `galaxia-sc-access` itself, keeps the field PC on the list, and switches on only when a new
connection gets back in through it. It also settles the open question by itself: if the robot sees the field PC under
another MAC address, the radios hide them and the list stays off. Tested against the simulated field, and the real
script over real SSH with a stand-in firewall. Not tried on the robot.

## 2026-12-27: Who can reach the robot, on each device

David looked for the choice in the device's own panel on the map, so it is there too, under **The robot**. The radios'
addresses on the team's network (10.TE.AM.1 and .4) and the robot's are no longer offered as devices to allow.

## 2026-12-28: The handbook takes in the night's changes

The table "What changed on 2026-12-28" is gone from `docs/handbook.md`: its lines are now steps in the parts they belong to, and the
pictures of the field app, the driver station app, the queue and Match play are new. Added: who can reach what, the
robot's own list, and driving from home.

**Checked** by following the changed steps on the programs with a simulated field and pretended driver stations: a match from
the queue to **Commit, same teams again**, an unknown team, Load over a result, letting a driver station in, and the robot's
list. **Not checked:** Windows, installing and going back, the real field, a real robot's list, the iPhone app, driving from home.

## 2026-12-27, night: The robot's list on Who can reach what

The robot's own list (PR 144) can be seen and changed in the Robot column of Galaxia's page (PR 191), so that access is
chosen in one place (`fieldctl/robotlist.go`). Normal mode only, never during a match, and the field PC stays on it.

**Decided:** the page shows the robot's last answer and asks again meanwhile, as SSH takes seconds. The robot's password
and a robot that changed are still settled on the field PC only.
**Checked** in a browser against the simulated field and robot. **Not checked:** the real robot.

**Merged with the rest of the night (2026-12-28):** the setup program of the field computer did not bring `galaxia-relay.exe`,
which driving from home needs on some networks; now it does. Letting a driver station in by its key does not put its
computer on the robot's list, and the guides say so.

**Found by the checks on this merge (2026-12-28):** the FMS and the stream program could connect to an OBS that was still
starting. It refuses every request then, so its version, scenes and running recording stayed empty until something changed. Both now
wait until OBS answers (`obs/director.go`). The cameras page's test of a recording with a gap now makes the gap long enough.

## 2026-12-28: The guard comes with the setup programs

Both setup programs bring `galaxia-guard`, with **Galaxia Guard** in the Start menu, so nobody has to copy it by hand. It stays
off until somebody opens it and chooses a rule.

**Decided:** an update of Galaxia leaves a guard that is on as it is, and removing Galaxia does too, since taking it off opens
the computer again. Both are in `docs/installing.md`. **Not checked:** opening it from the Start menu on a real computer.

## 2026-12-28: Version 1.2.0

The first release with the setup programs and signed updates; notes in `docs/releases/v1.2.0.md`. The whole build of
`release.yml` was run by hand first, without publishing. The Update button offers it only once David has signed it.

## 2026-12-29: Driver practice without a schedule

**Practice** runs a whole match, one part of it or free driving for one team or more, keeps a list of the runs, and starts the next one
with one press (`field/practice.go`, [docs/practice.md](docs/practice.md)). A run is a test match, so the stops and the checks before a
start are the same. The first page and the menu go by what the field is used for; what belongs to a tournament is under **Tournament**.
Galaxia Field has a practice card, Galaxia Driver Station a link.

**Decided:** free driving ends after at most 15 minutes, since a robot must not stay enabled after everybody left. Nothing is loaded
when Galaxia starts, because that sets up the access point. Other computers start a run on Galaxia's page and not in Galaxia Field,
where changing the mode is allowed to people who may not run matches.
**Not checked:** the real field, a robot, Windows.
## 2026-12-29: A new computer reaches the robot with one yes

A programmer's laptop used to need a hand-made address on the robot's network and a line on the robot's list. Now it gets
`galaxia-join` from the field app's `/join` page or from the driver station app, shows a code, and somebody lets it in: at the field
computer, on Who can reach what, or over the API. The guide is `docs/joining.md`.

**Decided:** letting in is a permission of its own, for admins only by default and never for a team or by address; for a week unless
another end is chosen, and for a driver station without an end; normal mode only; the robot's list is never switched on or off by it; the
laptop keeps its address for 30 minutes when the field app is closed.
**Checked** with the real programs on a played network (`cmd/galaxia-join/network_linux_test.go`), and in a browser against the simulated
field. **Not checked:** a real laptop, the real radios and robot, antivirus programs, Windows' warning for the unsigned file.
## 2026-12-29: The field's devices work for the programmers

Most evenings are for robot code, not for matches. **Run → Programming** shows the sensors, times the robot with them,
switches lights by hand and shares the sensors with robot code over NetworkTables (`bench/`, `docs/programming.md`).

**Decided:** nothing there moves a part of the field, and robot code may switch only the lights that a person ticked. A relay, digital or pwm output may drive
a motor, so it stays off until somebody who sets up devices says that nothing moves on it. The link to the
robot is off until somebody turns it on, and rests while a match of a tournament is loaded.
**Checked** with the real program, virtual devices and a robot program on WPILib 2027's own NetworkTables (alpha 6, Linux):
sensors, counts, lights, stopwatch, the field stop, a match, a robot that restarts, closing Galaxia.
**Not checked:** a real board, a real robot, Windows.
## 2026-12-29: A page for the people who program the robot

**Run > Robot** shows what the robot says of itself (battery, code version, warnings, any value as a graph) and records every
time it is enabled. Two recordings can be laid over each other, and each opens in AdvantageScope. The API `/api/v1/robot`
serves the page and the iPhone app. The guide is `docs/robot-data.md`.

**Decided:** Galaxia only reads the robot; the reader's connection has no way to publish, and a test fails if anything is
written. It gives the field computer no address on the robot's network and says instead which one is missing. A scheduled
match leaves the robots alone. Recording is on by itself, with at most 5 GB, and the oldest without a star go first. Notes,
marks, pins and limits need the permission to reach the robot; choosing the robot and deleting need the one to put code on it.

**Not checked:** a real robot. It was tried with `tools/pretend-robot`, which speaks NetworkTables 4 as WPILib does. The
downloaded log was read with WPILib's own log reader, not yet in AdvantageScope itself. The names of the topics come from the
sources of WPILib, AdvantageKit and DogLog.

**Second round, together with the other work of the day (2026-12-29):** a recording belongs to the practice runs that went on
in it and says who drove, and it holds the field's sensors, outputs and stopwatches from its first moment. When the robot does
not answer, the page has the command that gives the field computer an address on the robot's network, and the one that takes it
off, which has to come before FMS mode. The live stream (`stream/robot.go`) sees with a 2027 robot program too that an FMS is
attached; it knew only the older name. Tried against pretended robots.

## 2026-12-29: Version 1.3.0

The practice and programming work of the day; notes in `docs/releases/v1.3.0.md`. Tried first on the combined branch: the whole
build of `release.yml` without publishing, every mix with 1.2.0's programs, and an update from 1.2.0 and back with the same
database (Linux). The Update button offers it only once David has signed it.

## 2026-12-29: The programming team's screens in the iPhone app

**More → Programming**: the robot as it says itself, its values with charts, its recordings with a note, marking a moment, who
has the robot, letting a new computer in, and the field's devices without a match. Each is there only when the field's
Galaxia has its routes, so nothing changes with 1.2.0. An alert says when a computer begins to wait, and when robot code fails.

**Decided:** what the robot said over two seconds ago is "Not known", and no robot state is green. A computer is let in only
under the code to compare, for a week unless somebody chooses otherwise. A screen no longer throws an answer away because the
next one was asked for meanwhile, as happened on a slow Wi-Fi.
**Changed after a try with the real routes:** a chart holds a value until the robot says another one, and no longer than the robot
was heard (it had drawn slopes that never were). A yes to a computer sends back its code and what it wants. A driver station that
wants the robot too is let in under New computers only, not also under Who can reach what. A lamp's buttons open below its row.
**Checked** in a browser, with a pretend robot, laptop and field devices behind the joined branches of the other three parts, and
with an FMS of 1.2.0, where nothing shows. **Not checked:** a real iPhone, robot, laptop or field device.

## 2026-12-29: A journal of the robot's code

**Run > Code on the robot** notes each start of the robot's program, with the version if the code says it, its recordings, its
practice runs and a note. **The whole evening** (`/tonight`) sums the evening up for a mentor, also as a PDF. The guide is
`docs/code-journal.md`, the package `codejournal/`.

**Decided:** what the code says of itself is shown as that, never as who did it; which computer deployed cannot be seen, so the
page names those that were let in and there. A start is known by the robot's clock or, where that goes on, by all values being newer than
the break. The journal is a file of its own, at most 5000 starts, and part of the field's backup.
**Checked** with `tools/pretend-robot` in a browser, also stopped and started again. **Not checked:** a real robot, a real
deploy, a SystemCore, real laptops.
## 2026-12-29: Reach the robot in normal mode

**Reach the robot** in Galaxia Field gives the field computer its address on the robot's network, which had to be typed as a
command before, and takes it off by itself: before a change to an FMS mode, when the field turns out to be in one, when the team
changes, and when the app closes. A closed app had left the addresses of access by login behind when it closed for an update; that
is put right too.

**Decided:** 250 to 253, which neither the radios nor Galaxia Join give out. The page reads the adapter and remembers nothing. A change
to an FMS mode stops at its first step if the address stays, since a match would not work with it. One that somebody typed goes with
that change too, but no timer takes it off. Galaxia and the field app refuse whoever comes in at the computer's addresses on the
robot's network, where a device that is kept out by its field address has another one; the field app sends them with its rules. The address is put on with Galaxia Join's code.
**Checked** on the simulated field in a browser; on a real Windows by a test on GitHub, with a container in the robot's
place. While nobody is at the robot's address, Windows sends what is for it to another adapter's gateway, route or not; so the
field app asks for the robot from its own address there every five seconds, which brings the way back when the robot comes on. **Not checked:** a real robot, radio or
field computer.

## 2026-12-29: A screen for the workshop's TV

**Displays → Workshop** (`/displays/workshop`): the robot, its battery and code, the practice clock, quiet field devices and the
code to scan for a new computer, in type that is read from across the room. The guide is `docs/workshop-screen.md`.

**Decided:** it goes by what the field is used for, and shows nothing of a robot at an event. It has no sign-in, like the other
displays, so what it gets is chosen field by field: no person's or computer's name, no driver, no note, none of the texts of the
robot's program. What the robot said over two seconds ago is "Not known", and "Disabled" has no calm colour. What other parts of
Galaxia know (which battery, the robot check, since when the code runs) is asked over their own routes, as somebody who may only
watch and see the robot, and is left out where a route does not exist.
**Checked** in a browser at 1920 by 1080, 1280 by 720 and phone size, with a pretended robot and a simulated field: a run in
normal mode, a robot that hangs or is off, Galaxia hanging and starting again. **Not checked:** a real TV's browser, a real robot,
and the tiles of the parts that are not merged, which were tried with made-up answers.

## 2026-12-29: A page for the first evening on the real field

**Setup → First evening** (`/first-try`): the steps to try the field for real, in an order in which nobody gets hurt, each with
what to do, what to see, an answer, a note and what the field sees by itself. The answers end in one text file to send.
There is a page to print. The page only tells; it switches nothing.

**Decided:** normal mode comes first, as most evenings are in it, and FMS mode with its stops is another evening. The robot's
wheels turn only after the space bar was seen to stop them. In a match with FMS the Driver Station ignores its space bar and Enter
(WPILib's pages say so), so there the first stops are Abort match, E-STOP in Galaxia Driver Station and the pulled cable. A stop that did not work holds every step with a robot that is on,
until it worked: skipping it or taking the answer back does not help. A step for a page that this Galaxia does not have is not
shown, so the steps can be written before their part is merged.
**Checked** in a browser with a simulated field and a pretended robot. **Not checked:** the real field, for which it is made.

## 2026-12-29: The robot's side screen on the iPhone

**Programming** in the app has a **Side screen** (state, battery with its last minute, six values in big digits, a mark in one
press) and lays two recordings over each other. The check of the robot, the journal of its code, the batteries and the
measurements each show once the field's Galaxia has their routes ([docs/robot-on-the-phone.md](docs/robot-on-the-phone.md)).

**Decided:** the chosen values are kept on the phone and do not change the pins others look at. A battery is changed only after a
yes, also when its label was scanned.
**Checked** in a browser with Galaxia 1.3.0 and a pretend robot, with made-up answers for the parts that are not in 1.3.0, and with
1.2.0, where nothing shows. **Not checked:** a real iPhone, robot or battery label.

## 2026-12-29: the coach runs practice from the phone

The app's Practice tab has a clock across the whole width, sounds beside the vibration, the driver's best and a note at the end
of a run, and a chart of each driver's runs. A **stopwatch** times laps and cycles with no field at all and keeps its runs on the
phone ([docs/app-practice.md](docs/app-practice.md)). Drills of the field are shown once the field has them.

**Decided:** the stopwatch's runs are never sent to a field. In normal mode the clock itself says that only the driver stops the
robot. A run that was ended early counts for no best. The sounds play on a silent phone too, and one switch turns them off.
**New native part:** `expo-audio`, without a microphone, so the app needs a new build.
**Checked** in a browser of phone size, alone and with a Galaxia 1.3.0 whose robots listened to their own driver station; drills only
with made-up answers. **Not checked:** a real iPhone, its sounds and vibration, a robot that the field holds.

## 2026-12-29: A field library for robot code, and a pretend field

`sdk/robot/` replaces the two classes in `field-devices/robot/`: one file for Java and Kotlin, one for Python, with sensors,
counters, lamps, sounds, stopwatch results and marks. `galaxia-build.gradle` puts into the program which code it is, under
`/Galaxia/Code/`; the library also says which sensors and lamps the code uses, under `/Galaxia/Uses/`. `tools/pretend-field`
stands in for the field beside the WPILib simulator, on the same computer only.

**Found on the way:** the betas of WPILib 2027 count NetworkTables time in nanoseconds, the alphas in microseconds, under the same
names. With a beta the old classes said "not connected" for ever. A lamp switched with true could not be given back with an empty
text, since a topic keeps its first type. The same sound asked for twice was played once.

**Decided:** no vendordep, since it needs a server or an absolute path; one file that needs no change is less to go wrong. The
pretend field refuses every address that is not this computer. The names of the computer and its user are left out of the build
facts, since everybody who reaches the robot can read those; one line adds them.

**Checked:** the same program in Java and Python on WPILib's own NetworkTables, against the code of the Programming page and
against the pretend field, with alpha 6 (Java) and the first beta (both). **Not checked:** the WPILib simulator itself, a real
robot, Windows, a deploy with GradleRIO or RobotPy.

## 2026-12-29: The robot's batteries

**Run > Batteries** says which battery is in the robot, what each one did, how tired it seems, which to take next, and when to
change it (`battery/`, `web/batteries.go`, `docs/batteries.md`). It works through the recordings of the Robot page, old ones too.

**Decided:** it only advises, and nothing moves by it, as anything on the robot's network can fake a voltage. A higher voltage
after the robot was off makes one question to people, never a change by itself. How tired a battery is, is a comparison with the best
battery of the same robot and not an absolute number. `batteries.json` is beside the database, and it is a part of the field's backup file.
**Not checked:** a real robot or battery. The limits (12.2 and 11.9 V at rest, 9.5 and 8 V under load, 35% and 70% more sag) are chosen
from how lead-acid batteries behave and have to prove themselves.

## 2026-12-29: One list of notices, on every page and in the iPhone app

**A bell on every FMS page** and **More → Notices** in the app show what needs somebody: a computer that waits, a robot that is not
heard, a low battery, a quiet field device, access that ends, a full disk. Each person gets what their permissions allow. With an
older Galaxia the app has no such row and tells what it told before.

**Decided:** a notice opens a screen and carries no button that acts. Notices by the phone itself are switched on by the person.
They come from the phone's own look at the field, which iOS allows seldom, and the screen says so. The sign-in stays readable on an
unlocked phone only, so a locked iPhone finds nothing; making it readable would have weakened every phone for a look hours apart.
No push token is asked for. The two ways to be told on a locked phone are in docs/notices.md, and wait for David.
**Checked** in browsers from 320 to 1280 px with a simulated field and a pretend robot. **Not checked:** a real iPhone, the phone's
permission question, its own look in the background, a real robot.

## 2026-12-29: The driver station app on a programming evening

Galaxia Driver Station arranges the screen for what the field is used for. For programming: the editor, Elastic or AdvantageScope, and a
strip with the robot, its battery, its code, the time this computer has left and the field's sensors; for practice the strip with
the clock. Joining stands at the top of the page with the code while it waits. The stop panel says what it does in normal mode. Over the Driver Station goes Elastic, Tuner X, AdvantageScope or any open program.
Closed: the app took requests from a page of any other local port.

**The stops, after David: "when I try to click it it works (if it works) bad".** Found by reading and arithmetic, not on his laptop:
the FIRST Driver Station needs 1280 pixels at 100 % and was asked to be narrower, so it lay over E-STOP on a laptop's screen; a press
brought the Driver Station to the front, over the stops, and gave it the key for whichever of its own buttons was used last; the key
was down for no time at all; and the button said "Sent" whatever happened. Now the stops have a column along the right edge that Windows
keeps free, the Driver Station stays behind, the key is held for 100 ms, and the button says what Galaxia sees of the robot.

**Decided:** the Driver Station and the stops never change places. Windows move on a press only. An editor is never started. The strip
does not read `/api/v1/bench`, since whoever reads that counts as somebody at the bench and keeps lamps on that were switched by hand.
The strip has no colour that says "safe", and no stop.
**Checked** with a simulated field, a pretended robot and a pretended Galaxia Join, its pages in a browser, and its windows under Wine.
**Not checked:** Windows keeping the strip's line free with a maximized editor on a real computer, WPILib's own VS Code and AdvantageScope
(their program names are from memory), a real robot, field or laptop.

## 2026-12-29: Ready roles, remembered laptops, and access that warns before it ends

**Setup → Accounts** has the roles mentor, programmer and driver, each filled in with one press, and makes a sheet of invites from
a list of names. A programmer's laptop can be let in as their own and is then remembered as long as the admin chose. A quarter of
an hour before a computer's or an account's time ends, those it concerns are told, and one press gives one more hour. Guides:
`docs/accounts.md`, `docs/access.md`.

**Decided:** at its end a computer keeps the robot while that is enabled, ten minutes at most after a warning somebody saw and an
hour at most otherwise, because "enabled" is only the robot's own word. An own laptop asks again every evening until an admin
chooses longer. A mentor may let computers in for a week at most, and cannot make accounts. A programmer has no `devices`
permission, which moves parts of the field. Driver practice got a permission of its own, `practice`.
**Not checked:** a real laptop, robot or field.

## 2026-12-29: The app's first start

**Look around without a field**, on the first screen, opens the whole app with made-up data and a robot that drives a pretend
run. The demo takes the place of the client and of the live connection (`app/src/api/demo-client.ts`, `app/src/lib/demo/`) and has
no network code, so no screen knows of it. It is marked in the title bar and above the stop, and its stop says that it stops
nothing. A person who joins gets a user name to begin with and lands on the screen of their role. A field the phone knows is seen
in the list when it is on this Wi-Fi, and is found again at another address by its certificate.

**Decided:** the demo is entered only by a press, never by a failed connect, is not offered while a field answers, and is not
kept: the next start is as if it had not been. Its data are real answers of a simulated field on 1.3.0 with other names, in one
file. Programmers start on Programming; drivers on Practice, but on Field while the field is used for an event; scorers and
referees on Score at an event. Two fields with the same address no longer push each other out of the list, as most fields have the same one.
While the phone does not give out the saved fields, as when it is locked, the app waits and says so; it had taken that for no fields, and
the next one added would have replaced them all.
**Checked** in a browser: all screens of the demo at the size of an iPhone SE, no request in it with a real field beside it, and
joining, losing and coming back with an FMS of 1.3.0. **Not checked:** a real iPhone, and a field's computer that changes its address.

## 2026-12-29: Check the robot before driving

**Run > Robot** has a strip that is always live and a button **Check the robot**: battery, brownouts, CAN, loop time, joysticks, the
radio link, the delay, the robot's clock and disk, each with what to do. **Why does my robot lag?** draws the connection over
the evening. Also `GET /api/v1/robot/check` and `/connection`, and the event `robot.check`.

**Decided:** it only reads. What the robot does not publish is "not known", never well, and nothing says "safe". What the robot
wrote is only quoted, never in Galaxia's own words. The radio's numbers come from the question that Galaxia Field asks it anyway,
and only a program on the field's computer gets them. The delay is measured with NetworkTables' own time question, since a ping
does not go through the robot's program; not closely during a match. Packets are counted only in FMS mode.
A recording can also hold marks of the field's sensors, for the field's own measurements.
**Checked** with a pretend robot, well and ill, and a simulated field radio. **Not checked:** a real robot, whose limits may need
other numbers, and a real VH-109. AdvantageKit's names were read in its source.

## 2026-12-29: Any laptop joins: Mac and Linux, a short name, a check, and leaving

**Galaxia Join runs on a Mac and Linux too**, as a launch daemon or a systemd service, with the same page, code and yes.
`http://join.local` leads to the page for new computers, and `/join/sign` is a sign with a QR code for the wall screen. After the
yes the laptop tries the way to the robot (its answer, port 22, its program, its page) and has words for each thing that fails. One
press takes everything off and tells the field. A router that answers for every address no longer makes every address look taken.

**Decided:** not `galaxia.local`, since a driver station PC may have that name. The page shows no checksum, only the command for
it: whoever puts up a false page could put up a false sum, so it is compared with the field computer's own screen. The door on
port 80 leads to `/join` and nothing else. Two computers with one code can neither be let in. One address can have eight
requests at most, and the list takes one from each address first. `GET /api/v1/join` needs no sign-in and says the page's
address and whether joining is open, no names.
**Checked** on a played network with the real programs (Linux), with a router that answers for all and a computer that has the
address. The whole way of a laptop, from the service to taking it off, passed on
GitHub's own Windows, Mac and Linux machines. **Not checked:** a real laptop,
robot or field router, and `join.local` from a phone.
**Three faults of the recordings, found by the fault hunt of the same evening:** an infinite value beyond a limit took the Robot
page away from everybody; a power cut lost a recording's marks, which are now written every two seconds; and a recording
whose notes a power cut emptied is kept from its log, for administrators, as the log does not say whose robot it was.

## 2026-12-29: Measuring the robot without code

**Run → Programming** measures times, counts and speeds with the field's sensors, keeps each result with the code on the robot
and a few words of the programmer, and says whether the newest is faster than the one before or too close to tell. A lamp test
repeats itself. What the sensors see is in the robot's recording at the moment it happened, with how far off that may be. A
sensor can be drawn above any value of the robot (`bench/`, `docs/programming.md`).

**Decided:** a comparison needs 5 results on each side, and says "faster" only when chance seldom does it. The lamp test uses the
rule for switching by hand as it is: no moving part, and it ends at every stop and match. Results are not in the backup.
**Checked** with the real program, a browser, virtual devices and the pretended robot, also over a restart; and
against WPILib 2026's own NetworkTables server, which reads every sensor as before, with the time it happened.
**Not checked:** a real board, a real robot, Windows. How late a sensor is, is an estimate and not measured.

## 2026-12-29: Replay of practice runs, the film beside the robot's values

Every practice run of the FMS is recorded, with a camera or without one, and says who drove and which part. The page at
`/recordings/review` puts the films above the battery, any value of the robot, the field's sensors and the marks; two runs stand
beside each other from the same moment, and a part is saved as a clip. Every enable is recorded too, once somebody turns it on. What
is marked Keep never goes by itself, and the page says how full the disk is and how much film still fits. Guide: `docs/cameras.md`.

**Decided:** the films and the page stay on the driver station PC, so nothing about who may see pictures changed. The camera program
asks the FMS for the robot's values after a recording and keeps them beside it, so a replay works without the FMS. A run in
which nothing was filmed and nothing told leaves nothing. The FMS's camera report has a run's number and no driver's name.
**Changed after a try:** in normal mode the FMS's own log says of every robot that it never connected, so it is hidden there. A
sensor tells 0 and 1, which is now shown as on and off. A pause of 5 seconds after each enable lost the next one; it is 2.
**Checked** with the real programs, two simulated cameras, a pretended robot and a virtual sensor, and without a camera.
**Not checked:** real cameras, a real robot, Windows, and an evening long enough to fill the disk.

## 2026-12-29: Drills and each driver's progress

**Practice** has drills beside the parts of a match: cycles in a time, a number of cycles as fast as possible, targets called at
random, and an endurance set. Four are ready and work with presses alone; a page makes more, with the field's sensors and lamps. **Progress**
shows each driver's best, usual and latest results over the weeks, and a run ends with the words whether it was a personal best. There is a
count-in, a big clock for a far screen, and a table for a spreadsheet. The guide is `docs/practice.md`.

**Decided:** a drill is one more part of a practice run, so it starts only by the same press through the same checks, and nothing in it
starts the next one. It switches lamps only. A best is per driver and version of the drill; a run that was stopped has no result. The
comparison is worked out when runs are read and never stored, so a corrected name is right everywhere. The big clock shows no names.

**Changed after trying it:** the answer to a press could reach a page after the news that the drill had ended, and the page then stayed
at "running". A page now leaves an answer that is older than the news, and the field says its last news once more after a second.

**Checked** in a browser with virtual devices, as a clock in normal mode. **Not checked:** a real robot, sensor or lamp, and the voices of a
phone.
**Checked** in a browser of phone size, alone and with a Galaxia 1.3.0 whose robots listened to their own driver station, and with the
drills of PR #233 as a clock: a timed one and one with targets, counted by presses. **Not checked:** drills counted by a sensor, a real iPhone, its sounds and vibration, a robot that the field holds.

## 2026-12-29: The app on Android phones

The same app, built for Android 8 and newer (`docs/app-android.md`). `app/modules/field-link/android` is the Android half of the
connection: HTTPS and the live connection only to the field's own certificate, finding fields by themselves, and a web view for
the FMS's pages that takes that certificate. `app/plugins/with-android-field.js` is what Android needs beyond `app.json`. The FMS
gives the app to phones at `/android`, with a QR code, once `galaxia-android.apk` lies beside the database.

**Decided:** in no store. The app holds on to a Wi-Fi without internet, where Android would take the mobile network. Phones older than
Android 8 are left out. Google's code scanner stays, without the parts that tell Google of its use. Without a key of the team's own
the app is signed with the one of every React Native project, which is for trying only.
drills of PR #233 as a clock: a timed one and one with targets, counted by presses. **Not checked:**
drills counted by a sensor, a real iPhone, its sounds and vibration, a robot that the field holds.
The app does not look by itself while it is closed: iOS lets it hours apart, and an app that iOS starts on a locked phone finds
none of its fields and could forget them (found in the review, and taken out).
**Checked** in browsers from 320 to 1280 px with a simulated field and a pretend robot. **Not checked:** a real iPhone, a real robot.

**Being told on a locked phone (David: "Do both options").** Both ways are built, and both are off. Over the field's Wi-Fi an
extension of the app listens to the field's computer, with a token that opens the notices and nothing else. Through Apple the field
sends a phone's push token and one fixed line, and only what the phone did not hear by itself. **Setup → Notices on phones** takes
the Wi-Fi's name and the key; the key only on the field's computer itself. Neither is in a build of the app before `extra.push` in
`app/app.json` says so, as Apple refuses a build with something that it has not allowed.
**Decided:** the key stays in a file beside the database and in no backup. What a robot, a person or a computer is called goes
neither to Apple nor to the lock screen; a computer that asks to be let in is no longer named in its notice, as it names itself.
**Checked** against a pretend Apple, the page in a browser, the extension's Xcode project, and its rule for what is new on Linux.
**Not checked:** Apple itself, an iPhone, and a whole build of the app with the extension in it.

## 2026-12-29: iPhone simulator tests that fail only for the app's faults

The last four runs were red on one or two phones each, for reasons of the test's own: a swipe that moved nothing, a tap on a row
under the title bar, iOS's sheet for a strong password, and a simulator that answered nobody for over a minute. `app/e2e/phone.py`
now handles each, and tells a failure of the simulator (`ToolProblem`) from one of the app (`Problem`). Only for the first does a
part begin again, once, and the report counts it. `report.html` shows each fault with its picture and what was done before it.

**Decided:** a pull request runs the parts that its change needs, followed through the imports, on one iPhone 17; what is around
every screen still runs every part. All parts on all four devices run when somebody starts them by hand, and only that is called
green. A tap is never repeated. A new part is one file, `*_scenarios.py`.

## 2026-12-29: A hunt for faults in release 1.3.0

Thread "Hunt faults in release 1.3.0" of the round of 25. Main was looked at, not the evening's branches, for what would
spoil the first evening on the real field. Every fix has a test that fails without it. The whole list, with what was looked
at and found sound, is in the project files: `round-25/hunt/found.md`.

**In this pull request:** a NetworkTables value nested without end no longer ends the FMS (`nt4/msgpack.go`); the client
follows the computer's clock when Windows sets it anew (`nt4/client.go`); an installed galaxia-fms keeps a database named
without a folder in the data folder (`data_folder.go`); the test server tells a late subscriber the last values, which two
bench tests needed; the handbook no longer says that the space bar stops a robot in every mode; and `tools/soak`, a week of
programming evenings on the real program with power cuts, a robot that comes and goes and a disk that fills up.

**Sent to the Robot page's owner as patches** (pull request 229): a robot that says infinity no longer takes the Robot page
away, and a recording that a power cut ends keeps its marks and is not lost from the list.

**Not tried:** anything real. The soak's power cut is an ended program and shortened files, not a disk that lost power.

## 2026-12-29: A client for DogLog's Cloud API

Thread "Talk to DogLog's Cloud API" of the round "robot logs with video". `doglog/` lists the team's runs and files and sends
changes; `tools/pretend-doglog` is a Cloud that is not there, for tests and for trying things by hand.

**Decided:** all changes are checked before the first is sent. Two changes that touch the same file or run never share a
request, so that after a timeout the list says of each one whether it took effect, and only what is missing goes out again. The
key is asked for by a function, kept in memory, asked for again after a 401, and goes to no other address, not even by a
redirect. The pretend Cloud checks requests with DogLog's own OpenAPI file and not with our types, so that a mistake in the types
shows. Where that file is silent, it does what DogLog's public server code was seen to do (commit 5ab1aaa); nothing was copied.

**Not tried:** DogLog's real Cloud, with any key.

## 2026-12-29: What a recording is called in DogLog Studio

Thread "Name and describe runs in DogLog" of the round of logs with video. New package `doglog/runs`: the key, the details, the
paths and the camera names of a run, and which changes DogLog's Cloud needs when a recording changes. It sends nothing itself.

**Decided:** an enable has no match, only the event "Enable", because Studio then lists it by its time, and because a match that
begins with P, Q or E is filed as one of a tournament. A practice run is `RUN12`. All films of one camera have one camera name,
and each log has a file name of its own, since Studio finds a log's run by that name. No typed name of a recording, part, driver
or note is sent; a camera's name is, and `Options.CameraNames` can replace it. What a person changed in Studio is not
overwritten. A file goes out of the storage before Cloud forgets it, or Studio would register it again.

**Checked** against a stand-in for DogLog's server, and with the real client against `tools/pretend-doglog` (pull request 239).
**Not checked:** the real Cloud and Studio.

## 2026-12-29: Logs and films go into the team's storage

Thread "Put logs and films into storage" of the round "robot logs with video". New package `doglog/storage/`: an S3 bucket
(Cloudflare R2 first) or a folder behind one interface, and `pretends3/`, a bucket in memory to test against. No page or
program uses it yet; the queue that does comes with its own pull request.

**Decided:** no new dependency, requests are signed by about 80 lines of our own, tested with Amazon's example and by a
server that is not ours. Parts of 8 MB, one after another. What is unfinished is written down on the PC before the
storage is asked for anything, so a power cut leaves no parts that nobody knows of. A file of Galaxia carries a mark in
the bucket itself, which stays when the PC is installed anew; without the mark nothing is replaced or deleted, but for the
picture that Studio makes of a film, which goes with our film. A checksum
that is not made Amazon's way is not trusted: the file is read back then.

**Tried** with a pretended bucket, and by hand with the S3 server versitygw: 200 MB, killed in the middle, went on where it
was. **Not tried:** Cloudflare R2 itself, and Windows.

## 2026-12-29: From the FMS's pages to the film and to DogLog

The Robot page, one recording's page, the code journal, the evening page and the practice runs lead to the film of what they
show (only on the computer that has it) and to its run in DogLog Studio, or say in a word where that stands. The cameras page
says how it goes with DogLog for the whole field. The camera program sends it with its report (`FmsFollower.DoglogStates`); an
older one sends nothing, and then nothing is shown.

**Decided:** a DogLog problem never turns the cameras' sign on Match Play red, as no match waits for it. The FMS shows only links
to a run at `https://doglog.studio/runs/`. DogLog does not describe the link to a run; it was read from Studio's public files and can change.
Only the newest 200 recordings are known to the FMS, so older ones have no links.

**Not tried:** a real run in DogLog Studio, and the queue that fills in the states, which is another pull request.

## 2026-12-29: Keeping recordings, storage and DogLog in step

Thread "Repair and catch up DogLog records" of the round "logs with video". `doglog/repair` compares the recordings on the
driver station PC, the files in the team's storage and DogLog's list, mends what is out of step after showing it, and sends
recordings from before DogLog was connected, the newest first. `galaxia-camera doglog check`, `repair` and `push` and the
part "In step?" of the DogLog page ask the camera program that runs, so that only one program sends.

**Decided:** it deletes no file anywhere. A recording that is only in the cloud stays there, as this PC may have been
set up anew. What a person did in Studio (another offset or run, a record taken off) is shown and stays, unless somebody
chooses that very finding. When DogLog and the storage have no file in common, it is taken for the wrong storage and
nothing is mended or sent. Catching up stops when the room for the cloud is full.

**Not tried:** the real DogLog and a real bucket. How DogLog treats a change was read in its public code (cloud/convex/runs.ts
at 5ab1aaa): a request counts whole or not at all, and a run goes with its last file. Until the parts of the other threads
are joined to it, the program says that DogLog is not connected.

## 2026-12-29: Open a log file with its films

Thread "Open a log file with its videos" of the round "Robot logs with video". New page `/recordings/open` of the camera program:
somebody chooses a `.wpilog`, sees each time the robot was enabled in it, and opens it beside the films of that time
([docs/log-files.md](docs/log-files.md)). `logfile/` reads the log and finds the film; the replay page shows it.

**Decided:** the page keeps the file and streams it to the program on the same computer, so that nothing is copied and no
page can name a path to read. A log's clock is not believed alone: the lengths of the enables say by how much it is off. Text
in a log is not shown. On the replay page K plays now and the space bar does nothing, as the Driver Station hears it.

**Checked** with made logs, simulated films, a real browser on Linux, and a 1 GB file (11 seconds, 160 MB of memory).
**Not checked:** a log of a real robot, the program's window on Windows, a real USB drive.

## 2026-12-29: Moving between an evening's recordings

Thread "Move between an evening's recordings" of the round on robot logs with video. The replay page has the evening above the
films (`camera/timeline.go`, `camera/timeline.js`, `docs/evening-strip.md`); the grid takes the same strip with one call.

**Decided:** one film is one block. Breaks are drawn shorter than true, or forty short recordings would be slivers. Play on is on
from the start, waits three seconds and stops at the end of the evening. The place is kept by the camera program and not by the
browser, so it holds in the app's window and in any browser. K plays on the replay page in place of the space bar, which the
Driver Station hears from any window.

**Not tried:** a real robot, a real FMS, real cameras, Windows, the app's window.

## 2026-12-29: Robot code that logs with DogLog

One of the threads for David's "I want each log to be with a video". This part is what the programmers do on the robot.

- **Logging with DogLog** in `docs/programming.md`: the lines for `Robot.java`, what each costs, how to see on the Robot page that it
  works, and where the robot keeps its file.
- `examples/robot-doglog`: a 2027 project with those lines. Its test runs the program in WPILib's simulation with a field attached
  and checks what is on NetworkTables and in the file. `robot-example.yml` builds it on GitHub when it changes. A light strip
  that flashes at each enable and is logged in the same loop shows whether a film is in step with the log.
- `tools/pretend-robot` says what a program with DogLog 2027 says (`-year 2026` for older ones) and writes the robot's own file.
  Its test compares that file with one that the example wrote.
- **Check the robot** says so when a program publishes no values of its own.

**Found:** our guide said that DogLog stops with a field attached. That was so up to 2026. DogLog 2027 publishes under
`/Telemetry/` with a field or without, and `withNtPublish` is gone.

**Decided:** the guide advises against DogLog Studio's own upload from the robot, because every log would be there twice.

**Not tried:** a real SystemCore. The folders, the names and the deleting of files there were read in WPILib's source; the light
strip was not wired; what DogLog's extras cost on the robot is not known.

## 2026-12-29: Recordings in the driver station app

Thread "Add recordings to Galaxia DS", a part of "Robot logs with video". Galaxia Driver Station has a button **Recordings** that
opens a window with every film on that computer, by evening, with pictures, search, filters and two to compare
(`cmd/galaxia-ds/recordings.go`, `camera/library.*`). `camera/static/viewer_bar.js` is the top bar that all pages for recordings share.

**Decided:** a window of its own, between the strip, the stops and the Driver Station, so that nothing of the stops moves. The list
is made from the JSON of `/recordings.json`, so what others add to a recording is in it by itself. What the robot said is read
once per recording and kept in `library.json` beside the films. The pictures are those of the thread "Make films quick
to browse". The strip shows what the camera program says of its recording (`/rec-light.json`) and has a button that marks the
moment on the film (`/recordings/mark`); both stay away while that program does not know them. No page uses the space bar or Enter:
the Driver Station hears them from every window.

**Not tried:** the driver station computer itself, real films, and the window beside a real Driver Station.

## 2026-12-29: The robot's own logs

Part `robot-log` of the round "robot logs with video". The FMS can fetch the `.wpilog` that DogLog or WPILib writes on the robot
and cut out each recording (`robotlog/`, `robotdata/ownlog.go`), so that a run in DogLog has everything the program logged.

**Decided:** off until somebody turns it on; the logins that robots come with are tried, and a robot's key is remembered so that
another computer at its address gets none. A login of the team's own waits until a person looked at the robot. Studio's own upload from the robot is not used: it sends whole files, one for each
start of the program, and puts the storage's credentials on the robot.
**Checked** against the file server of the SystemCore image (OS 2027.0.0-beta17) in an emulator, with a real DogLog file of 2025, and
the whole program with a pretend robot, its pages in a browser at two widths. **Not checked:** a real robot and its radio, a USB
stick, a roboRIO, a file that a 2027 program wrote.

## 2026-12-29: The page DogLog

Thread "Set up DogLog from Galaxia" of the round "robot logs with video". http://localhost:8791/doglog leads through DogLog's
team, a bucket at Cloudflare R2 and its CORS policy and tokens, then checks the whole way with a run that it takes away
again. Afterwards it shows what did not arrive. The settings are `doglog.json` (package `doglog/settings`), without secrets.
The guide is `docs/doglog.md`.

**Decided:** everything is off until a good check and a press on the button, which stands below what leaves the computer and who
sees it. Another bucket, server or root folder turns it off again. Galaxia and Studio get a token each. A missing CORS policy
is a warning, as Studio's desktop app needs none. The check takes its file out of the bucket before it takes the run out of
Cloud, as Studio could list a file that is left by itself.

**Not tried:** Cloudflare, DogLog's Cloud and Studio with an account. This program alone cannot send: the storage and the API
come with other pull requests of the round, through `DoglogParts`.

## 2026-12-29: Room in the cloud for DogLog's films

Part "cloud-room" of the round that puts each log with its video into DogLog. New package `doglog/room` and its part of the DogLog
page (`camera/static/doglog_room.js`); guide in `docs/doglog-room.md`. Nothing calls it yet: `doglog/sync` and the DogLog page do, in
pull requests of their own.

**Decided:** all recordings with a robot go, clips do not; copies of 720p and at most 1.5 Mbit/s; 9 GB; the oldest films that nobody marked
Keep leave first and their logs stay; an old recording never pushes out a newer one; when it would not be enough, nothing leaves. A copy that
has not exactly the film's picture times is not used. Copies are made
only from the file that `Room.Share` gives, which is the blurred one where a camera has blur.

**Not tried:** real cameras, Windows, a real bucket. The lowest priority on Windows was only built, not run.

## 2026-12-29: Every recording goes to DogLog by itself

Thread "Send every recording to DogLog" of the round of logs with video. `doglog/sync` is a queue on the disk with one worker:
it brings a finished recording's log and films into the team's storage and then tells DogLog's Cloud, as one run. The camera
program feeds it (`camera/doglog*.go`), and fetches the robot's logs from the FMS. **Nothing is connected in this change
alone**: the storage, the Cloud, the names, the offsets and the page to set it up are other pull requests, and
`camera/doglog_parts.go` is where they come together. Until then the program sends nothing to anybody.

**How it holds together:** each round compares what was sent, as written down, with what there is now, and sends the
difference. A late log, a corrected offset, a mark in a log and the first sending are the same thing. Everything is written down
before and after it is done; a test ends the program between any two steps and finds everything there once.

**Decided:** recordings that end after DogLog was turned on go by themselves, older ones when somebody asks. The newest goes first.
Films wait ten minutes at most for the FMS to say which log is theirs. The PC's disk limit changes nothing in DogLog;
a person's Delete takes a recording out everywhere, later if there is no internet. Taking away goes from the storage first,
as Studio looks through the storage by itself. A full storage gets the log without the films.
What somebody deletes in Studio stays deleted, and nothing new goes into a run that was deleted there, until a person presses
"send again". What Cloud is about to be told is written down first, so that our own change is never taken for a person's.

**Not tried:** the real DogLog, a real storage, a real robot.

## 2026-12-29: Each film lies right beside the robot's log

Thread "Line up video with the log" of the round "DogLog runs with video". DogLog wants one number for each film, its offset.

**Found:** DogLog Studio counts a log from the earliest value in it, and with several logs in a run from the earliest of
all. Its own log reader was run here on eight small logs. ffmpeg takes a stream of JPEGs for 25 pictures a second, also with
`-use_wallclock_as_timestamps`: the films of phones, small network cameras and the Pi's own camera ran at the wrong speed,
with 30 a second a fifth too slow. Each picture now gets the time at which it came (`camera/source.go`). The NetworkTables
client kept its best comparison of the clocks for ever, though clocks drift by up to a third of a second in an hour.

**Made:** `doglog/timing` (the offset of each film, how sure it is and why, and one log out of all the robot's recordings of
a film, also when its program started again in between), `camera/timing.go`, *Film and log* on the replay page, where a person
says in which picture the robot was enabled, and `tools/lineup`, which measures the error from the picture.

**Measured** on one computer, four films with 31 changes of a light: 12 to 19 ms off in the middle, 32 ms at most, and the
same for smaller copies. One more change, of a light that went out with the robot's program, is in no log.

**Decided:** all logs of a run begin 3 s before its recording (or with the robot, up to 30 s before), so that the offset is
the same whichever log is open. A camera's own delay is taken as 0 until somebody has checked that camera.

**Not tried:** real cameras, the Pi's camera, a real robot, DogLog Cloud.

## 2026-12-29: The cameras' films in the phone app

More has a row **Films** when a computer of the field records its cameras: what it filmed, by evening, how each film stands
with DogLog, and the robot's recording that goes with it. A film that is registered opens in DogLog Studio. No film and no
picture of one comes to the phone.

**Mark this moment** works while the robot is enabled and recorded. It is the mark of the Robot page (`POST /api/v1/robot/marks`),
which the camera program takes beside its film, and not the referee's, which only a match has. When the field does not answer,
the app looks into the recording before it sends again, so one press is one mark, at the moment of the press.

**Decided:** the phone opens only addresses of the form `https://doglog.studio/runs/<id>`, as anybody who may watch the field can
send a camera report. The names in the list and Keep are read only.

**Checked** in a browser against the real FMS and camera program with a pretend robot and simulated cameras, with answers lost
on purpose, against Galaxia 1.2.0, and in the demo. **Not checked:** a real phone, DogLog Studio, a real run.
stick, a roboRIO. A short file that DogLog 2027 wrote in simulation is in the tests.

## 2026-12-29: The livestream goes on undisturbed

Thread "Keep the livestream undisturbed" (`stream-safe`) of the round "Robot logs with video". The computer that streams will also
make films smaller and upload them.

**Built:** `load/`, the one place that says what may run now: recording never asks, the stream comes next, everything
else asks. During a stream uploads begin after a minute, slowly, and stop at the first sign of trouble; nothing makes films
smaller. The livestream program now also passes on how full OBS's buffer is, and notices pictures that were drawn but never
encoded, which it had missed until now. **Check everything** says whether the computer manages a stream and the
recordings at once. `tools/load-trial` measures all this with OBS and a line of a chosen speed. Areas to blur are covered in
the page that OBS shows; a camera with faces to blur is kept off the stream. DogLog 2027's names (`/Telemetry/`) are known.

**Decided:** uploads get at most 2 Mbit/s beside a stream and half of what it leaves; when OBS is open and nobody can say
whether it streams, that counts as a stream; the blur is in the page and not in a filter of OBS, so it cannot be missing from one
scene.

**Not tried:** real cameras, YouTube, the school's internet, a graphics card.

## 2026-12-29: Marks and code facts in the robot's log

Thread "Put marks and code into logs" of the round "robot logs with video". `doglog/annotate` copies a log and adds entries under
`/GalaxiaField/`: marks, mode, practised part, commit and branch, battery, where a camera did not film. Marks are in a group of WPILib
alerts too, as Studio draws those on its time line without a graph. `camera/marks.go` marks a moment with one press (key X) and adds
notes afterwards. Guide: `docs/log-marks.md`.

**Decided:** no name of a person goes in, and typed text only when `withTexts` is given; no entry is earlier than the log's first
value, which is where Studio counts from. Nothing sends such a log yet: that is the part `sync` of the same round.

## 2026-12-29: One autonomous over the code versions

Thread "Compare autonomous between code versions" of the round for logs with video. The camera program finds which autonomous and
which code each recording ran, keeps it beside the film (`auto.json`), and `/recordings/compare` shows the runs of one autonomous in a
box for each code: marks, one value of all runs, and the films of up to three from the start of autonomous. *What broke it?* opens
the last run that worked and the first after it that did not.

**Decided:** changes that were not committed are never called the same code, except while one build stays on the robot. The name says
how sure it is, and a person's word wins. Good and Bad of the Robot page count where there is no mark; marks are not sent back.
Commit messages and notes are asked of the FMS each time and not kept. The films use the clock of the page with all cameras; without
it the replay page shows two of them.

**Checked** with the real FMS and camera program, simulated cameras and a pretend robot that changes its code, and in a browser.
Joined with pull request 255 on the side, two and three films of different runs played less than 1 ms apart by the browser's clock,
to which a picture's own 33 ms are added. **Not checked:** a real robot or camera, Windows.

## 2026-12-29: Every camera at once

Thread "Show all cameras in one grid" of the round "robot logs with video". `/recordings/grid` on the driver station PC shows every
film of a recording on one clock, with the robot's mode, battery and chosen values below, or what the cameras see now, with
*Back 30 seconds* from the recorder's tape. Guide: `docs/all-cameras.md`.

**Decided:** the clock is the page's own and each film is held to it by running up to a fifth faster or slower; it jumps only when it
is more than 0.3 s off. All wait for a film that loads, 3 seconds at most. Films are served in parts of 2 MB: a browser has six connections to one
address, and a film that is asked for whole keeps one. Space and Enter do nothing, as the FIRST Driver Station hears them from any window.
*Pictures only* fills the window and never the screen, so that the stops stay in sight.

**Measured** in headless Chromium on Linux, 4 processors and no graphics card, six 720p films with their picture's number in the picture,
read twice a second: over 610 s, with the test suite running beside it for much of the time, the films were 33 ms apart in the middle case and 53 ms in 19
of 20, 139 ms at worst, and no further apart at the end than at the start. Films that begin at different parts of a picture are up to 33 ms apart
by themselves. On the quiet machine, 45 s: 30 ms, 63 ms and 80 ms, and 3 of 8196 pictures left out.
**Not tried:** the driver station PC, WebView2, the FIRST Driver Station beside it, real cameras. A camera whose clock runs faster than
another's is not put right: a recording has one start for each film.

## 2026-12-29: Recordings open in DogLog Studio

`<studio-button>` and `<studio-follow>` (`/recordings/studio.js`) are for the pages of the recordings: one press opens the same
recording at the same second in DogLog Studio on this computer, and the films can follow Studio's cursor. The pages get them
from their own pull requests. `studiolink/` starts Studio's `doglog` command.

**Decided:** only `window list`, `source get`, `source update`, `timeline get`, `timeline update`, `run list`, and `source delete` for
a log that was opened from here are ever run; the command could also write to the robot. `source update` without a run or a file
connects Studio to the robot, so that is checked before anything starts. On Windows the program behind `doglog.cmd` is started, as
a `.cmd` reads its arguments like a shell. A Studio that the button started stays when the camera program ends
(`camera/process_windows.go`). A recording that is not in DogLog goes over as the FMS's log, without films, and the copy is deleted
at once. Following costs one short process a second, one in three seconds while Studio stands still, and none while a film is made
or nobody looks.
**Checked** with the real Studio 2026.8.0 for Linux without internet: opening, moving, one recording after another, a file name with
quotes, `&` and Hebrew. **Not checked:** Windows, a run in DogLog's Cloud, its films, and being signed in.

## 2026-12-29: No enable is left out of the recordings

Thread "Recover enables that left no video" of the round "Robot logs with video". It stands on the pull request that records every
enable. That one films as it happens; `camera/missed.go` looks afterwards.

**Decided:** every enable that the FMS saw is a recording. It is found in the FMS's events, which know of enables shorter than a
second. What no film shows is saved from the cameras' last minute, bounded in time and written a little at a time beside the queue
of the films that are being made, so that it cannot cost those their pictures. Without a memory of it there is a recording with no
film that says why; this goes back 15 minutes, and what is older is only listed. The memory stays 60 seconds: with six simulated
cameras at 4 Mbit/s the program took 325 MB after a minute and 443 MB while it saved a film and made another. Twice as long
would cost about that much again, and only help when the network is gone for more than a minute.
`robotdata` keeps recordings from 0.1 seconds on (it was one second), so that a short enable has its log too.

**Cannot be found:** an enable that begins and ends while the FMS itself does not run. Only the robot's own log knows of it.

**Not tried:** a real robot, real cameras, Windows.

## 2026-12-29: A light that says whether the cameras record

Thread "Show that the cameras are recording" (`rec-light`) of the round "robot logs with video". Guide: `docs/recording-light.md`.

`camera/watch.go` looks once a second, from outside the recorder: at the files on the disk, not at what the recorder counted, and
it asks the FMS itself whether the robot is enabled. The light is on the cameras page (`camera/static/rec_light.js`), on the
workshop screen, and as one line of JSON for the driver station app. `web/camera_light.go` makes notices of it.

**Decided:** red only while a file grows. DogLog that is not reached never makes the light amber. Notices only while the field is in
use, or every dark night would tell. The workshop screen has a camera's short name and not its label, as it asks for no sign-in.

**Measured** with six simulated cameras of 720p, 20 seconds of film: 1.00 s of processor time in place of 0.81 s, and 672 of 672
pictures in every film with and without it. **Not tried:** real cameras, a real disk that fills or hangs, Windows.

## 2026-12-29: blur in the recordings

David asked to blur parts of the picture in each camera's recordings, and for a button for people's faces. The page **Blur**
of the camera program does both. When a film is finished a blurred copy is made beside it, with the same picture times, and
whatever leaves the computer is to be made from that copy (`Recorder.ShareFile`). Faces are found by YuNet, a small
network that runs in plain Go inside the program (`blur/net.go`); no picture goes anywhere. [docs/blur.md](docs/blur.md) says
what it does not do.

**Tried** with simulated cameras that show public photos of groups, and in a browser. **Not tried:** the real cameras, the
driver station PC, Windows.

## 2026-12-29: Clips to share

Thread "Save video clips to share" of the round "robot logs with video". From the replay page (and the grid, when it is
there) a part of a recording is saved as one MP4 in a folder that the person chooses: one camera, or several in one picture,
with a title and up to four of the robot's values under it if wanted ([docs/clips.md](docs/clips.md)).

**Decided:** one camera with nothing drawn on it is copied out of its film as before; everything else is made by ffmpeg at
the lowest priority, one at a time, never during a recording, its finish or a stream, and what waits survives a restart.
Words and graphs are drawn in Go (`golang.org/x/image`, and the font Rubik as a TTF), because an ffmpeg without font support
would fail and none of them writes Hebrew the right way round. No camera name, recording name, driver or note gets into the
file unless it was typed or ticked for this clip.

**Not tried:** Windows, a real phone, a thumb drive, real cameras.

## 2026-12-29: Every enable is recorded, from the start

David: "I want in general to it to record each enable." The camera program did that only when somebody had turned it on, missed
enables under about two seconds, and stopped for good after 20 minutes. Now it is on unless somebody turned it off
(`camera/enables.go`, `camera/choices.go`). The FMS's recording of the robot says when an enable really began and how long it was, so a
film begins at the right moment also when this heard of it late, and an enable that nobody saw is saved from the cameras' last minute. What
cannot be saved is told on *Recordings* with its reason.

**Decided:** a `settings.json` from before with `"enables": false` stays off and the page asks once, as nobody can tell whether
somebody wanted that. The room is 100 GB instead of 50. With less than 10 GB free on the disk only films of enables from earlier days make
room. An enable has its own film also while somebody records by hand. Several enables within 5 seconds stay one film. No page of the
cameras uses the space bar any more (K plays): the Driver Station hears it from every window as an emergency stop.

**For other parts of the program:** `OnFinished`, `OnChanged`, `OnDeleted` (`camera/recorder_news.go`) and `keepsBeside` (`camera/recorder.go`).

**Not tried:** anything real. Simulated cameras and a pretend robot on Linux, with the program killed and the FMS restarted in between.
**After the review:** in the Recordings window of a 1366 x 768 laptop (1246 x 488) the other pages' bar and evening left the pictures 83 px.
Now the pictures have at least half of a low window, the strip below gives way first, and the evening stands beside the title. The clock
begins with the earliest film, 3 s before the recording's 0.

## 2026-12-29: No enable is left out of the recordings

Thread "Recover enables that left no video" of the round "Robot logs with video". It stands on the pull request that records every
enable. That one films as it happens; `camera/missed.go` looks afterwards.

**Decided:** every enable that the FMS saw is a recording. It is found in the FMS's events, which know of enables shorter than a
second. What no film shows is saved from the cameras' last minute, bounded in time and written a little at a time beside the queue
of the films that are being made, so that it cannot cost those their pictures. Without a memory of it there is a recording with no
film that says why; this goes back 15 minutes, and what is older is only listed. The memory stays 60 seconds: with six simulated
cameras at 4 Mbit/s the program took 325 MB after a minute and 443 MB while it saved a film and made another. Twice as long
would cost about that much again, and only help when the network is gone for more than a minute.
`robotdata` keeps recordings from 0.1 seconds on (it was one second), so that a short enable has its log too.

**Cannot be found:** an enable that begins and ends while the FMS itself does not run. Only the robot's own log knows of it.

**Not tried:** a real robot, real cameras, Windows.

## 2026-12-29: Films that are quick to browse

Each finished film gets a sheet of small pictures, and each recording one picture for the list, from the moment where most moves
(`camera/preview.go`). `/recordings/{id}/thumb.jpg`, `/recordings/{id}/strip` and `/recordings/preview.js` give them to the pages.

**Decided:** ffmpeg gets a film of only the pictures that are needed, so three minutes of film take half a second and three hours
less than that; one recording at a time, never while one is recorded or finished or OBS streams. A route makes nothing, it only puts
a recording first in the queue. When the blur of a camera changes, its small pictures are not shown until they are made again.

**Found on the way:** beside six open films a browser loads nothing else from the same address, as each film holds one of its six
connections. A player now gets a film in parts of 1 MB, which also makes jumping in six films a third quicker.

**Not tried:** Windows, David's cameras, and Chrome with a graphics card.

## 2026-12-29: The recordings viewer tried on Windows

Thread "Try the recordings viewer on Windows". The cameras' recordings and their viewer are written on Linux and used on
Windows, so `.github/workflows/viewer-windows.yml` now tries them on GitHub's Windows computer: a pretended robot is enabled
again and again, and every page opens in a WebView2 window like the driver station app's, with Hebrew letters in the folders'
names. It runs when the viewer's own files change in a pull request, and by hand with the name of any branch.

**Found and given to the owners:** six films on one page held all six connections a browser has to one address, so anything
else on the page waited up to 46 seconds. Answering a player in pieces of 1 MB cures it. And
a film that a page had open could not be deleted on Windows; opened through `os.Root` it can.

**Decided:** what depends on the computer's speed is written down and never fails a run. A page that a version does not have
is named as missing, so the same runs fit main and later branches.

**Not tried:** a graphics card, real cameras, a real robot, DogLog Studio, a computer that sleeps, and the firewall's question,
which Windows Server does not ask.
## 2026-12-30: The app's first screen keeps still

When the connection came back while somebody was on Fields, the demo's part of the page went away and Connect moved from under the
finger, as a simulator run showed. What was once shown there now stays while the page is open; the demo's button is off while a
field answers. The practice stopwatch had no button on that page, as the page looked for its screen under another name.
**Checked** in a browser with an FMS that goes and comes back: Connect moved 186 points before and 20 now, which is the stop bar getting lower.

## 2026-12-30: Release 1.4.0

David asked for a release on the morning of 30 December, to have everything ready for Friday. It holds the evening of 29 December
(pull request 237), the films of every enable with the recordings viewer and DogLog (268), and the app's fixes (264, 266, 267).
New in the release's files: `galaxia-cameras.v1.4.0.zip`, built by `field-devices/camera/build.sh`, because the camera programs were
in no release and no setup program. The notes say what to do before installing and how to go back; `docs/try-for-real.md` is
the list for the first real try. No Android file is in the release.
**Checked:** all checks of 268; the viewer and the recording on GitHub's Windows computer on main at 5cff92ac.
**Not tried:** real cameras, a real robot, the real DogLog Cloud and R2, the field's computers, and the release workflow's new step.

## 2026-12-31: The field in 3D

David asked to put the live tracker, made in the FRC 3D Simulator project, into Galaxia. The camera program now has it inside
(`field-devices/tracker`, `camera/tracker.go`): **3D field** on the cameras page, in the recordings' bar and on the FMS's cameras page
opens it, one press sets it up, and from then on it starts with the camera program. It follows live cameras or a recording.

**Decided:** it is off until somebody turns it on, as it takes about half a processor core on the driver station PC. It has a
Python of its own and only the parts of the follow program that look, so nothing in it can drive the robot. The page is for the driver
station PC only, as with the follow program's places. The repository is public, so David's field outline and the drawing of a real robot
that came with the tracker are not in it: the outline comes from the drawing given to *Aim the cameras*, and a robot is drawn
round, as its direction is not known, until somebody puts a drawing of their own beside it.
**Checked:** simulated films through the real camera program, live and as a recording, on Linux and on GitHub's Windows computer
(`tracker.yml`); the page in Chromium.
**Not tried:** real cameras, a real robot, the driver station PC. It is not in release 1.4.0.

## 2026-12-31: Release 1.5.0

David wants the 3D field in what he installs on Friday, 1 January. This release is 1.4.0 with that added and nothing else.
The 3D field is inside `galaxia-camera.exe`, so it comes with `galaxia-cameras.v1.5.0.zip`.

## 2026-12-31: One setup program for the cameras

David asked why the cameras are not just an exe, and wants it for Friday. `galaxia-cameras-setup.exe` holds the
`galaxia-cameras` folder of a release, asks which computer it is on (it knows the two by their addresses), and has
`galaxia-camera` set itself up as the .bat files do. It also asks for the FMS's token: the notes said to start the camera
program with `-fms-token`, but what a person starts (`galaxia-camera start`) refuses that option.

**Decided:** the one for release 1.5.0 is built around the zip that release already has, so the camera programs in it are the
same files. The camera programs have no Update button; a newer setup program is run again. There is no entry under Installed apps.
**Checked:** on GitHub's Windows computer (`cameras-setup.yml`): new on both kinds of computer, over an older program that is
open, a newer version over it, with the token, and changed from one kind of computer to the other.
**Not tried:** real cameras, the field's computers, Windows' own questions (its unknown program warning and the firewall's).

## 2026-12-31: Release 1.5.1

David asked for a release once the setup program of the cameras is finished. This is 1.5.0 with that added and nothing else, so the
setup programs of the field and driver station computer from 1.5.0 can be used beside it.

## 2026-12-31: The repository moved to the team

David moved the repository from `DavidMasin/galaxia-fms` to `Galaxia5987/galaxia-fms`. GitHub sends the old addresses on, so
clones, downloads and links go on working. One thing did not: the Update button compared the address of each file in
GitHub's answer with the old one, and that answer names the new owner now. Every installed version up to 1.5.1 says "This
release has no package for the Update button."

**Decided:** the button makes the address of each file itself, from the release's number and the file's name, and no longer
looks at the one in the answer, so another move does not break it. The signature and the checksum are checked as before. Links
name the new place. The Go module path stays `github.com/DavidMasin/galaxia-fms`: it is a name, not an address that a
computer looks up here, and it is in more than 600 files.
`sdk/arduino/library.json` keeps the old link until the devices' firmware is built again, as that file counts as its source.
**Checked:** 1.5.1's code against the real release (it says the sentence above), and that the addresses the new code makes exist.
**Not tried:** the button on an installed program. A computer with 1.5.1 or older needs the setup program of a newer version
once, by hand. Nobody may make a new repository `DavidMasin/galaxia-fms`: that ends the forwarding.

## 2026-12-31: Release 1.5.2

1.5.1 with the repaired Update button and nothing else, so that the computers installed on Friday can be updated by the button later.

## 2026-12-29: galaxia-sc-setup writes SystemCore OS 2027.1.1

CTRE has a CANivore driver for OS 2027.1 now (kernel 6.12.121, the same as in the 2027.1.1 image), so the program
offers 2027.1.1 first and keeps 2027.0.0-beta17. Reading the 2027.1.1 image showed two changes that would have broken
the CAN HAT: `robot.service` moved to /usr/lib and now asks for `limelight_canbusprocess` itself, which fails on a Pi's
virtual buses and takes the HAT's down every 5 seconds, and there is a new `limelight_canbusconfig`. The installer now
gives all three CAN services a condition that is not met while the kit is there. The rest that the kit relies on is as
it was: boot partition, `/dev/mrccan`, `/sys/battery` in MrcCommDaemon. Tried by preparing the real image; not on a Pi.

## 2027-01-01: Release 1.6.0

1.5.2 with the open pull requests: the Robot Signal Light, the SD cards of the mock SystemCore (OS 2027.1.1, written by
`galaxia-sc-setup.exe` itself), the CAN HAT's interrupt pins, and a test that no longer depends on timing. The programs of the
field, the driver station and the cameras are those of 1.5.2 with another version number.

**Decided:** 1.6.0 and not 1.5.3, as the setup program does new things. The notes say that nobody needs it for the field.
**Not tried:** a real Pi with a real light, OS 2027.1.1 on a real Pi, writing a card on Windows.

## 2027-01-01: The practice clock in normal mode waited for a stop panel that had left

First day at the field, on 1.6.0. In normal mode **Start the clock** waited for `stop device ds-galaxia "Driver station stop
panel" ... is offline`. The driver station app takes its stop panel out of Galaxia there on purpose (`stopsThroughFms`), and the
start conditions still asked for it. With Galaxia left running through the change of mode it was worse: the panel's leaving latched
a fault, which is an E-stop of the station and cannot be cleared while the panel is away.

**Decided:** where the driver stations enable the robots, neither the absence nor the fault of a driver station's stop panel holds up
a start or calls off a countdown. This goes for any match there and not only practice. Everything else still does: stop boxes and any
device with a field stop (they also stop what moves on the field), required devices, the start button, field checks, the PLC, and a
panel that is connected and pressed. The fault stays latched and counts again the moment Galaxia holds the robots, so a start there
needs the panel back and the fault cleared, as before. What moves on the field also stays still until then, as before.
**Found on the way:** loading a database file during a clock could have handed the robots to Galaxia in the middle of it. It is
refused now while a match or a clock runs. The other ways to that setting were refused already.
**Not tried:** the real field. The field computer needs the new `galaxia-fms.exe`; the driver station app stays as it is.

## 2027-01-01: Release 1.6.1

1.6.0 with the practice clock above and the internet repair of PR 274. Only the programs of the field computer behave differently.
