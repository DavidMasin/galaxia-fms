"""Finds where the field cameras are relative to each other from one person who stands still in a dozen places. No tags.

    python person.py watch               notes each place where the person stands still, until Ctrl+C
    python person.py solve --height 1.80 works out the positions and draws positions.png

Start with nobody in view for 10 seconds. Then only one person walks about, and stands upright and still for about
6 seconds at each place, with feet and head in the pictures. The height is with shoes, in metres.
Less exact than the tags of positions.py, but a person is seen from much further away. See README.md beside this file.
"""

import argparse
import itertools
import json
import math
import pathlib
import sys
import time

import cv2
import numpy as np
from scipy.optimize import least_squares

import positions

STILL = 4  # Pictures, one a second.
PERSON, MARK = 5, 1.2  # How far off a foot or a head, and a point on the floor, usually is in the picture, in pixels.


# --- Solving --------------------------------------------------------------------------------------------------------
# A camera is x, y, height, heading, down, roll (metres and radians) and the logarithm of its focal length in pixels.

def world_from_camera(camera):
    heading, down, roll = camera[3:6]
    forward = np.array([math.cos(heading) * math.cos(down), math.sin(heading) * math.cos(down), -math.sin(down)])
    right = np.array([math.sin(heading), -math.cos(heading), 0.0])
    lower = np.cross(forward, right)
    return np.column_stack([math.cos(roll) * right + math.sin(roll) * lower,
                            math.cos(roll) * lower - math.sin(roll) * right, forward])


def project(points, camera, size):
    local = (points - camera[:3]) @ world_from_camera(camera)
    return local[:, :2] / np.maximum(local[:, 2:], 0.05) * math.exp(camera[6]) + np.asarray(size) / 2


def on_floor(pixel, camera, size):
    ray = world_from_camera(camera) @ [*((np.asarray(pixel) - np.asarray(size) / 2) / math.exp(camera[6])), 1.0]
    return camera[:2] + ray[:2] * camera[2] / max(-ray[2], 0.02)


def alone(sights, size, focal, up):
    """What one camera may be by itself, at 0, 0 and looking along x: one answer when it saw enough whole persons, else
    one for each of a few tilts. up is its height above the floor and how sure that is."""
    whole = [sight for sight in sights if sight["head"] is not None]

    def errors(x, down):
        camera = np.array([0, 0, x[0], 0, x[1], x[2], x[3]])
        result = []
        for sight in whole:
            place = on_floor(sight["foot"], camera, size)
            result.extend((project(np.array([[*place, sight["tall"]]]), camera, size)[0] - sight["head"]) / 3)
        return np.array(result + [x[2] / 0.1, (x[3] - math.log(focal)) / 0.2, (x[0] - up[0]) / up[1],
                                  (x[1] - down) / (3 if len(whole) >= 3 else 0.3)])
    tries = [least_squares(errors, [up[0], down, 0, math.log(focal)], loss="soft_l1", max_nfev=100, args=(down,),
                           bounds=([0.2, -0.3, -0.6, 5], [15, 1.4, 0.6, 9])) for down in (0.2, 0.4, 0.6, 0.8)]
    if len(whole) >= 3:
        tries = [min(tries, key=lambda found: found.cost)]
    return [np.array([0, 0, x[0], 0, x[1], x[2], x[3]]) for x in (found.x for found in tries)]


def join(guess, by, sizes):
    """Puts the cameras on one floor by turning and moving each until the places it shares with the others agree. Gives
    the cameras, the places and how badly they agree, in metres."""
    names = list(guess)
    cameras = {names[0]: guess[names[0]]}
    seen = {n: {spot: on_floor(s["foot"], guess[n], sizes[n]) for spot, s in by[n].items()} for n in names}
    places, misses = dict(seen[names[0]]), []
    while len(cameras) < len(names):
        name = max((n for n in names if n not in cameras), key=lambda n: len(set(by[n]) & set(places)))
        shared = sorted(set(by[name]) & set(places))
        if len(shared) < 3:
            raise SystemExit(f"{name} shares only {len(shared)} places with the others; it needs 3, better 6.")
        a, b = np.array([seen[name][s] for s in shared]), np.array([places[s] for s in shared])
        a0, b0 = a - a.mean(axis=0), b - b.mean(axis=0)
        turn = math.atan2((a0[:, 0] * b0[:, 1] - a0[:, 1] * b0[:, 0]).sum(), (a0 * b0).sum())
        rotation = np.array([[math.cos(turn), -math.sin(turn)], [math.sin(turn), math.cos(turn)]])
        move = (b - a @ rotation.T).mean(axis=0)
        misses.extend(np.linalg.norm(a @ rotation.T + move - b, axis=1))
        cameras[name] = np.array([*move, guess[name][2], turn, *guess[name][4:]])
        for spot, place in seen[name].items():
            places.setdefault(spot, rotation @ place + move)
    return cameras, places, float(np.mean(misses))


def solve(sizes, sightings, height, fov=None, up=None, apart=None, between=None):
    """sizes: camera -> [w, h]; sightings: camera, spot, foot and head in pixels, head None where the picture cuts it
    off. What was measured helps much: up: camera -> its height, apart: (camera, camera) -> metres from lens to lens,
    between: (spot, spot) -> metres on the floor. A sighting with "mark" true is not the person but a point on the floor,
    such as a cross of tape, that was found in several pictures; those are much finer than feet.
    The same result as positions.solve."""
    fov, up, apart, between = fov or {}, up or {}, apart or {}, between or {}
    sightings = [dict(s, tall=height) for s in sightings]
    names = [name for name in sizes if sum(s["camera"] == name for s in sightings) >= 3]
    if len(names) < 2:
        raise SystemExit("At least two cameras have to see the person in three places or more.")
    by = {name: {s["spot"]: s for s in sightings if s["camera"] == name} for name in names}
    known = [s for s in sightings if s["camera"] in names]
    apart = {pair: metres for pair, metres in apart.items() if set(pair) <= set(names)}
    focals = {name: positions.focal_from(fov.get(name, positions.DEFAULT_FOV), sizes[name][0]) for name in names}
    ups = {name: (up[name], 0.03) if name in up else (2.5, 1.0) for name in names}
    answers = [alone(list(by[name].values()), sizes[name], focals[name], ups[name]) for name in names]
    starts = []
    for guess in itertools.product(*answers):
        cameras, places, miss = join(dict(zip(names, guess)), by, sizes)
        miss += sum(abs(np.linalg.norm(cameras[a][:3] - cameras[b][:3]) - metres) for (a, b), metres in apart.items())
        starts.append((miss, cameras, places))
    starts.sort(key=lambda start: start[0])
    spots = sorted(starts[0][2])
    count = len(names)

    def unpack(x):
        cameras = {names[0]: np.array([0, 0, x[0], 0, x[1], x[2], x[3]])}
        for i, name in enumerate(names[1:]):
            cameras[name] = x[4 + 7 * i:11 + 7 * i]
        return cameras, dict(zip(spots, x[4 + 7 * (count - 1):-1].reshape(-1, 2))), x[-1]

    def errors(x):
        cameras, at, shoe = unpack(x)
        result = [[(shoe - 0.1) / 0.05]]
        for s in known:
            camera, foot = cameras[s["camera"]], at[s["spot"]]
            if not s.get("mark"):  # The picture shows the shoes' near edge, a little nearer to the camera than the body.
                towards = camera[:2] - foot
                foot = foot + shoe * towards / max(np.linalg.norm(towards), 0.01)
            body = np.array([[*foot, 0], [*at[s["spot"]], height]])
            seen = [s["foot"], s["foot"] if s["head"] is None else s["head"]]
            miss = (project(body, camera, sizes[s["camera"]]) - seen) / (MARK if s.get("mark") else PERSON)
            result.append((miss * [[1], [s["head"] is not None]]).ravel())
        for name in names:
            result.append([cameras[name][5] / 0.1, (cameras[name][2] - ups[name][0]) / ups[name][1],
                           (cameras[name][6] - math.log(focals[name])) / (0.02 if name in fov else 0.2)])
        for (a, b), metres in apart.items():
            result.append([(np.linalg.norm(cameras[a][:3] - cameras[b][:3]) - metres) / 0.03])
        for (a, b), metres in between.items():
            result.append([(np.linalg.norm(at[a] - at[b]) - metres) / 0.01])
        return np.concatenate(result)

    best = None
    for _, cameras, places in starts[:5]:
        start = np.concatenate([cameras[names[0]][[2, 4, 5, 6]]] + [cameras[n] for n in names[1:]] +
                               [places[s] for s in spots] + [[0.1]])
        found = least_squares(errors, start, loss="soft_l1", x_scale="jac", max_nfev=200)
        if best is None or found.cost < best.cost:
            best = found
    found = best
    cameras, at, _ = unpack(found.x)
    scales = np.repeat([MARK if s.get("mark") else PERSON for s in known], 2)
    ratios = np.linalg.norm(errors(found.x)[1:1 + 4 * len(known)].reshape(-1, 2), axis=1)
    misses = ratios * scales
    points = len(known) + sum(s["head"] is not None for s in known)
    pixels = float(np.sqrt((misses ** 2).sum() / points))
    covariance = np.linalg.pinv(found.jac.T @ found.jac) * max(math.sqrt((ratios ** 2).sum() / points), 1.0) ** 2
    result = {"pixels": pixels, "spots": len(spots), "level": True, "cameras": {},
              "boards": {str(s): [*map(float, p), 0.0] for s, p in at.items()},
              "misses": [{"camera": s["camera"], "spot": s["spot"], "pixels": round(float(misses[2 * i:2 * i + 2].max()), 1)}
                         for i, s in enumerate(known)]}
    for i, name in enumerate(names):
        camera = cameras[name]
        first = 4 + 7 * (i - 1)
        doubt = float(np.linalg.eigvalsh(covariance[first:first + 3, first:first + 3]).max()) if i else 0.0
        result["cameras"][name] = {
            "position": camera[:3].tolist(), "rotation": world_from_camera(camera).tolist(),
            "heading": math.degrees(camera[3]), "down": math.degrees(camera[4]), "focal": math.exp(camera[6]),
            "size": list(sizes[name]), "spots": len(by[name]), "doubt": 2 * math.sqrt(max(doubt, 0))}
    return result


# --- Watching -------------------------------------------------------------------------------------------------------

def find_person(picture, empty):
    """The feet's middle and the top of the head (None when cut off) by what differs from the empty field; or None."""
    height, width = picture.shape[:2]
    blur = lambda p: cv2.GaussianBlur(p, (7, 7), 0)
    changed = cv2.absdiff(blur(picture), blur(empty)).max(axis=2)
    mask = ((changed > 28) * 255).astype(np.uint8)
    mask = cv2.morphologyEx(mask, cv2.MORPH_OPEN, np.ones((3, 3), np.uint8))
    tall = max(9, height // 30)  # Joins the legs, the body and the head where the clothes look like the floor.
    mask = cv2.morphologyEx(mask, cv2.MORPH_CLOSE, np.ones((tall * 2, tall), np.uint8))
    count, labels, stats, _ = cv2.connectedComponentsWithStats(mask)
    if count < 2:
        return None
    best = 1 + int(np.argmax(stats[1:, cv2.CC_STAT_AREA]))
    x, y, w, h, area = stats[best]
    cut = y <= 2  # The head is above the picture; the feet still tell the place.
    if h < height / 14 or h < (0.6 if cut else 1.3) * w or area < 0.25 * w * h:
        return None
    if x <= 2 or x + w >= width - 2 or y + h >= height - 2:
        return None  # The feet may be outside the picture.
    rows, columns = np.nonzero(labels == best)
    part = max(2, h // 12)
    foot, head = columns[rows >= y + h - part], columns[rows <= y + part]
    return ([float(foot.min() + foot.max()) / 2, float(y + h - part / 4)],
            None if cut else [float(np.median(head)), float(y)])


class Watcher:
    """Learns the empty field from each camera's first pictures, then notes each place where the person stands still."""

    def __init__(self, folder, out):
        self.folder, self.out = pathlib.Path(folder), pathlib.Path(out)
        self.out.mkdir(parents=True, exist_ok=True)
        self.times, self.first, self.empty, self.recent, self.sizes, self.current = {}, {}, {}, {}, {}, {}
        self.sightings, self.spot = [], 0

    def step(self):
        """Looks at the new pictures and gives what there is to say about them."""
        news = []
        for path in sorted(self.folder.glob("camera-*.jpg")):
            name = path.stem.removeprefix("camera-")
            try:
                changed = path.stat().st_mtime
                if self.times.get(name) == changed:
                    continue
                picture = cv2.imdecode(np.frombuffer(path.read_bytes(), np.uint8), cv2.IMREAD_COLOR)
            except OSError:
                continue  # Being replaced; the next one comes in a second.
            if picture is None:
                continue
            self.times[name] = changed
            self.sizes[name] = [picture.shape[1], picture.shape[0]]
            if name not in self.empty:
                self.first.setdefault(name, []).append(picture)
                if len(self.first[name]) == 8:
                    self.empty[name] = np.median(np.array(self.first.pop(name)), axis=0).astype(np.uint8)
                    cv2.imwrite(str(self.out / f"empty-{name}.jpg"), self.empty[name])
                    news.append(f"{name} knows the empty field.")
                continue
            history = self.recent.setdefault(name, [])
            history.append((find_person(picture, self.empty[name]), picture))
            del history[:-STILL]
        for name in [n for n in self.recent if not (self.folder / f"camera-{n}.jpg").exists()]:
            self.recent.pop(name)  # A camera that went off does not see the person stand anywhere.
        return news + self.note()

    def note(self):
        standing = {}
        for name, history in self.recent.items():
            sights = [sight for sight, _ in history]
            if len(sights) < STILL or any(sight is None for sight in sights):
                continue
            whole = all(head is not None for _, head in sights)
            points = np.array([[foot, head if whole else foot] for foot, head in sights])
            tall = (points[:, 0, 1] - points[:, 1, 1]).mean() if whole else points[:, 0, 1].mean()
            if np.abs(points - np.median(points, axis=0)).max() < 0.04 * tall + 2:
                foot, head = np.median(points, axis=0)
                standing[name] = foot, head if whole else None, tall
        moved = [n for n in standing if n in self.current and
                 np.linalg.norm(standing[n][0] - self.current[n][0]) > 0.15 * standing[n][2] + 4]
        fresh = [n for n in standing if n not in self.current]
        if standing and (not self.current or moved):
            self.spot, self.current, fresh = self.spot + 1, {}, list(standing)
        for name in fresh:
            self.current[name] = standing[name]
            foot, head = (None if point is None else point.tolist() for point in standing[name][:2])
            self.sightings.append({"camera": name, "spot": self.spot, "foot": foot, "head": head})
            marked = self.recent[name][-1][1].copy()
            for point in filter(None, (foot, head)):
                cv2.circle(marked, tuple(int(v) for v in point), 6, (0, 0, 255), 2)
            cv2.imwrite(str(self.out / f"spot-{self.spot:02d}-{name}.jpg"), marked)
        return [f"Place {self.spot}: seen by {', '.join(self.current)}"] if fresh else []


def watch(options):
    watcher = Watcher(options.folder, options.out)
    print("Nobody in view for 10 seconds, please.", flush=True)
    end = time.time() + options.minutes * 60
    try:
        while time.time() < end:
            for text in watcher.step():
                print(text, flush=True)
                if watcher.sightings:
                    (watcher.out / "person.json").write_text(
                        json.dumps({"sizes": watcher.sizes, "sightings": watcher.sightings}, indent=1))
            time.sleep(0.1)
    except KeyboardInterrupt:
        pass


def run_solve(options):
    folder = pathlib.Path(options.out)
    data = json.loads((folder / "person.json").read_text())
    fov = {item.partition("=")[0]: float(item.partition("=")[2]) for item in options.fov or []}
    left_out = set(options.without or [])
    sightings = [s for s in data["sightings"] if f"{s['spot']}:{s['camera']}" not in left_out and
                 str(s["spot"]) not in left_out]
    up = {item.partition("=")[0]: float(item.partition("=")[2]) for item in options.up or []}
    apart = {tuple(item.partition("=")[0].split(",")): float(item.partition("=")[2]) for item in options.apart or []}
    between = {tuple(int(spot) for spot in item.partition("=")[0].split(",")): float(item.partition("=")[2])
               for item in options.between or []}
    for spot in {spot for pair in between for spot in pair} - {s["spot"] for s in sightings}:
        raise SystemExit(f"There is no place {spot}")
    for name in {*fov, *up, *(name for pair in apart for name in pair)} - set(data["sizes"]):
        raise SystemExit(f"There is no camera {name}: {', '.join(data['sizes'])}")
    result = solve(data["sizes"], sightings, options.height, fov, up, apart, between)
    (folder / "positions.json").write_text(json.dumps(result, indent=2))
    positions.draw(result, str(folder / "positions.png"))
    print(f"{result['spots']} places, typical error {result['pixels']:.1f} pixels")
    for name, c in result["cameras"].items():
        x, y, z = c["position"]
        print(f"{name}: x {x:.2f} m, y {y:.2f} m, height {z:.2f} m, looks {c['down']:.0f} degrees down, heading "
              f"{c['heading']:.0f}, {c['spots']} places, {positions.field_of_view(c):.0f} degrees wide, within about "
              f"{c['doubt'] * 100:.0f} cm")
    for miss in sorted(result["misses"], key=lambda m: -m["pixels"])[:5]:
        print(f"  off by {miss['pixels']} pixels: --without {miss['spot']}:{miss['camera']}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    watching, solving = commands.add_parser("watch"), commands.add_parser("solve")
    watching.add_argument("--folder", default=str(pathlib.Path.home() / "Documents" / "field-cameras"),
                          help="where galaxia-camera keeps the pictures")
    watching.add_argument("--minutes", type=float, default=20)
    solving.add_argument("--height", type=float, required=True, help="the person's height with shoes, in metres")
    solving.add_argument("--fov", action="append", metavar="CAMERA=DEGREES", help="a lens that is known, across")
    solving.add_argument("--up", action="append", metavar="CAMERA=METRES", help="a camera's measured height")
    solving.add_argument("--apart", action="append", metavar="CAMERA,CAMERA=METRES", help="measured from lens to lens")
    solving.add_argument("--between", action="append", metavar="PLACE,PLACE=METRES", help="measured along the floor")
    solving.add_argument("--without", action="append", metavar="PLACE[:CAMERA]", help="leave out a bad one")
    for command in (watching, solving):
        command.add_argument("--out", default="person", help="the folder for the places and the result")
    options = parser.parse_args()
    {"watch": watch, "solve": run_solve}[options.command](options)


if __name__ == "__main__":
    sys.exit(main())
