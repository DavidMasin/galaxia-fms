"""Finds people in the pictures, where they stand, and what they say with their arms."""

import itertools
import math
from dataclasses import dataclass, field

import cv2
import numpy as np

# The body's points, in the order of the Halpe 26 set that the model gives.
NOSE, LEFT_EAR, RIGHT_EAR, HEAD, NECK = 0, 3, 4, 17, 18
SHOULDER, ELBOW, WRIST = (5, 6), (7, 8), (9, 10)  # Left, right.
HIP, ANKLE = (11, 12), (15, 16)
BONES = [(5, 7), (7, 9), (6, 8), (8, 10), (5, 6), (5, 11), (6, 12), (11, 12), (11, 13), (13, 15), (12, 14), (14, 16),
         (18, 17)]
UPPER = [0, 1, 2, 3, 4, 5, 6, 11, 12, 17, 18]  # From the head to the hips, without the arms.
SURE = 0.35  # A point under this score is not seen.

# Parts of the body's height.
SHOULDER_HEIGHT, EYE_HEIGHT, ANKLE_HEIGHT = 0.815, 0.93, 0.045
UPPER_ARM, FOREARM, HAND = 0.186, 0.146, 0.10
ARM = UPPER_ARM + FOREARM


class BodyFinder:
    """People's body points in a picture: YOLOX finds the people and RTMPose their points."""

    def __init__(self, people_model, body_model, threads=2):
        import onnxruntime
        options = onnxruntime.SessionOptions()
        options.intra_op_num_threads = threads
        # A graphics card, where onnxruntime-directml is installed, and the processor otherwise.
        wanted = ["DmlExecutionProvider", "CPUExecutionProvider"]
        providers = [p for p in wanted if p in onnxruntime.get_available_providers()]
        self.people = onnxruntime.InferenceSession(str(people_model), options, providers=providers)
        self.body = onnxruntime.InferenceSession(str(body_model), options, providers=providers)

    def boxes(self, picture, least=0.4):
        side = self.people.get_inputs()[0].shape[2]
        scale = side / max(picture.shape[:2])
        small = cv2.resize(picture, None, fx=scale, fy=scale, interpolation=cv2.INTER_LINEAR)
        padded = np.full((side, side, 3), 114, np.uint8)
        padded[:small.shape[0], :small.shape[1]] = small
        found, _ = self.people.run(None, {"input": padded.transpose(2, 0, 1)[None].astype(np.float32)})
        return [box[:4] / scale for box in found[0] if box[4] >= least]

    def __call__(self, picture, before=()):
        """[(26 points, 26 scores)], one for each person. before: what this gave for the picture before.

        YOLOX loses people whose legs are hidden, as when the robot is between them and the camera. RTMPose does not,
        so whoever was there in the picture before is looked for at the same place."""
        boxes = self.boxes(picture)
        fresh = len(boxes)
        for points, scores in before:
            box = box_around(points, scores)
            if all(overlap(box, other) < 0.3 for other in boxes):
                boxes.append(box)
        if not boxes:
            return []
        width, height = 192, 256
        crops, backs = [], []
        for left, top, right, bottom in boxes:
            middle = np.array([(left + right) / 2, (top + bottom) / 2])
            tall = max(bottom - top, (right - left) * height / width) * 1.25
            scale = height / tall
            matrix = np.array([[scale, 0, width / 2 - middle[0] * scale], [0, scale, height / 2 - middle[1] * scale]])
            crop = cv2.warpAffine(picture, matrix, (width, height), flags=cv2.INTER_LINEAR).astype(np.float32)
            crops.append(((crop - (103.53, 116.28, 123.675)) / (57.375, 57.12, 58.395)).transpose(2, 0, 1))
            backs.append((scale, matrix[:, 2]))
        x, y = self.body.run(None, {"input": np.array(crops, np.float32)})
        result = []
        for one_x, one_y, (scale, shift) in zip(x, y, backs):
            points = np.column_stack([one_x.argmax(1), one_y.argmax(1)]) / 2  # The model answers in half pixels.
            scores = np.minimum(one_x.max(1), one_y.max(1))
            points = (points - shift) / scale
            # On an empty floor this is at most 0.23, and on somebody with hidden legs at least 0.58.
            if scores[UPPER].mean() < (0.3 if len(result) < fresh else 0.45):
                result.append(None)
            elif any(other and overlap(box_around(points, scores), box_around(*other)) > 0.6 for other in result):
                result.append(None)  # The same one twice.
            else:
                result.append((points, scores))
        return [one for one in result if one]


def box_around(points, scores):
    seen = points[scores >= SURE]
    low, high = seen.min(axis=0), seen.max(axis=0)
    margin = 0.08 * (high - low).max()
    return np.concatenate([low - margin, high + margin])


def overlap(a, b):
    """The part of both boxes that they share."""
    shared = np.prod(np.maximum(np.minimum(a[2:], b[2:]) - np.maximum(a[:2], b[:2]), 0))
    return shared / max(np.prod(np.subtract(a[2:], a[:2])) + np.prod(np.subtract(b[2:], b[:2])) - shared, 1e-6)


@dataclass
class Arm:
    up: bool = False
    points_at: np.ndarray | None = None  # The spot on the floor.
    sure: bool = True  # Whether two cameras measured the arm. One alone has to guess how long it is.


@dataclass
class Sight:
    """One person, as one or more cameras see them at about the same time."""
    place: np.ndarray  # On the floor.
    views: list  # [(camera, points, scores)]
    taken: float = 0.0  # When its pictures were taken, on average.
    times: dict = field(default_factory=dict)  # Camera name -> when its picture was taken, where that is known.
    height: float = 1.72
    arms: tuple = field(default_factory=lambda: (Arm(), Arm()))


def standing_place(camera, points, scores, height=1.72):
    """Where on the floor a person stands, by the ankles, or by the neck where something hides the ankles."""
    ankles = [p for p in ANKLE if scores[p] >= SURE]
    if ankles:
        spot = np.nanmean(camera.at_height(points[ankles], ANKLE_HEIGHT * height), axis=0)
    elif scores[NECK] >= SURE:
        spot = camera.at_height(points[NECK], SHOULDER_HEIGHT * height)[0]
    else:
        return None
    return None if np.isnan(spot).any() else spot[:2]


def body_height(camera, points, scores, place):
    """How tall the person is, from the top of the head over the place where they stand."""
    if scores[HEAD] < SURE or max(scores[list(ANKLE)]) < SURE:
        return None
    ray = camera.rays(points[HEAD])[0]
    level = np.linalg.norm(ray[:2])
    if level < 0.3:  # Seen from right above.
        return None
    along = (place - camera.position[:2]) @ ray[:2] / level ** 2
    height = camera.position[2] + ray[2] * along
    return height if 1.2 < height < 2.2 else None


def join_views(found, height=1.72, now=0.0, taken=None):
    """Joins the people that several cameras see. found: [(camera, points, scores)]. taken: camera name -> when its
    picture was taken; now for the others."""
    sights = []
    for camera, points, scores in found:
        place = standing_place(camera, points, scores, height)
        if place is None:
            continue
        known = {camera.name: taken[camera.name]} if camera.name in (taken or {}) else {}
        when = known.get(camera.name, now)
        near = [s for s in sights if np.linalg.norm(s.place - place) < 0.7 and
                all(view[0].name != camera.name for view in s.views)]
        if near:
            sight = min(near, key=lambda s: np.linalg.norm(s.place - place))
            sight.place = (sight.place * len(sight.views) + place) / (len(sight.views) + 1)
            sight.taken = (sight.taken * len(sight.views) + when) / (len(sight.views) + 1)
            sight.views.append((camera, points, scores))
            sight.times.update(known)
        else:
            sights.append(Sight(place, [(camera, points, scores)], when, known))
    return sights


def meet(lines):
    """The point nearest to several lines [(start, direction)], or None when they are nearly parallel."""
    if len(lines) < 2 or max(np.linalg.norm(np.cross(a[1], b[1])) for a, b in itertools.combinations(lines, 2)) < 0.2:
        return None
    sides = [np.eye(3) - np.outer(d, d) for _, d in lines]
    return np.linalg.solve(sum(sides), sum(side @ start for side, (start, _) in zip(sides, lines)))


def read_arms(sight, height):
    """What each arm does. A straight arm has a known length, so even one camera can tell where its hand is."""
    sight.height = height
    sight.arms = tuple(read_arm(sight.views, side, height) for side in (0, 1))


def agreeing(views, joints, height):
    """(the views that see these points in the same places, those places in the world or None)

    A camera that sees somebody from behind, or only partly, can guess an arm wrong with good scores. So the largest
    group of cameras that agree counts, and where no two agree, the one that is surest."""
    joints = list(joints)
    seeing = [view for view in views if min(view[2][joints]) >= SURE and in_picture(view[0], view[1][joints])]
    best = None
    for size in range(len(seeing), 1, -1):
        for group in itertools.combinations(seeing, size):
            places = [meet([(camera.position, camera.rays(points[joint])[0]) for camera, points, _ in group])
                      for joint in joints]
            if any(place is None for place in places):
                continue
            wrong = 0
            for camera, points, _ in group:
                pixels, depth = camera.project(places)
                away = np.linalg.norm(pixels - points[joints], axis=1) * depth / camera.focal  # In metres.
                wrong = max(wrong, away.max()) if (depth > 0.3).all() else math.inf
            if wrong < 0.06 * height and (best is None or wrong < best[0]):
                best = wrong, list(group), places
        if best:
            return best[1], best[2]
    return sorted(seeing, key=lambda view: -min(view[2][joints]))[:1], None


def in_picture(camera, points, margin=0.01):
    """Whether the points are not cut off by the picture's sides or its lower edge, where the model guesses. The upper
    edge is allowed: a raised hand is often above it, and what is seen of the arm still says that it is up."""
    edge = margin * camera.size[0]
    return bool((points[:, 0] > edge).all() and (points < np.array(camera.size) - edge).all())


def read_arm(views, side, height):
    joints = (SHOULDER[side], ELBOW[side], WRIST[side])
    seeing, together = agreeing(views, joints, height)
    if not seeing:
        return Arm()
    if any(points[WRIST[side]][1] <= 0.01 * camera.size[0] for camera, points, _ in seeing):
        # The hand is above the picture, so it is not where the model puts it. The upper arm tells whether it is up.
        return Arm(up=all(upper_arm_is_up(camera, points, side, height) for camera, points, _ in seeing))
    if together:
        shoulder, elbow, wrist = together
        reach = np.linalg.norm(wrist - shoulder)
        bones = np.linalg.norm(elbow - shoulder) + np.linalg.norm(wrist - elbow)
        if not 0.7 * ARM * height < reach < 1.35 * ARM * height or reach < 0.93 * bones:
            return Arm()
        choices = [(shoulder, (wrist - shoulder) / reach)]
    else:
        choices = straight_arms(*seeing[0][:2], joints, height)
    if any(direction[2] > math.cos(math.radians(38)) for _, direction in choices):
        return Arm(up=True)
    # To one camera, a hanging arm and one that points towards the camera can look the same. Hanging is far more common.
    if any(direction[2] < -math.cos(math.radians(28)) for _, direction in choices):
        return Arm()
    arm = reach if together else ARM * height  # Measured, where it can be.
    spots = []
    for shoulder, direction in choices:
        spot = pointed_spot(seeing, views, shoulder, shoulder + direction * (arm + HAND * height), height)
        if spot is not None:
            spots.append(spot)
    if not spots:
        return Arm()
    # People point ahead of themselves rather than behind their back.
    ahead, spot = max(spots, key=lambda item: item[0])
    return Arm(points_at=spot, sure=bool(together)) if ahead > -0.3 else Arm()


def upper_arm_is_up(camera, points, side, height):
    """A raised upper arm leans out: in the tent it gave 0.50 to 0.72 of a vertical one, and with a bent arm 0.21 to 0.37,
    but then the forearm goes up from there by 0.31 to 0.57. An arm that points sideways gives about 0 in both."""
    shoulder = camera.at_height(points[SHOULDER[side]], SHOULDER_HEIGHT * height)[0]
    if np.isnan(shoulder).any():
        return False
    (_, highest), _ = camera.project([shoulder, shoulder + [0, 0, UPPER_ARM * height]])
    along = highest - points[SHOULDER[side]]
    upper = (points[ELBOW[side]] - points[SHOULDER[side]]) @ along / (along @ along)
    # The hand is cut off, so the forearm looks shorter than it is.
    lower = (points[WRIST[side]] - points[ELBOW[side]]) @ along / (along @ along)
    return bool(upper > 0.45 or upper > 0.1 and lower > 0.2)


def straight_arms(camera, points, joints, height):
    """The straight arms that look like this in the picture: up to two, one nearer to the camera and one further."""
    shoulder = camera.at_height(points[joints[0]], SHOULDER_HEIGHT * height)[0]
    if np.isnan(shoulder).any():
        return []
    ray, length = camera.rays(points[joints[2]])[0], ARM * height
    nearest = (shoulder - camera.position) @ ray
    miss = np.linalg.norm(camera.position + ray * nearest - shoulder)
    if miss > 1.3 * length:
        return []
    half = math.sqrt(max(length ** 2 - miss ** 2, 0))
    result = []
    for along in ({nearest} if half < 0.05 * length else (nearest - half, nearest + half)):
        direction = camera.position + ray * along - shoulder
        direction /= np.linalg.norm(direction)
        # In a bent arm the elbow is not where a straight one has it.
        (elbow, wrist), depth = camera.project([shoulder + direction * UPPER_ARM * height, shoulder + direction * length])
        size = camera.focal * length / depth[0]
        if np.linalg.norm(elbow - points[joints[1]]) < 0.17 * size + 3:
            result.append((shoulder, direction))
    return result


def pointed_spot(seeing, views, shoulder, finger, height):
    """(how much ahead of the body it is, the spot on the floor) on the line from the eyes over the fingertip."""
    _, eyes = agreeing(views, [NOSE], height)
    if eyes:
        eye = eyes[0]
    else:
        camera, points, scores = seeing[0]
        eye = shoulder + [0, 0, (EYE_HEIGHT - SHOULDER_HEIGHT) * height]
        neck = camera.at_height(points[NECK], SHOULDER_HEIGHT * height)[0] if scores[NECK] >= SURE else None
        if neck is not None and not np.isnan(neck).any():
            eye[:2] = neck[:2]
    line = finger - eye
    if line[2] > -0.08 * np.linalg.norm(line):  # Further away than anyone can aim.
        return None
    spot = (eye - line * eye[2] / line[2])[:2]
    if not 0.8 < np.linalg.norm(spot - eye[:2]) < 12:
        return None
    return facing(views, height) @ (line[:2] / np.linalg.norm(line[:2])), spot


def facing(views, height):
    """The way the body looks, by its left and right shoulder and hip. Zero when it cannot be told."""
    left = np.zeros(2)
    for camera, points, scores in views:
        for pair, level in ((SHOULDER, SHOULDER_HEIGHT), (HIP, 0.53)):
            if min(scores[list(pair)]) >= SURE:
                a, b = camera.at_height(points[list(pair)], level * height)
                if not np.isnan([a, b]).any():
                    left += (a - b)[:2]
    size = np.linalg.norm(left)
    return np.zeros(2) if size < 0.08 else np.array([left[1], -left[0]]) / size


class Person:
    """Someone followed from picture to picture."""

    HOLD = 0.5  # Seconds that a camera's pictures wait for those that the other cameras took at the same time.

    def __init__(self, number, now, place, taken=None):
        self.number, self.seen, self.place, self.speed = number, now, np.asarray(place, float), np.zeros(2)
        self.taken = now if taken is None else taken  # When they were at that place: before now, as pictures come late.
        self.height, self.sight = 1.72, None
        self.ups = []  # [(time, how many hands are up)]
        self.answered = False  # What the raised hand says is done with. It counts again after it has come down.
        self.views = {}  # Camera name -> [(when the picture was taken, the view in it)] of the last moment, where known.
        self.paired = None  # When the pictures were taken that the arms were read from last.
        self.aims = []  # [(time, spot)] of the arm that points now.
        self.sure = True  # Whether the arm was measured by two cameras.
        self.used = False  # What the arm says now is done with. It counts again after it has come down.

    def update(self, now, sight):
        passed = sight.taken - self.taken
        if passed >= 0:
            ahead = self.place + self.speed * passed
            self.place = ahead + 0.6 * (sight.place - ahead)
            self.speed = np.clip(self.speed + 0.25 * (sight.place - ahead) / max(passed, 0.05), -3, 3)
            self.taken = sight.taken
        else:
            # Another camera's picture, taken before the last one was: it says where they were then.
            self.place = self.place + 0.6 * (sight.place - self.at(sight.taken))
        self.seen, self.sight = now, sight
        heights = [h for view in sight.views if (h := body_height(*view, sight.place)) is not None]
        if heights:
            self.height += 0.1 * (float(np.mean(heights)) - self.height)
        read_arms(sight, self.height)
        self.ups = [up for up in self.ups if now - up[0] < 2] + [(now, sum(arm.up for arm in sight.arms))]
        if len(self.ups) >= 4 and not any(count for _, count in self.ups[-4:]):
            self.answered = False
        arms = [arm for arm in self.pointing_arms(sight) or () if arm.points_at is not None]
        if len(arms) == 1:  # Both arms at once say nothing.
            self.aims.append((now, arms[0].points_at))
            self.sure = arms[0].sure
        self.aims = [aim for aim in self.aims if now - aim[0] < 2]
        if not self.aims:
            self.used = False

    def pointing_arms(self, sight):
        """The arms by pictures that all cameras took at about the same time, however late each comes: one camera alone
        has to guess how an arm points, and an arm that moves is somewhere else in every picture. So this waits for the
        camera that is latest. Raised hands do not wait, as they stop the robot. None when there is nothing new."""
        if not sight.views or len(sight.times) < len(sight.views):
            return sight.arms
        for view in sight.views:
            self.views.setdefault(view[0].name, []).append((sight.times[view[0].name], view))
        last = max(sight.times.values())
        self.views = {name: those for name, all_those in self.views.items()
                      if (those := [one for one in all_those if abs(last - one[0]) <= self.HOLD])}
        if len(self.views) < 2:
            return sight.arms
        then = min(those[-1][0] for those in self.views.values())
        pictures = [min(those, key=lambda one: abs(one[0] - then)) for those in self.views.values()]
        times = [taken for taken, _ in pictures]
        if times == self.paired:
            return None
        self.paired = times
        # They have walked on a little between the pictures. A camera that moves along with them sees the same.
        together = Sight(sight.place, [(camera.moved(self.pace * (last - taken)), points, scores)
                                       for taken, (camera, points, scores) in pictures])
        read_arms(together, self.height)
        return together.arms

    @property
    def pace(self):
        """Their speed, without the trembling of someone who stands."""
        fast = np.linalg.norm(self.speed)
        return self.speed * np.clip((fast - 0.15) / 0.25, 0, 1)

    def at(self, now):
        """Where they should be now, ahead of the last picture, or where they were a moment before it. Somebody who stops
        at once is not there yet or never will be, so the robot's distance to people goes by place too."""
        return self.place + self.pace * np.clip(now - self.taken, -0.5, 0.5)

    def hand_up(self, now, hold=0.8):
        """One hand held up. A picture now and then in which it is missed does not matter."""
        recent = [count for when, count in self.ups if now - when <= hold]
        if len(recent) < 4:  # A slow computer: the last four pictures, however long they took.
            recent = [count for _, count in self.ups[-4:]]
        # Two hands of which one is missed must not look like one.
        return (not self.answered and any(now - when >= hold for when, _ in self.ups) and len(recent) >= 3 and recent[-1] == 1 and
                all(count < 2 for _, count in self.ups) and sum(recent) >= 0.7 * len(recent))

    def any_up(self, now):
        """A hand that has just gone up, or two of which maybe only one was seen."""
        recent = [count for when, count in self.ups if now - when <= 0.6]
        return not self.answered and len(recent) >= 3 and min(recent[-3:]) > 0

    def both_up(self, now):
        recent = [count for when, count in self.ups if now - when <= 0.5]
        # The hand that just started it may still be up, and seen from the side it can look like two.
        return recent.count(2) >= (4 if self.answered else 2) and recent[-1] > 0

    def pointing(self, now, hold=0.9):
        """The spot they point at steadily, or None."""
        recent = [aim for aim in self.aims if now - aim[0] <= hold + 0.2]
        if len(recent) < 4:
            recent = self.aims[-4:]
        if len(recent) < 3 or now - recent[-1][0] > 0.4 or recent[-1][0] - recent[0][0] < 0.75 * hold:
            return None
        spots = np.array([spot for _, spot in recent])
        middle = np.median(spots, axis=0)
        # The further away, the less steady a finger is.
        wide = 0.25 + 0.08 * np.linalg.norm(middle - self.place)
        return middle if np.mean(np.linalg.norm(spots - middle, axis=1) < wide) > 0.75 else None


class People:
    """Everyone on the field."""

    def __init__(self):
        self.all, self.count = [], 0

    def update(self, now, found, taken=None):
        """found: [(camera, points, scores)] from pictures that came at about this time. taken: camera name -> when its
        picture was taken, where that is known."""
        sights = join_views(found, now=now, taken=taken)
        pairs = sorted(((np.linalg.norm(person.at(sight.taken) - sight.place), i, j) for i, person in enumerate(self.all)
                        for j, sight in enumerate(sights)), key=lambda pair: pair[0])
        people, taken = set(), set()
        for distance, i, j in pairs:
            person = self.all[i]
            if i in people or j in taken or distance > 0.6 + 1.5 * min(now - person.seen, 1):
                continue
            people.add(i)
            taken.add(j)
            person.update(now, sights[j])
        for j, sight in enumerate(sights):
            if j not in taken:
                self.count += 1
                person = Person(self.count, now, sight.place, sight.taken)
                person.update(now, sight)
                self.all.append(person)
        self.all = [person for person in self.all if now - person.seen < 3]

    def get(self, number):
        return next((person for person in self.all if person.number == number), None)
