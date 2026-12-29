"""One Android emulator (or a phone on a cable): starts the app, taps, types, waits for words, takes pictures. Only adb and
what is in Android itself."""

import re
import subprocess
import time
import xml.etree.ElementTree
from pathlib import Path

AUTHORITIES = "/apex/com.android.conscrypt/cacerts"  # Where Android has them from 14 on.
APP = "com.frcbom.galaxiafms"


class Problem(Exception):
    pass


class Element:
    def __init__(self, node):
        self.identifier = node.get("resource-id", "").removeprefix(f"{APP}:id/")
        self.text = node.get("text") or node.get("content-desc") or ""
        self.left, self.top, self.right, self.bottom = map(int, re.findall(r"-?\d+", node.get("bounds")))
        self.enabled = node.get("enabled") == "true"
        self.kind = node.get("class", "")

    @property
    def middle(self):
        return (self.left + self.right) // 2, (self.top + self.bottom) // 2

    @property
    def shown(self):
        return self.right > self.left and self.bottom > self.top


class Phone:
    # slow is how many times slower than on a computer with hardware help for emulators.
    def __init__(self, output, slow=1.0, serial=None):
        self.output, self.slow, self.serial = Path(output), slow, serial
        self.output.mkdir(parents=True, exist_ok=True)
        self.pictures = 0
        size = re.findall(r"(\d+)x(\d+)", self.shell("wm size"))[-1]
        self.width, self.height = map(int, size)
        self.density = int(re.findall(r"\d+", self.shell("wm density"))[-1]) / 160

    def adb(self, *arguments, text=True, timeout=60):
        command = ["adb", *(["-s", self.serial] if self.serial else []), *arguments]
        done = subprocess.run(command, capture_output=True, timeout=timeout * self.slow)
        if done.returncode:
            raise Problem(f"{' '.join(arguments[:4])}: {(done.stderr or done.stdout).decode(errors='replace').strip()[-300:]}")
        return done.stdout.decode(errors="replace") if text else done.stdout

    def shell(self, command, **options):
        return self.adb("shell", command, **options)

    def launch(self, link=None):
        self.shell(f"am force-stop {APP}")
        self.open(link) if link else self.shell(f"am start -W -n {APP}/.MainActivity")

    def open(self, link):
        if "'" in link:
            raise Problem("A link with a quote would end the command.")
        self.shell(f"am start -W -a android.intent.action.VIEW -d '{link}' {APP}")

    def running(self):
        return bool(self.shell(f"pidof {APP} || true").strip())

    def elements(self):
        """What is on the screen. A screen that moves, as a clock does, cannot always be read, so it is tried again."""
        for _ in range(6):
            said = self.shell("uiautomator dump /data/local/tmp/screen.xml 2>&1 || true")
            if "dumped" in said:
                try:
                    root = xml.etree.ElementTree.fromstring(self.shell("cat /data/local/tmp/screen.xml"))
                    return [each for each in map(Element, root.iter("node")) if each.shown]
                except xml.etree.ElementTree.ParseError:
                    pass
            time.sleep(0.5)
        raise Problem("The screen could not be read.")

    def find(self, wanted, elements=None):
        """By testID, or by words that are on the screen when it starts with a quote: "'Practice field"."""
        for each in elements if elements is not None else self.elements():
            if each.identifier == wanted or wanted[0] == "'" and wanted[1:].lower() in each.text.lower():
                return each
        return None

    def wait(self, *wanted, seconds=15):
        """Returns which of these came first."""
        end = time.monotonic() + seconds * self.slow
        while True:
            elements = self.elements()
            for each in wanted:
                if self.find(each, elements):
                    return each
            self.answer_android(elements)
            if time.monotonic() > end:
                self.shot("went wrong")
                seen = [each.identifier or each.text for each in elements if each.identifier or each.text]
                raise Problem(f"Waited {seconds} s for {' or '.join(wanted)}. There is: {', '.join(seen)[:900]}")

    def answer_android(self, elements):
        """Emulators that were just started say of their own programs that they do not respond."""
        dialog = self.find("android:id/aerr_wait", elements)
        if dialog:
            self.tap(dialog.middle)

    def reach(self, wanted, seconds=15):
        """The element, scrolled to where a finger gets at it: over the stop bar and under the title."""
        end = time.monotonic() + seconds * self.slow
        while True:
            elements = self.elements()
            found = self.find(wanted, elements)
            bar = self.find("stop.bar", elements)
            fixed = wanted.startswith(("tab.", "stop.", "dialog"))
            floor = bar.top if bar and not fixed else self.height
            if not fixed:
                floor = min(floor, self.keyboard_top())
            if found and (fixed or found.middle[1] < floor - 8):
                return found
            if time.monotonic() > end:
                self.shot("went wrong")
                raise Problem(f"{wanted} cannot be reached.")
            self.answer_android(elements)
            if self.find("screen.fields", elements) is None or found:
                x = self.width // 2
                self.shell(f"input swipe {x} {self.height * 6 // 10} {x} {self.height * 3 // 10} 400")
                time.sleep(0.6)

    def tap(self, place):
        self.shell(f"input tap {place[0]} {place[1]}")

    def touch(self, wanted, seconds=15):
        self.tap(self.reach(wanted, seconds).middle)

    def hold(self, wanted, seconds=1.6):
        x, y = self.reach(wanted).middle
        self.shell(f"input swipe {x} {y} {x} {y} {int(seconds * 1000)}")

    def write(self, text, wanted):
        self.touch(wanted)
        time.sleep(0.5)
        field = self.reach(wanted)
        self.shell("input keyevent KEYCODE_MOVE_END")
        if field.text:
            self.shell("input keyevent " + " ".join(["KEYCODE_DEL"] * (len(field.text) + 2)))
        self.shell(f"input text '{text.replace(' ', '%s')}'")

    def hide_keyboard(self):
        if self.keyboard():
            self.back()
            time.sleep(0.5)

    def keyboard(self):
        return "mInputShown=true" in self.shell("dumpsys input_method")

    def keyboard_top(self):
        """The bottom of the screen when there is no keyboard."""
        for frame, seen, visible in re.findall(
                r"type=ime frame=\[\d+,(\d+)\]\S*(?: visibleFrame=\[\d+,(\d+)\]\S*)? visible=(\w+)",
                self.shell("dumpsys window")):
            if visible == "true":
                return int(seen or frame)
        return self.height

    def become_root(self):
        """Only an emulator without Google's shop lets adb do this."""
        if self.shell("id -un").strip() != "root":
            self.adb("root")
            self.adb("wait-for-device")

    def keep_from(self, port):
        """Nothing on the phone reaches this port of any computer until Android starts again."""
        self.become_root()
        for program in ("iptables", "ip6tables"):
            self.shell(f"{program} -I OUTPUT -p tcp --dport {port} -j REJECT")
            if f"dpt:{port}" not in self.shell(f"{program} -nL OUTPUT"):
                raise Problem(f"Android could not be kept from port {port}.")

    def trust(self, authority, name):
        """Android itself trusts this authority from now on, as if it had come with the phone. Until it starts again."""
        self.become_root()
        self.adb("push", str(authority), f"/data/local/tmp/{name}")
        said = self.shell(f"""set -e
            from=/system/etc/security/cacerts; [ -d {AUTHORITIES} ] && from={AUTHORITIES}
            all=/data/local/tmp/authorities; rm -rf $all; mkdir $all; cp $from/* $all/; mv /data/local/tmp/{name} $all/
            chmod 755 $all; chmod 644 $all/*; chcon -R u:object_r:system_security_cacerts_file:s0 $all
            for each in 1 $(pidof zygote64 zygote); do nsenter --mount=/proc/$each/ns/mnt -- mount --bind $all $from; done
            echo trusted""")
        if "trusted" not in said:
            raise Problem(f"Android could not be made to trust the test's authority: {said}")

    def back(self):
        self.shell("input keyevent KEYCODE_BACK")

    def shot(self, name):
        self.pictures += 1
        path = self.output / f"{self.pictures:02} {name}.png"
        path.write_bytes(self.adb("exec-out", "screencap", "-p", text=False))
        return path

    def dark(self, on):
        self.shell(f"cmd uimode night {'yes' if on else 'no'}")
