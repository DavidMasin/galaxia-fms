# Testing the iPhone app on simulators

`.github/workflows/iphone.yml` does this on a Mac of GitHub for every pull request that changes `app/`. Each phone has a
Mac of its own. The run's artifacts hold a picture of every screen, a report, and one sheet with all pictures. A run takes
about 90 minutes when the native part of the app has to be built anew; "light half <phone>" is there earlier.

| File | What it does |
|------|--------------|
| `field.py` | Starts a real `galaxia-fms -dev` and a simulated `galaxia-field`, with teams and a schedule. The app reaches them through links that can go down, go silent (as when a phone leaves the Wi-Fi) or be slow. They read HTTPS too, with the field's own certificate, and can give the field's address to another computer |
| `phone.py` | One simulator: launch, tap, type, wait for words, take a picture. Every picture also checks for controls that are too small or outside the screen, and for what VoiceOver cannot read |
| `run.py` | Runs a scenario on one phone, light and dark |
| `galaxia_scenario.py` | What is tried in the app: every screen, stops that fail or come late, scoring, roles, links, large text, landscape, another field at the address, and whether a sign-in is left in a file |
| `build_app.sh`, `rebundle.sh` | Build the app, or put today's JavaScript into one built before |
| `branches.txt`, `branches.sh` | Other branches to take in before a test, while work is still apart |
| `alerts_scenarios.py` | The field's notices and what the phone does with them by itself, or no row without them |
| `practice_scenarios.py` | A driver's practice, or without one on the field that the tabs are as before |
| `more_scenarios.py` | The rest of the scenario: a practice match, correcting a result, adding a device, logs, permissions |
| `programming_scenarios.py` | The programming team's screens, each only where the field has its routes |
| `probe_scenario.py`, `probe/` | A small app, and its scenario, that show whether the tests themselves work |
| `report.py` | Puts the results of all phones together |

The whole test takes over an hour. To run some of it, start **iPhone app on simulators** by hand on GitHub with their names in
`parts`, such as `first_run programming`; `run.py` takes the same as `--parts`.

The simulator is driven with [conorluddy/ios-simulator-skill](https://github.com/conorluddy/ios-simulator-skill) (MIT),
downloaded at a fixed commit and not copied here.

On a Mac with Xcode 26 or newer, Go, Python 3.12 or newer, and `brew install facebook/fb/idb`:

    git clone https://github.com/conorluddy/ios-simulator-skill /tmp/skill
    mkdir -p build && go build -o build/ . ./cmd/galaxia-field ./app/e2e/seed
    app/e2e/probe/build.sh build
    IOS_SIMULATOR_SKILL=/tmp/skill python3 app/e2e/run.py --app build/Probe.app --programs build

For the real app: `app/e2e/build_app.sh build`, then `--app build/Galaxia.app --scenario galaxia_scenario`. Its results are
in `iphone-test-results/`: `result.json`, `app.log` (what the app told iOS) and `link.log` (each connection the phone made).

`python3 app/e2e/field_test.py "$PWD/build"` checks the simulated field alone, and runs on Linux too.
