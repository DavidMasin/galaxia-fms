"""Lets the robot follow a person and go where they point, by the field cameras. See README.md.

    python follow.py                       with the settings in follow.json
    python follow.py --look                only look: nothing is sent to the robot
"""

import argparse
import concurrent.futures
import http.server
import json
import math
import os
import pathlib
import threading
import time
import urllib.parse
import webbrowser

import cv2
import numpy as np

import drive
import people
from brain import Brain
from robot import Things
from view import Times, Video, load_cameras

HERE = pathlib.Path(__file__).parent
PORT = 8794
SETTINGS = {
    "receiver": "127.0.0.1:8791",  # galaxia-camera's receiver.
    # What galaxia-cameras/positions/person.py makes.
    "positions": str(pathlib.Path("..") / "galaxia-cameras" / "positions" / "person" / "positions.json"),
    "robot": "10.59.87.2",
    "area": None,  # The corners of the floor where the robot may drive. The page sets it.
    "speed": 0.8,
    "follow_distance": 1.5,
    "robot_radius": 0.42,  # From the robot's middle to its side, bumpers included.
    "robot_reach": 0.9,  # From its middle to the tip of its arm. It keeps this much further away from everything.
    "microphone": True,  # This computer's own; true, false or a part of its name.
    "other_microphones": False,  # Take sound that start-microphone.bat sends from another computer.
}


class Program:
    def __init__(self, options):
        self.path = pathlib.Path(options.settings)
        self.settings = dict(SETTINGS)
        if self.path.exists():
            self.settings.update(json.loads(self.path.read_text()))
        place = pathlib.Path(self.settings["positions"])
        place = place if place.is_absolute() else HERE / place
        if not place.exists():
            raise SystemExit(f"There is no {place}. The cameras have to be measured first: see galaxia-cameras/positions.")
        self.cameras = load_cameras(place)
        self.look_only = options.look
        self.lock = threading.Lock()  # Around the brain.
        self.spoken = []  # [(number, text)] for the page to say aloud.
        self.brain = Brain(self.settings["area"], drive.Limits(
            speed=min(float(self.settings["speed"]), 1.0), radius=float(self.settings["robot_radius"]),
            reach=float(self.settings["robot_reach"]),
            follow_distance=max(float(self.settings["follow_distance"]), 1.3)), self.say)
        self.brain.finder.cameras = {name: camera.position for name, camera in self.cameras.items()}
        models = HERE / "models"
        self.finder = people.BodyFinder(models / "people.onnx", models / "body.onnx", max(os.cpu_count() // 2, 2))
        self.times = Times(self.settings["receiver"])
        self.videos = {name: Video(name, self.settings["receiver"], self.times) for name in self.cameras}
        self.things = {}
        self.drawn = {}  # Camera -> its newest picture with what was found, as a JPEG.
        self.speed, self.velocity, self.voice = 0.0, (0, 0, 0), "off"
        self.map_path = self.path.with_name("field-map.json")  # The drawn field, for the page /map.

    def say(self, text):
        self.spoken.append((self.spoken[-1][0] + 1 if self.spoken else 1, text))
        del self.spoken[:-20]

    # --- The loops ---

    def look(self):
        """Pictures in, people and things out, as fast as this computer can."""
        last, bodies, began = {}, {}, time.monotonic()
        workers = concurrent.futures.ThreadPoolExecutor(6)  # numpy and OpenCV let threads work at the same time.
        drawing = {}
        while True:
            fresh = {name: news for name, video in self.videos.items()
                     if (news := video.latest()) and news[0] != last.get(name)}
            if not fresh:
                time.sleep(0.002)
                continue
            found, searches = [], {}
            for name, (came, picture, _) in fresh.items():
                last[name] = came
                size = (picture.shape[1], picture.shape[0])
                camera = self.cameras[name].scaled(size)
                bodies[name] = self.finder(picture, bodies.get(name, ()))
                found += [(camera, points, scores) for points, scores in bodies[name]]
                if name not in self.things or self.things[name].whole.size != size:
                    self.things[name] = self.brain.finder.eyes[name] = Things(camera, self.brain.finder.left_behind)
                searches[name] = workers.submit(self.things[name], came, picture, bodies[name],
                                                self.brain.driver.limits.radius)
            things = {name: search.result() for name, search in searches.items()}
            with self.lock:
                self.brain.saw(max(came for came, *_ in fresh.values()), found, things,
                               {name: taken for name, (came, _, taken) in fresh.items() if taken != came})
            for name, (_, picture, _) in fresh.items():
                if name in drawing and not drawing[name].done():
                    continue  # The page can miss a picture; the robot cannot wait for it.
                if name in drawing:
                    drawing[name].result()  # So that a fault in it is not hidden.
                drawing[name] = workers.submit(self.show, name, picture, bodies[name], things[name])
            now = time.monotonic()
            self.speed += 0.1 * (1 / max(now - began, 1e-3) - self.speed)
            began = now

    def steer(self, link):
        """Fifty times a second, whatever the cameras do."""
        while True:
            with self.lock:
                if link:
                    for when, x, y, turn, held in link.news():
                        self.brain.told(when, x, y, turn, held)
                self.velocity = self.brain.step(time.monotonic())
                elevator = self.brain.elevator, self.brain.elevator_count
            if link and not self.look_only:
                link.send(self.velocity)
                link.send_elevator(*elevator)
            time.sleep(0.02)

    def heard(self, command):
        with self.lock:
            self.brain.heard(time.monotonic(), command)

    def listen(self):
        wanted, others = self.settings["microphone"], self.settings["other_microphones"]
        if not wanted and not others:
            return
        try:
            import voice
            ears = voice.Voice(HERE / "models" / "speech", self.heard)
            if others:
                self.server = ears.listen_to_others()
                self.voice = "on, waiting for other microphones"
            if wanted:
                self.stream = ears.listen_here(None if wanted is True else wanted)
                self.voice = "on"
        except Exception as problem:  # No microphone is no reason not to work without one.
            self.voice = f"off: {problem}"

    # --- The page ---

    def show(self, name, picture, bodies, things):
        self.drawn[name] = self.draw(name, picture, bodies, things)

    def draw(self, name, picture, bodies, things):
        picture = picture.copy()
        camera = self.cameras[name].scaled((picture.shape[1], picture.shape[0]))
        with self.lock:
            pose, goal, area = self.brain.finder.pose(), self.brain.driver.goal, self.brain.driver.area
            leader = self.brain.people.get(self.brain.leader)
        for points, scores in bodies:
            for a, b in people.BONES:
                if min(scores[a], scores[b]) >= people.SURE:
                    cv2.line(picture, whole(points[a]), whole(points[b]), (120, 230, 120), 3, cv2.LINE_AA)

        def ring(place, radius, colour, thick=3):
            angles = np.linspace(0, math.tau, 40)
            line(np.column_stack([place[0] + radius * np.cos(angles), place[1] + radius * np.sin(angles)]), colour, thick)

        def line(spots, colour, thick):
            pixels, depth = camera.project(np.column_stack([spots, np.zeros(len(spots))]))
            for i in range(len(spots) - 1):
                if min(depth[i], depth[i + 1]) > 0.3 and np.abs(pixels[i:i + 2]).max() < 1e4:
                    cv2.line(picture, whole(pixels[i]), whole(pixels[i + 1]), colour, thick, cv2.LINE_AA)
        if area is not None:
            # In short pieces, as an end of a side can be behind the camera.
            for a, b in zip(area, np.roll(area, -1, axis=0)):
                line(np.linspace(a, b, 25), (200, 160, 60), 2)
        for place, width, _ in things:
            ring(place, width / 2, (160, 160, 160), 1)
        if pose:
            ring(pose[0], self.brain.driver.limits.radius, (60, 120, 255))
            ahead = np.array([math.cos(pose[1]), math.sin(pose[1])])
            line(np.array([pose[0], pose[0] + ahead * 0.7]), (60, 120, 255), 3)
        if leader:
            ring(leader.place, 0.35, (120, 230, 120))
        if goal.spot is not None:
            ring(goal.spot, 0.25, (80, 220, 255), 5)
        if picture.shape[1] > 960:
            picture = cv2.resize(picture, None, fx=960 / picture.shape[1], fy=960 / picture.shape[1],
                                 interpolation=cv2.INTER_AREA)
        return cv2.imencode(".jpg", picture, [cv2.IMWRITE_JPEG_QUALITY, 75])[1].tobytes()

    def status(self):
        now = time.monotonic()
        with self.lock:
            brain, goal = self.brain, self.brain.driver.goal
            pose = brain.finder.pose()
            return {
                "says": brain.says, "mode": goal.mode, "held": brain.held, "look_only": self.look_only,
                "connected": now - brain.odometry_at < 0.5, "voice": self.voice, "speed": round(self.speed, 1),
                "velocity": [round(v, 2) for v in self.velocity],
                "robot": [*pose[0].tolist(), pose[1]] if pose else None,
                "goal": goal.spot.tolist() if goal.spot is not None else None,
                "area": brain.driver.area.tolist() if brain.driver.area is not None else None,
                "late": {name: round(late, 3) for name, late in brain.late.items()},
                "people": [{"number": p.number, "place": p.at(now).tolist(), "speed": p.pace.tolist(),
                            "leader": p.number == brain.leader}
                           for p in brain.people.all if now - p.seen < 1],
                "things": [[*map(float, place), float(width)] for those in brain.things.values() for place, width, *_ in those],
                "cameras": [{"name": name, "place": camera.position[:2].tolist(), "live": name in brain.pictures and
                             now - brain.pictures[name] < 1, **looks(camera)} for name, camera in self.cameras.items()],
                "log": brain.log[-8:], "spoken": self.spoken[-5:],
            }

    def act(self, what):
        now = time.monotonic()
        if what.get("do") == "stop":
            with self.lock:
                self.brain.stop(now)
        elif what.get("do") == "again":
            with self.lock:
                self.brain.driver.wait()
                self.brain.finder.forget("Drive the robot around by hand where a camera sees it, until I find it.")
                for things in self.things.values():
                    things.still = []
        elif what.get("do") == "area":
            corners = []
            for name, x, y in what["corners"]:  # Parts of the picture's width and height.
                camera = self.cameras[name]
                spot = camera.at_height([float(x) * camera.size[0], float(y) * camera.size[1]])[0]
                if np.isnan(spot).any():
                    raise ValueError("One of the corners is not on the floor.")
                corners.append(spot[:2].round(3).tolist())
            check_area(corners)
            with self.lock:
                self.brain.driver.wait()
                self.brain.driver.area = np.array(corners)
            self.settings["area"] = corners
            self.path.write_text(json.dumps(self.settings, indent=2))
        elif what.get("do") == "map":
            self.map_path.write_text(json.dumps(checked_map(what["map"]), indent=2))
        else:
            raise ValueError("Unknown.")


def looks(camera):
    """Which way a camera looks over the floor, and how wide, both in radians, for the map."""
    ahead = camera.rotation[:, 2]
    return {"heading": round(math.atan2(ahead[1], ahead[0]), 3),
            "fov": round(2 * math.atan(camera.size[0] / 2 / camera.focal), 3)}


def check_area(corners):
    if len(corners) < 3:
        raise ValueError("Mark at least three corners.")
    if len(corners) > 100:
        raise ValueError(f"These are {len(corners)} corners, and 100 is the most. Press Cancel and mark only the turns.")
    sides = list(zip(corners, corners[1:] + corners[:1]))

    def left(a, b, c):
        return (b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]) > 0
    for i, (a, b) in enumerate(sides):
        for c, d in sides[i + 2:len(sides) - (i == 0)]:
            if left(a, b, c) != left(a, b, d) and left(c, d, a) != left(c, d, b):
                raise ValueError("The outline crosses itself. Press Cancel and click the corners in order around the edge.")


def checked_map(drawn):
    """The part of a drawn field that the page /map needs. Metres; the program itself does not use it."""
    def spot(p):
        x, y = float(p["x"]), float(p["y"])
        if not (abs(x) < 500 and abs(y) < 500):
            raise ValueError("The drawing has a place that cannot be right.")
        return {"x": x, "y": y}
    corners = [spot(p) for p in drawn["perimeter"]]
    if not 3 <= len(corners) <= 100:
        raise ValueError("The drawing has no closed perimeter.")
    return {"perimeter": corners, "cameras": {str(name)[:30]: spot(c) for name, c in drawn["cameras"].items()}}


def whole(point):
    return int(round(float(point[0]))), int(round(float(point[1])))


def page_for(program):
    class Page(http.server.BaseHTTPRequestHandler):
        def allowed(self):
            # A page on the internet that points its own name at 127.0.0.1 must get nothing.
            return self.headers.get("Host") in (f"localhost:{PORT}", f"127.0.0.1:{PORT}")

        def answer(self, code, kind, data):
            self.send_response(code)
            self.send_header("Content-Type", kind)
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self):
            path = urllib.parse.urlparse(self.path).path
            if not self.allowed():
                self.answer(403, "text/plain", b"only on this computer")
            elif path == "/":
                self.answer(200, "text/html; charset=utf-8", (HERE / "page.html").read_bytes())
            elif path == "/map":
                self.answer(200, "text/html; charset=utf-8", (HERE / "map.html").read_bytes())
            elif path == "/field-map.json" and program.map_path.exists():
                self.answer(200, "application/json", program.map_path.read_bytes())
            elif path == "/status.json":
                self.answer(200, "application/json", json.dumps(program.status()).encode())
            elif path.startswith("/picture/") and (picture := program.drawn.get(path[9:])):
                self.answer(200, "image/jpeg", picture)
            else:
                self.answer(404, "text/plain", b"not there")

        def do_POST(self):
            # Browsers cannot send this type to another site without asking first.
            if not self.allowed() or self.headers.get("Content-Type") != "application/json":
                self.answer(403, "text/plain", b"only from this page")
                return
            try:
                size = min(int(self.headers.get("Content-Length", 0)), 20000)
                program.act(json.loads(self.rfile.read(size)))
                self.answer(200, "application/json", b"{}")
            except (ValueError, KeyError, TypeError) as problem:
                self.answer(400, "text/plain", str(problem).encode())

        def log_message(self, *_):
            pass
    return Page


def guarded(loop, *arguments):
    """A loop that breaks must end the program: the robot stops by itself when nothing comes any more."""
    try:
        loop(*arguments)
    except BaseException:
        import traceback
        traceback.print_exc()
        os._exit(1)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--settings", default=str(HERE / "follow.json"))
    parser.add_argument("--look", action="store_true", help="only look: send nothing to the robot")
    parser.add_argument("--robot", help="the robot's address, instead of the one in the settings")
    parser.add_argument("--quiet", action="store_true", help="do not open the page")
    options = parser.parse_args()
    server_class = http.server.ThreadingHTTPServer
    server_class.allow_reuse_address = os.name != "nt"  # On Windows it would let a second copy run beside the first.
    program = Program(options)
    try:
        server = server_class(("127.0.0.1", PORT), page_for(program))
    except OSError:
        raise SystemExit(f"It is running already: http://localhost:{PORT}") from None
    from link import Link
    address, _, port = (options.robot or program.settings["robot"]).partition(":")
    link = Link(address, int(port or 0))
    program.times.start()
    for video in program.videos.values():
        video.start()
    program.listen()
    for loop in ((program.look,), (program.steer, link)):
        threading.Thread(target=guarded, args=loop, daemon=True).start()
    print(f"The page is http://localhost:{PORT}. Speech: {program.voice}. Ctrl+C ends it.", flush=True)
    if not options.quiet:
        webbrowser.open(f"http://localhost:{PORT}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
