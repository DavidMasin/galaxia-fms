"""Finds where the field cameras are relative to each other, from boards with an AprilTag on each side.

    python positions.py collect          watches the cameras while the boards are carried from spot to spot
    python positions.py solve            works out the positions and draws positions.png

FRC field tags do, and so do the sheets in tags.pdf. A board is given by its two tags, such as --pair 1,2.

Cameras that never see each other's tag can still be placed, as long as each shares a few spots with another one.
Needs opencv-contrib-python-headless, numpy and scipy. See README.md beside this file.
"""

import argparse
import json
import math
import pathlib
import sys
import time

import cv2
import numpy as np
from scipy.optimize import least_squares
from scipy.sparse.csgraph import breadth_first_order

FRONT, BACK = 0, 1  # A board's sides.
DICTIONARY = cv2.aruco.getPredefinedDictionary(cv2.aruco.DICT_APRILTAG_36h11)
DEFAULT_FOV = 60.0  # Degrees across, for a camera whose lens is not given. It is then worked out with the rest.


# --- Geometry -------------------------------------------------------------------------------------------------------

def transform(rotation, translation):
    result = np.eye(4)
    result[:3, :3] = rotation if np.shape(rotation) == (3, 3) else cv2.Rodrigues(np.asarray(rotation, float))[0]
    result[:3, 3] = np.ravel(translation)
    return result


def split(matrix):
    return np.concatenate([cv2.Rodrigues(matrix[:3, :3])[0].ravel(), matrix[:3, 3]])


def join(six):
    return transform(six[:3], six[3:])


def board_corners(tag, size, thickness):
    """The tag's corners on the board: x to the right and y up seen from the front, z towards the viewer."""
    half = size / 2
    corners = np.array([[-half, half, 0], [half, half, 0], [half, -half, 0], [-half, -half, 0]])
    if tag == BACK:
        corners = corners * [-1, 1, 1] - [0, 0, thickness]
    return corners


def project(points, camera_from_points, focal, image_size):
    points = points @ camera_from_points[:3, :3].T + camera_from_points[:3, 3]
    depth = np.maximum(points[:, 2:], 1e-3)  # Behind the camera: a huge error, not a division by zero.
    return points[:, :2] / depth * focal + np.asarray(image_size) / 2


def board_poses(seen, tag, size, thickness, focal, image_size):
    """Where the board can be for this camera. A small flat tag usually has two answers that look nearly the same."""
    matrix = np.array([[focal, 0, image_size[0] / 2], [0, focal, image_size[1] / 2], [0, 0, 1]])
    tag_corners = board_corners(FRONT, size, 0)
    count, rotations, translations, _ = cv2.solvePnPGeneric(
        tag_corners, np.asarray(seen, float).reshape(-1, 1, 2), matrix, None, flags=cv2.SOLVEPNP_IPPE_SQUARE)
    to_tag = np.eye(4)
    if tag == BACK:
        to_tag = np.linalg.inv(transform(np.diag([-1.0, 1.0, -1.0]), [0, 0, -thickness]))
    return [transform(rotations[i], translations[i]) @ to_tag for i in range(count)]


# --- Solving --------------------------------------------------------------------------------------------------------

def first_guess(cameras, sightings, size, thickness):
    """Places every camera from the first one, by the answer that the spots shared with a neighbour agree on."""
    names = list(cameras)
    poses = {(s["camera"], s["spot"]): board_poses(
        s["corners"], s["tag"], size, thickness, cameras[s["camera"]]["focal"], cameras[s["camera"]]["size"])
        for s in sightings}
    seen = {(s["camera"], s["spot"]): s for s in sightings}
    shared = np.zeros((len(names), len(names)))
    links = {}
    for i, a in enumerate(names):
        for j, b in enumerate(names):
            spots = [spot for (camera, spot) in poses if camera == a and (b, spot) in poses]
            if i == j or not spots:
                continue
            best = (math.inf, None)
            for spot in spots:
                for pose_a in poses[a, spot]:
                    for pose_b in poses[b, spot]:
                        b_from_a = pose_b @ np.linalg.inv(pose_a)
                        errors = []
                        for other in spots:
                            sight = seen[b, other]
                            points = board_corners(sight["tag"], size, thickness)
                            errors.append(min(np.linalg.norm(project(
                                points, b_from_a @ pose, cameras[b]["focal"], cameras[b]["size"]) - sight["corners"],
                                axis=1).mean() for pose in poses[a, other]))
                        best = min(best, (float(np.median(errors)), b_from_a), key=lambda item: item[0])
            links[i, j] = best[1]
            shared[i, j] = len(spots)
    order, before = breadth_first_order((shared > 0).astype(int), 0, directed=False)
    missing = [name for i, name in enumerate(names) if i not in order]
    if missing:
        raise SystemExit(f"No spot joins these cameras to {names[0]}: {', '.join(missing)}. "
                         "Put the board where two cameras see it at the same time, and collect again.")
    camera_from_world = {0: np.eye(4)}
    for i in order[1:]:
        camera_from_world[i] = links[before[i], i] @ camera_from_world[before[i]]
    boards = {}
    for spot in {s["spot"] for s in sightings}:
        best = (math.inf, None)
        watching = [s for s in sightings if s["spot"] == spot]
        for sight in watching:
            for pose in poses[sight["camera"], spot]:
                board = np.linalg.inv(camera_from_world[names.index(sight["camera"])]) @ pose
                error = sum(np.linalg.norm(project(
                    board_corners(s["tag"], size, thickness), camera_from_world[names.index(s["camera"])] @ board,
                    cameras[s["camera"]]["focal"], cameras[s["camera"]]["size"]) - s["corners"], axis=1).mean()
                            for s in watching)
                best = min(best, (error, board), key=lambda item: item[0])
        boards[spot] = best[1]
    return {name: camera_from_world[i] for i, name in enumerate(names)}, boards


def solve(cameras, sightings, size, thickness, below=0.0):
    """The cameras' places in metres. cameras: name -> {size: [w, h], focal, known}; sightings: camera, spot, tag, corners."""
    cameras = {name: camera for name, camera in cameras.items() if any(s["camera"] == name for s in sightings)}
    if len(cameras) < 2:
        raise SystemExit("At least two cameras have to see the board.")
    names = list(cameras)
    best = None
    # A wrong first guess of the lenses can lead the search astray, so a few are tried where they are not known.
    for scale in (1.0, 0.85, 1.18):
        guess = {name: dict(camera, focal=camera["focal"] * (1 if camera["known"] else scale))
                 for name, camera in cameras.items()}
        camera_guess, board_guess = first_guess(guess, sightings, size, thickness)
        spots = sorted(board_guess)
        start = np.concatenate([[math.log(guess[n]["focal"]) for n in names]] +
                               [split(camera_guess[n]) for n in names[1:]] + [split(board_guess[s]) for s in spots])
        count = len(names)

        def unpack(x):
            focals = np.exp(x[:count])
            sixes = x[count:].reshape(-1, 6)
            poses = [np.eye(4)] + [join(six) for six in sixes[:count - 1]]
            return focals, poses, {spot: join(six) for spot, six in zip(spots, sixes[count - 1:])}

        def errors(x):
            focals, poses, boards = unpack(x)
            result = []
            for s in sightings:
                i = names.index(s["camera"])
                result.append((project(board_corners(s["tag"], size, thickness), poses[i] @ boards[s["spot"]],
                                       focals[i], cameras[s["camera"]]["size"]) - s["corners"]).ravel())
            # The lens stays near what is known of it: 1 % when given, 15 % when only guessed. In pixels like the rest.
            for i, name in enumerate(names):
                doubt = 0.01 if cameras[name]["known"] else 0.15
                result.append([(x[i] - math.log(cameras[name]["focal"])) / doubt])
            return np.concatenate(result)

        found = least_squares(errors, start, loss="soft_l1", x_scale="jac", max_nfev=200)
        if best is None or found.cost < best[0].cost:
            best = (found, *unpack(found.x))
    found, focals, poses, boards = best
    residuals = errors(found.x)[:len(sightings) * 8].reshape(-1, 2)
    pixels = float(np.sqrt((residuals ** 2).sum(axis=1).mean()))

    floor = floor_from(boards, size / 2 + below, thickness, [np.linalg.inv(pose)[:3, 3] for pose in poses])
    result = {"pixels": pixels, "spots": len(boards), "level": floor is not None, "cameras": {}, "boards": {}}
    level = floor if floor is not None else np.eye(4)
    doubts = position_doubts(found, len(names), poses, max(pixels, 0.3))
    for i, name in enumerate(names):
        world_from_camera = level @ np.linalg.inv(poses[i])
        forward = world_from_camera[:3, 2]
        result["cameras"][name] = {
            "position": world_from_camera[:3, 3].tolist(),
            "rotation": world_from_camera[:3, :3].tolist(),
            "heading": math.degrees(math.atan2(forward[1], forward[0])),
            "down": -math.degrees(math.asin(np.clip(forward[2], -1, 1))),
            "focal": float(focals[i]),
            "size": list(cameras[name]["size"]),
            "doubt": doubts[i],
            "spots": sum(s["camera"] == name for s in sightings),
        }
    for spot, board in boards.items():
        result["boards"][str(spot)] = (level @ board)[:3, 3].tolist()
    return result


def position_doubts(found, count, poses, noise):
    """About how far off each camera's place can be, in metres (two standard deviations), beside the first camera's."""
    try:
        covariance = np.linalg.pinv(found.jac.T @ found.jac) * noise ** 2
    except np.linalg.LinAlgError:
        return [None] * count
    result = [0.0]
    for i in range(1, count):
        at = count + 6 * (i - 1)
        six = found.x[at:at + 6]
        centre = lambda v: -join(v)[:3, :3].T @ v[3:]
        slope = np.column_stack([(centre(six + step) - centre(six - step)) / 2e-6 for step in np.eye(6) * 1e-6])
        spread = slope @ covariance[at:at + 6, at:at + 6] @ slope.T
        result.append(float(2 * np.sqrt(np.linalg.eigvalsh(spread).max())))
    return result


def floor_from(boards, down, thickness, camera_places):
    """Turns the world so that z is the height over the floor. The board stands on the floor at every spot, so the
    middles of its lower edge lie in a plane beside the floor."""
    feet = np.array([(board @ [0, -down, -thickness / 2, 1])[:3] for board in boards.values()])
    if len(feet) < 3:
        return None
    middle = feet.mean(axis=0)
    _, spread, axes = np.linalg.svd(feet - middle)
    if spread[1] < 0.3:  # All spots on one line: the floor could turn about it.
        return None
    up = axes[2]
    if np.mean([(place - middle) @ up for place in camera_places]) < 0:
        up = -up
    along = camera_places[0] - middle
    along = along - (along @ up) * up
    along /= np.linalg.norm(along)
    rotation = np.array([-along, np.cross(up, -along), up])
    return transform(rotation, -rotation @ middle)


# --- Collecting -----------------------------------------------------------------------------------------------------

def make_detector():
    parameters = cv2.aruco.DetectorParameters()
    parameters.cornerRefinementMethod = cv2.aruco.CORNER_REFINE_SUBPIX
    parameters.minMarkerPerimeterRate = 0.01
    parameters.adaptiveThreshWinSizeMax = 53
    return cv2.aruco.ArucoDetector(DICTIONARY, parameters)


def find_tags(picture, detector):
    """The tags in a grey picture, as {id: corners}. Looks at larger copies too, for boards far away."""
    result = {}
    for scale in (1, 2, 3):
        grey = picture if scale == 1 else cv2.resize(picture, None, fx=scale, fy=scale, interpolation=cv2.INTER_CUBIC)
        corners, ids, _ = detector.detectMarkers(grey)
        for tag, four in zip([] if ids is None else ids.ravel(), corners):
            # Pixel centres are at whole numbers, also after making the picture larger.
            corners_here = (four.reshape(4, 2) + 0.5) / scale - 0.5
            # The corners of a small tag are finer in a larger copy, where its cells do not get into each other's way.
            if int(tag) not in result or np.linalg.norm(corners_here[0] - corners_here[1]) < 60:
                result[int(tag)] = corners_here
    return result


class Boards:
    """Gathers the spots. The pictures of different cameras are up to a second or so apart, so only a board that stands
    still is in the same place in all of them."""

    def __init__(self, pairs, needed=4, pixels=1.5, moved=6):
        self.needed, self.pixels, self.moved = needed, pixels, moved
        self.side = {tag: (f"{pair[0]}", side) for pair in pairs for side, tag in enumerate(pair)}
        self.recent = {}  # camera -> its last pictures' {board: (side, corners)}
        self.current = {}  # board -> [spot, {camera: (side, corners)}]
        self.count = 0

    def add(self, camera, tags):
        seen, twice = {}, set()
        for tag, corners in tags.items():
            board, side = self.side.get(tag, (f"{tag}", FRONT))
            if board in seen:
                twice.add(board)  # Both sides at once cannot be: one is a misreading.
            seen[board] = (side, corners)
        history = self.recent.setdefault(camera, [])
        history.append({board: sight for board, sight in seen.items() if board not in twice})
        del history[:-self.needed]

    def forget(self, camera):
        self.recent.pop(camera, None)

    def _still(self, camera, board):
        """The board's average corners in this camera; None while it moves, False when it is not in view."""
        history = self.recent[camera]
        sights = [pictures[board] for pictures in history if board in pictures]
        if not sights:
            return False
        if len(sights) < self.needed or len({side for side, _ in sights}) > 1:
            return None
        corners = np.array([corners for _, corners in sights])
        middle = corners.mean(axis=0)
        return None if np.abs(corners - middle).max() > self.pixels else (sights[0][0], middle)

    def news(self):
        """Boards that stand still somewhere new, or that one more camera sees now: [(spot, board, {camera: sight})]."""
        result = []
        for board in sorted({board for history in self.recent.values() for seen in history for board in seen}):
            sights = {camera: self._still(camera, board) for camera in self.recent}
            if any(sight is None for sight in sights.values()):
                continue
            sights = {camera: sight for camera, sight in sights.items() if sight}
            spot, before = self.current.get(board, (None, {}))
            both = set(sights) & set(before)
            same = bool(both) and all(sights[c][0] == before[c][0] and
                                      np.abs(sights[c][1] - before[c][1]).max() < self.moved for c in both)
            if same and set(sights) <= set(before):
                continue
            if same:
                sights = {**sights, **before}
            else:
                self.count += 1
                spot = self.count
            self.current[board] = [spot, sights]
            result.append((spot, board, sights))
        return result


def collect(options):
    folder = pathlib.Path(options.folder)
    detector = make_detector()
    pairs = [tuple(int(tag) for tag in pair.split(",")) for pair in options.pair or []]
    boards, spots, times, data = Boards(pairs), {}, {}, {"cameras": {}, "sightings": []}
    if options.add and pathlib.Path(options.data).exists():
        data = json.loads(pathlib.Path(options.data).read_text())
        for sight in data["sightings"]:
            spots.setdefault(sight["spot"], []).append(sight)
        boards.count = max(spots, default=0)
    print("Stand the boards on the floor and leave them still for about 8 seconds. Ctrl+C when done.", flush=True)
    end = time.time() + options.minutes * 60
    try:
        while time.time() < end:
            for path in sorted(folder.glob("camera-*.jpg")):
                name = path.stem.removeprefix("camera-")
                try:
                    changed = path.stat().st_mtime
                    if times.get(name) == changed:
                        continue
                    picture = cv2.imdecode(np.frombuffer(path.read_bytes(), np.uint8), cv2.IMREAD_GRAYSCALE)
                except OSError:
                    continue  # Being replaced; the next one comes in a second.
                if picture is None:
                    continue
                times[name] = changed
                data["cameras"][name] = {"size": [picture.shape[1], picture.shape[0]]}
                boards.add(name, find_tags(picture, detector))
            for name in [n for n in times if not (folder / f"camera-{n}.jpg").exists()]:
                times.pop(name)
                boards.forget(name)  # A camera that went off must not hold up the others.
            for spot, board, sights in boards.news():
                spots[spot] = [{"camera": camera, "spot": spot, "tag": side, "corners": corners.round(3).tolist()}
                               for camera, (side, corners) in sights.items()]
                data["sightings"] = [sight for group in spots.values() for sight in group]
                pathlib.Path(options.data).write_text(json.dumps(data))
                print(f"Spot {spot}, board {board}: seen by " + ", ".join(
                    f"{camera} ({np.linalg.norm(four[0] - four[1]):.0f} px)" for camera, (_, four) in sights.items()) +
                      ("" if len(sights) > 1 else "  <- only one camera, so this does not help yet"), flush=True)
            time.sleep(0.1)
    except KeyboardInterrupt:
        pass
    useful = sum(len(group) > 1 for group in spots.values())
    print(f"{useful} spots seen by two cameras or more, in {options.data}")


# --- Output ---------------------------------------------------------------------------------------------------------

def focal_from(fov, width):
    return width / 2 / math.tan(math.radians(fov) / 2)


def run_solve(options):
    data = json.loads(pathlib.Path(options.data).read_text())
    given = {}
    for item in options.fov or []:
        name, _, degrees = item.partition("=")
        given[name] = float(degrees)
    for name, camera in data["cameras"].items():
        camera["known"] = name in given
        camera["focal"] = focal_from(given.get(name, DEFAULT_FOV), camera["size"][0])
    many = {}
    for s in data["sightings"]:
        many.setdefault(s["spot"], []).append(s)
    sightings = [dict(s, corners=np.array(s["corners"])) for group in many.values() if len(group) > 1 for s in group]
    if not sightings:
        raise SystemExit("No spot was seen by two cameras at the same time.")
    result = solve(data["cameras"], sightings, options.size / 1000, options.thickness / 1000,
                   options.below / 1000)
    pathlib.Path(options.out + ".json").write_text(json.dumps(result, indent=2))
    print(f"{result['spots']} spots, typical error {result['pixels']:.2f} pixels"
          + ("" if result["level"] else "; the floor is not known, so heights are only from the first camera"))
    for name, camera in result["cameras"].items():
        x, y, z = camera["position"]
        print(f"{name}: x {x:.2f} m, y {y:.2f} m, height {z:.2f} m, looks {camera['down']:.0f} degrees down, "
              f"heading {camera['heading']:.0f}, {camera['spots']} spots, "
              f"{field_of_view(camera):.0f} degrees wide" + (f", within about {camera['doubt'] * 100:.0f} cm"
                                                             if camera["doubt"] else ""))
    names = list(result["cameras"])
    for i, a in enumerate(names):
        for b in names[i + 1:]:
            apart = np.subtract(result["cameras"][a]["position"], result["cameras"][b]["position"])
            print(f"{a} to {b}: {np.linalg.norm(apart):.2f} m")
    draw(result, options.out + ".png")


def field_of_view(camera):
    return math.degrees(2 * math.atan(camera["size"][0] / 2 / camera["focal"]))


def draw(result, path):
    """A map from above: each camera, the way it looks, and where the board stood."""
    places = [c["position"][:2] for c in result["cameras"].values()] + [b[:2] for b in result["boards"].values()]
    low, high = np.min(places, axis=0) - 1.5, np.max(places, axis=0) + 1.5
    scale = min(1400 / (high[0] - low[0]), 1000 / (high[1] - low[1]))
    width, height = ((high - low) * scale).astype(int)
    picture = np.full((height, width, 3), 250, np.uint8)
    at = lambda p: (int((p[0] - low[0]) * scale), int((high[1] - p[1]) * scale))
    text = lambda words, p, size=0.7: cv2.putText(picture, words, p, cv2.FONT_HERSHEY_SIMPLEX, size, (40, 40, 40), 2,
                                                 cv2.LINE_AA)
    for x in range(math.ceil(low[0]), math.floor(high[0]) + 1):
        cv2.line(picture, at((x, low[1])), at((x, high[1])), (225, 225, 225), 1)
    for y in range(math.ceil(low[1]), math.floor(high[1]) + 1):
        cv2.line(picture, at((low[0], y)), at((high[0], y)), (225, 225, 225), 1)
    for board in result["boards"].values():
        cv2.circle(picture, at(board), 6, (150, 150, 150), -1, cv2.LINE_AA)
    colours = [(200, 90, 20), (30, 120, 220), (60, 150, 40), (160, 50, 150)]
    for (name, camera), colour in zip(result["cameras"].items(), colours):
        place, half = np.array(camera["position"][:2]), field_of_view(camera) / 2
        for side in (-half, half):
            angle = math.radians(camera["heading"] + side)
            cv2.line(picture, at(place), at(place + 3 * np.array([math.cos(angle), math.sin(angle)])), colour, 2,
                     cv2.LINE_AA)
        cv2.circle(picture, at(place), 11, colour, -1, cv2.LINE_AA)
        x, y = at(place)
        text(f"{name}, {camera['position'][2]:.1f} m up", (min(max(x - 90, 10), width - 260), max(y - 22, 30)))
    text("One square is 1 metre", (10, height - 14), 0.6)
    cv2.imwrite(path, picture)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    home = pathlib.Path.home() / "Documents" / "field-cameras"
    collecting = commands.add_parser("collect")
    collecting.add_argument("--folder", default=str(home), help="where galaxia-camera keeps the pictures")
    collecting.add_argument("--pair", action="append", metavar="FRONT,BACK", help="a board's two tags, one per board")
    collecting.add_argument("--data", default="sightings.json")
    collecting.add_argument("--minutes", type=float, default=30)
    collecting.add_argument("--add", action="store_true", help="add to the spots collected before (cameras not moved)")
    solving = commands.add_parser("solve")
    solving.add_argument("--data", default="sightings.json")
    solving.add_argument("--size", type=float, default=165.1,
                         help="black square's side in mm: 165.1 for FRC tags, 360 for tags.pdf")
    solving.add_argument("--thickness", type=float, default=5, help="from the front paper to the back paper, in mm")
    solving.add_argument("--below", type=float, default=51, help="from the black square down to the floor, in mm")
    solving.add_argument("--fov", action="append", metavar="CAMERA=DEGREES", help="a lens that is known, across")
    solving.add_argument("--out", default="positions")
    options = parser.parse_args()
    {"collect": collect, "solve": run_solve}[options.command](options)


if __name__ == "__main__":
    sys.exit(main())
