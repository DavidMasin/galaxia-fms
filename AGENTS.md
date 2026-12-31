# Repository Guidelines

Galaxia FMS is a field management system for FRC practice fields, built on Team 254's Cheesy Arena. It runs any game
from a definition file. Read `docs/PLAN.md` for the plan and `docs/architecture.md` for how a match runs in code.

## Project Structure & Module Organization
`main.go` is the entry point for the Go web server and for the `galaxia-fms game ...` commands.

| Path | What lives there |
|------|------------------|
| `gamedef/`, `rules/`, `scoring/` | The game engine: definition files, expressions, raw score state and computation |
| `games/` | Example game definitions (`<id>/game.yaml`, `<id>/tests.yaml`), embedded in the binary |
| `bus/` | The internal event bus |
| `notices/`, `web/api_notices.go`, `web/notice_sources.go` | What somebody at the field should know now: the bell and the app's notices ([docs/notices.md](docs/notices.md)) |
| `push/`, `web/phones.go`, `app/local-push/` | The two ways to a locked phone: through Apple, and the app's extension that listens on the field's Wi-Fi. Both are off until set up |
| `field/` | The arena: stations, driver stations, the phase clock, the live score, notifiers |
| `field/practice.go`, `web/api_practice.go`, `static/js/practice.js` | Driver practice: a run is a test match, whole or one part of it ([docs/practice.md](docs/practice.md)) |
| `drills/`, `field/practice_drill.go`, `web/practice_drills.go` | The drills of driver practice, their results, and each driver's progress. A drill is one more part of a practice run |
| `automation/` | What the field does by itself: automations, moving parts, field checks, the dry run. `automation/templates/` are the ready-made ones |
| `bench/` | The Programming page: devices for robot code without a match, stopwatches, the link to the robot's NetworkTables |
| `model/` | Stored records (BoltDB) |
| `tournament/`, `playoff/` | Schedules, rankings, brackets |
| `partner/`, `network/`, `plc/` | The Blue Alliance, Nexus, access point and switch, PLC |
| `web/`, `templates/`, `static/` | HTTP handlers, pages, browser code |
| `cmd/galaxia-field/`, `fieldctl/` | The field app: field modes (radio firmware, switch VLANs, addresses), automation recipes |
| `look/` | The colours, sizes and font that the field, driver station, camera and stream programs' pages share |
| `desktop/`, `tools/winres/` | The apps' own windows on Windows (WebView2), and the icons and names in the .exe files |
| `cmd/galaxia-ds/`, `dsctl/` | The driver station app: screen layout, Driver Station and Elastic windows, the stop panel |
| `camera/library.*`, `camera/static/viewer_bar.js`, `cmd/galaxia-ds/recordings.go` | The recordings in the driver station app: the list, the top bar that the recordings' pages share, and the app's window for them |
| `cmd/galaxia-relay/` | A small relay for the field computer: lets the robot reach Tailscale, and only that, through its Wi-Fi |
| `update/`, `cmd/galaxia-setup/`, `cmd/galaxia-sign/`, `tools/installer/` | Installing on Windows, the Update button, the way back, and signing releases ([docs/installing.md](docs/installing.md)) |
| `mock-systemcore/`, `cmd/galaxia-sc-agent/`, `cmd/galaxia-sc-setup/`, `nt4/` | The kit that makes a Raspberry Pi 5 with the SystemCore image a robot controller for this field: setup scripts, the battery voltage program, the program that puts the kit on an SD card or into the image, a small NetworkTables 4 client |
| `cmd/galaxia-cameras-setup/` | The setup program of the cameras: one file with the whole `galaxia-cameras` folder inside, which has `galaxia-camera` set itself up ([docs/installing.md](docs/installing.md#the-cameras)) |
| `camera/`, `cmd/galaxia-camera/` | Live video from the cameras around the field, collected on one computer, with a picture a second in a folder there. One program for all: it sets itself up in a page, starts with the computer and starts again what stops. It follows the match in the FMS and records it. `camera/page.html` and `camera/static/` are its page, `camera/view.go` what that page asks for |
| `doglog/repair/`, `cmd/galaxia-camera/doglog.go` | Keeps the recordings, the team's storage and DogLog's list in step: `galaxia-camera doglog check`, `repair` and `push`, and the part "In step?" of the DogLog page. It deletes no file |
| `logfile/`, `camera/openlog.go` | Opening a log file of the robot that somebody has, and finding the films of each enable in it ([docs/log-files.md](docs/log-files.md)). The file is read as a stream and never written anywhere |
| `camera/timeline.go`, `camera/timeline.js` | The strip of an evening above the films: the next and the previous recording, playing on, the place one was in ([docs/evening-strip.md](docs/evening-strip.md)). A page has it with one call. Space and Enter stay free: the Driver Station hears them from any window |
| `doglog/settings/`, `camera/doglog_page.go`, `camera/doglog_check.go` | The page DogLog of the camera program: sets up where recordings go, checks the whole way, and shows what did not arrive ([docs/doglog.md](docs/doglog.md)). Nothing may leave the computer unless `Settings.Active()` |
| `doglog/room/` | What of a recording goes to the team's storage in the cloud, the smaller film for it, and what leaves when it is full ([docs/doglog-room.md](docs/doglog-room.md)) |
| `doglog/annotate/`, `camera/marks*.go` | Marks, code and missing film as entries in a log before it is sent, and marking a moment ([docs/log-marks.md](docs/log-marks.md)). No person's name goes in |
| `camera/autos.go`, `camera/compare.*` | Which autonomous and which code a recording ran, and the page that compares them ([docs/compare-autonomous.md](docs/compare-autonomous.md)) |
| `camera/grid.*`, `camera/grid_strip.js` | Every camera at once on one clock: a recording, live, and the last minute ([docs/all-cameras.md](docs/all-cameras.md)). The clock is `FilmClock` in `camera/static/player.js`. No page of recordings uses Space or Enter: the FIRST Driver Station hears them from any window |
| `blur/`, `camera/blur*.go` | Areas and faces that are blurred in the recordings. Whatever takes a film away from the computer asks `Recorder.ShareFile` for it, and never opens the `.mp4` itself ([docs/blur.md](docs/blur.md)) |
| `stream/`, `cmd/galaxia-stream/`, `obs/` | The live stream of the field cameras: sets up and drives OBS, serves the overlays. `obs/` is the OBS client, which the FMS uses too |
| `doglog/`, `tools/pretend-doglog/` | The client of DogLog's Cloud API, which takes paths and details of logs and films and no files, and a pretend Cloud to try it with. No test calls the real one. `go run ./tools/pretend-doglog -compare` says what DogLog changed in its API |
| `doglog/runs/` | What a recording is called in DogLog Studio: its run's key and details, its files' paths, its cameras' names, and what changes in DogLog's Cloud when the recording changes. Nothing that a person typed goes into any of it, except a camera's name |
| `studiolink/`, `camera/studio_open.*`, `tools/pretend-studio/` | "Open in DogLog Studio": the same recording and second in Studio on this computer, and films that follow its cursor. Studio's command can write to the robot, so nothing but `studiolink/` starts it, and only for the few things listed there |
| `robotcheck/` | Says in plain lines what is wrong with the robot and what to do, from what `robotdata` knows. It judges only; nothing may move or open because of it |
| `doglog/sync/`, `camera/doglog*.go`, `doglog/recording.go` | The queue that sends every finished recording to DogLog Studio. `camera/doglog_parts.go` is the only place where the packages under `doglog/` are put together; none of them may import `camera/`, and take `doglog.Recording` instead |
| `load/`, `tools/load-trial/` | Who may use the driver station PC and its internet now: recording, then the livestream, then copying and uploading, which ask `load.Now()` first. The trial measures with OBS what each costs |
| `robotdata/`, `tools/pretend-robot/` | What the robot says of itself, read over NetworkTables and never written: the Robot page's live values, limits and a recording of every enable ([docs/robot-data.md](docs/robot-data.md)). `tools/pretend-robot` is a robot program to try it with |
| `examples/robot-doglog/` | A robot project with DogLog that WPILib's own tools build and run in simulation (`robot-example.yml`). [docs/programming.md](docs/programming.md#logging-with-doglog) stands on its test, and `tools/pretend-robot/testdata/` has a file it wrote |
| `robotlog/`, `robotdata/ownlog.go` | Fetches the log that the robot's program writes on the robot, and cuts out one recording. It only reads, only while the robot says that it is disabled, and never in a qualification or playoff match. `robotlog/pretendrobot` is a robot's file server to try it with |
| `codejournal/`, `web/journal_robot.go`, `web/tonight.go` | Which code ran on the robot and when, with its recordings and notes, and the page of the evening ([docs/code-journal.md](docs/code-journal.md)) |
| `web/first_try*.go`, `web/first_try_steps.yaml` | The page First evening: the steps to try the field for real, their answers and one report ([docs/first-try.md](docs/first-try.md)). A new part that needs trying gets a step in the yaml file |
| `doglog/timing/`, `tools/lineup/` | Where a film lies beside the robot's logs, and those logs joined into one for DogLog. `go run ./tools/lineup` films a pretend robot's light and says by how many milliseconds it is off; run it after a change to the cameras' or the robot's times |
| `sdk/robot/`, `tools/pretend-field/` | The library for robot code that reads the field's sensors and asks for its lamps, in Java and Python, and a field that is not there to write such code at home ([docs/programming.md](docs/programming.md#robot-code)). The topics are those of `bench/`; `sdk/robot/README.md` says how to try both on WPILib itself |
| `battery/`, `web/batteries.go` | The robot's batteries: which one is in, how tired each is, which to take next ([docs/batteries.md](docs/batteries.md)). It reads the robot through `robotdata/` and only advises |
| `doglog/storage/` | The team's storage that DogLog reads: puts logs and films into an S3 bucket (Cloudflare R2) or a folder, goes on after a restart, checks what arrived, and touches only what it put there. `pretends3/` is a bucket to test against |
| `field-devices/follow/` | Python on the driver station PC: the field cameras find a person and the robot, and the robot follows, goes where they point, and listens to a few words. `robot/CameraDrive.kt` is the robot's side |
| `field-devices/tracker/`, `camera/tracker.go` | The field in 3D ([README](field-devices/tracker/README.md)): Python that finds robots and balls in the cameras' video, which the camera program has inside, sets up and runs, and its page. It only looks: nothing in it may reach the robot or start the follow program. A game is a file in `games/` |
| `field-devices/kits/`, `cmd/galaxia-device-setup` | Ready-made field devices: the catalog, their one ESP32 firmware, wiring, cases, and the program that loads and tries them. After a change to `firmware/` or `sdk/arduino/src`, run `firmware/build.py` |
| `join/`, `cmd/galaxia-join/` | Brings a let-in computer to the robot's network, and nothing else ([docs/joining.md](docs/joining.md)) |
| `guard/`, `cmd/galaxia-guard/` | Keeps other computers of the field out of the computer it runs on, as the field app's list says ([docs/computers.md](docs/computers.md)) |
| `field-devices/` | Ready-to-run ESP32 and Raspberry Pi devices (button, counter, light) with setup instructions |
| `app/` | The iPhone and iPad app (Expo, React Native), see `docs/app.md`. `app/modules/field-link` is its native HTTPS to the field. Its words are in `app/src/strings.ts`; run `tsc`, `eslint` and `jest` there |
| `app/android-test/`, `web/android_app.go` | Building the app for Android and walking through it on an emulator; the page that gives it to phones ([docs/app-android.md](docs/app-android.md)) |
| `static/js/commit_check.js` | Who a commit would not wait for, shared by Match Play and the head referee's panel |
| `web/workshop_display.go`, `static/js/workshop_tiles.js` | The workshop screen for the TV in the room ([docs/workshop-screen.md](docs/workshop-screen.md)). It has no sign-in, so no person's name and no free text goes on it |
| `static/js/film_links.js`, `web/camera_doglog.go`, `camera/fms_doglog.go` | The links from a robot recording or a practice run to its film and its run in DogLog Studio, and what the camera program tells the FMS for them |
| `tools/viewer-try/` | Tries the cameras' recordings and their viewer in the real window on GitHub's Windows computer ([README](tools/viewer-try/README.md)). A new page of the viewer goes into `PAGES` in `try.mjs` |
| `docs/` | Plan, architecture, game definition reference, milestone reports |

BoltDB data is stored in `event.db` beside the binary. Pre-generated schedules are in `schedules/`.

## The one rule that matters most
No game-specific identifier may appear in Go, templates, JavaScript or CSS: no element, phase, foul or ranking point
of any particular game. Everything of that kind comes from the game definition (in the browser, through `GameView`
in `static/js/game_view.js`). The only exceptions are tests that explicitly load an example game.

## Build, Test, and Development Commands
See `go.mod` for what version of Go to use.
1. `go build`
   Builds the `galaxia-fms` binary in the repo root.
1. `./galaxia-fms -dev`
   Runs the server without requiring the field IP address; open `http://localhost:8080` in a browser.
1. `go test ./...`
   Runs all Go tests across packages. Should be run after making any code changes to ensure nothing is broken.
1. `go fmt ./...`
   Formats all Go code in the repo. Should be run after making any code changes to ensure consistent style.
1. `./galaxia-fms game validate games` and `./galaxia-fms game test games`
   Check the game definitions and run their worked examples.
1. `go vet -composites=false -hostport=false -structtag=false ./...`
   The three analyzers are off because of code inherited from upstream; do not add new findings.

## Coding Style & Naming Conventions
Follow standard Go style: tabs for indentation, exported names in `CamelCase`, unexported in `camelCase`, lines up to
120 columns. Format code with `gofmt` before submitting changes; line endings are LF everywhere (see
`.gitattributes`). If you update a set of enum-style constants, run `go generate ./...` to refresh the generated enum
string helpers. Keep package names short and domain-focused (matching existing directories like `field`, `scoring`,
`partner`). Comments explain why, not what.

Order imports alphabetically without any grouping or empty lines between them or special treatment of standard
library vs third-party imports. Update any files that don't adhere to this standard if editing them for other
reasons. Don't use goimports.

Browser code is plain JavaScript with jQuery and no build step. The UI, documentation and code are English only.

Colours, type and sizes come from `static/css/tokens.css` (`--gx-*`); `static/css/galaxia.css` gives Bootstrap's
classes the look. Use one `btn-primary` on a page, `btn-secondary` for the rest, `btn-outline-danger` to delete, and
`btn-stop` (solid red) only to stop robots or a match. A state has a word beside its colour.

## Testing Guidelines
Tests are Go `*_test.go` files co-located with packages. Use `go test ./...` for the full suite and
`go test ./field -run TestName` to target specific areas. When adding new behavior, add or update tests in the same
package and prefer table-driven tests for coverage. Tests that need a game load one of the examples from `games/`;
use `ball-count` when a tiny game makes the test clearer. A rule that is easy to get wrong in a game belongs in that
game's `tests.yaml`.

`go run ./tools/rehearsal` plays an evening of matches on the real program with simulated devices, a moving part,
automations, driver stations and people with the app, and lists what does not work. It takes two minutes, is part of
`go test ./...`, and is not for the field's computer.

`sudo go run ./tools/rehearsal -network` plays another evening, on Linux as root: every program of the field runs on a
pretended computer of its own (network namespaces on one bridge), with sign-in required, a driver station let in by its key,
a guarded computer, rights that change during a match and pages of other sites. CI runs it. What says who may do what, or
passes between two programs, belongs in it: `tools/rehearsal/evening.go`.

`sudo go run ./tools/rehearsal -team` plays the evening the field is used for most, in 40 seconds on such a network: normal
mode, a new laptop that is let in, the robot's program read and recorded, sensors and lamps for robot code, a practice run,
a power cut. What programmers or drivers use belongs in `tools/rehearsal/team_evening.go`.

`go run ./tools/soak` plays a week of programming evenings on the real program: the robot comes and goes and says odd
things, the FMS is ended in the middle of a recording as by a power cut, and with `-small-disk` (Linux, as root) the disk
fills up. It takes about ten minutes and is not part of `go test ./...`. What must survive a restart or a robot's odd
values belongs in it.

The camera and stream pages are also tested in a real browser with simulated cameras: `camera/browser/`, run with `npm ci`,
`npx playwright install chromium` once, and `npm test` in that folder. It needs Node.js, Go and ffmpeg.

## Commit & Pull Request Guidelines
Commit messages are short, imperative sentences (for example "Fix driver station TCP reads"), with a body when the
change needs explaining. Update `docs/` in the same commit as the behaviour it describes.

PRs should include:
1. A clear summary of the change.
1. Test notes (exact commands run, for example `go test ./...`).
1. UI screenshots when changing pages in `web/`, `static/`, or `templates/`.

## Configuration & Ops Notes
Galaxia FMS runs as a local web server and uses BoltDB for data. For field networking and hardware integrations, see
the project README and the relevant `field/`, `network/` or `plc/` code before making behavioral changes.

## Licence
This is a modified version of Cheesy Arena. Keep `LICENSE` and every Team 254 copyright header unchanged on files
that came from upstream; do not add those headers to new files. See `NOTICE.md`.
