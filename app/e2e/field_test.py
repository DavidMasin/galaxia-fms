"""python3 field_test.py <folder with galaxia-fms and galaxia-field>: the simulated field works and its link can fail."""

import json
import sys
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


if __name__ == "__main__":
    PROGRAMS = sys.argv.pop(1)
    unittest.main()
