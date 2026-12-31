"""Pretend field: two cameras as in the follow program's own test, robots that drive up to 3 m/s, late pictures. No real
pictures.

  python -m pytest field-devices/tracker      the bar that a change has to meet, about half a minute
  python test_tracker.py [NUMBER ...]         the numbers themselves, of all cases or some, about a minute"""

import json
import math
import pathlib
import sys
from concurrent.futures import ProcessPoolExecutor

HERE = pathlib.Path(__file__).resolve().parent
sys.path[:0] = [str(HERE), str(HERE.parent / "follow")]
import cv2
import numpy as np
import pretend
import pytest
from robot import Things

from field_tracker import Balls, Field, drawing, films_of, floor_seen, forgetting

GAMES = {
    "2026": json.loads((HERE / "games" / "2026.json").read_text())["piece"],
    # Red goes round the end of the hue scale, and the ball is larger: a new game is a file and no code.
    "red": {"diameter": 0.241, "hsv_low": [172, 120, 90], "hsv_high": [8, 255, 255], "colour": "#d62222"},
}


def path(t, k, top):
    # figure of eight in the 8 x 6 m area; top speed about `top`
    # several robots pass each other at 1 to 2 m, as real ones must
    s = top / 3.4 * t + k * OFF
    return 2.4 * math.sin(s), 1.14 * math.sin(2 * s), s


OFF = 2.09


def draw_ball(pic, c, b, R, bgr):
    (u, v), dep = [w[0] for w in c.project([[*b, R]])]
    if dep < 0.5 or not (12 < u < c.size[0] - 12 and 12 < v < c.size[1] - 12):
        return False
    r = c.focal * R / dep
    cv2.circle(pic, (int(u), int(v)), max(1, round(r)), bgr, -1, cv2.LINE_AA)
    cv2.circle(
        pic,
        (int(u + 0.3 * r), int(v + 0.45 * r)),
        max(1, round(0.5 * r)),
        tuple(int(0.8 * w) for w in bgr),
        -1,
        cv2.LINE_AA,
    )
    return True


def run(robots, top, seconds=22, fps=10, walker=False, noise=3, balls=0, there=False, game="2026"):
    rnd = np.random.default_rng(3)
    C = pretend.CAMERAS
    floor = {n: pretend.floor_picture(c, i) for i, (n, c) in enumerate(C.items())}
    eyes = {n: forgetting(Things)(c) for n, c in C.items()}
    F = Field()
    F.teams = [str(i) for i in range(robots)]
    err = []
    seen = tot = wrong = 0
    ghosts = none = trap = 0
    piece = GAMES[game]
    R = piece["diameter"] / 2
    bgr = tuple(int(piece["colour"][i : i + 2], 16) for i in (5, 3, 1))
    lie = np.column_stack([rnd.uniform(-3.4, 3.4, balls), rnd.uniform(-2.6, 2.6, balls)]) if balls else []
    finders = {n: Balls(c, piece) for n, c in C.items()}
    hit = miss = false = 0
    off = []
    q = []
    for f in range(int(seconds * fps)):
        for i, (n, c) in enumerate(C.items()):
            t = f / fps + i * 0.021
            q.append((t + rnd.uniform(0.12, 0.3), t, n))
    q.sort()
    named = False
    waits = {}
    calls = 0
    for came, t, n in q:
        c = C[n]
        pic = floor[n].copy()
        if walker and (t > 1.5 or there):
            pretend.draw_body(pic, pretend.Body((-2 + 0.5 * math.sin(t / 3), 2.6)), c)
        vis = []
        # from far to near, so that a robot hides the balls behind it; it pushes away those in its place
        here = [path(t, k, top) for k in range(robots)]
        far = lambda p: -math.dist(p[:2], c.position[:2])
        for b in (
            sorted(
                [(*h, k) for k, h in enumerate(here)]
                + [tuple(b) for b in lie if all(math.dist(b, h[:2]) > 0.6 for h in here)],
                key=far,
            )
            if (t > 1.5 or there)
            else []
        ):
            if len(b) == 4:
                pretend.draw_box(pic, c, b[:2], b[2], 0.36, 0.45, [(40, 40, 200), (200, 60, 40), (60, 180, 60)][b[3]])
                continue
            if draw_ball(pic, c, b, R, bgr) and all(math.dist(b, h[:2]) > 1.6 for h in here):
                vis.append(b)
        if noise:
            cv2.add(pic, rnd.integers(0, noise + 1, pic.shape, np.uint8), pic)
        got, circles = finders[n](pic) if balls else ([], [])
        for b in vis:
            d = min((math.dist(b, g) for g in got), default=9)
            hit += d < 0.25
            miss += d >= 0.25
            if d < 0.25:
                off.append(d)
        false += sum(min((math.dist(b, g) for b in lie), default=9) > 0.4 for g in got)
        F.see(t, [(float(p[0]), float(p[1]), float(w), bool(u)) for p, w, u in eyes[n].look(t, pic, (), circles, 0.42)])
        real = [k for k in F.tracks if k.real()]
        if t > 6 and robots > 1 and n == "two":
            for r in range(robots):
                if str(r) in {k.name for k in real}:
                    waits[r] = t
                elif t - waits.get(r, -9) > 3 and real:  # the person needs 3 s to notice
                    k = min(real, key=lambda k: math.dist(k.at(t), path(t, r, top)[:2]))
                    if math.dist(k.at(t), path(t, r, top)[:2]) < 0.7 and not k.name:
                        F.call(k.id, str(r))
                        calls += named
                        waits[r] = t
            named = all(str(r) in {k.name for k in real} for r in range(robots)) or named
        if t > 8 and n == "two":
            ghosts += max(0, len(real) - robots)
            for r in range(robots):
                # as shown on the page: the place of NOW, reckoned from late pictures
                g = path(came, r, top)[:2]
                tot += 1
                near = [k for k in real if math.dist(k.at(came), g) < 0.7]
                if near:
                    k = min(near, key=lambda k: math.dist(k.at(came), g))
                    seen += 1
                    err.append(math.dist(k.at(came), g))
                    w = k.name not in (None, str(r))
                    wrong += w
                    trap += w and k.sure
                    none += k.name is None
    return {
        "found": seen / tot,
        "middle_cm": float(np.median(err)) * 100,
        "worst_tenth_cm": float(np.quantile(err, 0.9)) * 100,
        "wrong_name": wrong / max(1, seen),
        "wrong_and_sure": trap / max(1, seen),
        "no_name": none / max(1, seen),
        "named_again": calls,
        "extra_robots": ghosts / (tot / robots),
        "balls_found": hit / max(1, hit + miss),
        "balls_cm": float(np.median(off)) * 100 if off else 0,
        "false_balls": false / len(q),
    }


CASES = [
    dict(robots=1, top=1.5),
    dict(robots=1, top=3),
    dict(robots=2, top=2),
    dict(robots=3, top=2),
    dict(robots=1, top=2, walker=True),
    dict(robots=1, top=2, balls=40),
    dict(robots=1, top=2, balls=150),
    dict(robots=1, top=2, balls=25, game="red"),
    dict(robots=1, top=2, balls=40, there=True),
]


def job(case):
    cv2.setNumThreads(1)
    return run(**case)


@pytest.mark.parametrize("case", [CASES[0], CASES[2], CASES[7], CASES[8]], ids=str)
def test_finds_them(case):
    got = job({**case, "seconds": 14})
    assert got["found"] > 0.95 and got["middle_cm"] < 25 and got["extra_robots"] < 0.2, got
    if case.get("balls"):
        assert got["balls_found"] > 0.95 and got["balls_cm"] < 5 and got["false_balls"] < 0.05, got


def test_places_go_to_the_drawing(tmp_path):
    turned = lambda x, y: (3 - y, 2 + x)  # A quarter turn and a shift.
    path = tmp_path / "field-map.json"
    cameras = {n: dict(zip("xy", turned(*c.position[:2]))) for n, c in pretend.CAMERAS.items()}
    path.write_text(
        json.dumps({"perimeter": [{"x": 0, "y": 0}, {"x": 5, "y": 0}, {"x": 0, "y": 5}], "cameras": cameras})
    )
    put, corners = drawing(pretend.CAMERAS, path)
    assert np.allclose(put(1, 2), turned(1, 2)) and corners[1] == [5, 0]
    path.write_text(json.dumps({"perimeter": [], "cameras": {"one": {"x": 0, "y": 0}}}))
    put, corners = drawing(pretend.CAMERAS, path)
    assert put(1, 2) == (1, 2) and corners is None, "one camera does not say how the drawing is turned"


def test_floor_seen_without_a_drawing():
    edge = np.array(floor_seen(pretend.CAMERAS), np.float32)
    assert cv2.pointPolygonTest(edge, (0.0, 0.0), False) > 0 and cv2.pointPolygonTest(edge, (-9.0, 0.0), False) < 0


def test_films_of_a_recording(tmp_path):
    for name in ("one.mp4", "one-2.mp4", "other.mp4"):
        (tmp_path / name).write_bytes(b"")
    cameras = [
        {"name": "one", "file": "/recordings/a%20b/one.mp4", "starts_at": 0.5},
        {"name": "one", "file": "/recordings/a%20b/one-2.mp4", "starts_at": 9},
        {"name": "two", "file": "/recordings/a%20b/gone.mp4", "starts_at": 0},
        {"name": "other", "file": "/recordings/a%20b/other.mp4", "starts_at": 0},
    ]
    (tmp_path / "recording.json").write_text(json.dumps({"cameras": cameras}))
    films, _ = films_of(tmp_path, pretend.CAMERAS, 100)
    assert films == {"one": [(tmp_path / "one.mp4", 100.5), (tmp_path / "one-2.mp4", 109)]}


if __name__ == "__main__":
    cases = [CASES[int(i)] for i in sys.argv[1:]] or CASES
    with ProcessPoolExecutor(4) as pool:
        for case, got in zip(cases, pool.map(job, cases)):
            print(case, {k: round(v, 2) for k, v in got.items()}, flush=True)
