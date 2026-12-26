# Testing the iPhone app on simulators

`.github/workflows/iphone.yml` does this on a Mac of GitHub for every pull request that changes `app/`. Each phone has a
Mac of its own. The run's artifacts hold a picture of every screen, a report, and one sheet with all pictures.

| File | What it does |
|------|--------------|
| `field.py` | Starts a real `galaxia-fms -dev` and a simulated `galaxia-field`, with teams and a schedule. The app reaches them through links that can go down, go silent (as when a phone leaves the Wi-Fi) or be slow |
| `phone.py` | One simulator: launch, tap, type, wait for words, take a picture. Every picture also checks for controls that are too small or outside the screen, and for what VoiceOver cannot read |
| `run.py` | Runs a scenario on one phone, light and dark |
| `probe_scenario.py`, `probe/` | A small app, and its scenario, that show whether the tests themselves work |
| `report.py` | Puts the results of all phones together |

The simulator is driven with [conorluddy/ios-simulator-skill](https://github.com/conorluddy/ios-simulator-skill) (MIT),
downloaded at a fixed commit and not copied here.

On a Mac with Xcode 26 or newer, Go, Python 3.12 or newer, and `brew install facebook/fb/idb`:

    git clone https://github.com/conorluddy/ios-simulator-skill /tmp/skill
    mkdir -p build && go build -o build/ . ./cmd/galaxia-field ./app/e2e/seed
    app/e2e/probe/build.sh build
    IOS_SIMULATOR_SKILL=/tmp/skill python3 app/e2e/run.py --app build/Probe.app --programs build

`python3 app/e2e/field_test.py "$PWD/build"` checks the simulated field alone, and runs on Linux too.
