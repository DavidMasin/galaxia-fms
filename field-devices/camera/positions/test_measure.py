"""python test_measure.py"""

import json
import math
import pathlib
import tempfile
import unittest
import urllib.error
import urllib.request

import cv2
import numpy as np

import measure
import person
from test_person import HEIGHT, SIZE, TRUE, sightings

CROSSES = {100 + i: np.array([[3.2 + 0.4 * i, 0.3 + 0.35 * (i % 3), 0]]) for i in range(8)}


def crosses(noise=0.7):
    random = np.random.default_rng(3)
    for spot, place in CROSSES.items():
        for name, camera in TRUE.items():
            pixel = person.project(place, camera, SIZE)[0]
            if (pixel > 5).all() and (pixel < np.array(SIZE) - 5).all():
                yield name, spot, (pixel + random.normal(0, noise, 2)).tolist()


class Test(unittest.TestCase):
    def setUp(self):
        kept = tempfile.TemporaryDirectory()
        self.addCleanup(kept.cleanup)
        self.folder, self.out = pathlib.Path(kept.name) / "in", pathlib.Path(kept.name) / "out"
        self.folder.mkdir()
        for name in TRUE:
            cv2.imwrite(str(self.folder / f"camera-{name}.jpg"), np.full((720, 1280, 3), 90, np.uint8))

    def measuring(self):
        return measure.Measuring(self.folder, self.out, "127.0.0.1:9")

    def test_from_nothing_to_positions(self):
        measuring = self.measuring()
        self.assertIn("how tall", measuring.state()["advice"])
        apart = {f"{a},{b}": float(np.linalg.norm(TRUE[a][:3] - TRUE[b][:3])) for a, b in ("ab", "bc")}
        measuring.measure({"height": HEIGHT, "up": {n: float(TRUE[n][2]) for n in TRUE}, "apart": dict(apart, **{"a,c": ""})})
        self.assertIn("5 more are needed", measuring.state()["advice"])
        for sight in sightings(5, 1):
            if sight["spot"] < 7:
                measuring.sizes[sight["camera"]] = SIZE
                measuring.sightings.append(dict(sight, spot=sight["spot"] + 1, foot=sight["foot"].tolist(),
                                                head=None if sight["head"] is None else sight["head"].tolist()))
        for name, spot, pixel in crosses():
            measuring.mark(name, spot, pixel)
        with self.assertRaises(ValueError):  # Not before it is worked out.
            measuring.save()
        self.assertTrue(measuring.solve())
        self.assertFalse(measuring.solve())
        state = measuring.state()
        self.assertTrue(state["done"], state["advice"])
        measuring.save()
        cameras = json.loads((self.out / "positions.json").read_text())["cameras"]
        for a in TRUE:
            for b in TRUE:
                got = np.linalg.norm(np.subtract(cameras[a]["position"], cameras[b]["position"]))
                self.assertAlmostEqual(got, np.linalg.norm(TRUE[a][:3] - TRUE[b][:3]), delta=0.3)
        self.assertTrue((self.out / "map.png").exists())
        # A second time keeps the first, and a restart keeps what was collected.
        measuring.save()
        self.assertEqual(len(list(self.out.glob("positions-*.json"))), 1)
        again = self.measuring()
        self.assertEqual(again.sightings, measuring.sightings)
        self.assertEqual(again.measured, measuring.measured)
        again.leave_out("1:a")
        self.assertEqual(len(again.used()), len(again.sightings) - 1)
        again.leave_out("1:a")
        self.assertEqual(len(again.used()), len(again.sightings))

    def test_advice(self):
        def sights(**cameras):
            return [{"camera": name, "spot": spot} for name, spots in cameras.items() for spot in spots]
        tall = {"height": 1.8}
        self.assertIn("Start the cameras", measure.advice(["a"], [], tall, None)[0])
        # c hangs on b, and b on a: a and c need not share anything.
        chain = sights(a=range(5), b=range(10), c=range(5, 10))
        good = {"cameras": {n: {"doubt": 0.1} for n in "abc"}}
        self.assertEqual(measure.advice(["a", "b", "c"], chain, tall, good)[1], True)
        text, done = measure.advice(["a", "b", "c"], sights(a=range(5), b=range(9), c=range(5, 9)), tall, good)
        self.assertIn("both b and c", text)
        self.assertIn("1 more is", text)
        self.assertFalse(done)
        good["cameras"]["c"]["doubt"] = 1.0
        self.assertIn("how high c hangs", measure.advice(["a", "b", "c"], chain, tall, good)[0])

    def test_walking(self):
        random = np.random.default_rng(1)
        measuring = self.measuring()

        def show(x, at):
            for name in TRUE:
                picture = np.full((720, 1280, 3), 110, np.uint8)
                if x:
                    cv2.rectangle(picture, (x, 260), (x + 50, 500), (40, 40, 160), -1)
                    cv2.circle(picture, (x + 25, 240), 20, (90, 120, 170), -1)
                path = self.folder / f"camera-{name}.jpg"
                cv2.imwrite(str(path), (picture + random.normal(0, 3, picture.shape)).clip(0, 255).astype(np.uint8))
                import os
                os.utime(path, (at, at))
            measuring.look()

        measuring.start()
        self.assertIn("out of the pictures", measuring.state()["advice"])
        for at in range(8):
            show(None, 1000 + at)
        for at in range(5):
            show(400, 1010 + at)
        for at in range(5):
            show(800, 1020 + at)
        self.assertEqual({s["spot"] for s in measuring.sightings}, {1, 2})
        self.assertIn("Place 2: seen by a, b, c", [one["text"] for one in measuring.state()["said"]])
        # A second walk goes on with the numbers.
        measuring.start()
        self.assertEqual(measuring.watcher.spot, 2)

    def test_page(self):
        server = measure.serve(self.measuring(), 0)
        self.addCleanup(server.shutdown)
        port = server.server_address[1]
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

        def ask(path, body=None, **headers):
            request = urllib.request.Request(f"http://127.0.0.1:{port}{path}", body, headers)
            try:
                return opener.open(request).status
            except urllib.error.HTTPError as problem:
                problem.close()
                return problem.code
        self.assertEqual(ask("/"), 200)
        self.assertEqual(ask("/picture/a"), 200)
        self.assertEqual(ask("/picture/nobody"), 404)
        self.assertEqual(ask("/picture/..%2f..%2fetc"), 404)
        self.assertEqual(ask("/state.json", Host="evil.example"), 403)
        sends = {"Content-Type": "application/json"}
        self.assertEqual(ask("/mark", b'{"camera": "a", "spot": 100, "pixel": [5, 5]}', **sends), 200)
        self.assertEqual(ask("/mark", b'{"camera": "a", "spot": 100, "pixel": [5000, 5]}', **sends), 400)
        self.assertEqual(ask("/mark", b'{"camera": "../a", "spot": 100, "pixel": [5, 5]}', **sends), 400)
        self.assertEqual(ask("/measured", b'{"height": 190}', **sends), 400)
        self.assertEqual(ask("/start", b"{}"), 415)


if __name__ == "__main__":
    unittest.main()
