"""A pretend field for the tests: cameras, a person whose arms move, and a robot, as the cameras would see them."""

import math

import cv2
import numpy as np

import people as p
from view import Camera

AREA = [[-4, -3], [4, -3], [4, 3], [-4, 3]]


def camera(name, place, at, focal=950.0, size=(1280, 720)):
    forward = np.subtract(at, place) / np.linalg.norm(np.subtract(at, place))
    right = np.cross(forward, [0, 0, 1])
    right /= np.linalg.norm(right)
    return Camera(name, place, np.column_stack([right, np.cross(forward, right), forward]), focal, size)


# As in the tent: two cameras side by side on one wall, up high, that share only a strip of the floor.
CAMERAS = {"one": camera("one", (-6.2, -1.6, 3.6), (0, -1.9, 0), 800),
           "two": camera("two", (-6.2, 1.6, 3.6), (0, 1.9, 0), 800)}


class Body:
    def __init__(self, place, looks=0.0, height=1.75):
        self.place, self.looks, self.height = np.array(place, float), looks, height
        self.left = self.right = "hang"  # Or "up", or a spot on the floor to point at.

    def points(self):
        """The 26 points in the world."""
        h = self.height
        ahead = np.array([math.cos(self.looks), math.sin(self.looks), 0])
        left = np.array([-ahead[1], ahead[0], 0])
        at = lambda sideways, forward, up: np.append(self.place, 0) + (left * sideways + ahead * forward) * h + [0, 0, up * h]
        points = np.zeros((26, 3))
        points[0] = at(0, 0.06, 0.93)
        points[[1, 2, 3, 4]] = at(0.02, 0.05, 0.95), at(-0.02, 0.05, 0.95), at(0.045, 0, 0.94), at(-0.045, 0, 0.94)
        points[17], points[18], points[19] = at(0, 0, 1), at(0, 0, 0.835), at(0, 0, 0.53)
        for side, (sign, arm) in enumerate([(1, self.left), (-1, self.right)]):
            shoulder = at(0.11 * sign, 0, p.SHOULDER_HEIGHT)
            eye = points[0]
            if isinstance(arm, str) and arm == "up":
                direction = np.array([0, 0, 1.0]) + 0.15 * left * sign
            elif isinstance(arm, str):
                direction = np.array([0, 0, -1.0]) + 0.1 * left * sign
            else:
                # The fingertip on the line from the eye to the spot, an arm's length from the shoulder.
                line = np.append(arm, 0) - eye
                line = line / np.linalg.norm(line)
                reach, off = (p.ARM + p.HAND) * h, eye - shoulder
                b = off @ line
                direction = off + line * (-b + math.sqrt(max(b * b - off @ off + reach * reach, 0)))
            direction = direction / np.linalg.norm(direction)
            points[p.SHOULDER[side]] = shoulder
            points[p.ELBOW[side]] = shoulder + direction * p.UPPER_ARM * h
            points[p.WRIST[side]] = shoulder + direction * p.ARM * h
            points[p.HIP[side]], points[13 + side], points[p.ANKLE[side]] = (
                at(0.06 * sign, 0, 0.53), at(0.06 * sign, 0.01, 0.28), at(0.06 * sign, 0, p.ANKLE_HEIGHT))
            for foot in (20, 22, 24):
                points[foot + side] = at(0.06 * sign, 0.04, 0.01)
        return points

    def seen_by(self, camera, noise=0.0, random=None):
        """(points, scores) in the picture, or None when hardly anything of them is in it."""
        pixels, depth = camera.project(self.points())
        if noise:
            pixels = pixels + random.normal(0, noise, pixels.shape)
        inside = (depth > 0.3) & (pixels > 0).all(axis=1) & (pixels < camera.size).all(axis=1)
        return (pixels, np.where(inside, 0.9, 0.05)) if inside.sum() > 12 else None


def draw_box(picture, camera, place, turn, half, height, colour):
    corners = np.array([[x, y, z] for x in (-half, half) for y in (-half, half) for z in (0.03, height)])
    c, s = math.cos(turn), math.sin(turn)
    corners[:, :2] = corners[:, :2] @ np.array([[c, s], [-s, c]]) + place
    pixels, depth = camera.project(corners)
    if (depth > 0.3).all():
        cv2.fillConvexPoly(picture, cv2.convexHull(pixels.astype(np.int32)), colour, cv2.LINE_AA)


def draw_body(picture, body, camera):
    pixels, depth = camera.project(body.points())
    if (depth < 0.3).any():
        return
    thick = max(int(camera.focal * 0.09 / depth.mean()), 1)
    for a, b in p.BONES + [(5, 12), (6, 11)]:
        cv2.line(picture, tuple(map(int, pixels[a])), tuple(map(int, pixels[b])), (60, 70, 160), thick, cv2.LINE_AA)


def floor_picture(camera, seed=0):
    """An empty floor with some texture and a line of tape."""
    random = np.random.default_rng(seed)
    grain = cv2.resize(random.integers(45, 65, (90, 160), np.uint8), camera.size, interpolation=cv2.INTER_CUBIC)
    picture = cv2.cvtColor(grain, cv2.COLOR_GRAY2BGR)
    pixels, _ = camera.project([[-3.5, 0.3, 0], [3.8, 0.3, 0]])
    cv2.line(picture, tuple(map(int, pixels[0])), tuple(map(int, pixels[1])), (170, 170, 170), 5)
    return picture
