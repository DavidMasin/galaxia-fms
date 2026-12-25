"""python test_positions.py"""

import math
import unittest

import cv2
import numpy as np

import positions as p

SIZE, THICK, IMAGE = 0.36, 0.005, (1280, 720)


def looking(place, at):
    """camera_from_world for a camera at place that looks at a point, level."""
    forward = np.subtract(at, place) / np.linalg.norm(np.subtract(at, place))
    right = np.cross(forward, [0, 0, 1])
    right /= np.linalg.norm(right)
    rotation = np.array([right, np.cross(forward, right), forward])
    return p.transform(rotation, -rotation @ place)


def board_at(x, y, turn, lean=8):
    """world_from_board: standing on the floor, front towards `turn` degrees, leaning back a little."""
    turn, lean = math.radians(turn), math.radians(lean)
    out = np.array([math.cos(turn) * math.cos(lean), math.sin(turn) * math.cos(lean), math.sin(lean)])
    right = np.array([-math.sin(turn), math.cos(turn), 0])
    up = np.cross(out, right)
    return p.transform(np.column_stack([right, up, out]), np.array([x, y, 0]) + up * SIZE / 2)


TRUE = {"a": (looking((-6, -3, 2.4), (0, 0, 0)), 933.0), "b": (looking((-5.5, 3.5, 2.6), (1, 0, 0)), 1430.0),
        "c": (looking((6.5, 0.5, 2.2), (0, 0, 0)), 1400.0)}
SPOTS = [board_at(x, y, turn) for x, y, turn in [
    (0, 0, 170), (1.5, 1, 200), (-1.5, -1, 150), (0.5, -1.5, 185), (-1, 1.2, 160), (2.2, 0, 175), (-2, 0.3, 190),
    (1, -0.6, 210)]]


def sightings(noise=0.4, seed=1):
    random = np.random.default_rng(seed)
    result = []
    for spot, board in enumerate(SPOTS):
        for name, (pose, focal) in TRUE.items():
            facing = (np.linalg.inv(pose)[:3, 3] - board[:3, 3]) @ board[:3, 2]
            tag = p.FRONT if facing > 0 else p.BACK
            corners = p.project(p.board_corners(tag, SIZE, THICK), pose @ board, focal, IMAGE)
            if (corners > 0).all() and (corners < IMAGE).all():
                result.append({"camera": name, "spot": spot, "tag": tag,
                               "corners": corners + random.normal(0, noise, (4, 2))})
    return result


def cameras(focals):
    return {name: {"size": IMAGE, "focal": focals.get(name, p.focal_from(60, 1280)), "known": name in focals}
            for name in TRUE}


class Test(unittest.TestCase):
    def check(self, result, within):
        real = {name: np.linalg.inv(pose)[:3, 3] for name, (pose, _) in TRUE.items()}
        for a in TRUE:
            self.assertAlmostEqual(result["cameras"][a]["position"][2], real[a][2], delta=within)
            for b in TRUE:
                got = np.linalg.norm(np.subtract(result["cameras"][a]["position"], result["cameras"][b]["position"]))
                self.assertAlmostEqual(got, np.linalg.norm(real[a] - real[b]), delta=within, msg=f"{a}-{b}")

    def test_known_lenses(self):
        for seed in range(4):
            self.check(p.solve(cameras({n: f for n, (_, f) in TRUE.items()}), sightings(seed=seed), SIZE, THICK), 0.15)

    def test_unknown_lenses(self):
        for seed in range(4):
            result = p.solve(cameras({}), sightings(seed=seed), SIZE, THICK)
            self.check(result, 0.4)

    def test_cameras_that_share_nothing(self):
        apart = [s for s in sightings() if (s["camera"] == "a") == (s["spot"] < 4)]
        with self.assertRaises(SystemExit):
            p.solve(cameras({}), apart, SIZE, THICK)

    def test_tags_in_a_picture(self):
        """The corners that the detector gives are in the order that board_corners has, on both sides."""
        pose, focal = TRUE["a"]
        for turn, tag in ((200, p.FRONT), (20, p.BACK)):
            board = board_at(-1, -0.5, turn)
            corners = p.project(p.board_corners(tag, SIZE, THICK), pose @ board, focal, IMAGE).astype(np.float32)
            cells = 40
            sheet = np.full((10 * cells, 10 * cells), 255, np.uint8)
            sheet[cells:9 * cells, cells:9 * cells] = cv2.aruco.generateImageMarker(p.DICTIONARY, tag, 8 * cells)
            edge = np.array([[1, 1], [9, 1], [9, 9], [1, 9]], np.float32) * cells - 0.5
            big = cv2.warpPerspective(sheet, cv2.getPerspectiveTransform(edge, (corners + 0.5) * 4 - 0.5),
                                      (IMAGE[0] * 4, IMAGE[1] * 4), borderValue=120)
            picture = cv2.GaussianBlur(cv2.resize(big, IMAGE, interpolation=cv2.INTER_AREA), (3, 3), 0)
            found = p.find_tags(picture, p.make_detector())
            self.assertEqual(list(found), [tag])
            self.assertLess(np.abs(found[tag] - corners).max(), 0.8)

    def test_still(self):
        still, there = p.Still(needed=3), np.zeros((4, 2))
        for i in range(3):
            still.add("a", {0: there + i * 5})
            still.add("b", {})
        self.assertIsNone(still.spot())
        for _ in range(3):
            still.add("a", {0: there})
            still.add("b", {1: there + 9})
        self.assertEqual({c: tag for c, (tag, _) in still.spot().items()}, {"a": 0, "b": 1})


if __name__ == "__main__":
    unittest.main()
