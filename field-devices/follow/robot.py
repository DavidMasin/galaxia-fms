"""Finds the robot without any mark on it: it is the thing that moves the way the robot's own wheels and gyro say."""

import bisect
import collections
import math

import cv2
import numpy as np

import people


def turned(vector, angle):
    c, s = math.cos(angle), math.sin(angle)
    return np.array([c * vector[0] - s * vector[1], s * vector[0] + c * vector[1]])


def turn_between(a, b):
    """From angle b to angle a, the short way round."""
    return math.remainder(a - b, math.tau)


def shape(length=0.71, width=0.70, arm=(0.6, -0.3, 0.15, 0.2)):
    """The robot's outermost points, x ahead and y left of its middle. arm: how far ahead its tip is, from where to where
    it goes sideways, and how high it hangs. As measured on the robot of 2026, whose arm is 5 cm longer all around, but
    clear, so that the cameras miss its ends."""
    ahead, right, left, high = arm
    return np.array([[x, y, z] for x in (-length / 2, length / 2) for y in (-width / 2, width / 2) for z in (0, 0.08)] +
                    [[ahead, y, z] for y in (right, left) for z in (high, high + 0.1)])


class Things:
    """What stands on the floor in one camera's pictures that was not there before: the robot, but also boxes and
    people. The camera does not move, so everything that differs from the picture of the empty floor is a thing."""

    WIDTH = 480

    def __init__(self, camera, left_behind=lambda place, since: False):
        self.left_behind = left_behind
        self.whole = camera
        self.camera = camera.scaled((self.WIDTH, round(camera.size[1] * self.WIDTH / camera.size[0])))
        self.first, self.floor, self.last = [], None, None
        self.still = []  # [(middle, since, last seen)]
        self.hidden = np.zeros(self.camera.size[::-1], np.uint8)  # Floor that people hid while it was learned.

    def __call__(self, now, picture, bodies, radius):
        """[(place of the middle, how wide)] in metres, for things about as big as a robot or a person. bodies: this
        picture's people, [(points, scores)], who are left out."""
        small = cv2.GaussianBlur(cv2.resize(picture, self.camera.size, interpolation=cv2.INTER_AREA), (5, 5), 0)
        if self.floor is None:
            self.first.append(small)
            self.paint(self.hidden, bodies, 1, 0.3)
            if len(self.first) >= 12:
                self.floor = np.median(np.array(self.first), axis=0).astype(np.float32)
                self.first = []
            return []
        # The camera brightens and darkens its whole picture by itself, so compare after evening that out.
        gain = np.median(small.reshape(-1, 3)[::7], axis=0) / np.maximum(
            np.median(self.floor.reshape(-1, 3)[::7], axis=0), 1)
        gain = np.clip(gain, 0.5, 2).astype(np.float32)
        level = small.astype(np.float32) / gain
        # OpenCV does these on the whole picture several times faster than numpy.
        blue, green, red = cv2.split(cv2.absdiff(level, self.floor))
        mask = cv2.threshold(cv2.max(cv2.max(blue, green), red), 22, 1, cv2.THRESH_BINARY)[1].astype(np.uint8)
        # A cable that swings or a door that opens lights up everything: such a picture says nothing.
        if cv2.countNonZero(mask) > 0.6 * mask.size:
            self.floor += 0.05 * (level - self.floor)
            return []
        without = mask.copy()
        self.paint(without, bodies, 0, 0.16)
        without = cv2.morphologyEx(without, cv2.MORPH_OPEN, np.ones((3, 3), np.uint8))
        without = cv2.morphologyEx(without, cv2.MORPH_CLOSE, np.ones((9, 9), np.uint8))
        result, settled = [], np.zeros_like(mask)
        count, labels, boxes, _ = cv2.connectedComponentsWithStats(without)
        for label in range(1, count):
            left, top, width, height, area = boxes[label]
            right, bottom = left + width, top + height
            if area < 60:
                continue
            # Where a thing's shadow crosses the white tape, a thin tip hangs below it.
            rows = np.flatnonzero((labels[top:bottom, left:right] == label).sum(axis=1) >= 0.1 * width)
            spot = self.on_floor(left, right, top + rows[-1] + 1 if len(rows) else bottom, radius)
            if spot is None or spot[1] < 0.25:
                continue
            if self.settles(now, spot[0], lambda: self.uncovered(labels == label, level, mask, bodies)):
                settled[labels == label] = 1
                self.hidden[labels == label] = 0
                continue
            # Cut off by the picture's edge, or as wide as nothing here is: its middle cannot be told.
            cut = left <= 1 or right >= self.camera.size[0] - 1 or bottom >= self.camera.size[1] - 1
            result.append((spot[0], spot[1], cut or spot[1] > 2.2))
        self.still = [item for item in self.still if now - item[2] < 2]
        # The floor itself changes slowly, with the light. What stands on it must not become a part of it.
        slow = (cv2.dilate(mask, np.ones((9, 9), np.uint8)) == 0).astype(np.uint8)
        cv2.accumulateWeighted(level, self.floor, 0.02, slow)
        if settled.any():
            self.floor[settled > 0] = level[settled > 0]
        return result

    def paint(self, mask, bodies, value, thick):
        scale = self.camera.size[0] / self.whole.size[0]
        for points, scores in bodies:
            seen = (points[scores >= people.SURE] * scale).astype(np.int32)
            if len(seen) >= 3:
                tall = np.ptp(seen[:, 1]) + np.ptp(seen[:, 0])
                hull = cv2.convexHull(seen)
                cv2.fillConvexPoly(mask, hull, value)
                cv2.polylines(mask, [hull], True, value, max(int(tall * thick), 5))

    def uncovered(self, region, level, mask, bodies):
        """Whether this is bare floor that a person hid when the program began. It has to look like the floor around it,
        so that a box they left there stays a thing."""
        if self.hidden[region].mean() < 0.8:
            return False
        here = np.zeros_like(mask)
        self.paint(here, bodies, 1, 0.16)
        if here[region].any():
            return False
        around = (cv2.dilate(region.astype(np.uint8), np.ones((15, 15), np.uint8)) > 0) & (mask == 0)
        if around.sum() < 30:
            return False
        return (np.abs(level[region] - np.median(level[around], axis=0)).max(axis=1) < 22).mean() > 0.8

    def on_floor(self, left, right, bottom, radius):
        """Where the middle of a thing is that stands on the floor: a robot's radius behind its lowest edge."""
        middle, a, b = self.camera.at_height([[(left + right) / 2, bottom], [left, bottom], [right, bottom]])
        if np.isnan([middle, a, b]).any():
            return None
        away = middle[:2] - self.camera.position[:2]
        distance = np.linalg.norm(away)
        # The sides stand out where the thing is widest, a radius further away than its lowest edge.
        width = np.linalg.norm(a - b) * (distance + radius) / max(distance, 0.1)
        return middle[:2] + away / max(distance, 1e-6) * radius, width

    def look_of(self, body, place, turn, radius):
        """What __call__ would give for the robot if it stood there: (middle, how wide), or None where it is cut off."""
        spots = np.column_stack([turned(body[:, :2].T, turn).T + place, body[:, 2]])
        pixels, depth = self.camera.project(spots)
        if (depth < 0.3).any() or (pixels < 2).any() or (pixels > np.array(self.camera.size) - 3).any():
            return None
        return self.on_floor(pixels[:, 0].min(), pixels[:, 0].max(), pixels[:, 1].max(), radius)

    def settles(self, now, place, uncovered):
        """Whether this is not a thing but the floor, which was never seen before because the robot or
        a person stood on it."""
        for i, (middle, since, _) in enumerate(self.still):
            if np.linalg.norm(middle - place) < 0.12:
                self.still[i] = (middle, since, now)
                # Nothing else ever becomes a part of the floor: not the robot that waits, nor a box that was put down.
                return now - since > 1 and (self.left_behind(middle, since) or uncovered())
        self.still.append((place, now, now))
        return False


class Finder:
    """Joins the robot's own idea of where it has driven (odometry) with what the cameras see. The odometry is exact and
    comes at once, but does not know where on the field it began; the cameras know that."""

    NEEDED = 1.2  # Metres the robot has to have driven.
    MEMORY = 45  # Seconds of sightings kept.
    LAG, OWN_LAG = 0.2, 0.05  # How old a picture is, until that is learned: when it came, and when it was "taken".
    LOST = 0.7  # Metres driven with no camera seeing it where it should be: then it is looked for everywhere again.

    def __init__(self):
        self.driven = collections.deque(maxlen=6000)  # (time, x, y, turn) as the robot says, times the scale.
        self.said, self.scale, self.scaled_at = None, 1.0, -math.inf  # Wheels that slip count too much way.
        # How old a camera's picture is: (camera, whether the time is known at which its computer got the picture) ->
        # seconds before that time, or else before it came here.
        self.lag = {}
        self.start = None  # The robot's own x, y when the program began: the floor there was never seen.
        self.spots = []  # Where something was seen: [place, last seen, {the robot's own places then: how often}]
        self.radius = self.reach = 0.42  # From the robot's middle to its side, and to the tip of its arm in front.
        self.cameras = {}  # Name -> where it hangs, (x, y, z).
        self.eyes, self.body = {}, shape()  # Name -> its Things, and the robot's outermost points.
        self.forget("Drive the robot around by hand where a camera sees it, until I find it.")

    def forget(self, why):
        self.sightings = []  # (time, camera as in lag, place, the robot's own x, y then)
        self.others = []  # The same for what is not where the robot should be, while it is lost.
        self.turn, self.shift = None, None  # Field from odometry.
        self.bettered = 0  # How often the turn was made better.
        self.last_seen, self.last_seen_at, self.last_try = -math.inf, None, -math.inf
        self.why = why

    @property
    def found(self):
        return self.turn is not None

    def odometry(self, now, x, y, turn):
        if self.driven:
            before = (self.driven[-1][0], *self.said, self.driven[-1][3])
            if now <= before[0]:
                return
            # Somebody reset the robot's position, or its program began again.
            step = min(now - before[0], 1)
            # A button that sets the gyro to zero may turn it by little, so go by how fast the robot was turning.
            earlier = self.driven[-min(len(self.driven), 6)]
            rate = abs(turn_between(before[3], earlier[3])) / max(before[0] - earlier[0], 0.05)
            if math.hypot(x - before[1], y - before[2]) > 0.3 + 6 * step or \
                    abs(turn_between(turn, before[3])) > 0.1 + (rate + 40 * step) * max(step, 0.04):
                self.driven.clear()
                self.start = (math.inf, math.inf)  # Nobody knows any more.
                self.forget("The robot's own position jumped. Drive it around by hand until I find it again.")
        place = np.array([x, y], float)
        if self.driven:
            place = np.array(self.driven[-1][1:3]) + self.scale * (place - self.said)
        self.said = np.array([x, y], float)
        self.driven.append((now, *place, turn))
        if self.start is None:
            self.start = place

    def own_place(self, when):
        """Where the robot says it was."""
        times = self.driven
        if not times or when < times[0][0] or when > times[-1][0] + 0.1:
            return None
        i = bisect.bisect_left(times, when, key=lambda item: item[0])
        if i == 0 or i == len(times):
            return np.array(times[min(i, len(times) - 1)][1:3])
        a, b = times[i - 1], times[i]
        part = (when - a[0]) / (b[0] - a[0])
        return np.array(a[1:3]) * (1 - part) + np.array(b[1:3]) * part

    def pose(self):
        """(place, turn) on the field now, or None."""
        if not self.found or not self.driven:
            return None
        _, x, y, turn = self.driven[-1]
        return turned((x, y), self.turn) + self.shift, turn + self.turn

    def unseen(self, now):
        """How long, and how far driven, since a camera last confirmed the place."""
        if self.last_seen_at is None or not self.driven:
            return math.inf, math.inf
        return now - self.last_seen, float(np.linalg.norm(np.subtract(self.driven[-1][1:3], self.last_seen_at)))

    def left_behind(self, place, since):
        """Whether a thing that stands still is only the hole where the robot stood when the program began: the floor
        under it had never been seen."""
        if not self.found or np.linalg.norm(self.pose()[0] - place) < 1.0:
            return False
        if math.isfinite(self.start[0]) and np.linalg.norm(turned(self.start, self.turn) + self.shift - place) < 0.85:
            return True
        return any(abs(when - since) < 1.5 and np.linalg.norm(turned((x, y), self.turn) + self.shift - place) < 0.7
                   for when, x, y, _ in list(self.driven)[::10])

    def usual_lag(self, eye):
        return self.lag.get(eye, self.OWN_LAG if eye[1] else self.LAG)

    def things(self, now, camera, things, taken=None):
        """Takes a camera's things in. Returns those that are not the robot, [(place, how wide, whether cut off)].
        taken: when the picture was taken, if that is known. What the camera itself needs is not in it."""
        eye = camera, taken is not None
        at = now if taken is None else taken
        when = at - self.usual_lag(eye)
        own = self.own_place(when)
        if own is None:
            return [thing for thing in things if thing[1] > 0.25]
        others, best, lost = [], None, self.found and self.unseen(now)[1] > self.LOST
        expected = turned(own, self.turn) + self.shift if self.found else None
        # Its arm, and the side it shows, move the middle of what is seen away from the robot's own middle.
        usual = self.eyes[camera].look_of(self.body, expected, self.pose()[1], self.radius) \
            if self.found and camera in self.eyes else None
        for place, width, unsure in things:
            if self.found:
                off = float(np.linalg.norm(place - expected))
                if off < 0.45 + width / 2:
                    if not unsure and off < 0.5 and (best is None or off < best[0]) and not self.stays(place, own):
                        best = (off, place, width)
                    continue
            if (lost or not self.found) and not unsure and 0.4 < width < 1.8:
                (self.others if lost else self.sightings).append((at, eye, place, own, place))
            if self.found and self.is_arm(camera, place, width, expected, own, now):
                continue
            others.append((place, width, unsure))
        self.spots = [spot for spot in self.spots if now - spot[1] < self.MEMORY]
        self.sightings = [s for s in self.sightings if now - s[0] < self.MEMORY]
        self.others = [s for s in self.others if now - s[0] < self.MEMORY] if lost and not best else []
        if best:
            self.last_seen, self.last_seen_at = now, own
            place, whole = best[1], True
            if camera in self.eyes:
                # Partly hidden, or together with something else, it says that the robot is there but not where exactly.
                whole = usual is not None and 0.78 * usual[1] < best[2] < 1.18 * usual[1]
                place = best[1] - (usual[0] - expected) if whole else None
            if whole:
                self.sightings.append((at, eye, place, own, best[1]))
                self.shift = self.shift + 0.12 * (place - expected)
        if now - self.last_try > (1.0 if self.found else 0.5):
            self.last_try = now
            if self.found and not lost:
                self.refine()
            else:
                self.search(now, self.others if lost else self.sightings)
        return others

    def is_arm(self, camera, place, width, middle, own, now):
        """Whether this is the robot's own arm, seen apart from the rest of it. The arm shows up beside the robot
        only when the robot is there; anything else in that spot was already there while the robot was elsewhere, or
        is still there once the robot has driven on a little."""
        here = (round(own[0] / 0.2), round(own[1] / 0.2))
        spot = next((s for s in self.spots if np.linalg.norm(s[0] - place) < 0.15), None)
        if spot is None:
            spot = [place, now, {}]
            self.spots.append(spot)
        spot[1] = now
        spot[2][here] = spot[2].get(here, 0) + 1
        if self.reach <= 0.5 or width > 0.6 or camera not in self.cameras:
            return False
        # The arm hangs above the floor. The camera sees it before floor that is further away, on any side of the robot.
        ahead, left, high = (part.ravel() for part in np.meshgrid(
            np.arange(0.35, self.reach + 0.01, 0.1), (-0.3, 0, 0.3), np.arange(0.05, 0.56, 0.05)))
        arm = turned((ahead, left), self.pose()[1]).T + middle
        eye = np.asarray(self.cameras[camera], float)
        away = arm - eye[:2]
        away /= np.linalg.norm(away, axis=1)[:, None]
        seen = eye[:2] + (arm - eye[:2]) * (eye[2] / (eye[2] - high))[:, None] + away * self.radius
        if np.linalg.norm(seen - place, axis=1).min() > 0.3:
            return False
        # The arm moves as far as the robot does, so it is in about the same spot only where the robot is too.
        there = 0
        for s in self.spots:
            apart = np.linalg.norm(s[0] - place)
            if apart < 0.35:
                there += sum(n for (x, y), n in s[2].items()
                             if math.hypot(x * 0.2 - own[0], y * 0.2 - own[1]) > apart + 0.35)
        return there < 3

    def stays(self, place, own):
        """Whether something was seen in this same spot while the robot was somewhere else, so that it is not the robot."""
        # The last entry is the place as it was seen, before it was corrected for the robot's looks.
        return sum(np.linalg.norm(seen[-1] - place) < 0.1 and np.linalg.norm(then - own) > 0.6
                   for _, _, _, then, *seen in self.sightings) >= 5

    def search(self, now, sightings):
        """Among everything the cameras saw, what moved the way the robot did?"""
        if len(sightings) < 15:
            return
        times = np.array([s[0] for s in sightings])
        seen = np.array([s[2] for s in sightings])
        own = np.array([s[3] for s in sightings])
        # What was in this same spot while the robot was somewhere else is not the robot.
        near = np.linalg.norm(seen[:, None] - seen[None], axis=2) < 0.1
        other = np.linalg.norm(own[:, None] - own[None], axis=2) > 0.35
        moved = (near & other).sum(axis=1) < 3
        times, seen, own = times[moved], seen[moved], own[moved]
        if len(times) < 12:
            return
        if np.linalg.norm(np.ptp(own, axis=0)) < self.NEEDED:
            return
        random = np.random.default_rng(len(times))
        picks = random.integers(0, len(times), (1500, 2))
        a, b = picks.T
        step_own, step_seen = own[b] - own[a], seen[b] - seen[a]
        long_own, long_seen = np.linalg.norm(step_own, axis=1), np.linalg.norm(step_seen, axis=1)
        good = (long_own > 0.6 * self.NEEDED) & (np.abs(long_seen - long_own) < 0.2 * long_own + 0.05)
        best = (0, None)
        for i in np.flatnonzero(good)[:250]:
            turn = math.atan2(step_seen[i][1], step_seen[i][0]) - math.atan2(step_own[i][1], step_own[i][0])
            matrix = np.array([[math.cos(turn), -math.sin(turn)], [math.sin(turn), math.cos(turn)]])
            shift = (seen[a[i]] + seen[b[i]] - (own[a[i]] + own[b[i]]) @ matrix.T) / 2
            fits = np.linalg.norm(own @ matrix.T + shift - seen, axis=1) < 0.22
            # A thing that stands still fits for as long as the robot stands still too, so count the way, not the time.
            score = len({(round(x / 0.1), round(y / 0.1)) for x, y in own[fits]})
            if score > best[0]:
                best = (score, fits)
        ways = {(round(x / 0.1), round(y / 0.1)) for x, y in own}
        if best[1] is None or best[0] < max(9, 0.5 * len(ways)):
            return
        fits = best[1]
        if np.linalg.norm(np.ptp(own[fits], axis=0)) < self.NEEDED or now - times[fits].max() > 1.5:
            return
        kept = [s for s, keep in zip(sightings, moved) if keep]
        self.sightings = [s for s, fit in zip(kept, fits) if fit]
        self.turn, self.shift = fit_turn(own[fits], seen[fits])
        self.last_seen, self.last_seen_at = self.sightings[-1][0], self.sightings[-1][3]
        self.scaled_at = now  # Until now the robot's looks were not corrected for.
        self.why = ""

    def refine(self):
        """Better the direction, and how old each camera's pictures are, from what was seen since."""
        if len(self.sightings) < 15:
            return
        seen = np.array([s[2] for s in self.sightings])
        own = np.array([s[3] for s in self.sightings])
        if np.linalg.norm(np.ptp(own, axis=0)) > self.NEEDED:
            turn, shift = fit_turn(own, seen)
            if abs(turn_between(turn, self.turn)) > 0.2:
                # The first look was a poor one, if everything seen fits another direction well.
                off = np.linalg.norm([turned(o, turn) + shift - s for o, s in zip(own, seen)], axis=1)
                if np.median(off) < 0.12 and np.quantile(off, 0.9) < 0.25:
                    self.turn, self.shift = turn, shift
                    return
                self.forget("I am no longer sure where the robot is. Drive it around by hand until I find it again.")
                return
            pivot = np.array(self.sightings[-1][3])
            # The gyro is good, so once the turn is right it hardly changes any more.
            self.bettered += 1
            step = float(np.clip(turn_between(turn, self.turn), -0.05, 0.05)) * max(0.5 / (1 + self.bettered / 15), 0.05)
            # Turn about where the robot is, so that its place stays.
            self.shift = self.shift + turned(pivot, self.turn) - turned(pivot, self.turn + step)
            self.turn += step
            self.learn_scale()
        for eye in {s[1] for s in self.sightings}:
            self.time_camera(eye)

    def learn_scale(self):
        """How far the robot really drives when it says a metre. In the tent it was 0.83 to 0.91 m."""
        fresh = [s for s in self.sightings if s[0] > self.scaled_at]
        if len(fresh) < 40:
            return
        seen, own = np.array([s[2] for s in fresh]), np.array([s[3] for s in fresh])
        if np.linalg.norm(np.ptp(own, axis=0)) < 1.5:
            return
        a, b = turned((own - own.mean(axis=0)).T, self.turn).T, seen - seen.mean(axis=0)
        longer = (a * b).sum() / (a * a).sum()
        self.scale = float(np.clip(self.scale * longer ** 0.6, 0.75, 1.05))
        self.scaled_at = self.sightings[-1][0]  # What was seen until now belongs to the old scale.

    def time_camera(self, eye):
        lag = self.usual_lag(eye)
        mine = [s for s in self.sightings if s[1] == eye]
        # Where the robot stands still, every lag fits.
        moving = []
        for now, _, place, own, *_ in mine:
            before = self.own_place(now - lag - 0.2)
            if before is not None and np.linalg.norm(own - before) > 0.05:
                moving.append((now, place))
        if len(moving) < 25:
            return
        best = (math.inf, lag)
        for guess in np.arange(0.0, 0.81, 0.05):
            own = [self.own_place(now - guess) for now, _ in moving]
            if any(o is None for o in own):
                continue
            errors = np.array([turned(o, self.turn) for o in own]) - np.array([place for _, place in moving])
            best = min(best, (float(np.linalg.norm(errors - np.median(errors, axis=0), axis=1).mean()), guess))
        self.lag[eye] = lag + 0.2 * (best[1] - lag)


def fit_turn(own, seen):
    """The turn and shift that lay the robot's own way over the one that was seen."""
    a, b = own - own.mean(axis=0), seen - seen.mean(axis=0)
    turn = math.atan2((a[:, 0] * b[:, 1] - a[:, 1] * b[:, 0]).sum(), (a * b).sum())
    return turn, seen.mean(axis=0) - turned(own.mean(axis=0), turn)
