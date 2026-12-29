"""python3 phone_test.py: the test's own finger and eyes, tried on a pretended simulator that fails in the ways the real ones
did. It needs no Mac. What a real one does is only seen on one."""

import json
import sys
import tempfile
import time
import types
import unittest
from pathlib import Path
from unittest import mock

import phone as phones
import pick
import report
import run
from phone import Phone, Problem, ToolProblem


class Element(types.SimpleNamespace):
    @property
    def center(self):
        return int(self.frame["x"] + self.frame["width"] / 2), int(self.frame["y"] + self.frame["height"] / 2)


def element(kind, identifier, y, value="", label=None, height=44, x=20, width=300):
    return Element(type=kind, identifier=identifier, label=label or identifier, value=value, description=identifier,
                   frame={"x": x, "y": y, "width": width, "height": height})


class Simulator(Phone):
    """A phone with one page: a field to type in and a button far below. Its faults are set from outside."""

    def __init__(self, folder, size=(375, 667)):
        self.kind, self.look, self.udid, self.output = "Pretended", "light", "0", Path(folder)
        self.findings, self.shots, self.parts, self.planned, self.retries = [], [], [], [], []
        self.steps, self.part, self.deep, self.stalled = phones.deque(maxlen=12), "", True, 0.0
        self.reads = {"plain": [], "deep": []}
        self.size, self.scrolled, self.length = size, 0, 1200
        self.text, self.pressed, self.running = "", [], True
        self.lost_swipes = self.failed_looks = self.lost_keys = self.gliding = 0
        self.who_fails, self.offer, self.stuck_page, self.failing_idb = phones.SIMULATOR, False, False, 0
        self.kind_of_field = "TextField"
        self.hidden_keyboard = False
        self.slow_keys, self.on_the_way = False, ""
        self.navigator = types.SimpleNamespace(_tree_cache=None, list_elements=self.on_screen)

    def on_screen(self):
        width, height = self.size
        glide = 15 * self.gliding
        shown = [element("Application", None, 0, height=height, x=0, width=width),
                 element(self.kind_of_field, "a.field", 150 - self.scrolled, self.text),
                 element("Button", "a.button", 900 - self.scrolled + glide),
                 element("Button", "a.first", 210 - self.scrolled + glide)]
        if self.hidden_keyboard:
            shown.append(element("Key", None, height + 7, label="q"))
        return shown

    def read_screen(self, deep):
        self.gliding = max(0, self.gliding - 1)
        self.text, self.on_the_way = self.text + self.on_the_way[:1], self.on_the_way[1:]
        if self.failed_looks:
            self.failed_looks -= 1
            return {}, self.who_fails
        return {"frame": {"width": 1, "height": 1}, "children": [1]}, phones.SIMULATOR

    def stop_reader(self):
        self.steps.append("idb was ended")

    def is_running(self):
        return self.running

    def idb(self, *arguments):
        if self.failing_idb:
            self.failing_idb -= 1
            raise ToolProblem("idb did not work")
        what, *rest = arguments
        if what == "swipe":
            if self.offer:
                self.offer = False
            elif self.lost_swipes:
                self.lost_swipes -= 1
            elif not self.stuck_page:
                self.scrolled = max(0, min(self.length - self.size[1], self.scrolled + rest[1] - rest[3]))
        elif what == "tap":
            hit = next((each.identifier for each in self.on_screen()[1:] if each.identifier and not self.gliding
                        and abs(each.center[1] - rest[1]) < 22), None)
            self.pressed.append(hit)
        elif what == "text":
            if self.slow_keys:
                self.on_the_way += rest[0]
                return
            kept = rest[0][:1] if self.offer else rest[0][1:] if self.lost_keys else rest[0]
            self.lost_keys = max(0, self.lost_keys - 1)
            self.text += kept
        elif what == "key-sequence":
            self.text = self.text[:-len(rest)]


class Clock:
    """Time that passes only while somebody sleeps."""

    def __init__(self):
        self.now = 0.0

    def monotonic(self):
        self.now += 0.01
        return self.now

    def sleep(self, seconds):
        self.now += seconds

    strftime = staticmethod(time.strftime)


class PhoneTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)
        clock = Clock()
        navigator = types.SimpleNamespace(is_stuck_tree=lambda tree: False)
        for patch in (mock.patch.object(phones, "time", clock), mock.patch.object(run, "time", clock),
                      mock.patch.dict(sys.modules, navigator=navigator), mock.patch("builtins.print"),
                      mock.patch.object(phones, "simctl", lambda *arguments, **_: Path(arguments[-1]).write_bytes(b""))):
            patch.start()
            self.addCleanup(patch.stop)
        self.phone = Simulator(self.folder)

    def test_scrolls_and_touches(self):
        self.phone.touch("a.button")
        self.assertEqual(self.phone.pressed, ["a.button"])
        self.assertEqual(self.phone.retries, [])

    def test_a_lost_swipe_is_done_again_and_counted(self):
        self.phone.lost_swipes = 2
        self.phone.touch("a.button")
        self.assertEqual(self.phone.pressed, ["a.button"])
        self.assertEqual(len(self.phone.retries), 1)

    def test_a_page_that_does_not_scroll_is_the_apps_fault(self):
        self.phone.stuck_page = True
        with self.assertRaisesRegex(Problem, "cannot be scrolled"):
            self.phone.touch("a.button")
        self.assertEqual(self.phone.retries, [])

    def test_waits_until_the_page_is_still(self):
        self.phone.elements()
        self.phone.gliding = 3
        self.phone.touch("a.first")
        self.assertEqual(self.phone.pressed, ["a.first"])

    def test_a_row_under_the_title_of_a_tall_phone_is_scrolled_down_first(self):
        self.phone = Simulator(self.folder, size=(440, 956))
        self.phone.scrolled = 122  # The row's middle is at 110, where the title bar takes the touch.
        self.phone.touch("a.first")
        self.assertLess(self.phone.scrolled, 122)
        self.assertEqual(self.phone.pressed, ["a.first"])

    def test_a_hidden_keyboard_hides_nothing(self):
        self.phone.hidden_keyboard = True
        self.phone.elements()
        self.assertEqual(self.phone.view()[1], 659)

    def test_a_short_stall_of_the_simulator_is_waited_for(self):
        self.phone.failed_looks = 20
        self.phone.elements()
        self.assertEqual(len(self.phone.retries), 1)
        self.assertIn("idb was ended", self.phone.steps)

    def test_a_simulator_that_never_answers_is_no_fault_of_the_app(self):
        self.phone.failed_looks = 10 ** 6
        with self.assertRaises(ToolProblem):
            self.phone.elements()

    def test_an_app_that_hangs_is(self):
        self.phone.failed_looks, self.phone.who_fails = 10 ** 6, phones.APP
        with self.assertRaisesRegex(Problem, "app did not answer"):
            self.phone.elements()

    def test_lost_letters_are_typed_again(self):
        self.phone.lost_keys = 1
        self.phone.write("5987", "a.field")
        self.assertEqual(self.phone.text, "5987")
        self.assertEqual(len(self.phone.retries), 1)

    def test_letters_that_come_slowly_are_waited_for(self):
        self.phone.slow_keys = True
        self.phone.write("Practice field", "a.field")
        self.assertEqual(self.phone.text, "Practice field")
        self.assertEqual(self.phone.retries, [])

    def test_what_a_field_held_goes_first(self):
        self.phone.text = "1577"
        self.phone.write("1690", "a.field")
        self.assertEqual(self.phone.text, "1690")
        self.assertEqual(self.phone.retries, [])

    def test_the_offer_of_a_password_is_pulled_away(self):
        self.phone.offer, self.phone.kind_of_field = True, "SecureTextField"
        self.phone.write("a-password", "a.field")
        self.assertEqual(self.phone.text, "a-password")

    # A part of the test.

    def part(self, *ends):
        """Runs a part that ends in these ways, one after the other, and returns how often it began."""
        waiting = list(ends)

        def a_part(phone, simulated):
            end = waiting.pop(0)
            if end:
                raise end

        simulated = types.SimpleNamespace(well=lambda: None)
        with mock.patch.object(Phone, "recover", lambda phone: None), mock.patch("traceback.print_exc"):
            run.run_part(a_part, self.phone, simulated)
        return len(ends) - len(waiting)

    def test_what_the_app_does_wrong_counts_the_first_time(self):
        self.assertEqual(self.part(Problem("wrong"), None), 1)
        self.assertEqual(self.phone.parts[0]["ended"], "broken")
        self.assertEqual(self.phone.findings[0].kind, "app")
        self.assertTrue((self.folder / self.phone.findings[0].picture).exists())

    def test_a_failure_of_the_tool_begins_the_part_again_once(self):
        self.assertEqual(self.part(ToolProblem("stall"), None), 2)
        self.assertEqual(self.phone.parts[0]["ended"], "passed")
        self.assertEqual(len(self.phone.retries), 1)

    def test_twice_is_red_and_said_to_be_untested(self):
        self.assertEqual(self.part(ToolProblem("stall"), ToolProblem("stall")), 2)
        self.assertEqual(self.phone.parts[0]["ended"], "broken")
        self.assertEqual(self.phone.findings[0].kind, "tool")

    def test_the_app_can_fail_the_second_try(self):
        self.part(ToolProblem("stall"), Problem("wrong"))
        self.assertEqual(self.phone.findings[0].kind, "app")

    def test_a_mistake_in_the_test_is_red(self):
        self.assertEqual(self.part(KeyError("x"), None), 1)
        self.assertEqual(self.phone.findings[0].kind, "test")

    def test_an_app_that_closed_is_red(self):
        self.phone.running = False
        self.assertEqual(self.part(None, None), 1)
        self.assertEqual(self.phone.parts[0]["ended"], "broken")

    # The report.

    def results(self):
        self.phone.planned = [{"name": "a_part", "look": "light"}]
        self.phone.save()
        return report.collect(self.folder)

    def test_green_only_when_everything_ran(self):
        self.assertEqual(report.verdict(self.results(), ["Pretended"]), "RED")
        self.part(None)
        results = self.results()
        self.assertEqual(report.verdict(results, ["Pretended"]), "GREEN")
        self.assertEqual(report.verdict(results, ["Pretended", "iPad"]), "RED")
        self.assertIn("iPad: no result", report.report(results, ["Pretended", "iPad"]))
        self.assertEqual(report.verdict({}, []), "RED")

    def test_says_who_failed_and_what_came_before(self):
        self.phone.touch("a.first")
        self.phone.note("broken", "A <screen>", "It is wrong.")
        text = report.report(self.results())
        self.assertIn("The app: It is wrong.", text)
        self.assertIn("touched a.first", text)
        for each in self.phone.findings:
            (self.folder / each.picture).unlink()  # An empty file is no picture.
        self.assertIn("A &lt;screen&gt;", report.page(self.results()))


class PickTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        import galaxia_scenario
        cls.scenario = galaxia_scenario
        cls.all = [part.__name__ for part in galaxia_scenario.SCENARIOS]

    def pick(self, *changed):
        return pick.pick(changed, self.scenario.SCENARIOS, self.scenario.SCREENS)[0]

    def test_what_is_around_every_screen_needs_every_part(self):
        for path in ("src/app/_layout.tsx", "src/app/(tabs)/_layout.tsx", "src/components/tab-bar.tsx",
                     "src/components/stop.tsx", "src/api/client.ts", "src/store/live.ts", "src/strings.ts",
                     "src/theme/index.ts", "modules/field-link/index.ts", "modules/field-link/ios/New.swift",
                     "package-lock.json", "app.json", "plugins/x.js", "e2e/phone.py", "e2e/galaxia_scenario.py"):
            self.assertEqual(self.pick(path), self.all, path)

    def test_one_screen_needs_its_own_parts(self):
        self.assertEqual(self.pick("src/app/(tabs)/more/programming/values.tsx"), ["first_run", "stop_match", "programming"])

    def test_a_scenario_needs_itself(self):
        self.assertEqual(self.pick("e2e/practice_scenarios.py"), ["first_run", "stop_match", "driver_practice"])

    def test_nothing_in_the_app(self):
        self.assertEqual(self.pick("src/lib/stop.test.ts", "e2e/README.md", "e2e-ids.md"), [])

    def test_every_name_is_right(self):
        for part, screens in self.scenario.SCREENS.items():
            self.assertIn(part, self.all)
            for screen in screens:
                self.assertTrue(pick.screen_files(screen), f"{part}: there is no screen {screen}")
        self.assertLessEqual(set(self.scenario.ONCE), set(self.all))

    def test_the_wrong_passwords_come_last(self):
        self.assertEqual(self.all[-1], "wrong_passwords")


if __name__ == "__main__":
    unittest.main()
