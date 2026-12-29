# Testing the iPhone app on simulators

`.github/workflows/iphone.yml` does this on GitHub's Macs, each phone on a Mac of its own.

- **A pull request that changes `app/`** runs the parts that its change needs, on an iPhone 17. `pick.py` follows the
  imports from the changed files to the screens each part visits. A change of what is around every screen (the tabs, the
  stop bar, the client, the words, the native half, a package) runs every part.
- **Started by hand** (Actions, "iPhone app on simulators", Run workflow) it runs every part on an iPhone SE, 17, 17 Pro Max
  and an iPad, light and dark. Only such a run that is green on all four says that the app is green. Do it before a merge of
  something large and before a build for TestFlight. `parts` and `devices` make it smaller.

The run's artifact `report` holds `report.html`: each fault with its picture, who failed and what was done just before it.
`report.md` has the rest too, and `sheet.jpg` all pictures. "pictures <phone>" has the pictures themselves and the logs.

## What counts as a failure

| Raised | Means | What happens |
|---|---|---|
| `Problem`, or `note("broken", ...)` | The app did something wrong | Red, the first time |
| `ToolProblem` | The simulator could not be read or pressed. Nothing is known about the app | The part begins once more. Twice: red, "NOT TESTED" |
| Anything else | A mistake in the test | Red, the first time |

Below that, `phone.py` repeats only a swipe that moved nothing (three times, then it is the app's fault), text of which
letters were lost, and a look at the screen that failed. Each time is counted in the report. A tap is never repeated: a
button that needs two is a fault. No part is ever skipped to get green, and a part that did not run makes the report red.

## Adding a part

One new file, `<name>_scenarios.py`, which `galaxia_scenario.py` takes in by itself:

```python
"""What the programmer's side screen does."""

import galaxia_scenario as galaxia  # It takes this file in at its end: use its names only inside functions.


def side_screen(phone, simulated):
    """What a person does, and what has to be true."""
    galaxia.enter(phone, simulated)  # The app's home, signed in as the admin.
    with simulated.robot(galaxia.token(simulated, galaxia.OWNER)):  # A pretended robot, for as long as this takes.
        galaxia.look(phone, "more", "more.programming", "Programming")  # Tab, row, name of the picture.
        phone.touch("programming.live")  # A testID. It scrolls there and presses as a finger does.
        phone.wait("live.state")
        phone.shot("Side screen")  # A picture, and the checks of sizes and VoiceOver.
        if not phone.by_id("live.battery"):  # In the last look at the screen.
            phone.note("broken", "Side screen", "There is no battery on it.")


SCENARIOS = [side_screen]
SCREENS = {"side_screen": ["(tabs)/more/programming/live"]}  # Files under app/src/app, without .tsx. * is any one name.
ONCE = []  # Names of parts that are the same in light and dark. A pull request's run does them once.
```

Without `SCREENS` a part runs for every change. Wait for what the screen or the field says, never a fixed time. Ask the field
(`galaxia.ask`), not the screen, whether something happened. Leave the field as it was (`finally:`), also for an older Galaxia
that has none of the new routes. The names of parts have to differ. `python3 app/e2e/phone_test.py` checks the names of the
screens on any computer in seconds.

| File | What it does |
|------|--------------|
| `field.py` | Starts a real `galaxia-fms -dev` and a simulated `galaxia-field`, with teams and a schedule. The app reaches them through links that can go down, go silent (as when a phone leaves the Wi-Fi) or be slow. They read HTTPS too, with the field's own certificate, and can give the field's address to another computer |
| `pick.py` | Which parts a change needs |
| `phone_test.py` | Tries the finger, the eyes, the choice of parts and the report on a pretended simulator that fails as real ones did. Needs no Mac |
| `phone.py` | One simulator: launch, tap, type, wait for words, take a picture. Every picture also checks for controls that are too small or outside the screen, and for what VoiceOver cannot read |
| `run.py` | Runs a scenario on one phone, light and dark |
| `galaxia_scenario.py` | What is tried in the app: every screen, stops that fail or come late, scoring, roles, links, large text, landscape, another field at the address, and whether a sign-in is left in a file |
| `build_app.sh`, `rebundle.sh` | Build the app, or put today's JavaScript into one built before |
| `branches.txt`, `branches.sh` | Other branches to take in before a test, while work is still apart |
| `alerts_scenarios.py` | The field's notices and when the phone tells, or no row without them |
| `recordings_scenarios.py` | The cameras' films, how they stand with DogLog, and marking a moment, or no row without a camera computer |
| `practice_scenarios.py` | A driver's practice, or without one on the field that the tabs are as before |
| `more_scenarios.py` | The rest of the scenario: a practice match, correcting a result, adding a device, logs, permissions |
| `programming_scenarios.py` | The programming team's screens, each only where the field has its routes |
| `probe_scenario.py`, `probe/` | A small app, and its scenario, that show whether the tests themselves work |
| `report.py` | Puts the results of all phones together. Red when anything that should have run did not |

The simulator is driven with [conorluddy/ios-simulator-skill](https://github.com/conorluddy/ios-simulator-skill) (MIT),
downloaded at a fixed commit and not copied here.

On a Mac with Xcode 26 or newer, Go, Python 3.12 or newer, and `brew install facebook/fb/idb`:

    git clone https://github.com/conorluddy/ios-simulator-skill /tmp/skill
    mkdir -p build && go build -o build/ . ./cmd/galaxia-field ./app/e2e/seed ./tools/pretend-robot
    app/e2e/probe/build.sh build
    IOS_SIMULATOR_SKILL=/tmp/skill python3 app/e2e/run.py --app build/Probe.app --programs build

For the real app: `app/e2e/build_app.sh build`, then `--app build/Galaxia.app --scenario galaxia_scenario`. Its results are
in `iphone-test-results/`: `result.json`, `app.log` (what the app told iOS) and `link.log` (each connection the phone made).

`python3 app/e2e/field_test.py "$PWD/build"` checks the simulated field alone, and runs on Linux too.
