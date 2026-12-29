"""python3 field_test.py <folder with galaxia-fms and galaxia-field>: the simulated field works and its link can fail."""

import json
import shutil
import ssl
import subprocess
import sys
import threading
import time
import unittest
import urllib.error
import urllib.request

import field


class FieldTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.field = field.Field(PROGRAMS)
        cls.addClassCleanup(cls.field.stop)
        cls.field.start()

    def tearDown(self):
        self.field.well()

    def ask(self, timeout=2):
        with urllib.request.urlopen(self.field.address + "/api/matches/qualification", timeout=timeout) as answer:
            return json.load(answer)

    def test_has_a_schedule(self):
        matches = self.ask()
        self.assertEqual(len(matches), 10)

    def test_down_refuses_and_comes_back(self):
        self.field.link(field.DOWN)
        with self.assertRaises(OSError):
            self.ask()
        self.field.link(field.UP)
        self.assertEqual(len(self.ask()), 10)

    def test_a_moved_field_answers_only_elsewhere(self):
        self.field.fms.moved = True
        try:
            with self.assertRaises(OSError):
                self.ask()
            elsewhere = f"http://127.0.0.2:{self.field.fms.port}/api/v1/field"
            if sys.platform == "linux":  # Where the whole of 127 is this computer.
                with urllib.request.urlopen(elsewhere, timeout=2) as answer:
                    self.assertEqual(answer.status, 200)
        finally:
            self.field.fms.moved = False
        self.assertEqual(len(self.ask()), 10)

    def test_silent_never_answers(self):
        self.field.link(field.SILENT)
        start = time.monotonic()
        with self.assertRaises(TimeoutError):
            self.ask(timeout=1)
        self.assertGreaterEqual(time.monotonic() - start, 0.9)

    def test_down_cuts_an_open_connection(self):
        import socket
        connection = socket.create_connection(("127.0.0.1", self.field.fms.port), timeout=3)
        self.addCleanup(connection.close)
        time.sleep(0.2)
        self.field.link(field.DOWN)
        self.assertEqual(connection.recv(1), b"")

    def test_open_connections_can_die_silently(self):
        import http.client
        path = "/api/matches/qualification"
        old = http.client.HTTPConnection("127.0.0.1", self.field.fms.port, timeout=1)
        self.addCleanup(old.close)
        old.request("GET", path)
        old.getresponse().read()
        self.field.fms.lose_open_connections()
        self.field.fms.requests.clear()
        old.request("GET", path)
        with self.assertRaises(TimeoutError):
            old.getresponse()
        self.assertEqual(len(self.ask()), 10)
        self.assertEqual(len(self.field.fms.asked("GET " + path)), 1)

    def test_slow(self):
        self.field.fms.delay = 0.3
        start = time.monotonic()
        self.ask(timeout=10)
        self.assertGreater(time.monotonic() - start, 0.5)

    def test_faults(self):
        path = "/api/matches/qualification"
        self.field.fms.requests.clear()
        self.field.fms.faults["GET " + path] = field.Fault(status=500)
        with self.assertRaises(urllib.error.HTTPError) as answer:
            self.ask()
        self.assertEqual(answer.exception.code, 500)
        answer.exception.close()
        self.field.fms.faults["GET " + path] = field.Fault(delay=1)
        start = time.monotonic()
        self.assertEqual(len(self.ask(timeout=5)), 10)
        self.assertGreaterEqual(time.monotonic() - start, 1)
        self.assertEqual(len(self.field.fms.asked("GET " + path)), 2)

    def test_reads_https_too(self):
        if not self.field.fms.certificate:
            self.skipTest("This FMS has no HTTPS.")
        self.field.fms.requests.clear()
        trusted = ssl.create_default_context(cafile=self.field.fms.certificate)  # The field's own, which the app pins.
        address = f"https://127.0.0.1:{self.field.fms.port}/api/matches/qualification"
        with urllib.request.urlopen(address, timeout=5, context=trusted) as answer:
            self.assertEqual(len(json.load(answer)), 10)
        self.assertEqual(len(self.field.fms.asked("GET /api/matches/qualification")), 1)

    def test_slow_handshake(self):
        if not self.field.fms.certificate:
            self.skipTest("This FMS has no HTTPS.")
        self.addCleanup(self.field.well)
        self.field.fms.handshake = 1
        trusted = ssl.create_default_context(cafile=self.field.fms.certificate)
        start = time.monotonic()
        with urllib.request.urlopen(f"https://127.0.0.1:{self.field.fms.port}/api/v1/field", timeout=5, context=trusted):
            self.assertGreaterEqual(time.monotonic() - start, 1)

    def test_another_field_has_another_certificate(self):
        stranger = field.OtherField()
        self.addCleanup(stranger.server_close)
        self.addCleanup(stranger.shutdown)
        trusted = self.field.fms.certificate and ssl.create_default_context(cafile=self.field.fms.certificate)
        self.field.give_address_to(stranger)
        try:
            with urllib.request.urlopen(self.field.address + "/api/v1/field", timeout=5) as answer:
                self.assertEqual(json.load(answer)["id"], "another-field")
            if trusted:
                with self.assertRaises(urllib.error.URLError):
                    urllib.request.urlopen(self.field.address.replace("http:", "https:"), timeout=5, context=trusted)
        finally:
            self.field.give_address_to(None)
        self.assertEqual(len(self.ask()), 10)

    def test_another_field_without_a_certificate(self):
        stranger = field.OtherField("somebody")
        self.addCleanup(stranger.server_close)
        self.addCleanup(stranger.shutdown)
        self.field.give_address_to(stranger, has_certificate=False)
        try:
            with urllib.request.urlopen(self.field.address + "/api/v1/field", timeout=5) as answer:
                self.assertEqual(json.load(answer)["id"], "somebody")
            with self.assertRaises(OSError):
                urllib.request.urlopen(self.field.address.replace("http:", "https:"), timeout=5)
        finally:
            self.field.give_address_to(None)
        self.assertEqual(len(self.ask()), 10)

    def test_an_old_galaxia_has_no_https_and_no_accounts(self):
        old = field.OldGalaxia()
        self.addCleanup(old.server_close)
        self.addCleanup(old.shutdown)
        self.field.give_address_to(old, has_certificate=False)
        try:
            with urllib.request.urlopen(self.field.address + "/api/v1/auth", timeout=5) as answer:
                self.assertEqual(json.load(answer), {"required": False})
            with self.assertRaises(urllib.error.HTTPError) as answer:
                urllib.request.urlopen(self.field.address + "/api/v1/field", timeout=5)
            self.assertEqual(answer.exception.code, 404)
            answer.exception.close()
        finally:
            self.field.give_address_to(None)

    def test_starts_again_as_the_same_field(self):
        before = self.field.api("GET", "/api/v1/field")[1]["id"]
        self.field.restart_fms()
        self.assertEqual(self.field.api("GET", "/api/v1/field")[1]["id"], before)
        self.assertEqual(len(self.ask()), 10)

    def test_has_a_robot_for_a_while(self):
        self.field.api("POST", "/api/v1/auth/setup", {"username": "fta", "password": "galaxy-5987-field", "name": "Tester",
                                                      "device": "The test"})
        token = self.field.api("POST", "/api/v1/auth/login", {"username": "fta", "password": "galaxy-5987-field",
                                                              "device": "The test"})[1]["token"]

        def robot():
            return json.dumps(self.field.api("GET", "/api/v1/robot", token=token)[1])

        def address():
            return self.field.api("GET", "/api/v1/robot/settings", token=token)[1]

        before = address()
        with self.field.robot(token):
            deadline = time.monotonic() + 15
            while '"connected": true' not in robot():
                self.assertLess(time.monotonic(), deadline, robot()[:600])
                time.sleep(0.3)
        self.assertEqual(address(), before)

    @unittest.skipUnless(shutil.which("dns-sd"), "Only a Mac has dns-sd.")
    def test_is_announced(self):
        with self.field.announced():
            looking = subprocess.Popen(["dns-sd", "-B", "_galaxia-fms._tcp", "local"], stdout=subprocess.PIPE, text=True)
            timer = threading.Timer(10, looking.kill)
            timer.start()
            seen = any("Practice field" in line for line in looking.stdout)
            timer.cancel()
            looking.kill()
            looking.communicate()
        self.assertTrue(seen)


if __name__ == "__main__":
    PROGRAMS = sys.argv.pop(1)
    unittest.main()
