"""python test_person.py"""

import math
import unittest

import cv2
import numpy as np

import person

SIZE, HEIGHT = [1280, 720], 1.8
# x, y, height, heading, down, roll, focal: two at one end, one opposite with a narrow lens.
TRUE = {"a": [0, -1.7, 2.8, 0.15, 0.6, 0.02, 930], "b": [0, 1.7, 2.8, -0.15, 0.62, -0.03, 1000],
        "c": [9, 0.5, 2.0, math.pi, 0.35, 0.0, 1300]}
TRUE = {name: np.array(c[:6] + [math.log(c[6])]) for name, c in TRUE.items()}


def sightings(noise, seed):
    random = np.random.default_rng(seed)
    result = []
    for spot in range(14):
        x, y = random.uniform(2.5, 7.5), random.uniform(-2.5, 2.5)
        for name, camera in TRUE.items():
            foot, head = person.project(np.array([[x, y, 0], [x, y, HEIGHT]]), camera, SIZE)
            inside = [(p > 5).all() and (p < np.array(SIZE) - 5).all() for p in (foot, head)]
            if inside[0]:
                result.append({"camera": name, "spot": spot, "foot": foot + random.normal(0, noise, 2),
                               "head": head + random.normal(0, noise, 2) if inside[1] else None})
    return result


class Test(unittest.TestCase):
    def check(self, seeds, within, **measured):
        for seed in seeds:
            result = person.solve({n: SIZE for n in TRUE}, sightings(5, seed), HEIGHT, **measured)["cameras"]
            for a in TRUE:
                self.assertAlmostEqual(result[a]["position"][2], TRUE[a][2], delta=within)
                self.assertAlmostEqual(result[a]["down"], math.degrees(TRUE[a][4]), delta=5)
                turn = result[a]["heading"] - result["a"]["heading"] - math.degrees(TRUE[a][3] - TRUE["a"][3])
                self.assertAlmostEqual((turn + 180) % 360 - 180, 0, delta=6)
                for b in TRUE:
                    got = np.linalg.norm(np.subtract(result[a]["position"], result[b]["position"]))
                    self.assertAlmostEqual(got, np.linalg.norm(TRUE[a][:3] - TRUE[b][:3]), delta=within)

    def test_measured(self):
        """The tape measure is 2 cm off."""
        self.check(range(2), 0.15, up={n: TRUE[n][2] + 0.02 for n in TRUE},
                   apart={(a, b): np.linalg.norm(TRUE[a][:3] - TRUE[b][:3]) - 0.02 for a, b in ("ab", "ac", "bc")})

    def test_marks(self):
        """Few places, but crosses of tape on the floor that several cameras see."""
        random = np.random.default_rng(3)
        crosses = {100 + i: np.array([[3.2 + 0.4 * i, 0.3 + 0.05 * i, 0]]) for i in range(8)}
        sights = [s for s in sightings(5, 1) if s["spot"] < 7]
        for spot, place in crosses.items():
            for name, camera in TRUE.items():
                pixel = person.project(place, camera, SIZE)[0]
                if (pixel > 5).all() and (pixel < np.array(SIZE) - 5).all():
                    sights.append({"camera": name, "spot": spot, "mark": True, "head": None,
                                   "foot": pixel + random.normal(0, 0.7, 2)})
        result = person.solve({n: SIZE for n in TRUE}, sights, HEIGHT, up={n: TRUE[n][2] for n in TRUE},
                              between={(100, 107): float(np.linalg.norm(crosses[107] - crosses[100]))})["cameras"]
        for a in TRUE:
            for b in TRUE:
                got = np.linalg.norm(np.subtract(result[a]["position"], result[b]["position"]))
                self.assertAlmostEqual(got, np.linalg.norm(TRUE[a][:3] - TRUE[b][:3]), delta=0.3)

    def test_not_measured(self):
        self.check(range(1), 1.0)

    def test_find_person(self):
        random = np.random.default_rng(1)
        empty = np.full((720, 1280, 3), 110, np.uint8)
        cv2.rectangle(empty, (0, 0), (1280, 250), (190, 190, 180), -1)
        picture = empty.copy()
        cv2.rectangle(picture, (600, 260), (650, 420), (40, 40, 160), -1)
        cv2.circle(picture, (625, 240), 20, (90, 120, 170), -1)
        for x in (610, 640):
            cv2.line(picture, (x, 420), (x, 500), (30, 30, 30), 14)
        noisy = lambda p: (p + random.normal(0, 4, p.shape)).clip(0, 255).astype(np.uint8)
        foot, head = person.find_person(noisy(picture), noisy(empty))
        self.assertLess(np.linalg.norm(np.subtract(foot, (625, 505))), 9)
        self.assertLess(np.linalg.norm(np.subtract(head, (625, 220))), 9)
        self.assertIsNone(person.find_person(noisy(empty), noisy(empty)))


if __name__ == "__main__":
    unittest.main()
