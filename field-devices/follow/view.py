"""The cameras: their live video, and where on the floor a point in a picture is."""

import datetime
import json
import pathlib
import threading
import time
import urllib.request

import numpy as np


class Camera:
    """A camera whose place is known, as galaxia-cameras/positions/positions.py writes it. World: metres, z up from the
    floor. Camera: x to the right, y down, z forward."""

    def __init__(self, name, position, rotation, focal, size):
        self.name = name
        self.position = np.asarray(position, float)
        self.rotation = np.asarray(rotation, float)  # World from camera.
        self.focal, self.size = float(focal), tuple(size)

    def rays(self, pixels):
        """Unit directions in the world of points in the picture."""
        pixels = np.atleast_2d(np.asarray(pixels, float))
        middle = np.array(self.size) / 2
        directions = np.column_stack([(pixels - middle) / self.focal, np.ones(len(pixels))]) @ self.rotation.T
        return directions / np.linalg.norm(directions, axis=1, keepdims=True)

    def at_height(self, pixels, height=0.0):
        """Where the points are if they are at this height. NaN where the camera looks past it."""
        rays = self.rays(pixels)
        with np.errstate(divide="ignore", invalid="ignore"):
            along = (height - self.position[2]) / rays[:, 2]
            result = self.position + rays * along[:, None]
        result[~((along > 0) & (along < 60))] = np.nan
        return result

    def project(self, points):
        """Where world points are in the picture, and how far in front of the camera."""
        local = (np.atleast_2d(np.asarray(points, float)) - self.position) @ self.rotation
        depth = local[:, 2]
        return local[:, :2] / np.maximum(depth, 1e-3)[:, None] * self.focal + np.array(self.size) / 2, depth

    def moved(self, way):
        """The same camera, moved over the floor."""
        return Camera(self.name, self.position + [*way, 0.0], self.rotation, self.focal, self.size)

    def scaled(self, size):
        """The same camera for pictures of another size."""
        if tuple(size) == self.size:
            return self
        return Camera(self.name, self.position, self.rotation, self.focal * size[0] / self.size[0], size)


def load_cameras(path):
    data = json.loads(pathlib.Path(path).read_text())
    if not data.get("level"):
        raise SystemExit(f"{path} does not know where the floor is. Measure the cameras again, with the boards spread "
                         "over the floor.")
    return {name: Camera(name, c["position"], c["rotation"], c["focal"], c["size"])
            for name, c in data["cameras"].items()}


class Times(threading.Thread):
    """When the pictures were taken. The receiver works out for each camera when the time 0 in its video was. An older
    receiver does not say it; then nothing is known here, and a picture counts from when it came."""

    SURE = 1.5  # Seconds after a video began here until what the receiver says is about this video, not the one before.

    def __init__(self, server):
        super().__init__(daemon=True)
        self.address = f"http://{server}/cameras.json"
        self.zeros = {}  # Camera -> (when the time 0 in its video was, when that was learned), both monotonic.

    def run(self):
        # The receiver is on this computer, so a proxy that Windows knows of has no part in it.
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        while True:
            try:
                with opener.open(self.address, timeout=2) as answer:
                    self.learn(json.load(answer), time.monotonic(), time.time())
            except (OSError, ValueError, KeyError, TypeError, AttributeError):
                pass  # What is known stays right for as long as the same video goes on.
            time.sleep(1)

    def learn(self, answer, now, clock):
        """now and clock: the same moment on the monotonic clock and on the one that people read."""
        for camera in answer["cameras"]:
            if zero := camera.get("video_zero"):
                self.zeros[camera["name"]] = now - (clock - datetime.datetime.fromisoformat(zero).timestamp()), now

    def taken(self, name, began, came, at):
        """When a picture was taken that came just now and has the time at in its video. Without knowing: when it came.
        began: when this video began to come."""
        zero, learned = self.zeros.get(name, (0, -float("inf")))
        if at is None or learned < began + self.SURE:
            return came
        return min(zero + at, came)


class Video(threading.Thread):
    """Reads one camera's live video from galaxia-camera and keeps only the newest picture."""

    def __init__(self, name, server, times):
        super().__init__(daemon=True)
        self.name_, self.address, self.times = name, f"http://{server}/video/{name}", times
        self.lock = threading.Lock()
        self.newest = None  # (time it came, picture, time it was taken)

    def latest(self):
        with self.lock:
            return self.newest

    def run(self):
        import av
        while True:
            try:
                began = time.monotonic()
                # Without these, the reader first collects seconds of video to look at.
                with av.open(self.address, format="mp4", timeout=5,
                             options={"fflags": "nobuffer", "probesize": "4096", "analyzeduration": "0"}) as video:
                    video.streams.video[0].codec_context.flags |= av.codec.context.Flags.low_delay
                    video.streams.video[0].thread_type = "NONE"
                    for frame in video.decode(video=0):
                        picture = frame.to_ndarray(format="bgr24")
                        came = time.monotonic()
                        with self.lock:
                            self.newest = (came, picture, self.times.taken(self.name_, began, came, frame.time))
            except (av.error.FFmpegError, OSError, IndexError):
                pass
            time.sleep(1)
