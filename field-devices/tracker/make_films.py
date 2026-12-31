"""Makes films of a pretend field with a robot and balls, and the places of its cameras, to try the tracker without a tent.

  python make_films.py FOLDER [SECONDS]

FOLDER gets demo-1.mp4, demo-2.mp4, positions.json and field-map.json. No real field is in it. README.md says how to show
them with "galaxia-camera demo"."""

import json
import math
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "follow"))
import av
import cv2
import numpy as np
import pretend

LINE = 24.67  # Seconds for one round, so that a film can begin again where it ends.


def place(t):
    s = math.tau * t / LINE
    return 2.4 * math.sin(s), 1.14 * math.sin(2 * s), s


def ball(picture, camera, spot, radius=0.075, colour=(17, 194, 245)):
    (u, v), depth = [w[0] for w in camera.project([[*spot, radius]])]
    r = camera.focal * radius / depth
    if depth > 0.5 and r < u < camera.size[0] - r and r < v < camera.size[1] - r:
        cv2.circle(picture, (int(u), int(v)), max(1, round(r)), colour, -1, cv2.LINE_AA)


def make(folder, seconds=LINE, rate=15):
    folder.mkdir(parents=True, exist_ok=True)
    random = np.random.default_rng(3)
    balls = np.column_stack([random.uniform(-3.2, 3.2, 25), random.uniform(-2.4, 2.4, 25)])
    places, drawn = {}, {}
    for i, camera in enumerate(pretend.CAMERAS.values()):
        name = f"demo-{i + 1}"
        places[name] = {
            "position": camera.position.tolist(),
            "rotation": camera.rotation.tolist(),
            "focal": camera.focal,
            "size": list(camera.size),
        }
        drawn[name] = {"x": camera.position[0] + 6.5, "y": camera.position[1] + 4}
        floor = pretend.floor_picture(camera, i)
        with av.open(str(folder / f"{name}.mp4"), "w") as film:
            stream = film.add_stream("libx264", rate=rate, options={"preset": "veryfast", "g": str(rate)})
            context = stream.codec_context
            context.width, context.height, context.pix_fmt = *camera.size, "yuv420p"
            for n in range(round(seconds * rate)):
                picture = floor.copy()
                # The floor is empty for a moment, as the tracker likes it best.
                if n >= 2 * rate:
                    x, y, turn = place(n / rate)
                    for spot in balls:
                        if math.dist(spot, (x, y)) > 0.6:
                            ball(picture, camera, spot)
                    pretend.draw_box(picture, camera, (x, y), turn, 0.36, 0.45, (40, 40, 200))
                film.mux(stream.encode(av.VideoFrame.from_ndarray(picture, format="bgr24")))
            film.mux(stream.encode())
    corners = [[0, 0], [11, 0], [11, 8], [0, 8]]
    (folder / "positions.json").write_text(json.dumps({"level": True, "cameras": places}))
    (folder / "field-map.json").write_text(
        json.dumps({"perimeter": [{"x": x, "y": y} for x, y in corners], "cameras": drawn})
    )


if __name__ == "__main__":
    make(pathlib.Path(sys.argv[1]), *[float(q) for q in sys.argv[2:]])
