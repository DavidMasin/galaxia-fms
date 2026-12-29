"""Measures where the field cameras are, step by step in a page: http://localhost:8795

    python measure.py

One person walks and stands still in a few places, and clicks the same points of the floor in the cameras' pictures.
The page says what is still missing and how sure the result is. It ends in positions.json, which the follow program and
the map read. See README.md beside this file.
"""

import argparse
import http.server
import itertools
import json
import pathlib
import re
import threading
import time
import traceback
import urllib.request
import webbrowser

import person
import positions

PORT = 8795
ENOUGH_SHARED = 5  # Places or points that each camera should share with another one.
GOOD_DOUBT = 0.4  # Metres.
FIRST_MARK = 100  # Points on the floor are numbered from here, places where the person stood from 1.
NAME = re.compile(r"^[a-z0-9][a-z0-9-]{0,29}$")


def advice(names, sightings, measured, result):
    """What to do next, as one sentence, and whether that is all."""
    if len(names) < 2:
        return "Fewer than two cameras send pictures. Start the cameras first.", False
    seen = {name: {s["spot"] for s in sightings if s["camera"] == name} for name in names}
    shared = {(a, b): len(seen[a] & seen[b]) for a, b in itertools.combinations(names, 2)}
    if not measured.get("height"):
        return "Type in how tall the person is, with shoes.", False
    # The cameras have to hang together, each with one that already does.
    together, rest = {names[0]}, set(names[1:])
    while rest:
        pairs = {pair: count for pair, count in shared.items() if (pair[0] in together) != (pair[1] in together)}
        a, b = max(pairs, key=pairs.get)
        if pairs[a, b] < ENOUGH_SHARED:
            missing = ENOUGH_SHARED - pairs[a, b]
            return (f"Stand still where both {a} and {b} see you, or click points of the floor that both see. "
                    f"{missing} more {'is' if missing == 1 else 'are'} needed."), False
        together |= {a, b}
        rest -= {a, b}
    if result is None:
        return "Working it out.", False
    if "error" in result:
        return result["error"], False
    worst = max(result["cameras"], key=lambda name: result["cameras"][name]["doubt"])
    doubt = result["cameras"][worst]["doubt"]
    if doubt > GOOD_DOUBT:
        tips = [] if worst in measured.get("up", {}) else [f"measure how high {worst} hangs"]
        if not any(worst in pair.split(",") for pair in measured.get("apart", {})):
            tips.append(f"measure from {worst} to another camera")
        tips.append(f"click more points of the floor that {worst} shares, far from each other")
        return f"{worst} is only sure within {doubt * 100:.0f} cm. To do better, {tips[0]}.", False
    return f"Done: every camera is sure within {max(doubt, 0.01) * 100:.0f} cm. Save it.", True


class Measuring:
    """What the page shows and changes. Everything is kept in person.json, so it goes on after a restart."""

    def __init__(self, folder, out, receiver):
        self.folder, self.out, self.receiver = pathlib.Path(folder), pathlib.Path(out), receiver
        self.out.mkdir(parents=True, exist_ok=True)
        self.lock = threading.RLock()
        self.watcher = None  # None while the person does not walk.
        self.sizes, self.sightings, self.without, self.said = {}, [], [], []
        self.measured = {"height": None, "up": {}, "apart": {}, "between": {}}
        self.result, self.changes, self.solved = None, 0, 0
        self.saved_at = None
        try:
            kept = json.loads((self.out / "person.json").read_text())
            self.sizes, self.sightings = kept["sizes"], kept["sightings"]
            self.without = kept.get("without", [])
            self.measured.update(kept.get("measured", {}))
            self.changes = 1
        except (OSError, ValueError, KeyError):
            pass

    # --- What changes ---

    def keep(self):
        """Saves what was collected; the result is worked out again. Needs the lock."""
        self.changes += 1
        data = {"sizes": self.sizes, "sightings": self.sightings, "without": self.without, "measured": self.measured}
        fresh = self.out / "person.json.new"
        fresh.write_text(json.dumps(data, indent=1))
        fresh.replace(self.out / "person.json")

    def say(self, text):
        self.said = (self.said + [{"at": time.time(), "text": text}])[-30:]

    def start(self, again=False):
        """The person begins to walk; with again, everything from before is forgotten, as after a camera moved."""
        with self.lock:
            if again:
                self.sightings, self.without, self.result = [], [], None
                self.measured["between"] = {}
            self.watcher = person.Watcher(self.folder, self.out)
            self.watcher.spot = max([s["spot"] for s in self.sightings if s["spot"] < FIRST_MARK], default=0)
            self.say("Nobody in view for 10 seconds, please.")
            self.keep()

    def stop(self):
        with self.lock:
            self.watcher = None

    def look(self):
        """Lets the watcher look at the new pictures."""
        with self.lock:
            watcher = self.watcher
        if watcher is None:
            return
        count = len(watcher.sightings)
        news = watcher.step()
        with self.lock:
            if watcher is not self.watcher:
                return
            for text in news:
                self.say(text)
            if len(watcher.sightings) > count:
                self.sizes.update(watcher.sizes)
                self.sightings.extend(watcher.sightings[count:])
                self.keep()

    def mark(self, camera, spot, pixel):
        """A point of the floor in one camera's picture; the same spot in every camera is the same point."""
        size = self.size(camera)
        x, y = (float(value) for value in pixel)
        if not (0 <= x < size[0] and 0 <= y < size[1]) or not FIRST_MARK <= int(spot) < 10 * FIRST_MARK:
            raise ValueError("This point is not in the picture.")
        with self.lock:
            self.sizes[camera] = size
            self.sightings = [s for s in self.sightings if (s["camera"], s["spot"]) != (camera, int(spot))]
            self.sightings.append({"camera": camera, "spot": int(spot), "mark": True, "foot": [x, y], "head": None})
            self.keep()

    def forget(self, spot):
        with self.lock:
            self.sightings = [s for s in self.sightings if s["spot"] != int(spot)]
            between = self.measured["between"]
            self.measured["between"] = {k: v for k, v in between.items() if str(spot) not in k.split(",")}
            self.keep()

    def measure(self, given):
        """What a person measured with a tape: the height, and up, apart and between as person.solve wants them."""
        def metres(value, low, high):
            if value in (None, ""):
                return None
            value = float(value)
            if not low <= value <= high:
                raise ValueError(f"{value:g} m cannot be right. Give metres, such as 3.55.")
            return value
        fresh = {"height": metres(given.get("height"), 1, 2.5)}
        for kind, low, high in (("up", 0.3, 15), ("apart", 0.05, 60), ("between", 0.05, 60)):
            fresh[kind] = {str(key): value for key, value in
                           ((key, metres(value, low, high)) for key, value in (given.get(kind) or {}).items())
                           if value is not None}
        with self.lock:
            self.measured = fresh
            self.keep()

    def leave_out(self, key):
        """A place that a camera saw wrong, such as 7:pi, or takes it back in."""
        with self.lock:
            self.without = [k for k in self.without if k != key] if key in self.without else self.without + [str(key)]
            self.keep()

    # --- What comes of it ---

    def used(self):
        return [s for s in self.sightings if f"{s['spot']}:{s['camera']}" not in self.without]

    def solve(self):
        """Works out the positions when something changed."""
        with self.lock:
            changes = self.changes
            if changes == self.solved:
                return False
            names = sorted({s["camera"] for s in self.sightings})
            sightings, measured = self.used(), json.loads(json.dumps(self.measured))
            sizes = {name: self.sizes[name] for name in names}
        result = None
        if advice(names, sightings, measured, {"cameras": {"": {"doubt": 0}}})[1]:
            try:
                have = {s["spot"] for s in sightings}
                result = person.solve(
                    sizes, sightings, measured["height"], up={k: v for k, v in measured["up"].items() if k in names},
                    apart={tuple(k.split(",")): v for k, v in measured["apart"].items()},
                    between={pair: v for pair, v in ((tuple(int(s) for s in k.split(",")), v)
                                                     for k, v in measured["between"].items()) if have.issuperset(pair)})
                positions.draw(result, str(self.out / "map.png"))
            except (SystemExit, Exception) as problem:  # person.solve says with SystemExit what it misses.
                if not isinstance(problem, SystemExit):
                    traceback.print_exc()
                result = {"error": str(problem) if isinstance(problem, SystemExit) else
                          "These places do not fit together. Leave out one that a camera saw wrong."}
        with self.lock:
            self.result, self.solved = result, changes
        return True

    def save(self):
        with self.lock:
            if not self.result or "error" in self.result or self.solved != self.changes:
                raise ValueError("There is no result yet.")
            result = dict(self.result, measured=self.measured, time=time.strftime("%Y-%m-%dT%H:%M:%S%z"))
        target = self.out / "positions.json"
        if target.exists():
            stamp = time.strftime("%Y%m%d-%H%M%S", time.localtime(target.stat().st_mtime))
            target.replace(self.out / f"positions-{stamp}.json")
        target.write_text(json.dumps(result, indent=2))
        with self.lock:
            self.saved_at = time.time()
        # The cameras page says with it which way to tilt each camera. An older camera program does not know this.
        request = urllib.request.Request(f"http://{self.receiver}/api/aim", json.dumps(result).encode(),
                                         {"Content-Type": "application/json"})
        try:
            urllib.request.build_opener(urllib.request.ProxyHandler({})).open(request, timeout=5).close()
        except OSError:
            pass
        unchecked = []
        for name in result["cameras"]:
            # From now on the receiver tells when a camera no longer sees what it sees now.
            request = urllib.request.Request(f"http://{self.receiver}/api/cameras/{name}", b'{"checked": true, "measured": true}',
                                             {"Content-Type": "application/json"})
            try:
                urllib.request.build_opener(urllib.request.ProxyHandler({})).open(request, timeout=5).close()
            except OSError:
                unchecked.append(name)
        self.say(f"Saved in {target}." + (f" The camera program does not watch {', '.join(unchecked)} for moving."
                                          if unchecked else ""))

    def size(self, camera):
        if camera in self.sizes:
            return self.sizes[camera]
        import cv2
        picture = cv2.imread(str(self.picture(camera)))
        if picture is None:
            raise ValueError(f"{camera} gives no picture now.")
        return [picture.shape[1], picture.shape[0]]

    def picture(self, camera):
        """The empty field when it is known, as nobody stands on the points then."""
        empty = self.out / f"empty-{camera}.jpg"
        return empty if self.watcher and camera in self.watcher.empty else self.folder / f"camera-{camera}.jpg"

    def state(self):
        with self.lock:
            live = sorted(path.stem.removeprefix("camera-") for path in self.folder.glob("camera-*.jpg"))
            names = sorted(set(live) | {s["camera"] for s in self.sightings})
            result = self.result if self.solved == self.changes else None
            text, done = advice(names, self.used(), self.measured, result)
            learning = self.watcher is not None and any(name not in self.watcher.empty for name in live)
            if learning:
                text, done = "Everybody out of the pictures for 10 seconds, please.", False
            shown = None
            if self.result and "error" not in self.result:
                shown = {"pixels": self.result["pixels"], "misses": sorted(self.result["misses"],
                                                                         key=lambda m: -m["pixels"])[:5],
                         "cameras": {name: {"height": c["position"][2], "down": c["down"], "doubt": c["doubt"]}
                                     for name, c in self.result["cameras"].items()}}
            return {"cameras": names, "live": live, "walking": self.watcher is not None, "advice": text, "done": done,
                    "measured": self.measured, "without": self.without, "said": self.said, "result": shown,
                    "solved": self.solved, "saved_at": self.saved_at,
                    "sightings": [{"camera": s["camera"], "spot": s["spot"], "foot": s["foot"],
                                   "mark": bool(s.get("mark"))} for s in self.sightings]}


class Handler(http.server.BaseHTTPRequestHandler):
    measuring = None

    def log_message(self, *_):
        pass

    def answer(self, code, kind, body):
        self.send_response(code)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def refuses(self):
        # A page on the internet that points its own name at this computer must not get the pictures.
        if self.headers.get("Host", "").rsplit(":", 1)[0] in ("localhost", "127.0.0.1"):
            return False
        self.answer(403, "text/plain", b"only on this computer")
        return True

    def do_GET(self):
        if self.refuses():
            return
        path = self.path.partition("?")[0]
        files = {"/": pathlib.Path(__file__).with_name("measure.html"), "/map.png": self.measuring.out / "map.png"}
        picture = re.fullmatch(r"/(picture|spot/(\d{1,3}))/([a-z0-9-]+)", path)
        if path == "/state.json":
            self.answer(200, "application/json", json.dumps(self.measuring.state()).encode())
            return
        if picture and NAME.match(picture[3]):
            files[path] = (self.measuring.out / f"spot-{int(picture[2]):02d}-{picture[3]}.jpg" if picture[2]
                           else self.measuring.picture(picture[3]))
        try:
            kinds = {".html": "text/html; charset=utf-8", ".png": "image/png", ".jpg": "image/jpeg"}
            self.answer(200, kinds[files[path].suffix], files[path].read_bytes())
        except (KeyError, OSError):
            self.answer(404, "text/plain", b"not there")

    def do_POST(self):
        if self.refuses():
            return
        # Browsers cannot send this type to another site without asking first.
        if self.headers.get("Content-Type") != "application/json":
            self.answer(415, "text/plain", b"send JSON")
            return
        try:
            asked = json.loads(self.rfile.read(min(int(self.headers.get("Content-Length", 0)), 1 << 16)))
            measuring = self.measuring
            if self.path == "/start":
                measuring.start(bool(asked.get("again")))
            elif self.path == "/stop":
                measuring.stop()
            elif self.path == "/mark":
                if not NAME.match(asked["camera"]):
                    raise ValueError("There is no such camera.")
                measuring.mark(asked["camera"], asked["spot"], asked["pixel"])
            elif self.path == "/forget":
                measuring.forget(asked["spot"])
            elif self.path == "/measured":
                measuring.measure(asked)
            elif self.path == "/without":
                measuring.leave_out(asked["key"])
            elif self.path == "/save":
                measuring.save()
            else:
                self.answer(404, "text/plain", b"not there")
                return
            self.answer(200, "application/json", b"{}")
        except (ValueError, KeyError, TypeError) as problem:
            self.answer(400, "text/plain", str(problem).encode())


def serve(measuring, port):
    handler = type("MeasuringHandler", (Handler,), {"measuring": measuring})
    server = http.server.ThreadingHTTPServer(("127.0.0.1", port), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()

    def work():
        while True:
            if not measuring.solve():
                time.sleep(0.3)
    threading.Thread(target=work, daemon=True).start()
    return server


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--folder", default=str(pathlib.Path.home() / "Documents" / "field-cameras"),
                        help="where galaxia-camera keeps the pictures")
    parser.add_argument("--out", default=str(pathlib.Path(__file__).with_name("person")),
                        help="the folder for the places and the result")
    parser.add_argument("--receiver", default="127.0.0.1:8791")
    parser.add_argument("--port", type=int, default=PORT)
    parser.add_argument("--no-browser", action="store_true")
    options = parser.parse_args()
    measuring = Measuring(options.folder, options.out, options.receiver)
    server = serve(measuring, options.port)
    address = f"http://localhost:{options.port}"
    print(f"Measure the cameras at {address}. Ctrl+C ends it.", flush=True)
    if not options.no_browser:
        webbrowser.open(address)
    try:
        while True:
            measuring.look()
            time.sleep(0.1)
    except KeyboardInterrupt:
        server.shutdown()


if __name__ == "__main__":
    main()
