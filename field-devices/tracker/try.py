"""Tries the 3D field as a person uses it: pretend cameras, the camera program, its page's buttons, a recording, the end.

  python try.py GALAXIA-CAMERA FILMS

GALAXIA-CAMERA is the built program, with ffmpeg on the path or beside it. FILMS is a folder made by make_films.py. It
downloads the libraries, as the first press on a real computer does. Only Python's own library is needed here."""

import json
import math
import os
import pathlib
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

PORT = 18791
ADDRESS = f"http://localhost:{PORT}"


def ask(path, what=None, data=None):
    data = json.dumps(what).encode() if what is not None else data
    request = urllib.request.Request(ADDRESS + path, data, {"Content-Type": "application/json"} if data else {})
    with urllib.request.urlopen(request, timeout=10) as answer:
        text = answer.read()
    return json.loads(text) if text else None


def until(what, look, seconds):
    began = time.monotonic()
    while time.monotonic() - began < seconds:
        try:
            if got := look():
                if what:
                    print(f"{what}: {time.monotonic() - began:.0f} s", flush=True)
                return got
        except (urllib.error.URLError, OSError):
            pass
        time.sleep(0.3)
    raise SystemExit(f"{what}: not within {seconds} s. {ask('/field3d/status.json')}")


def robots_and_balls():
    state = ask("/field3d/state")
    return state if state["robots"] and state["balls"] else None


def off_the_way(state):
    """How far the robot is from the way it drives in the films, wherever on it"""
    way = [(2.4 * math.sin(s / 50) + 6.5, 1.14 * math.sin(s / 25) + 4) for s in range(315)]
    return min(math.dist((r["x"], r["y"]), p) for r in state["robots"] for p in way)


def is_free():
    with socket.socket() as one:
        return one.connect_ex(("127.0.0.1", 8799)) != 0


def main(program, films):
    folder = pathlib.Path(tempfile.mkdtemp()) / "שדה 3D"  # Folders have such names too.
    folder.mkdir()
    names = ",".join(str(films / f"demo-{i}.mp4") for i in (1, 2))
    command = [program, "demo", "-videos", names, "-port", str(PORT), "-folder", str(folder / "cameras")]
    command += ["-receive-options", "-phone-port 0 -fms 127.0.0.1:1"]
    places = {"XDG_CONFIG_HOME": str(folder), "LOCALAPPDATA": str(folder)}
    running = subprocess.Popen(command, env={**os.environ, **places})
    try:
        until("The camera program answers", lambda: ask("/cameras.json"), 20)
        for name in ("positions.json", "field-map.json"):
            ask("/api/aim", data=(films / name).read_bytes())
        ask("/field3d/do", {"set_up": True, "on": True})
        until("Set up", lambda: ask("/field3d/status.json")["set_up"], 240)
        until("It follows the robot live", robots_and_balls, 60)
        off = sorted(off_the_way(until("", robots_and_balls, 5)) for _ in range(20))[10]
        print(f"The robot is {off * 100:.0f} cm off its way")
        assert off < 0.35
        assert is_free() is False

        ask("/recordings/start", {})
        time.sleep(12)
        ask("/recordings/stop", {})
        done = lambda: [r for r in ask("/recordings.json")["recordings"] if not r["going_on"]]
        recording = until("A recording is kept", done, 30)[0]["id"]
        before = ask("/field3d/state")["began"]
        ask("/field3d/do", {"on": False, "recording": recording})
        shown = lambda: ask("/field3d/state")["began"] != before and robots_and_balls()
        until("It follows the robot in the recording", shown, 40)
        ask("/field3d/do", {"recording": ""})
        until("It ends when it is turned off", is_free, 15)
        ask("/field3d/do", {"on": True})
        until("It starts again", lambda: not is_free(), 30)
    finally:
        running.kill()  # As in the Task Manager: what it started has to end too.
        running.wait()
    until("Nothing is left when the camera program was ended", is_free, 15)
    print("Everything works")


if __name__ == "__main__":
    main(sys.argv[1], pathlib.Path(sys.argv[2]).resolve())
