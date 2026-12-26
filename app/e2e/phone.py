"""An iPhone simulator that a test drives, through the scripts of conorluddy/ios-simulator-skill (IOS_SIMULATOR_SKILL)."""

import json
import os
import re
import subprocess
import sys
import time
from dataclasses import asdict, dataclass
from pathlib import Path

SKILL = Path(os.environ.get("IOS_SIMULATOR_SKILL", "ios-simulator-skill"))
SCRIPTS = SKILL / "ios-simulator-skill/skills/ios-simulator-skill/scripts"
sys.path.insert(0, str(SCRIPTS))

CONTROLS = {"Button", "Link", "Cell", "Switch", "CheckBox", "Tab", "TextField", "SecureTextField", "SearchField"}
SMALLEST_TARGET = 44  # Points, from Apple's Human Interface Guidelines.


class Problem(Exception):
    """The app did not do what the test asked."""


@dataclass
class Finding:
    """Something to look at, with the picture that shows it."""

    severity: str  # "broken", "poor" or "note"
    device: str
    look: str
    screen: str
    what: str


def simctl(*arguments, check=True, **options):
    return subprocess.run(["xcrun", "simctl", *map(str, arguments)], check=check, capture_output=True, text=True,
                          **options).stdout


def create(name, kind, runtime=None):
    """A new simulator, so that nothing of an earlier test is on it."""
    runtimes = [each for each in json.loads(simctl("list", "runtimes", "-j"))["runtimes"]
                if each["isAvailable"] and each["platform"] == "iOS" and (not runtime or each["version"] == runtime)]
    if not runtimes:
        raise Problem(f"This Mac has no simulator for iOS {runtime or ''}.")
    newest = max(runtimes, key=lambda each: [int(part) for part in each["version"].split(".")])
    kinds = {each["name"]: each["identifier"] for each in newest["supportedDeviceTypes"]}
    if kind not in kinds:
        raise Problem(f"iOS {newest['version']} has no {kind}. It has: {', '.join(kinds)}.")
    return simctl("create", name, kinds[kind], newest["identifier"]).strip()


class Phone:
    def __init__(self, kind, bundle, output, runtime=None):
        from accessibility_audit import AccessibilityAuditor
        from navigator import Navigator

        self.kind, self.bundle, self.look = kind, bundle, "light"
        self.output = Path(output)
        self.output.mkdir(parents=True, exist_ok=True)
        self.findings, self.shots = [], []
        self.udid = create(f"Galaxia {kind}", kind, runtime)
        self.script("simctl_boot.py", "--wait-ready")
        self.script("status_bar.py", "--preset", "clean")
        self.navigator = Navigator(self.udid)
        self.auditor = AccessibilityAuditor(self.udid)

    def script(self, name, *arguments):
        """Runs one of the skill's scripts."""
        result = subprocess.run([sys.executable, SCRIPTS / name, *map(str, arguments), "--udid", self.udid],
                                capture_output=True, text=True, timeout=600)
        if result.returncode:
            raise Problem(f"{name} {' '.join(map(str, arguments))}: {(result.stdout + result.stderr).strip()[-600:]}")
        return result.stdout.strip()

    # The app.

    def install(self, app):
        simctl("install", self.udid, app)

    def launch(self, *arguments, **environment):
        simctl("terminate", self.udid, self.bundle, check=False)
        simctl("launch", self.udid, self.bundle, *arguments,
               env={**os.environ, **{f"SIMCTL_CHILD_{name}": value for name, value in environment.items()}})

    def terminate(self):
        simctl("terminate", self.udid, self.bundle, check=False)

    def is_running(self):
        return f"UIKitApplication:{self.bundle}" in simctl("spawn", self.udid, "launchctl", "list")

    def appearance(self, look):
        self.script("appearance.py", "--theme", look)
        self.look = look

    def text_size(self, size):
        self.script("appearance.py", "--text-size", size)

    # What is on the screen.

    def elements(self, deep=False):
        """Everything on the screen, as VoiceOver finds it. Deep also finds what is inside the app's tab bar.

        The deep read looks from inside the app. It is the way out too when the plain one finds an empty screen, which
        happens after the app is started again (facebook/idb#964).
        """
        from navigator import is_stuck_tree

        for attempt in range(4):
            try:
                tree = self.read_screen(deep or attempt > 0)
            except SystemExit:  # The skill leaves this way when idb does not answer.
                tree = {}
            if tree and not is_stuck_tree(tree):
                self.navigator._tree_cache = tree
                return self.navigator.list_elements()
            time.sleep(0.5)
        raise Problem("The screen could not be read.")

    def read_screen(self, deep):
        from common import get_accessibility_tree

        return get_accessibility_tree(self.udid, api="axbridge" if deep else None)

    def words(self):
        return [part for element in self.elements() for part in (element.label, element.value) if part]

    def find(self, text=None, seconds=10, **how):
        deadline = time.monotonic() + seconds
        deep = False
        while True:
            self.elements(deep)
            element = self.navigator.find_element(text, **how)
            if element:
                return element
            if deep and time.monotonic() > deadline:
                raise Problem(f"Waited {seconds} s for {text or how}. The screen says: {' | '.join(self.words())[:500]}")
            deep = not deep

    def sees(self, text, seconds=0):
        try:
            return bool(self.find(text, seconds=seconds))
        except Problem:
            return False

    def gone(self, text, seconds=10):
        deadline = time.monotonic() + seconds
        while self.sees(text):
            if time.monotonic() > deadline:
                raise Problem(f"\"{text}\" is still there after {seconds} s.")
            time.sleep(0.4)

    # Fingers.

    def tap(self, text=None, seconds=10, **how):
        element = self.find(text, seconds, **how)
        if not self.navigator.tap(element):
            raise Problem(f"Could not tap {element.description}: {self.navigator.last_error}")
        time.sleep(0.7)  # For the animation to the next screen.

    def type(self, value, text=None, **how):
        element = self.find(text, **how)
        if not self.navigator.enter_text(value, element):
            raise Problem(f"Could not type into {element.description}: {self.navigator.last_error}")

    def fill(self, value, text=None, **how):
        """Replaces what a field holds."""
        element = self.find(text, **how)
        if not self.navigator.set_value(value, element):
            raise Problem(f"Could not fill {element.description}: {self.navigator.last_error}")

    def scroll(self, direction="down", amount=1):
        self.script("gesture.py", "--scroll", direction, "--scroll-amount", amount)
        time.sleep(0.5)

    # What to look at afterwards.

    def shot(self, screen, check=True):
        """A picture of the screen, and a check of its layout and of what VoiceOver reads."""
        name = re.sub(r"[^a-z0-9]+", "-", f"{self.kind} {self.look} {len(self.shots):02} {screen}".lower()).strip("-")
        path = self.output / f"{name}.png"
        simctl("io", self.udid, "screenshot", "--type=png", path)
        self.shots.append({"file": path.name, "device": self.kind, "look": self.look, "screen": screen})
        if check:
            self.check(screen)
        return path

    def check(self, screen):
        elements = self.elements()
        for problem in layout_problems(elements):
            self.note("poor", screen, problem)
        try:
            issues = self.auditor.audit(verbose=True)["issues"]
        except SystemExit:
            self.note("note", screen, "The accessibility audit could not read the screen.")
            return
        for issue in issues:
            if issue["severity"] == "critical":
                self.note("poor", screen, f"{issue['issue']} ({issue['element']['type']})")

    def note(self, severity, screen, what):
        finding = Finding(severity, self.kind, self.look, screen, what)
        if finding not in self.findings:
            self.findings.append(finding)
            print(f"  [{severity}] {self.kind}, {self.look}, {screen}: {what}", flush=True)

    def log(self, minutes=10):
        """What the app wrote to the system log, newest last."""
        return simctl("spawn", self.udid, "log", "show", "--last", f"{minutes}m", "--style", "compact", "--predicate",
                      f'subsystem == "com.facebook.react.log" OR (process == "{self.executable()}" AND messageType >= 16)',
                      check=False)

    def executable(self):
        container = simctl("get_app_container", self.udid, self.bundle, "app").strip()
        return subprocess.run(["defaults", "read", f"{container}/Info", "CFBundleExecutable"], check=True,
                              capture_output=True, text=True).stdout.strip()

    def finish(self):
        (self.output / "result.json").write_text(json.dumps(
            {"findings": [asdict(each) for each in self.findings], "shots": self.shots}, indent=1))
        simctl("shutdown", self.udid, check=False)
        simctl("delete", self.udid, check=False)


def layout_problems(elements):
    """Controls that are too small for a finger, or that reach outside the screen."""
    if not elements:
        return ["The screen is empty."]
    screen = elements[0].frame
    problems = []
    # The keyboard is Apple's, and starts a row above its letters.
    keyboard = next((each.frame["y"] - 60 for each in elements if (each.label or "").lower() == "q"), float("inf"))
    for element in elements[1:]:
        frame = element.frame
        if frame.get("y", 0) >= keyboard:
            continue
        if element.type not in CONTROLS or not frame.get("width") or not frame.get("height"):
            continue
        name = element.label or element.value or element.identifier or "unnamed"
        if frame["x"] < -1 or frame["x"] + frame["width"] > screen["width"] + 1:
            problems.append(f"{element.type} \"{name}\" reaches outside the screen's side.")
        # Below the fold is fine: it scrolls. Half a point is rounding.
        if min(frame["width"], frame["height"]) < SMALLEST_TARGET - 0.5:
            problems.append(f"{element.type} \"{name}\" is {frame['width']:.0f} by {frame['height']:.0f} points; "
                            f"a finger needs {SMALLEST_TARGET}.")
    return problems
