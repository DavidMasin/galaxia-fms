"""An iPhone simulator that a test drives, through the scripts of conorluddy/ios-simulator-skill (IOS_SIMULATOR_SKILL)."""

import json
import os
import plistlib
import re
import signal
import subprocess
import sys
import time
from contextlib import contextmanager
from dataclasses import asdict, dataclass
from pathlib import Path

SKILL = Path(os.environ.get("IOS_SIMULATOR_SKILL", "ios-simulator-skill"))
SCRIPTS = SKILL / "ios-simulator-skill/skills/ios-simulator-skill/scripts"
sys.path.insert(0, str(SCRIPTS))

CONTROLS = {"Button", "Link", "Cell", "Switch", "CheckBox", "Tab", "TextField", "SecureTextField", "SearchField"}
BACKSPACE = 42  # The key's number in the USB standard, which idb takes.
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
        self.stalled = 0.0  # Seconds spent on looks at the screen that failed.
        self.reads = {"plain": [], "deep": []}  # How long each look at the screen took.
        self.deep = False  # Whether to look inside the app first. React Native's containers are only there.
        self.udid = create(f"Galaxia {kind}", kind, runtime)
        self.script("simctl_boot.py", "--wait-ready")
        self.offer_no_passwords()
        self.script("status_bar.py", "--preset", "clean")
        self.navigator = Navigator(self.udid)
        self.navigator.get_accessibility_tree = self.tree
        self.auditor = AccessibilityAuditor(self.udid)
        self.auditor.get_accessibility_tree = lambda: self.navigator._tree_cache  # The one that was just read.

    def script(self, name, *arguments):
        """Runs one of the skill's scripts."""
        result = subprocess.run([sys.executable, SCRIPTS / name, *map(str, arguments), "--udid", self.udid],
                                capture_output=True, text=True, timeout=600)
        if result.returncode:
            raise Problem(f"{name} {' '.join(map(str, arguments))}: {(result.stdout + result.stderr).strip()[-600:]}")
        return result.stdout.strip()

    def offer_no_passwords(self):
        """Forbids iOS to fill in passwords, as a school's or company's settings can. Its offer of a strong password lies
        over the page then no more, and its close button cannot be pressed from here."""
        details = json.loads(simctl("list", "devices", "-j"))["devices"]
        data = next(each["dataPath"] for kind in details.values() for each in kind if each["udid"] == self.udid)
        folder = Path(data) / ("Containers/Shared/SystemGroup/systemgroup.com.apple.configurationprofiles/Library/"
                               "ConfigurationProfiles")
        simctl("shutdown", self.udid)
        for name in ("UserSettings", "EffectiveUserSettings", "PublicInfo/PublicEffectiveUserSettings"):
            path = folder / f"{name}.plist"
            settings = plistlib.loads(path.read_bytes()) if path.exists() else {}
            settings.setdefault("restrictedBool", {})["allowPasswordAutoFill"] = {"value": False}
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(plistlib.dumps(settings, fmt=plistlib.FMT_BINARY))
        self.script("simctl_boot.py", "--wait-ready")

    # The app.

    def install(self, app):
        simctl("install", self.udid, app)

    def wait_until_ready(self, minutes=8):
        """A simulator that was just made is busy with itself for minutes. It is ready once it is quick five times running."""
        self.launch()
        start = time.monotonic()
        quick = 0
        while quick < 5 and time.monotonic() - start < minutes * 60:
            before = time.monotonic()
            try:
                self.elements()
                quick = quick + 1 if time.monotonic() - before < 3 else 0
            except Problem:
                quick = 0
            time.sleep(1)
        print(f"The simulator {'was ready' if quick == 5 else 'was still slow'} after {time.monotonic() - start:.0f} s.",
              flush=True)

    def launch(self, *arguments, **environment):
        simctl("terminate", self.udid, self.bundle, check=False)
        simctl("launch", self.udid, self.bundle, *arguments,
               env={**os.environ, **{f"SIMCTL_CHILD_{name}": value for name, value in environment.items()}})

    def open(self, address):
        """Opens a link, as from the camera or a message, and says yes when iOS asks whether the app may."""
        simctl("openurl", self.udid, address)
        time.sleep(2)
        self.elements(deep=False)  # The question is not the app's, so it is only seen from outside.
        yes = next((each for each in self.navigator.list_elements()
                    if each.type == "Button" and each.label == "Open"), None)
        if yes:
            self.idb("tap", *yes.center)
            time.sleep(1.5)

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

    def elements(self, deep=None):
        """Everything on the screen, as VoiceOver finds it. Deep also finds what is inside the app's tab bar.

        The deep read looks from inside the app. It is the way out too when the plain one finds an empty screen, which
        happens after the app is started again (facebook/idb#964).
        """
        from navigator import is_stuck_tree

        deep = self.deep if deep is None else deep
        # A simulator that was just made is so busy that one look can take half a minute. An app that hangs looks the same,
        # so this ends too.
        end = time.monotonic() + 90
        attempt = 0
        while attempt < 4 or time.monotonic() < end:
            tree = self.read_screen(deep != (attempt % 2 == 1))
            if tree and not is_stuck_tree(tree):
                self.navigator._tree_cache = tree
                return self.navigator.list_elements()
            attempt += 1
            time.sleep(0.5)
        raise Problem("The screen could not be read.")

    def tree(self, force_refresh=False):
        """For the skill, which ends the whole test when the simulator stands still during a single look."""
        if force_refresh or self.navigator._tree_cache is None:
            self.elements()
        return self.navigator._tree_cache

    def read_screen(self, deep):
        """The same look as the skill's, with a limit: idb can wait for ever for an app that is busy."""
        command = ["idb", "ui", "describe-all", "--json", "--nested", "--udid", self.udid]
        start = time.monotonic()
        try:
            text = subprocess.run(command + (["--api", "axbridge"] if deep else []), check=True, capture_output=True,
                                  text=True, timeout=30).stdout
            tree = json.loads(text)
            return tree[0] if isinstance(tree, list) and tree else tree
        except (subprocess.SubprocessError, json.JSONDecodeError) as problem:
            print(f"  could not look at the screen {'from inside ' if deep else ''}({type(problem).__name__}: "
                  f"{str(getattr(problem, 'stderr', '') or problem).strip()[-160:]})", flush=True)
            self.stalled += time.monotonic() - start
            return {}
        finally:
            self.reads["deep" if deep else "plain"].append(time.monotonic() - start)

    def words(self):
        return [part for element in self.elements() for part in (element.label, element.value) if part]

    def find(self, text=None, seconds=10, **how):
        deadline = time.monotonic() + seconds - self.stalled  # Time in which the simulator stalls does not count.
        deep, looks = self.deep, 0
        while True:
            started = time.monotonic()  # A look can take many seconds. The last one has to begin after the time is up.
            self.elements(deep)
            element = self.navigator.find_element(text, **how)
            if element:
                return element
            looks += 1
            if looks > 1 and started > deadline + self.stalled:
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

    @staticmethod
    def sleep(seconds):
        time.sleep(seconds)

    # Fingers.

    def tap(self, text=None, seconds=10, **how):
        element = self.find(text, seconds, **how)
        if not self.navigator.tap(element):
            raise Problem(f"Could not tap {element.description}: {self.navigator.last_error}")
        time.sleep(0.7)  # For the animation to the next screen.

    def by_id(self, identifier):
        """The element with this testID in the last look at the screen, if it is there."""
        return next((each for each in self.navigator.list_elements() if each.identifier == identifier), None)

    def wait(self, *identifiers, seconds=10):
        """Waits for one of these testIDs, and says which one came."""
        deadline = time.monotonic() + seconds - self.stalled
        looks = 0
        while True:
            started = time.monotonic()
            self.elements(self.deep if looks % 3 < 2 else not self.deep)
            for identifier in identifiers:
                if self.by_id(identifier):
                    return identifier
            looks += 1
            if looks > 2 and started > deadline + self.stalled:
                raise Problem(f"Waited {seconds} s for {' or '.join(identifiers)}. "
                              f"The screen says: {' | '.join(self.words())[:400]}")

    def view(self):
        """The top and bottom of what a finger can reach on this screen, in points."""
        elements = self.navigator.list_elements()
        height = elements[0].frame["height"]
        top, bottom = 100, height - 8
        for each in elements:
            # On an iPad the tabs are at the side.
            if each.identifier in ("stop.bar", "tab.field") and each.frame["y"] > height / 2:
                bottom = min(bottom, each.frame["y"])
            # On a phone with a Dynamic Island the title bar ends lower, and it takes the touch of what is under it.
            if each.identifier == "BackButton" and each.frame["y"] < height / 4:
                top = max(top, each.frame["y"] + each.frame["height"] + 12)
        return top, min(bottom, keyboard_top(elements))

    def reach(self, identifier, seconds=10):
        """Scrolls until a finger can touch the element with this testID."""
        self.wait(identifier, seconds=seconds)
        for _ in range(30):  # With the largest text on the smallest phone, twelve swipes did not reach the end of Match.
            element = self.by_id(identifier)
            if element is None:
                raise Problem(f"{identifier} went away while scrolling to it.")
            top, bottom = self.view()
            middle = element.center[1]
            if element.identifier.startswith(("tab.", "stop.", "BackButton")) or top <= middle <= bottom - 4:
                return element
            width = self.navigator.list_elements()[0].frame["width"]
            step = max(-0.7, min(0.7, (middle - (top + bottom) / 2) / (bottom - top))) * (bottom - top)
            x, start = round(width * 0.6), round((top + bottom) / 2 + step / 2)
            self.idb("swipe", *self.glass(x, start), *self.glass(x, round(start - step)), "--duration", "0.3")
            before, after = middle, self.when_still(identifier)
            if after and abs(after.center[1] - before) < 2:
                if 60 <= middle < top:
                    return after  # At the top of its screen, just under the title.
                raise Problem(f"{identifier} is at {middle} points and cannot be scrolled into reach (view ends at "
                              f"{bottom:.0f}).")
        raise Problem(f"{identifier} could not be scrolled into reach.")

    def when_still(self, identifier):
        """The element once the page has stopped gliding. iOS takes a touch before that for a wish to stop the page."""
        places = []
        for _ in range(8):
            time.sleep(0.4)
            self.elements()
            element = self.by_id(identifier)
            places.append(element and element.center[1])
            if len(places) > 1 and places[-1] == places[-2]:
                break
        return element

    def touch(self, identifier, seconds=10):
        """A finger on the element with this testID. What lies over it gets the touch, as on a real phone."""
        self.idb("tap", *self.glass(*self.reach(identifier, seconds).center))
        time.sleep(0.6)

    def hold(self, identifier, seconds=1.6):
        self.idb("tap", *self.glass(*self.reach(identifier).center), "--duration", seconds)

    def glass(self, x, y):
        """Where a point of the app is on the glass. idb always counts from the top of the upright phone."""
        size = self.navigator.list_elements()[0].frame
        return (y, round(size["width"] - x)) if size["width"] > size["height"] else (x, y)

    def write(self, value, identifier):
        self.touch(identifier)
        self.idb("text", value)
        if self.holds(identifier, value):
            return
        # A busy simulator loses keys, above all while the keyboard comes up.
        for _ in range(3):
            print(f"  {identifier} did not get all of its text, so it is typed again", flush=True)
            self.touch(identifier)
            self.idb("key-sequence", *[BACKSPACE] * (len(value) + 2))
            for letter in value:
                self.idb("text", letter)
            if self.holds(identifier, value):
                return
        raise Problem(f"{identifier} does not take what is typed. It holds {self.by_id(identifier).value!r}.")

    def holds(self, identifier, value):
        """Whether this field shows the value. Of a password only the length can be seen."""
        for _ in range(4):
            time.sleep(0.5)
            self.elements()
            field = self.by_id(identifier)
            shown = (field and field.value) or ""
            if shown == value or field and field.type == "SecureTextField" and len(shown) == len(value):
                return True
        return False

    def idb(self, *arguments):
        from common import run_idb

        ok, error = run_idb(["idb", "ui", *map(str, arguments), "--udid", self.udid])
        if not ok:
            raise Problem(f"idb {' '.join(map(str, arguments))}: {error}")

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
        size = self.navigator.list_elements()[0].frame
        if size["width"] > size["height"]:  # The picture is of the glass, whose top is now at the side.
            subprocess.run(["sips", "--rotate", "90", path], check=True, capture_output=True)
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

    def certificate_service_log(self, minutes=30):
        """What iOS's own judge of certificates did. It is still starting on a new phone, which HTTPS may wait for."""
        return simctl("spawn", self.udid, "log", "show", "--last", f"{minutes}m", "--style", "compact", "--predicate",
                      'process == "trustd"', check=False)

    @contextmanager
    def certificate_service_paused(self):
        """Stops iOS's judge of certificates (trustd) for a while, so that whoever asks it waits."""
        listed = simctl("spawn", self.udid, "launchctl", "list")
        found = re.search(r"^(\d+)\s+\S+\s+com\.apple\.trustd$", listed, re.MULTILINE)
        if not found:
            raise Problem("The simulator has no running certificate service to pause: "
                          f"{[line for line in listed.splitlines() if 'trust' in line]}")
        pid = int(found.group(1))
        os.kill(pid, signal.SIGSTOP)
        try:
            print(f"  the certificate service ({pid}) is paused", flush=True)
            yield
            state = subprocess.run(["ps", "-o", "state=", "-p", str(pid)], capture_output=True, text=True).stdout.strip()
            if not state.startswith("T"):
                raise Problem(f"The certificate service did not stay paused ({state or 'gone'}), so this proves nothing.")
        finally:
            try:
                os.kill(pid, signal.SIGCONT)
            except ProcessLookupError:
                pass

    def crashes(self):
        """The reports of the app closing by itself, which the Mac writes for its simulators. Copied to the output."""
        name = self.executable()
        reports = sorted((Path.home() / "Library/Logs/DiagnosticReports").glob(f"{name}*.ips"))
        for report in reports:
            (self.output / report.name).write_bytes(report.read_bytes())
        return [report.name for report in reports]

    def executable(self):
        container = simctl("get_app_container", self.udid, self.bundle, "app").strip()
        return subprocess.run(["defaults", "read", f"{container}/Info", "CFBundleExecutable"], check=True,
                              capture_output=True, text=True).stdout.strip()

    def save(self):
        """What was found so far. Called after each part, as a run can be cut short."""
        (self.output / "result.json").write_text(json.dumps(
            {"findings": [asdict(each) for each in self.findings], "shots": self.shots}, indent=1))

    def finish(self):
        for kind, times in self.reads.items():
            if times:
                print(f"{len(times)} {kind} looks at the screen, {sum(times) / len(times):.1f} s each", flush=True)
        self.save()
        simctl("shutdown", self.udid, check=False)
        simctl("delete", self.udid, check=False)


def keyboard_top(elements):
    """Where the keyboard begins, or infinity without one."""
    keys = [each.frame["y"] for each in elements if each.type in ("Button", "Key", "KeyboardKey")
            and (each.label or "").lower() in ("q", "1")]
    return min(keys) - 60 if keys else float("inf")


def layout_problems(elements):
    """Controls that are too small for a finger, or that reach outside the screen."""
    if not elements:
        return ["The screen is empty."]
    screen = elements[0].frame
    problems = []
    # The keyboard is Apple's, and starts a row above its letters.
    keyboard = keyboard_top(elements)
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
