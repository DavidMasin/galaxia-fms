"""Runs the real firmware on simulated ESP32s against a real FMS and pulls cables, freezes the FMS and hangs the board.

    python test_firmware.py --qemu <qemu-system-xtensa> --fms <galaxia-fms> [--build <folder with firmware.bin>]
                            [--kits <file>]

QEMU is Espressif's (https://github.com/espressif/qemu/releases). What this cannot show: Wi-Fi, the network cable, the
pins' electrical side, displays, LED strips and sensors, updates over the network, and the chip's own watchdog."""

import argparse
import json
import os
import queue
import shutil
import signal
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request

from board import Board

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, "..", "..", "..", ".."))
BOOT_APP0 = os.path.expanduser(
    "~/.platformio/packages/framework-arduinoespressif32/tools/partitions/boot_app0.bin")
CLOCK = {"t": "clock", "t_ms": 1794510000000}


class Fms:
    def __init__(self, binary, port=8099):
        self.binary, self.url = binary, "http://localhost:%d" % port
        self.port = port
        self.folder = tempfile.mkdtemp(prefix="galaxia-fms-")
        self.start()

    def start(self):
        self.log = open(os.path.join(self.folder, "log"), "ab")
        self.process = subprocess.Popen(
            [self.binary, "-dev", "-no-window", "-port", str(self.port), "-db", os.path.join(self.folder, "event.db")],
            cwd=ROOT, stdout=self.log, stderr=self.log)
        for _ in range(100):
            try:
                self.state()
                return
            except OSError:
                time.sleep(0.1)
        raise RuntimeError("the FMS did not start")

    def stop(self):
        self.process.send_signal(signal.SIGCONT)
        self.process.kill()
        self.process.wait()

    def state(self):
        with urllib.request.urlopen(self.url + "/setup/devices/state", timeout=3) as answer:
            return json.load(answer)

    def device(self, ident):
        return next((one for one in self.state()["devices"] if one["id"] == ident), None)

    def post(self, path, data=b"", kind="application/json"):
        request = urllib.request.Request(self.url + path, data=data, headers={"Content-Type": kind}, method="POST")
        try:
            with urllib.request.urlopen(request, timeout=5) as answer:
                return answer.read().decode()
        except urllib.error.HTTPError as error:
            raise AssertionError("%s: %s" % (path, error.read().decode())) from error

    def bind(self, text):
        return self.post("/setup/bindings/import", text.encode(), "application/yaml")

    def faults(self):
        return self.state()["faults"] or []


def until(check, timeout, what):
    start = time.monotonic()
    while time.monotonic() - start < timeout:
        if check():
            return time.monotonic() - start
        time.sleep(0.02)
    raise AssertionError("not within %.1f s: %s" % (timeout, what))


def passed(text):
    print("  ok   " + text, flush=True)


def config(kind, parts, net="wifi", **more):
    return dict({"kind": kind, "name": kind, "net": net, "ssid": "field", "pass": "galaxia-field", "fms": "127.0.0.1",
                 "parts": parts}, **more)


def make(options, settings):
    board = Board(options.qemu, options.build, options.boot_app0)
    answer = board.set_up(settings)
    assert answer["ok"], answer
    return board


def test_settings(options):
    """Settings that cannot work are refused with a reason, and leave the board as it is."""
    board = Board(options.qemu, options.build, options.boot_app0)
    stop = {"t": "stop", "id": "estop", "pin": 25}
    for wrong, reason in (
            (config("Bad Kind", [stop]), "kind"),
            (config("x", []), "no parts"),
            (config("x", [dict(stop, pin=34)]), "GPIO 34 cannot"),
            (config("x", [stop, dict(stop, id="two")]), "used twice"),
            (config("x", [stop, dict(stop, pin=26)]), "id is used twice"),
            (config("x", [dict(stop, t="laser")]), "does not know"),
            (config("x", [stop], pw=1, **{"pass": "short"}), "8 to 63"),
            (config("x", [stop], net="eth"), "no network socket"),
            (config("x", [{"t": "relay", "id": "a", "pin": 16, "until": "b"}]), "no button called")):
        answer = board.ask({"galaxia": "set", "config": wrong})
        assert not answer["ok"] and reason in answer["error"], (wrong, answer)
    assert board.hello()["state"] == "new"
    passed("9 kinds of wrong settings are refused with the reason")
    board.power_off()


def test_stop_box(options):
    fms = Fms(options.fms, 8098)
    board = make(options, config("team-stop", [
        {"t": "stop", "id": "estop", "name": "E-stop", "job": "estop", "pin": 25, "pin2": 26},
        {"t": "lamp", "id": "lamp", "job": "lamp", "pin": 33}], place="R1"))
    try:
        board.pin(25, 0)  # released: the closed contact is closed, the open one is open
        board.wait("pending")
        ident = board.hello()["config"]["id"]
        fms.post("/setup/devices/%s/approve" % ident)
        board.wait("ready")
        passed("joins, waits for approval, and is ready after it without a restart")
        fms.bind("inputs:\n  - id: stop\n    device: %s\n    channel: estop\n    action: {field: estop, station: R1}\n"
                 % ident)
        time.sleep(0.5)
        fms.post("/setup/devices/clear_faults")
        until(lambda: not fms.faults(), 3, "no fault while the button is released")
        passed("released: no fault")

        def cleared():
            try:
                fms.post("/setup/devices/clear_faults")
            except AssertionError:
                return False  # the FMS clears nothing while the box is away or still reports a stop
            return not fms.faults()

        def trips(what, act, undo, limit):
            start = time.monotonic()
            act()
            until(fms.faults, limit, what)
            took = time.monotonic() - start
            assert [one["binding"] for one in fms.faults()] == ["stop"], fms.faults()
            undo()
            until(cleared, 25, "cleared: " + what)
            passed("%s: the FMS stops the station after %.2f s" % (what, took))

        trips("button pressed or wire cut", lambda: board.pin(25, 1), lambda: board.pin(25, 0), 0.6)
        trips("cable crushed (both contacts closed)", lambda: board.pin(26, 0), lambda: board.pin(26, 1), 0.6)

        def cable(on):
            board.cable = on

        trips("network gone without a word", lambda: cable(False), lambda: cable(True), 2)
        trips("program hangs", lambda: board.send({"hang": True}),
              lambda: (board.power_off(), board.start(), board.pin(25, 0)), 2)
        trips("power off", board.power_off, lambda: (board.start(), board.pin(25, 0)), 2)
    finally:
        board.power_off()
        fms.stop()


def test_outputs_without_the_fms(options):
    fms = Fms(options.fms, 8097)
    board = make(options, config("stack-light", [
        {"t": "lamp", "id": "green", "pin": 16}, {"t": "lamp", "id": "low", "pin": 17, "low": True}]))
    try:
        board.wait("pending")
        ident = board.hello()["config"]["id"]
        fms.post("/setup/devices/%s/approve" % ident)
        fms.bind("outputs:\n" + "".join(
            "  - {id: %s, device: %s, channel: %s, when: \"match_state != 'running'\"}\n" % (one, ident, one)
            for one in ("green", "low")))
        until(lambda: board.pins.get(16) == 1 and board.pins.get(17) == 0, 15, "both lamps on")
        passed("lamps on when the FMS says so, also on a board that switches on with a low pin")

        fms.process.send_signal(signal.SIGSTOP)
        took = until(lambda: board.pins[16] == 0 and board.pins[17] == 1, 6, "lamps off with a frozen FMS")
        passed("FMS computer asleep (connection still open): lamps off after %.1f s" % took)
        fms.process.send_signal(signal.SIGCONT)
        took = until(lambda: board.pins[16] == 1 and board.pins[17] == 0, 15, "lamps on again")
        passed("FMS awake again: lamps back after %.1f s" % took)

        fms.stop()
        took = until(lambda: board.pins[16] == 0 and board.pins[17] == 1, 6, "lamps off without an FMS")
        passed("FMS closed: lamps off after %.1f s" % took)
        fms.start()
        took = until(lambda: board.pins[16] == 1, 40, "lamps on with the new FMS")
        passed("FMS started again: lamps back after %.1f s" % took)
    finally:
        board.power_off()
        fms.stop()


def test_moving_parts(options):
    """Here this program is the FMS, over the USB cable, to send exactly what is wanted."""
    board = make(options, config("gate-motor", [
        {"t": "relay", "id": "open", "pin": 16, "moving": True, "max": 2000, "until": "opened", "never": "close"},
        {"t": "relay", "id": "close", "pin": 17, "moving": True, "max": 2000, "until": "closed", "never": "open"},
        {"t": "button", "id": "opened", "pin": 32, "open": True},
        {"t": "button", "id": "closed", "pin": 33, "open": True},
        {"t": "relay", "id": "horn", "pin": 18, "max": 1000, "rest": 700}], net="usb"))

    def out(channel, on, **more):
        board.send(dict({"t": "out", "ch": channel, "v": on}, **more))

    def running(pin):
        return board.pins.get(pin) == 1

    def keep(seconds, act=None):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            board.send(CLOCK)
            if act:
                act()
            time.sleep(0.2)

    try:
        board.pin(32, 0)
        board.pin(33, 0)
        keep(1)
        out("open", 1, ttl=1000)
        until(lambda: running(16), 1, "opens")
        until(lambda: not running(16), 1.4, "stops when the command runs out")
        on, off = [ms for _, pin, _, ms in board.pin_times if pin == 16][-2:]
        assert 950 <= off - on <= 1100, off - on
        passed("a motor stops by itself %d ms after the last command" % (off - on))

        out("open", 0)
        keep(0.3)
        out("open", 1, ttl=1000, since=1794510000001)
        until(lambda: running(16), 1, "opens")
        until(lambda: not running(16), 1.4, "stops in the silence")
        keep(0.6, lambda: out("open", 1, ttl=1000, since=1794510000001))
        assert not running(16)
        out("open", 1, ttl=1000, since=1794510000002)
        until(lambda: running(16), 1, "opens when it is asked anew")
        passed("a repeat that comes after a silence starts nothing, a new command does")

        out("open", 0)
        keep(0.3)
        start = time.monotonic()
        keep(2.9, lambda: out("open", 1, ttl=1000))
        assert not running(16)
        on, off = [ms for _, pin, _, ms in board.pin_times if pin == 16][-2:]
        assert 1950 <= off - on <= 2100, off - on
        passed("a motor that is asked for all the time stops after its longest time (%d ms) and stays off" % (off - on))
        del start

        out("open", 0)
        keep(0.3)
        out("open", 1, ttl=1000)
        until(lambda: running(16), 1, "opens again after it was let go")
        board.pin(32, 1)
        took = until(lambda: not running(16), 0.3, "stops at its end switch")
        passed("the end switch (or its broken wire) stops the motor after %d ms" % (took * 1000))
        out("open", 1, ttl=1000)
        keep(0.3)
        assert not running(16)
        out("close", 1, ttl=1000)
        until(lambda: running(17), 1, "closes")
        board.pin(32, 0)
        time.sleep(0.05)
        out("open", 1, ttl=1000)
        time.sleep(0.2)
        assert running(17) and not running(16)
        passed("opening and closing never run together")
        out("close", 0)
        keep(0.5)

        out("horn", 1)
        until(lambda: running(18), 1, "horn")
        keep(1.3)
        assert not running(18)
        passed("a horn that is never switched off stops by itself")
        out("horn", 0)
        out("horn", 1)
        time.sleep(0.2)
        assert not running(18)
        keep(0.8)
        out("horn", 0)
        out("horn", 1)
        until(lambda: running(18), 1, "horn again after its rest")
        passed("and rests before it sounds again")
        out("horn", 0)
        keep(0.3)

        out("open", 0)
        keep(0.3)
        out("open", 1, ttl=1000)
        until(lambda: running(16), 1, "opens")
        board.send({"hang": True})
        until(lambda: not running(16), 1.4, "a motor on a board that hangs")
        passed("a motor stops in time even when the board's program hangs")
        board.power_off()
        board.start()
        time.sleep(1)
        assert not running(16) and not running(17) and not running(18)
        passed("after a restart nothing moves")
    finally:
        board.power_off()


def test_every_kit(options):
    """The firmware takes the settings of every kit in the file, starts with them, and tells the FMS the channels the
    kit says it has. The file is a list of {"id", "board", "config", "manifest"}; "manifest" may be left out."""
    if not options.kits:
        print("  skipped: no --kits file")
        return
    with open(options.kits, encoding="utf-8") as listed:
        kits = [kit for kit in json.load(listed) if kit["config"].get("parts")]
    fms = Fms(options.fms, 8096)
    waiting, problems = queue.Queue(), []
    for kit in kits:
        waiting.put(kit)

    def one(board, kit):
        wanted = dict(kit["config"], id="%s-%s" % (kit["id"], kit["board"]), fms="127.0.0.1", port=1883)
        answer = board.set_up(wanted)
        assert answer["ok"], answer
        hello = board.hello()
        for key, value in wanted.items():
            if key != "pass":  # the board never says it
                assert hello["config"].get(key) == value, (key, value, hello["config"].get(key))
        board.wait("pending", 30)
        until(lambda: fms.device(wanted["id"]), 5, "the FMS knows it")
        if not kit.get("manifest"):
            return
        shown = {channel["id"]: channel for channel in fms.device(wanted["id"])["manifest"]["channels"]}
        said = {channel["id"]: channel for channel in kit["manifest"]["channels"]}
        assert list(shown) == list(said), (list(shown), list(said))
        for ident, channel in said.items():
            for key, value in channel.items():
                if key in shown[ident] or key in ("id", "dir", "type", "safety", "pixels"):  # an older FMS drops others
                    assert shown[ident].get(key) == value, (ident, key, value, shown[ident].get(key))

    def work():
        board = Board(options.qemu, options.build, options.boot_app0)
        while True:
            try:
                kit = waiting.get_nowait()
            except queue.Empty:
                break
            try:
                one(board, kit)
                passed("%s on %s" % (kit["id"], kit["board"]))
            except Exception as error:  # noqa: BLE001 - go on with the next kit
                last = [text for _, text in board.log if not text.startswith("{")][-3:]
                problems.append("%s on %s: %s: %s; %s" % (kit["id"], kit["board"], type(error).__name__, error, last))
                board.power_off()
                board = Board(options.qemu, options.build, options.boot_app0)
        board.power_off()

    try:
        workers = [threading.Thread(target=work) for _ in range(2)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join()
    finally:
        fms.stop()
    assert waiting.empty(), "some kits were not tried"
    assert not problems, "\n    ".join(problems)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--qemu", default=shutil.which("qemu-system-xtensa"))
    parser.add_argument("--fms", required=True)
    parser.add_argument("--build", default=os.path.join(HERE, "..", ".pio", "build", "simulated"))
    parser.add_argument("--boot-app0", default=BOOT_APP0)
    parser.add_argument("--kits", help="settings of every kit, as a JSON file, for test_every_kit")
    parser.add_argument("only", nargs="*")
    options = parser.parse_args()
    failed = 0
    for name, test in list(globals().items()):
        if not name.startswith("test_") or (options.only and name not in options.only):
            continue
        print(name, flush=True)
        try:
            test(options)
        except Exception as error:  # noqa: BLE001 - go on with the next test
            failed += 1
            print("  FAILED %s: %s" % (type(error).__name__, error), flush=True)
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
