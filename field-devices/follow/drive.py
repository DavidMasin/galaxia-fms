"""Decides how the robot drives: where it should go, and everything that holds it back."""

import functools
import math
from dataclasses import dataclass, field

import numpy as np

from robot import turn_between, turned

WAIT, FOLLOW, GO = "wait", "follow", "go"


@dataclass
class Limits:
    speed: float = 0.8  # m/s
    acceleration: float = 1.0  # m/s²; it brakes harder than it starts.
    turn_speed: float = 1.2  # rad/s
    follow_distance: float = 1.5  # From the middle of the robot to the person, in metres.
    person_stop: float = 1.15  # It never drives towards anyone nearer than this,
    person_slow: float = 2.4  # and slows down from here.
    edge: float = 0.65  # From the middle of the robot to the edge of its area.
    radius: float = 0.42  # From the middle of the robot to its side.
    reach: float = 0.42  # From the middle of the robot to the tip of what sticks out of it, such as its arm.

    def __post_init__(self):
        # The robot turns, so its arm can point anywhere.
        self.reach = max(self.reach, self.radius)
        self.person_stop = max(self.person_stop, self.reach + 0.73)
        self.person_slow = max(self.person_slow, self.person_stop + 1.25)
        self.follow_distance = max(self.follow_distance, self.person_stop + 0.35)
        self.edge = max(self.edge, self.reach + 0.23)
        # A slow robot turns slowly too: its arm sweeps around as it turns.
        self.turn_speed = min(self.turn_speed, 1.5 * self.speed)


@dataclass
class Goal:
    mode: str = WAIT
    person: int | None = None
    spot: np.ndarray | None = None
    distance: float = 0.0  # Stop this far from the spot.


@dataclass
class World:
    """All that the driving needs to know about now."""
    pose: tuple | None = None  # ((x, y), turn)
    held: bool = False  # The button on the robot's controller.
    odometry_age: float = math.inf
    unseen_time: float = math.inf  # Since a camera saw the robot,
    unseen_way: float = math.inf  # and how far it has driven since.
    silent: list = field(default_factory=list)  # Cameras that send nothing.
    people: list = field(default_factory=list)  # [(place, speed)]
    things: list = field(default_factory=list)  # [(place, width)]
    leader: tuple | None = None  # (place, how long ago seen)


def inside(point, area):
    result = False
    for (x1, y1), (x2, y2) in zip(area, np.roll(area, -1, axis=0)):
        if (y1 > point[1]) != (y2 > point[1]) and point[0] < (x2 - x1) * (point[1] - y1) / (y2 - y1) + x1:
            result = not result
    return result


def nearest_edges(point, area):
    """For each side of the area, its point nearest to this one."""
    a, b = np.asarray(area, float), np.roll(np.asarray(area, float), -1, axis=0)
    along = np.clip(((point - a) * (b - a)).sum(axis=1) / np.maximum(((b - a) ** 2).sum(axis=1), 1e-9), 0, 1)
    return a + along[:, None] * (b - a)


def has_room(points, area, edge):
    """For each point, whether the robot can stand there."""
    points, a = np.atleast_2d(points).astype(float), np.asarray(area, float)
    b = np.roll(a, -1, axis=0)
    along = ((points[:, None] - a) * (b - a)).sum(axis=2) / np.maximum(((b - a) ** 2).sum(axis=1), 1e-9)
    near = a + np.clip(along, 0, 1)[..., None] * (b - a)
    free = np.linalg.norm(points[:, None] - near, axis=2).min(axis=1) >= edge
    return free & np.array([inside(point, a) for point in points])


@functools.lru_cache(maxsize=8)
def standing_room(area, edge):
    """Every 5 cm, where the robot can stand. area: a tuple of tuples."""
    low, high = np.min(area, axis=0), np.max(area, axis=0)
    x, y = np.meshgrid(np.arange(low[0], high[0], 0.05), np.arange(low[1], high[1], 0.05))
    spots = np.column_stack([x.ravel(), y.ravel()])
    return spots[has_room(spots, area, edge)]


def pull_inside(point, area, edge):
    """The point, or the nearest one to it that the robot can stand on, or None where there is no room at all."""
    point = np.array(point, float)
    if has_room(point, area, edge)[0]:
        return point
    spots = standing_room(tuple(map(tuple, np.asarray(area, float).tolist())), edge)
    return spots[np.argmin(np.linalg.norm(spots - point, axis=1))] if len(spots) else None


class Driver:
    def __init__(self, area, limits=None):
        self.area = None if area is None else np.asarray(area, float)
        self.limits = limits or Limits()
        self.goal = Goal()
        self.velocity, self.turning, self.moving = np.zeros(2), 0.0, False
        self.look, self.turns = None, False  # Where to look, evened out, and whether it is turning there.
        self.last = None
        self.says = ""

    def wait(self):
        self.goal = Goal()

    def follow(self, person):
        self.goal = Goal(FOLLOW, person=person)

    def go(self, spot, distance=0.0):
        """Returns whether it can go there."""
        spot = np.asarray(spot, float)
        if self.area is None:
            return False
        reachable = pull_inside(spot, self.area, self.limits.edge)
        if reachable is None or not inside(spot, self.area) and np.linalg.norm(reachable - spot) > self.limits.edge + 0.35:
            return False
        self.goal = Goal(GO, spot=reachable, distance=distance)
        return True

    def blocked(self, world):
        """Why the robot must stand still now, or None."""
        if world.odometry_age > 0.3:
            return "No connection to the robot's program."
        if self.area is None:
            return "Mark the area where the robot may drive."
        if world.pose is None:
            return "I do not know yet which thing is the robot."
        if world.silent:
            return "No video from " + ", ".join(world.silent) + "."
        if world.unseen_time > 2.5 or world.unseen_way > 1.0:
            return "No camera sees the robot."
        if pull_inside(world.pose[0], self.area, self.limits.edge) is None:
            return "The area is too small for the robot. Mark a larger one."
        if not inside(world.pose[0], self.area):
            return "The robot is outside its area. Drive it back by hand."
        if not world.held:
            return "Hold the button on the controller."
        if self.goal.mode == FOLLOW and (world.leader is None or world.leader[1] > 0.8):
            return "I do not see the person I follow."
        return None

    def step(self, now, world):
        """The velocity for the robot, (forward, left, turn) in m/s and rad/s."""
        passed = 0.05 if self.last is None else min(max(now - self.last, 0.001), 0.2)
        self.last = now
        why = self.blocked(world)
        if not world.held:
            self.wait()  # Letting go ends the drive: pressing again must not start it.
        if why:
            self.says = why
            self.velocity, self.turning, self.moving = np.zeros(2), 0.0, False
            self.look, self.turns = None, False
            return 0.0, 0.0, 0.0
        place, turn = np.asarray(world.pose[0], float), world.pose[1]
        wanted, look = self.wanted(place, world)
        wanted = self.held_back(place, wanted, world)
        # Starting is gentle; braking, and any slowing for people, is quick.
        change = wanted - self.velocity
        braking = np.linalg.norm(wanted) < np.linalg.norm(self.velocity)
        most = self.limits.acceleration * (3.0 if braking else 1.0) * passed
        size = np.linalg.norm(change)
        self.velocity = self.velocity + change * min(1, most / max(size, 1e-9))
        # Easing the change must not push it towards someone either.
        self.velocity = self.held_back(place, self.velocity, world, around=False)
        spin = 0.0
        if look is None:
            self.look, self.turns = None, False
        else:
            # The cameras' places tremble by some centimetres. The wheels would steer back and forth with every one.
            before = look if self.look is None else self.look
            self.look = before + turn_between(look, before) * (1 - math.exp(-passed / 0.35))
            off = turn_between(self.look, turn)
            self.turns = abs(off) > (0.05 if self.turns else 0.17)
            if self.turns:
                # The real robot does not follow a turn slower than this.
                spin = math.copysign(min(max(1.5 * abs(off), 0.12), self.limits.turn_speed), off)
        self.turning += float(np.clip(spin - self.turning, -1.5 * passed, 1.5 * passed))
        forward, left = turned(self.velocity, -turn)
        return float(forward), float(left), self.turning

    def wanted(self, place, world):
        """The velocity towards the goal, and which way to look."""
        goal, limits = self.goal, self.limits
        if goal.mode == WAIT:
            self.says = "Waiting."
            self.moving = False
            return np.zeros(2), None
        if goal.mode == FOLLOW:
            leader = np.asarray(world.leader[0], float)
            away = place - leader
            distance = np.linalg.norm(away)
            target = pull_inside(leader + away / max(distance, 1e-6) * limits.follow_distance, self.area, limits.edge)
            look = math.atan2(-away[1], -away[0])
            self.says = "Following you."
        else:
            target = goal.spot
            if goal.distance:
                away = place - target
                target = target + away / max(np.linalg.norm(away), 1e-6) * goal.distance
                target = pull_inside(target, self.area, limits.edge)
            look = None
            self.says = "Going there."
        way = target - place
        distance = np.linalg.norm(way)
        # Without two different thresholds it would twitch all the time next to its target.
        self.moving = distance > (0.10 if self.moving else 0.3 if goal.mode == FOLLOW else 0.10)
        if not self.moving:
            if goal.mode == GO:
                self.wait()
                self.says = "I am there."
            return np.zeros(2), look
        if goal.mode == GO and distance > 0.6:
            look = math.atan2(way[1], way[0])
        speed = min(limits.speed, math.sqrt(2 * 0.6 * limits.acceleration * max(distance - 0.05, 0.01)))
        return way / distance * speed, look

    def held_back(self, place, velocity, world, around=True):
        """Takes away what would bring the robot too near to anyone, anything or the edge."""
        limits = self.limits
        velocity = np.array(velocity, float)
        if np.linalg.norm(velocity) < 1e-6:
            return velocity
        keep = []  # [(direction to it, fastest towards it, a person or thing)]
        for person, speed in world.people:
            for spot in (np.asarray(person, float), np.asarray(person, float) + np.asarray(speed, float) * 0.4):
                keep.append((spot - place, limits.person_stop, limits.person_slow, True))
        for thing, width in world.things:
            stop = limits.reach + min(width, 1.5) / 2 + 0.3
            keep.append((np.asarray(thing, float) - place, stop, stop + 1.0, True))
        for near in nearest_edges(place, self.area):
            keep.append((near - place, limits.edge - 0.05, limits.edge + 0.75, False))
        rules = []
        for way, stop, slow, body in keep:
            distance = np.linalg.norm(way)
            if distance < slow:
                most = limits.speed * max(distance - stop, 0) / (slow - stop)
                if body and distance < stop:
                    # Too near already: it may only move if it makes room at the same time.
                    most = -min(0.25, (stop - distance) * 0.8)
                rules.append((way / max(distance, 1e-6), most, body))
        if around:
            for way, most, body in rules:
                too_fast = velocity @ way - most
                if body and too_fast > 0:
                    # Go around: some of the speed goes sideways, to the side that the robot is on already.
                    sideways = np.array([-way[1], way[0]])
                    side = 1.0 if velocity @ sideways >= 0 else -1.0
                    velocity = velocity + sideways * side * 0.8 * too_fast
        # Several rules can pull against each other. After a few rounds they agree, or the robot stands.
        for _ in range(8):
            for way, most, _ in rules:
                velocity = velocity - way * max(velocity @ way - most, 0)
        if any(velocity @ way > most + 0.03 for way, most, _ in rules):
            return np.zeros(2)
        near = max(min([most for _, most, body in rules if body], default=limits.speed), 0)
        most = min(limits.speed, 0.3 + near)
        size = np.linalg.norm(velocity)
        return velocity * min(1, most / size) if size > 1e-9 else velocity
