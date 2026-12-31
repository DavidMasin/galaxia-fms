"""Follows the robots and the balls on the field live, from the field cameras. See README.md.

It runs beside the camera program on the driver station PC, which starts it, and only reads: the live video, the times of
its pictures, the match clock and the teams, all from there (:8791). It sends nothing to the robot, the FMS or the
internet. Each match or practice run becomes runs/<time>.json: the path of each robot, its distance and speeds.
It borrows view.py (cameras) and robot.py (what stands on the floor that was not there before) from the follow program.
"""

import argparse
import http.server
import json
import math
import os
import pathlib
import sys
import threading
import time
import urllib.parse
import urllib.request

import cv2
import numpy as np

PORT = 8799
HERE = pathlib.Path(__file__).resolve().parent


class Balls:
    """Finds the game piece by its colour, and only where it has the size it must have at that distance. Everything about
    the piece is in the game file, so a new game's ball needs no new code. A piece that is no ball or has no colour of its
    own needs a trained finder."""

    WIDTH = 640

    def __init__(self, camera, piece):
        self.c = camera.scaled((self.WIDTH, round(camera.size[1] * self.WIDTH / camera.size[0])))
        self.r = piece["diameter"] / 2
        self.low, self.high = np.array(piece["hsv_low"], np.uint8), np.array(piece["hsv_high"], np.uint8)
        self.big = camera.size[0] / self.WIDTH

    def __call__(self, picture):
        """[(x, y on the floor)], and circles in the picture of the size it came in: also of balls that hide each other too
        much to be placed"""
        small = cv2.resize(picture, self.c.size, interpolation=cv2.INTER_AREA)
        hsv = cv2.cvtColor(small, cv2.COLOR_BGR2HSV)
        if self.low[0] <= self.high[0]:
            mask = cv2.inRange(hsv, self.low, self.high)
        else:
            mask = cv2.inRange(hsv, np.array([0, *self.low[1:]], np.uint8), self.high) | cv2.inRange(
                hsv, self.low, np.array([179, *self.high[1:]], np.uint8)
            )  # red goes round the end of the scale
        if not mask.any():
            return [], []
        d = cv2.distanceTransform(cv2.copyMakeBorder(mask, 1, 1, 1, 1, cv2.BORDER_CONSTANT), cv2.DIST_L2, 5)[1:-1, 1:-1]
        top = (d >= cv2.dilate(d, np.ones((5, 5)))) & (d > 0.7)
        n, _, _, mid = cv2.connectedComponentsWithStats(top.astype(np.uint8))
        found, circles, clear = [], [], []
        if n < 2:
            return [], []
        spot = self.c.at_height(mid[1:], self.r)
        far = np.linalg.norm(spot - self.c.position, axis=1)
        want = self.c.focal * self.r / far
        for (u, v), p, w in sorted(zip(mid[1:], spot, want), key=lambda q: -d[int(q[0][1]), int(q[0][0])]):
            size = d[int(v), int(u)]
            if not np.isfinite(w) or size > 1.7 * w + 1:
                continue
            if any(math.hypot(u - a, v - b) < 1.1 * w for a, b in clear):
                continue
            circles.append((u, v, w))
            if size > max(1.2, 0.55 * w - 0.5):
                clear.append((u, v))
                found.append((float(p[0]), float(p[1])))
        return found, [(u * self.big, v * self.big, w * self.big) for u, v, w in circles]


def as_bodies(circles):
    """Balls in the form in which robot.py leaves people out, so that a heap of balls is not taken for a robot"""
    a = np.linspace(0, math.tau, 26, endpoint=False)
    return [(np.column_stack([u + 1.15 * r * np.cos(a), v + 1.15 * r * np.sin(a)]), np.ones(26)) for u, v, r in circles]


def forgetting(Things):
    """robot.py's finder, for a field that need not be empty at the start. A robot that already stood there leaves a hole
    in the learned floor when it drives off, which looks like a second robot. robot.py forgets such a hole where it knows
    a person hid the floor; here that may be anywhere, and balls lying in the hole do not matter."""

    class Eye(Things):
        people = ()
        begun = False

        def look(self, now, picture, people, circles, radius):
            self.people = people
            if self.floor is not None and not self.begun:
                self.hidden[:] = 1
                self.begun = True
            return self(now, picture, [*people, *as_bodies(circles)], radius)

        def uncovered(self, region, level, mask, bodies):
            return super().uncovered(region, level, mask, self.people)

    return Eye


def floor_seen(cameras, furthest=9):
    """The part of the floor that the cameras see, as measured: what stands for the field while nobody has drawn it"""
    spots = []
    for c in cameras.values():
        w, h = c.size
        for ray in c.rays([[u, v] for u in (0, w / 2, w) for v in (0, h / 4, h / 2, h)]):
            far = min(furthest, c.position[2] / -ray[2] * np.hypot(*ray[:2])) if ray[2] < 0 else furthest
            spots.append(c.position[:2] + ray[:2] / max(np.hypot(*ray[:2]), 1e-6) * far)
    return cv2.convexHull(np.array(spots, np.float32))[:, 0].tolist()


def drawing(cameras, path):
    """From the cameras' measured places to the drawing of the field, by the cameras that are in both, and the drawing's
    corners. Without a drawing: as measured, and no corners"""
    as_measured = lambda x, y: (x, y), None
    if not path:
        return as_measured
    m = json.loads(pathlib.Path(path).read_text(encoding="utf-8"))
    on = [n for n in cameras if n in m["cameras"]]
    if len(on) < 2:
        print(
            "The drawing of the field has fewer than two of these cameras, by their names. It is left out.", flush=True
        )
        return as_measured
    q = np.array([cameras[n].position[:2] for n in on])
    p = np.array([[m["cameras"][n]["x"], m["cameras"][n]["y"]] for n in on])
    a, b = q.mean(0), p.mean(0)
    u, v = q - a, p - b
    t = math.atan2((u[:, 0] * v[:, 1] - u[:, 1] * v[:, 0]).sum(), (u * v).sum())
    c, s = math.cos(t), math.sin(t)
    put = lambda x, y: (b[0] + (x - a[0]) * c - (y - a[1]) * s, b[1] + (x - a[0]) * s + (y - a[1]) * c)
    return put, [[k["x"], k["y"]] for k in m["perimeter"]]


class Track:
    def __init__(self, number, t, x, y, wide):
        self.id, self.t, self.p, self.v, self.wide = number, t, [x, y], [0.0, 0.0], wide
        self.born, self.hits, self.first, self.far, self.path, self.name, self.sure = t, 1, (x, y), 0.0, [], None, False

    def at(self, t):
        d = max(-0.5, min(0.4, t - self.t))
        return self.p[0] + self.v[0] * d, self.p[1] + self.v[1] * d

    def real(self):
        return self.hits >= 8 and self.far > 0.4  # a robot moves; a box that was put down does not


class Field:
    """Joins what all cameras see, looking only back. Pictures of several cameras may come late and in any order."""

    KEEP = 6.0  # seconds that a robot nobody sees keeps its place and name

    def __init__(self):
        self.tracks, self.count, self.teams = [], 0, []

    def see(self, t, things):
        """things: [(x, y, how wide, cut off)] of one picture that was taken at t"""
        things = [q for q in things if 0.45 < q[2] < 1.6]
        pairs = []
        for i, k in enumerate(self.tracks):
            x, y = k.at(t)
            gone = max(0, t - k.t)
            for j, q in enumerate(things):
                d = math.hypot(q[0] - x, q[1] - y)
                if d < min(3.5, 0.6 + 3 * gone):
                    pairs.append((d - 0.15 * k.real(), i, j))
        used, taken = set(), set()
        for d, i, j in sorted(pairs):
            if i in used or j in taken:
                continue
            used.add(i)
            taken.add(j)
            self.move(self.tracks[i], t, *things[j])
        for j, q in enumerate(things):
            if (
                j not in taken
                and not q[3]
                and all(math.hypot(q[0] - k.at(t)[0], q[1] - k.at(t)[1]) > 0.9 for k in self.tracks if t - k.t < 1)
            ):
                self.count += 1
                self.tracks.append(Track(self.count, t, *q[:3]))
        self.tracks = [k for k in self.tracks if t - k.t < (self.KEEP if k.real() else 0.7)]
        self.names()

    def move(self, k, t, x, y, wide, cut):
        dt = t - k.t
        px, py = k.at(t)
        rx, ry = x - px, y - py
        a = 0.12 if cut else 0.45
        if dt > 0.4:
            k.p, k.v, k.t = [x, y], [0.0, 0.0], t
        else:
            # an older picture than the newest one corrects the place of now by as much
            now = k.at(max(t, k.t))
            k.p = [now[0] + a * rx, now[1] + a * ry]
            b = 1.8 * (1 - cut)
            k.v = [k.v[0] + b * rx, k.v[1] + b * ry]
            k.t = max(t, k.t)
        k.hits += 1
        k.wide += 0.05 * (wide - k.wide)
        k.far = max(k.far, math.hypot(k.p[0] - k.first[0], k.p[1] - k.first[1]))
        if not k.path or k.t - k.path[-1][0] >= 0.05:
            k.path.append((k.t, *k.p))
        del k.path[:-6000]

    def names(self):
        """One team and one robot: no question. More: a person names each once on the page, and a lost one is asked for
        again."""
        real = [k for k in self.tracks if k.real()]
        for k in real:
            if k.name not in self.teams:
                k.name, k.sure = None, False
        # two robots that touched may have swapped places: from then on the page shows both names with a question mark
        for i, k in enumerate(real):
            for q in real[:i]:
                if math.dist(k.p, q.p) < 1.1:
                    k.sure = q.sure = False
        if len(self.teams) == 1 and len(real) == 1:
            real[0].name, real[0].sure = self.teams[0], True
        free, no = [t for t in self.teams if t not in {k.name for k in real}], [k for k in real if not k.name]
        if len(free) == 1 and len(no) == 1 and len(real) == len(self.teams):
            no[0].name, no[0].sure = free[0], False

    def call(self, number, team):
        for k in self.tracks:
            if k.id == number:
                k.name, k.sure = team, True
            elif k.name == team:
                k.name, k.sure = None, False


def summary(path):
    far = 0
    v = []
    # speed over a quarter of a second, so that the shaking of the place does not count as driving
    i = 0
    for j in range(1, len(path)):
        while path[j][0] - path[i][0] > 0.27:
            i += 1
        d = path[j][0] - path[i][0]
        if d > 0.15:
            v.append(math.hypot(path[j][1] - path[i][1], path[j][2] - path[i][2]) / d)
    q = None
    for p in path:
        if q is None:
            q = p
        elif math.hypot(p[1] - q[1], p[2] - q[2]) > 0.15:
            far += math.hypot(p[1] - q[1], p[2] - q[2])
            q = p
    v.sort()
    return {
        "metres": round(far, 1),
        "speed_95": round(v[int(0.95 * len(v))], 2) if v else None,
        "standing": round(sum(x < 0.15 for x in v) / len(v), 2) if v else None,
    }


class Fms(threading.Thread):
    """The match clock and the teams, as the camera program on this computer passes them on. It asks the FMS nothing
    itself."""

    def __init__(self, receiver):
        super().__init__(daemon=True)
        self.address, self.state, self.error = receiver, {}, "not asked yet"

    def run(self):
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        while True:
            try:
                with opener.open(f"http://{self.address}/fms.json", timeout=2) as r:
                    self.state = json.load(r)
                self.error = None if self.state.get("connected") else self.state.get("problem") or "not connected"
            except (OSError, ValueError) as e:
                self.error, self.state = str(e), {}
            time.sleep(0.2)


class Film(threading.Thread):
    """One camera's films of a recording, in place of its live video, at normal speed"""

    def __init__(self, films):
        """films: [(path, when it begins on the monotonic clock)]. There are several when the camera was gone meanwhile."""
        super().__init__(daemon=True)
        self.films, self.newest, self.over = sorted(films, key=lambda f: f[1]), None, False

    def latest(self):
        return self.newest

    def run(self):
        import av

        try:
            for path, zero in self.films:
                with av.open(str(path)) as film:
                    for f in film.decode(video=0):
                        at = zero + (f.time or 0)
                        time.sleep(max(0, at - time.monotonic()))
                        if time.monotonic() - at < 0.5:
                            self.newest = (time.monotonic(), f.to_ndarray(format="bgr24"), at)
        except (av.error.FFmpegError, OSError, IndexError) as e:
            print(f"A film cannot be read: {e}", flush=True)
        self.over = True


def films_of(folder, cameras, begins):
    """The films of a recording whose camera has a measured place, and what the recording says of itself"""
    said = json.loads((folder / "recording.json").read_text(encoding="utf-8"))
    films = {}
    for c in said["cameras"]:
        path = folder / pathlib.PurePosixPath(urllib.parse.unquote(c.get("file") or c["name"] + ".mp4")).name
        if c["name"] in cameras and path.exists():
            films.setdefault(c["name"], []).append((path, begins + c.get("starts_at", 0)))
    return films, said


class Program:
    def __init__(self, o):
        sys.path.insert(0, str(pathlib.Path(o.follow).resolve()))
        import view, robot

        self.game_path = pathlib.Path(o.game)
        self.game = json.loads(self.game_path.read_text(encoding="utf-8"))
        self.Things, self.radius, self.rate = forgetting(robot.Things), self.game["robot"]["radius"], o.rate
        self.cameras = view.load_cameras(o.positions)
        self.times = view.Times(o.receiver)
        self.fms, self.field, self.lock = Fms(o.receiver), Field(), threading.Lock()
        self.put, self.edge = drawing(self.cameras, o.map)
        self.drawn = self.edge is not None
        self.edge = self.edge or floor_seen(self.cameras)
        self.film = bool(o.recording)
        if self.film:
            films, said = films_of(pathlib.Path(o.recording), self.cameras, time.monotonic() + 1)
            if not films:
                raise SystemExit("This recording has no film of a camera whose place is measured.")
            self.videos = {name: Film(parts) for name, parts in films.items()}
            self.cameras = {n: c for n, c in self.cameras.items() if n in self.videos}
            teams = [{"team": t} for a in said.get("alliances") or [] for t in a.get("teams") or [] if t]
            self.fms.state = {"running": True, "match": said.get("match") or "Recording", "robots": teams}
            self.fms.error = None
        else:
            self.videos = {n: view.Video(n, o.receiver, self.times) for n in self.cameras}
        self.people = None
        self.balls = {n: [] for n in self.cameras}
        if o.people:
            import people

            m = pathlib.Path(o.follow) / "models"
            self.people = people.BodyFinder(m / "people.onnx", m / "body.onnx")
        self.runs, self.started = pathlib.Path(o.runs), time.time()
        self.run_from = None
        self.late, self.work, self.done = {}, {}, {}

    def inside(self, x, y, room=0.3):
        """whether a place is on the field, or at most `room` metres outside"""
        return cv2.pointPolygonTest(np.array(self.edge, np.float32), (float(x), float(y)), True) > -room

    def watch(self, name):
        last, eye, bodies = None, None, ()
        while True:
            news = self.videos[name].latest()
            if not news or news[0] == last:
                time.sleep(0.004)
                continue
            began = time.monotonic()
            last, picture, taken = news
            size = picture.shape[1], picture.shape[0]
            if eye is None or eye.whole.size != size:
                eye = self.Things(self.cameras[name].scaled(size))
                finder = Balls(self.cameras[name].scaled(size), self.game["piece"]) if self.game.get("piece") else None
            if self.people:
                bodies = self.people(picture, bodies)
            balls, circles = finder(picture) if finder else ([], [])
            things = eye.look(taken, picture, bodies, circles, self.radius)
            with self.lock:
                self.field.see(
                    taken,
                    [
                        (*q, float(w), bool(cut))
                        for p, w, cut in things
                        for q in [self.put(float(p[0]), float(p[1]))]
                        if self.inside(*q)
                    ],
                )
                self.balls[name] = [q for b in balls for q in [self.put(*b)] if self.inside(*q, 0)]
                self.done[name] = self.done.get(name, 0) + 1
            done = time.monotonic()
            self.late[name] = done - taken
            self.work[name] = done - began
            time.sleep(max(0, 1 / self.rate - (done - began)))

    def clock(self):
        """a run lasts while the FMS says in_match; it is written when it ends"""
        while True:
            s = self.fms.state
            going = bool(s.get("running")) and not (self.film and all(v.over for v in self.videos.values()))
            with self.lock:
                self.field.teams = sorted({str(r["team"]) for r in s.get("robots", []) if r.get("team")})
            if going and self.run_from is None:
                self.run_from, self.began = time.monotonic(), time.strftime("%Y-%m-%d_%H-%M-%S")
                self.kept = {}
                self.phases = []
            if self.run_from is not None:
                with self.lock:
                    for k in self.field.tracks:
                        if k.real():
                            self.kept[k.id] = k
                if going and (not self.phases or self.phases[-1][1] != s.get("state")):
                    self.phases.append((round(time.monotonic() - self.run_from, 2), s.get("state")))
                if not going and s:
                    self.write(time.monotonic())
                    self.run_from = None
            time.sleep(0.1)

    def write(self, end):
        by = {}
        for k in self.kept.values():
            q = [
                (round(t - self.run_from, 2), round(x, 2), round(y, 2))
                for t, x, y in k.path
                if self.run_from <= t <= end
            ]
            if q:
                by.setdefault(k.name or f"unknown {k.id}", []).extend(q)
        out = {"began": self.began, "seconds": round(end - self.run_from, 1), "phases": self.phases, "robots": {}}
        for n, q in by.items():
            q.sort()
            out["robots"][n] = {**summary(q), "path": q}
        if not self.film:  # Looking at a recording again is no new run.
            self.runs.mkdir(exist_ok=True, parents=True)
            (self.runs / f"{self.began}.json").write_text(json.dumps(out))

    def all_balls(self):
        """one place for a ball that several cameras see"""
        r = self.game["piece"]["diameter"] if self.game.get("piece") else 0
        out = []
        for n, c in sorted(self.balls.items()):
            new = []
            for b in c:
                if all(math.dist(b, q) > 1.2 * r for q in out):
                    new.append(b)
            out += new
        return out

    def state(self):
        now = time.monotonic()
        s = self.fms.state
        with self.lock:
            r = [
                {
                    "id": k.id,
                    "name": k.name,
                    "sure": k.sure,
                    "x": k.at(now)[0],
                    "y": k.at(now)[1],
                    "speed": math.hypot(*k.v),
                    "seen": now - k.t < 0.7,
                    "trail": [p[1:] for p in k.path[-100:]],
                }
                for k in self.field.tracks
                if k.real()
            ]
        cameras = [
            {
                "name": n,
                "at": [*self.put(*map(float, q.position[:2])), float(q.position[2])],
                "live": bool(self.videos[n].latest() and now - self.videos[n].latest()[0] < 2),
                "late": round(self.late.get(n, 0), 3),
                "work": round(self.work.get(n, 0), 3),
                "pictures": self.done.get(n, 0),
            }
            for n, q in self.cameras.items()
        ]
        with self.lock:
            balls = [[round(q, 2) for q in b] for b in self.all_balls()]
        return {
            "robots": r,
            "balls": balls,
            "teams": self.field.teams,
            "cameras": cameras,
            "fms": self.fms.error or "",
            "match": {k: s.get(k) for k in ("match", "state", "running", "seconds_left")},
            "began": self.started,
            "over": self.film and all(v.over for v in self.videos.values()),
        }


def handler(program):
    class H(http.server.BaseHTTPRequestHandler):
        def ok(self):
            return self.headers.get("Host") in (f"localhost:{PORT}", f"127.0.0.1:{PORT}")

        def send(self, code, kind, data):
            self.send_response(code)
            self.send_header("Content-Type", kind)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def do_GET(self):
            if not self.ok():
                return self.send(403, "text/plain", b"only on this computer")
            if self.path == "/state":
                return self.send(200, "application/json", json.dumps(program.state()).encode())
            if self.path == "/game.json":
                field = {**program.game.get("field", {}), "corners": program.edge, "drawn": program.drawn}
                if not program.drawn:
                    field["elements"] = []  # Their places are those of the drawing.
                g = {**program.game, "field": field}
                return self.send(200, "application/json", json.dumps(g).encode())
            self.send(404, "text/plain", b"")

        def do_POST(self):
            if not self.ok() or self.path != "/name" or self.headers.get("Content-Type") != "application/json":
                return self.send(403, "text/plain", b"")
            q = json.loads(self.rfile.read(min(1000, int(self.headers.get("Content-Length", 0)))))
            with program.lock:
                if str(q["team"]) in program.field.teams:
                    program.field.call(q["id"], str(q["team"]))
            self.send(200, "application/json", b"{}")

        def log_message(self, *_):
            pass

    return H


def give_way():
    """Everything else on the driver station PC goes first"""
    if sys.platform == "win32":
        import ctypes

        kernel = ctypes.windll.kernel32
        kernel.GetCurrentProcess.restype = ctypes.c_void_p
        kernel.SetPriorityClass(ctypes.c_void_p(kernel.GetCurrentProcess()), 0x00004000)  # Below normal.
    else:
        os.nice(5)


def end_with_input():
    """The program that started this one ended, however it did"""
    while sys.stdin.buffer.read(1024):
        pass
    os._exit(0)


def main():
    global PORT
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument("--follow", default=str(HERE), help="the folder with view.py and robot.py of the follow program")
    a.add_argument("--positions", required=True, help="the measured places of the cameras, positions.json")
    a.add_argument("--receiver", default="127.0.0.1:8791")
    a.add_argument("--game", default=str(HERE / "games" / "2026.json"), help="field, game piece and robot")
    a.add_argument("--map", help="the drawing of the field, field-map.json")
    a.add_argument("--recording", help="a folder of field-cameras/recordings: follow its films, not the live cameras")
    a.add_argument("--rate", type=float, default=10, help="pictures a second from each camera")
    a.add_argument("--runs", default="runs", help="where the path of each run goes")
    a.add_argument("--port", type=int, default=PORT)
    a.add_argument("--people", action="store_true", help="leave people out; needs the follow program's models")
    a.add_argument("--until-input-ends", action="store_true", help="stop when the standard input is closed")
    o = a.parse_args()
    PORT = o.port
    give_way()
    cv2.setNumThreads(1)
    p = Program(o)
    try:
        server = http.server.ThreadingHTTPServer(("127.0.0.1", PORT), handler(p))
    except OSError:
        raise SystemExit(f"Port {PORT} on this computer is in use by another program.")
    if o.until_input_ends:
        # Only now, with every library loaded: on Windows, loading one can wait for ever behind such a read.
        import av  # noqa: F401  (for its effect)

        threading.Thread(target=end_with_input, daemon=True).start()
    if not p.film:
        p.times.start()
        p.fms.start()
    for v in p.videos.values():
        v.start()
    for n in p.cameras:
        threading.Thread(target=p.watch, args=(n,), daemon=True).start()
    threading.Thread(target=p.clock, daemon=True).start()
    print(f"Following {', '.join(p.cameras)}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
