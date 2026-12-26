"""python test_follow.py: the whole thing on a pretend field, on a pretend clock, without cameras or a robot."""

import datetime
import math
import unittest
import unittest.mock

import cv2
import numpy as np

import drive
import follow
import people as p
import pretend
import view
import voice
from brain import Brain
from robot import Finder, Things, turned


class Field:
    """A pretend robot and people, with the delays and errors of the real ones."""

    LAG = {"one": 0.25, "two": 0.25}  # How old the pictures are when they come.
    OWN_LAG = 0.0  # The part of it that the camera itself needs, which nobody can tell.
    TIMES = False  # Whether it is known when the pictures were taken.

    def __init__(self, robot=(-1.0, -1.0), turn=0.7, bodies=(), noise=1.5, seed=0, area=pretend.AREA):
        self.random, self.noise, self.now = np.random.default_rng(seed), noise, 100.0
        self.place, self.turn, self.velocity = np.array(robot, float), turn, np.zeros(3)
        # The robot's own position begins anywhere, and drifts a little.
        self.own, self.own_turn = np.array([5.0, 2.0]), -1.1
        self.bodies = list(bodies)
        self.brain = Brain(area)
        self.cameras = pretend.CAMERAS
        self.empty = {name: pretend.floor_picture(camera) for name, camera in self.cameras.items()}
        self.finders = {name: Things(camera, self.brain.finder.left_behind) for name, camera in self.cameras.items()}
        self.brain.finder.eyes = self.finders
        self.brain.finder.body = np.array([[x, y, z] for x in (-0.38, 0.38) for y in (-0.38, 0.38) for z in (0, 0.25)])
        self.waiting = []  # Pictures on their way: (when it comes, when it was taken, camera, picture, people in it).
        self.held, self.hand, self.nearest, self.connected = False, None, math.inf, True
        self.dark, self.script = set(), None
        self.slip = 1.01  # How much too far its wheels say it drives.
        self.steps = 0

    def look(self):
        for name, camera in self.cameras.items():
            if name in self.dark:
                continue
            picture = self.empty[name].copy()
            far = sorted([(np.linalg.norm(self.place - camera.position[:2]), None)] +
                         [(np.linalg.norm(b.place - camera.position[:2]), b) for b in self.bodies],
                         key=lambda item: -item[0])
            for _, body in far:
                if body is None:
                    pretend.draw_box(picture, camera, self.place, self.turn, 0.38, 0.25, (40, 40, 190))
                    pretend.draw_box(picture, camera, self.place, self.turn, 0.15, 0.9, (150, 150, 150))
                else:
                    pretend.draw_body(picture, body, camera)
            seen = [s for body in self.bodies if (s := body.seen_by(camera, self.noise, self.random))]
            self.waiting.append((self.now + self.LAG[name], self.now + self.OWN_LAG, name, picture, seen))

    def run(self, seconds):
        for _ in range(round(seconds * 50)):
            self.now += 0.02
            self.steps += 1
            if self.script:
                self.script(self)
            if self.connected:
                self.brain.told(self.now, *self.own, self.own_turn, self.held)
            if self.steps % 5 == 0:
                self.look()
            due = [item for item in self.waiting if item[0] <= self.now]
            if due:
                self.waiting = [item for item in self.waiting if item[0] > self.now]
                self.brain.saw(self.now, [(self.cameras[name], *s) for *_, name, _, seen in due for s in seen],
                               {name: self.finders[name](self.now, picture, seen, 0.42) for *_, name, picture, seen in due},
                               {name: taken for _, taken, name, *_ in due} if self.TIMES else None)
            asked = np.array(self.brain.step(self.now))
            if self.hand is not None:
                asked = np.array(self.hand, float)  # Somebody drives it with the sticks.
            elif not self.held:
                asked = np.zeros(3)
            self.velocity += np.clip(asked - self.velocity, -0.12, 0.12)
            move = turned(self.velocity[:2] * 0.02, self.turn)
            self.place = self.place + move
            self.own = self.own + turned(self.velocity[:2] * 0.02 * self.slip, self.own_turn)
            self.turn += self.velocity[2] * 0.02
            self.own_turn += self.velocity[2] * 0.02
            for body in self.bodies:
                self.nearest = min(self.nearest, np.linalg.norm(body.place - self.place))

    def find_robot(self):
        """What the person does at the start: an empty floor first, then a short drive by hand."""
        self.run(3)
        self.hand = (0.6, 0.1, 0.0)
        self.run(3.5)
        # The page says when it is found. Until then they drive on, another way.
        for _ in range(8):
            if self.brain.finder.found:
                break
            middle = turned(-self.place, -self.turn) + [0.3, 0.8]
            self.hand = (*(middle / np.linalg.norm(middle) * 0.6), 0.0)
            self.run(1)
        self.hand = (0, 0, 0)
        self.run(1)
        self.hand = None
        self.held = True
        self.run(0.1)
        self.nearest = math.inf  # The program did not drive until now.

    def error(self):
        place, turn = self.brain.finder.pose()
        return np.linalg.norm(place - self.place), abs(math.remainder(turn - self.turn, math.tau))


def walk(body, speed):
    def script(field):
        body.place = body.place + np.array(speed) * 0.02
        body.looks = math.atan2(speed[1], speed[0])
    return script


class Robot(unittest.TestCase):
    def test_found_by_its_movement(self):
        for seed, start, turn in ((0, (-1, -1), 0.7), (1, (1.5, 1.0), 2.6), (2, (0, -1.5), 1.4)):
            person = pretend.Body((2.5, 0))
            field = Field(start, turn, [person], seed=seed)
            field.script = walk(person, (-0.25, 0.1))  # Someone else moves too.
            field.find_robot()
            self.assertTrue(field.brain.finder.found, field.brain.finder.why)
            place, angle = field.error()
            self.assertLess(place, 0.25)
            self.assertLess(angle, 0.2)

    def test_not_found_while_it_stands(self):
        person = pretend.Body((2.5, 0))
        field = Field(bodies=[person])
        field.script = walk(person, (-0.3, 0))
        field.run(12)
        self.assertFalse(field.brain.finder.found)

    def test_position_jump_forgets(self):
        field = Field()
        field.find_robot()
        self.assertTrue(field.brain.finder.found)
        field.own = field.own + 3
        field.run(0.1)
        self.assertFalse(field.brain.finder.found)


class Standing(unittest.TestCase):
    def test_waits_a_minute_and_goes_on(self):
        body = pretend.Body((2.6, 1.5), looks=math.pi)
        field = Field((-2.5, -1.5), bodies=[body])
        field.find_robot()
        field.brain.heard(field.now, "follow")
        field.run(70)
        self.assertLess(field.brain.finder.unseen(field.now)[0], 1)
        before = field.place
        field.script = walk(body, (-0.3, -0.5))
        field.run(8)
        self.assertGreater(np.linalg.norm(field.place - before), 0.4, field.brain.says)
        self.assertLess(field.error()[0], 0.25)

    def test_a_box_stays_in_the_way(self):
        camera = pretend.CAMERAS["one"]
        things, empty = Things(camera), pretend.floor_picture(camera)
        for i in range(600):
            picture = empty.copy()
            if i > 20:
                pretend.draw_box(picture, camera, np.array([-1.0, -1.0]), 0.3, 0.3, 0.5, (40, 90, 140))
            seen = things(i * 0.1, picture, [], 0.42)
        self.assertEqual(len(seen), 1)

    def test_a_shadow_on_the_tape_does_not_move_it(self):
        camera = pretend.CAMERAS["one"]
        places = []
        for spike in False, True:
            things, empty = Things(camera), pretend.floor_picture(camera)
            for i in range(40):
                picture = empty.copy()
                if i > 20:
                    pretend.draw_box(picture, camera, np.array([-1.0, -1.0]), 0.3, 0.35, 0.3, (40, 90, 140))
                    if spike:
                        (x, y), _ = camera.project([-1.0, -1.0, 0.0])[0][0], None
                        cv2.rectangle(picture, (int(x), int(y)), (int(x) + 9, int(y) + 85), (10, 10, 10), -1)
                seen = things(i * 0.1, picture, [], 0.42)
            places.append(seen[0][0])
        self.assertLess(np.linalg.norm(places[0] - places[1]), 0.06)

    def test_floor_under_a_person_at_the_start(self):
        camera = pretend.CAMERAS["one"]
        for box in False, True:
            body, random = pretend.Body((-1.0, -1.0)), np.random.default_rng(0)
            things, empty = Things(camera), pretend.floor_picture(camera)
            for i in range(120):
                picture, bodies = empty.copy(), []
                if i < 40:
                    pretend.draw_body(picture, body, camera)
                    bodies = [body.seen_by(camera, 1, random)]
                    self.assertIsNotNone(bodies[0])
                elif box:
                    pretend.draw_box(picture, camera, np.array([-1.0, -1.0]), 0.3, 0.3, 0.5, (40, 90, 140))
                if i == 45:
                    self.assertTrue(seen)
                seen = things(i * 0.1, picture, bodies, 0.42)
            self.assertEqual(bool(seen), box)


class Lost(unittest.TestCase):
    def test_moved_while_it_could_not_tell(self):
        """Lifted and turned by hand, or its gyro set to zero: its own idea of the field is wrong from then on."""
        field = Field((-1.5, -1.0))
        field.find_robot()
        field.run(3)
        field.place, field.turn = field.place + (1.8, 0.4), field.turn + 0.42
        field.run(1)
        field.find_robot()
        field.hand = None
        field.run(1)
        self.assertLess(field.error()[0], 0.25)
        self.assertLess(field.error()[1], 0.15)

    def test_wheels_that_slip(self):
        body = pretend.Body((2.2, 0.2), looks=math.pi)
        field = Field((-1.5, -1.0), bodies=[body])
        field.slip = 1.17
        field.find_robot()
        # Further away from them it has a longer way around.
        field.brain.driver.limits = drive.Limits(speed=0.5, reach=0.9)
        field.brain.heard(field.now, "follow")
        errors = []
        for i in range(50):  # It learns in steps, each time after 1.5 m.
            body.place = np.array([1.9 * math.cos(i * 0.16) + 0.3, 1.6 * math.sin(i * 0.16) + 0.2])
            field.run(1)
            errors.append(field.error()[0])
        self.assertLess(np.median(errors), 0.1)
        self.assertLess(max(errors), 0.3)
        self.assertAlmostEqual(field.brain.finder.scale, 1 / 1.17, delta=0.05)

    def test_a_button_that_sets_the_gyro(self):
        field = Field((-1.5, -1.0))
        field.find_robot()
        field.hand = (0, 0, 2.0)
        field.run(2)
        self.assertTrue(field.brain.finder.found)
        field.own_turn += 0.25
        field.run(0.1)
        self.assertFalse(field.brain.finder.found)

    def test_an_empty_spot_does_not_pull_it(self):
        finder = Finder()
        finder.turn, finder.shift = 0.0, np.zeros(2)
        for i in range(400):
            now, x = i * 0.05, max(0, i - 100) * 0.002
            finder.odometry(now, x, 0.0, 0.0)
            if i > 10:
                finder.things(now, "one", [(np.zeros(2), 0.8, False)])
        self.assertLess(abs(finder.pose()[0][0] - x), 0.6)


class Arm(unittest.TestCase):
    def finder(self):
        finder = Finder()
        finder.turn, finder.shift, finder.reach = 0.0, np.zeros(2), 0.9
        finder.cameras = {"one": (-3.0, 0.5, 3.5), "side": (1.0, 7.0, 3.5)}
        return finder

    def test_the_arm_is_not_in_its_way(self):
        finder = self.finder()
        for i in range(300):
            now, x = i * 0.05, i * 0.01
            finder.odometry(now, x, 0.0, 0.0)
            if i > 10:
                late = finder.own_place(now - 0.2)
                # As it was on the real field: seen from the side, the arm seems to stand beside the robot.
                for name, arm in ("one", (1.2, 0.0)), ("side", (0.57, -0.82)):
                    self.assertEqual(finder.things(now, name, [(late, 0.8, False), (late + arm, 0.32, False)]), [], name)

    def test_a_box_in_front_is(self):
        finder, box = self.finder(), np.array([3.0, 0.1])
        for i in range(210):
            now, x = i * 0.05, i * 0.01
            finder.odometry(now, x, 0.0, 0.0)
            if i > 10:
                late = finder.own_place(now - 0.2)
                self.assertEqual(len(finder.things(now, "one", [(late, 0.8, False), (box, 0.3, False)])), 1, x)

    def test_a_box_that_comes_out_from_behind_it(self):
        """Only seen once the robot is near: it counts as soon as the robot has moved on a little."""
        finder, box, seen = self.finder(), np.array([3.0, 0.1]), {}
        for i in range(300):
            now, x = i * 0.05, 2.0 + max(0, 100 - i) * -0.01 + max(0, i - 200) * -0.01
            finder.odometry(now, x, 0.0, 0.0)
            if i > 105:
                late = finder.own_place(now - 0.2)
                seen[round(x, 2)] = len(finder.things(now, "one", [(late, 0.8, False), (box, 0.3, False)]))
        self.assertEqual(seen[1.5], 1)

    def test_keeps_the_arm_away_from_people(self):
        limits = drive.Limits(reach=0.9)
        self.assertGreater(limits.person_stop - limits.reach, 0.7)
        body = pretend.Body((2.2, 1.2), looks=math.pi)
        field = Field(bodies=[body])
        field.brain.driver.limits = limits
        field.brain.finder.reach = 0.9
        field.brain.finder.cameras = {name: camera.position for name, camera in field.cameras.items()}
        field.find_robot()
        field.brain.heard(field.now, "follow")
        field.run(8)
        self.assertGreater(field.nearest, 1.6)
        self.assertLess(np.linalg.norm(field.place - body.place), 2.4)

    def test_a_hand_that_reaches_into_a_picture(self):
        brain = Brain([[-4, -4], [4, -4], [4, 4], [-4, 4]])
        brain.finder.cameras = {"one": np.array([-6.0, 0.0, 3.5])}
        person = p.Person(1, 10.0, np.array([0.0, 0.8]))
        person.seen = 10.0
        brain.people.all = [person]
        hand = np.array([2.5, 0.3])
        self.assertTrue(brain.is_hand(10.1, "one", hand, 0.5, True))
        self.assertFalse(brain.is_hand(10.1, "one", hand, 0.5, False))
        self.assertFalse(brain.is_hand(10.1, "one", np.array([2.5, -3.0]), 0.5, True))
        self.assertFalse(brain.is_hand(12.0, "one", hand, 0.5, True))

    def test_one_camera_does_not_guess_a_far_spot(self):
        for sure, away, goes in (False, 3.0, True), (False, 4.5, False), (True, 4.5, True):
            brain = Brain([[-9, -9], [9, -9], [9, 9], [-9, 9]])
            brain.held = True
            person = p.Person(1, 10.0, np.zeros(2))
            person.sure = sure
            brain.there(10.0, person, np.array([away, 0.0]))
            self.assertEqual(brain.driver.goal.mode == drive.GO, goes, (sure, away))

    def test_turns_without_twitching(self):
        """Next to a person who stands, with the trembling that the real cameras had."""
        for start in 0.0, 0.8:
            driver = drive.Driver([[-9, -9], [9, -9], [9, 9], [-9, 9]], drive.Limits(speed=0.3, reach=0.9))
            driver.follow(1)
            random, turn, before, changes = np.random.default_rng(0), start, 0.0, 0
            for i in range(1000):
                if i % 5 == 0:
                    shake, twist = random.normal(0, 0.04, (2, 2)), random.normal(0, 0.02)
                world = drive.World(pose=(shake[0], turn + twist), held=True, odometry_age=0, unseen_time=0,
                                    unseen_way=0, leader=(np.array([2.0, 0]) + shake[1], 0))
                spin = driver.step(i * 0.02, world)[2]
                turn += spin * 0.02
                changes += (abs(spin) > 0.01) != (abs(before) > 0.01)
                before = spin
            self.assertLess(abs(turn), 0.2)
            self.assertLess(changes, 6, start)

    def test_slow_means_turning_slowly_too(self):
        self.assertEqual(drive.Limits().turn_speed, 1.2)
        self.assertLess(drive.Limits(speed=0.3).turn_speed, 0.5)

    def test_goals_are_inside_the_real_area(self):
        area = [[4.01, 5.02], [7.16, 4.93], [7.77, 4.24], [9.89, 4.25], [9.93, 3.40], [10.78, 3.36], [10.82, 0.33],
                [10.64, -0.93], [10.95, -2.34], [7.51, -2.29], [6.67, -1.58], [5.40, -1.06], [4.31, -0.94]]
        driver, accepted = drive.Driver(area, drive.Limits(reach=0.9)), 0
        for x in np.arange(2, 13, 0.3):
            for y in np.arange(-4, 7, 0.3):
                if driver.go((x, y)):
                    accepted += 1
                    self.assertTrue(drive.has_room(driver.goal.spot, area, driver.limits.edge - 1e-6)[0], (x, y))
                else:
                    self.assertFalse(drive.inside((x, y), area))
        self.assertGreater(accepted, 400)
        self.assertFalse(drive.Driver([[0, 0], [2, 0], [2, 2], [0, 2]], drive.Limits(reach=0.9)).go((1, 1)))

    def test_a_spot_near_the_edge_is_not_refused(self):
        driver = drive.Driver([[0, 0], [6, 0], [6, 6], [0, 6]], drive.Limits(reach=0.9))
        for spot, goes in ((0.1, 3), True), ((5.8, 5.8), True), ((-0.3, 3), True), ((-1.0, 3), False):
            self.assertEqual(driver.go(spot), goes, spot)
        driver.go((0.1, 3))
        self.assertGreater(driver.goal.spot[0], 1.0)


class Area(unittest.TestCase):
    def test_corners(self):
        ring = [[math.cos(a) * 2, math.sin(a) * 2] for a in np.linspace(0, math.tau, 40, endpoint=False)]
        follow.check_area(ring)
        follow.check_area([[0, 0], [4, 0], [4, 4], [2, 1], [0, 4]])
        for wrong, why in ((ring[:2], "at least three"), (ring * 3, "100 is the most"),
                           ([[0, 0], [4, 4], [4, 0], [0, 4]], "crosses itself")):
            with self.assertRaisesRegex(ValueError, why):
                follow.check_area(wrong)


class Whole(unittest.TestCase):
    def test_follow_point_stop(self):
        body = pretend.Body((2.2, 1.2), looks=math.pi)
        field = Field(bodies=[body])
        field.find_robot()
        body.right = "up"
        field.run(1.6)
        body.right = "hang"
        self.assertEqual(field.brain.driver.goal.mode, drive.FOLLOW)
        field.run(6)
        distance = np.linalg.norm(field.place - body.place)
        self.assertTrue(1.2 < distance < 2.0, distance)
        # They walk away, and it comes along.
        field.script = walk(body, (0.0, -0.5))
        field.run(5)
        field.script = None
        field.run(4)
        distance = np.linalg.norm(field.place - body.place)
        self.assertTrue(1.2 < distance < 2.0, distance)
        # They point somewhere.
        spot = np.array([2.7, 1.7])
        body.looks = math.atan2(*(spot - body.place)[::-1])
        body.right = spot
        field.run(2)
        self.assertEqual(field.brain.driver.goal.mode, drive.GO, field.brain.log)
        field.run(10)
        self.assertLess(np.linalg.norm(field.place - spot), 0.7)
        self.assertGreater(field.nearest, 0.85)
        # Both hands stop it at once.
        body.right = "hang"
        field.run(1)
        body.right = "up"
        field.run(1.5)
        body.right = "hang"
        field.run(1)
        self.assertGreater(np.linalg.norm(field.velocity[:2]), 0.1, field.brain.says)
        body.left = body.right = "up"
        field.run(1.2)
        self.assertLess(np.linalg.norm(field.velocity[:2]), 0.02)
        self.assertEqual(field.brain.driver.goal.mode, drive.WAIT)

    def following(self):
        body = pretend.Body((2.6, 1.5), looks=math.pi)
        field = Field((-2.5, -1.5), bodies=[body])
        field.find_robot()
        field.brain.heard(field.now, "follow")
        field.run(1.2)
        self.assertGreater(np.linalg.norm(field.velocity[:2]), 0.3, field.brain.says)
        return field, body

    def stands(self, field, within):
        field.run(within)
        self.assertLess(np.linalg.norm(field.velocity[:2]), 0.02, field.brain.says)

    def test_one_hand_stops_it_too(self):
        """Of two raised hands only one may be seen. It once took that for "follow me"."""
        for command in "follow", "go":
            field, body = self.following()
            if command == "go":
                field.brain.go(field.now, np.array([1.0, 1.0]), "Going there.")
            body.right = "up"
            self.stands(field, 1.6)
            self.assertEqual(field.brain.driver.goal.mode, drive.WAIT)
            field.run(3)  # Still up: that is no new command.
            self.assertEqual(field.brain.driver.goal.mode, drive.WAIT, command)
            body.right = "hang"
            field.run(1)
            body.right = "up"
            field.run(1.6)
            self.assertEqual(field.brain.driver.goal.mode, drive.FOLLOW)
            field.run(2)  # The hand that started it does not stop it.
            self.assertEqual(field.brain.driver.goal.mode, drive.FOLLOW)

    def test_letting_go_stops_and_stays_stopped(self):
        field, _ = self.following()
        field.held = False
        self.stands(field, 0.4)
        field.held = True
        self.stands(field, 2)

    def test_lost_video_stops(self):
        field, _ = self.following()
        field.dark = {"two"}
        self.stands(field, 1.5)

    def test_lost_connection_stops(self):
        field, _ = self.following()
        field.connected = False
        self.stands(field, 0.7)

    def test_lost_person_stops(self):
        field, body = self.following()
        body.place = np.array([40.0, 40.0])
        self.stands(field, 1.8)

    def test_stop_beats_an_arm_that_still_points(self):
        field, body = self.following()
        body.right = field.place + turned(np.array([0.0, 1.5]), field.turn)
        body.looks = math.atan2(*(body.right - body.place)[::-1])
        field.run(2)
        self.assertEqual(field.brain.driver.goal.mode, drive.GO, field.brain.log)
        field.brain.heard(field.now, "stop")
        field.script = lambda f: setattr(body, "right", body.right + np.array([0.0, -0.01]))
        field.run(4)
        self.assertEqual(field.brain.driver.goal.mode, drive.WAIT)

    def test_does_not_push_through_someone(self):
        """Somebody stands right in the way."""
        body, other = pretend.Body((3.0, 0.8), looks=math.pi), pretend.Body((0.6, 0.2))
        field = Field((-2.4, -0.9), 0.3, [body, other])
        field.find_robot()
        field.brain.leader = min(field.brain.people.all, key=lambda x: np.linalg.norm(x.place - body.place)).number
        field.brain.heard(field.now, "follow")
        start = np.linalg.norm(field.place - other.place)  # Where the driving by hand ended, maybe near them.
        field.nearest = math.inf
        field.run(12)
        self.assertGreater(field.nearest, min(start, 1.0) - 0.05)
        self.assertGreater(np.linalg.norm(field.place - other.place), 1.0)

    def test_someone_steps_in_front(self):
        field, _ = self.following()
        other = pretend.Body(field.place + np.array([1.9, 1.6]))
        field.bodies.append(other)
        towards = field.place - other.place
        field.script = walk(other, 0.8 * towards / np.linalg.norm(towards))
        field.run(1.2)
        field.script = None
        field.run(3)
        self.assertGreater(field.nearest, 0.75)

    def test_stays_in_its_area(self):
        body = pretend.Body((1.0, 0.0), looks=0)
        field = Field(bodies=[body])
        field.find_robot()
        field.brain.heard(field.now, "follow")
        field.run(3)
        field.script = lambda f: (walk(body, (0, 0.9))(f) if body.place[1] < 2.9 else None,
                                  self.assertLess(f.place[1], 2.7))
        field.run(9)

    def test_pointing_outside_is_refused(self):
        driver = drive.Driver(pretend.AREA)
        self.assertFalse(driver.go((9, 0)))
        self.assertTrue(driver.go((3.9, 2.9)))
        self.assertTrue(drive.inside(driver.goal.spot, driver.area))

    def test_elevator_needs_the_button(self):
        brain = Brain(pretend.AREA)
        brain.heard(1, "elevator high")
        self.assertEqual(brain.elevator_count, 0)
        brain.held = True
        brain.heard(1, "elevator high")
        self.assertEqual((brain.elevator, brain.elevator_count), ("high", 1))


class WholeWithTimes(Whole):
    """The same with the times at which the pictures were taken, and one camera that is later than the other."""

    def setUp(self):
        for name, value in ("TIMES", True), ("LAG", {"one": 0.25, "two": 0.45}), ("OWN_LAG", 0.05):
            patch = unittest.mock.patch.object(Field, name, value)
            patch.start()
            self.addCleanup(patch.stop)

    def test_learns_what_the_camera_itself_needs(self):
        field = Field()
        field.find_robot()
        field.script = lambda f: setattr(f, "hand", (0.7 * math.cos(f.now), 0.7 * math.sin(f.now), 0.0))
        field.run(30)
        self.assertLess(field.error()[0], 0.12)
        for name in field.cameras:
            self.assertLess(field.brain.finder.lag[name, True], 0.12, name)


class StopsDead(unittest.TestCase):
    """Somebody walks 1.5 m/s and stops at once. The map then shows them too far on for a moment, but the robot must not
    come nearer to them than it does without the times."""

    def nearest(self, times, towards, mode):
        body = pretend.Body((3.2, 1.6) if towards else (0.9, 0.6))
        with unittest.mock.patch.multiple(Field, TIMES=times, LAG={"one": 0.3, "two": 0.3}):
            field = Field((-2.5, -1.5), bodies=[body])
            field.find_robot()
            field.hand, field.held = None, True
            field.brain.leader = field.brain.people.all[0].number
            if mode == "follow":
                field.brain.heard(field.now, "follow")
            else:
                field.brain.go(field.now, np.array([3.0, 2.0]), "Going there.")
            field.run(0.6)
            way = (field.place - body.place) * (1 if towards else -1)
            field.script = walk(body, 1.5 * way / np.linalg.norm(way))
            for _ in range(60):
                if towards and np.linalg.norm(field.place - body.place) < 1.7 or not towards and body.place[0] > 2.7:
                    break
                field.run(0.02)
            field.script, field.nearest = None, math.inf
            field.run(5)
            return field.nearest

    def test_keeps_its_distance(self):
        for towards in True, False:
            for mode in "follow", "go":
                with self.subTest(towards=towards, mode=mode):
                    before, now = self.nearest(False, towards, mode), self.nearest(True, towards, mode)
                    # While it follows, it may rest anywhere from its following distance on.
                    self.assertGreater(now, min(before, drive.Limits().follow_distance) - 0.03)
                    self.assertGreater(now, drive.Limits().person_stop)

    def test_both_places_count(self):
        brain, person = Brain(pretend.AREA), p.Person(1, 10.0, np.array([1.0, 0.0]), 9.7)
        person.speed = np.array([1.5, 0.0])
        brain.people.all = [person]
        with unittest.mock.patch.object(brain.driver, "step") as step:
            brain.step(10.0)
        places = [place[0] for place, _ in step.call_args.args[1].people]
        self.assertAlmostEqual(min(places), 1.0)
        self.assertAlmostEqual(max(places), 1.45)


class LatePictures(unittest.TestCase):
    """Where the map shows somebody, when the pictures come late."""

    def walk(self, times, lags, rate=10):
        """Mean distance from the truth while somebody walks, and while they stand before that."""
        random, people, body = np.random.default_rng(1), p.People(), pretend.Body((-2.0, 0.0))
        waiting, errors = [], {"stands": [], "walks": []}
        for i in range(700):
            now = i * 0.01
            if i > 300:
                body.place = body.place + np.array([0.012 if i < 500 else -0.012, 0.002])
            for name, camera in pretend.CAMERAS.items():
                if i % (100 // rate) == 0 and (seen := body.seen_by(camera, 1.5, random)):
                    waiting.append((now + lags[name], now, camera, seen))
            due = [item for item in waiting if item[0] <= now]
            waiting = [item for item in waiting if item[0] > now]
            if due:
                people.update(now, [(camera, *seen) for *_, camera, seen in due],
                              {camera.name: taken for _, taken, camera, _ in due} if times else None)
            if i > 100:
                self.assertEqual(len(people.all), 1)
                errors["walks" if i > 300 else "stands"].append(np.linalg.norm(people.all[0].at(now) - body.place))
        return np.mean(errors["walks"]), np.mean(errors["stands"])

    def test_the_dot_keeps_up(self):
        for lags in {"one": 0.25, "two": 0.25}, {"one": 0.2, "two": 0.4}:
            before, _ = self.walk(False, lags)
            walks, stands = self.walk(True, lags)
            self.assertGreater(before, 0.25)
            self.assertLess(walks, 0.18, lags)
            self.assertLess(walks, 0.6 * before, lags)
            self.assertLess(stands, 0.03, lags)

    def test_an_older_picture_does_not_pull_them_back(self):
        person = p.Person(1, 10.0, np.zeros(2))
        person.speed = np.array([1.0, 0.0])
        person.update(10.2, p.Sight(np.array([-0.3, 0.0]), [], 9.7))
        self.assertLess(np.linalg.norm(person.place), 0.01)
        self.assertEqual((person.taken, person.seen), (10.0, 10.2))
        self.assertEqual(person.speed[0], 1.0)

    def test_two_cameras_give_the_track_of_one(self):
        """Steadily late by different times, and each alone with the same person."""
        def track(cameras):
            people, places = p.People(), []
            for i in range(120):
                now = i * 0.05
                due = [name for n, name in enumerate(cameras) if i % 2 == n % 2]
                taken = {name: now - cameras[name] for name in due}
                if due:
                    bodies = {name: pretend.Body((-2 + 1.2 * max(taken[name] - 2, 0), 0.2)) for name in due}
                    people.update(now, [(pretend.CAMERAS[name], *bodies[name].seen_by(pretend.CAMERAS[name]))
                                        for name in due], taken)
                if i > 60:
                    self.assertEqual(len(people.all), 1)
                    places.append(people.all[0].at(now))
            return np.array(places)
        both = track({"one": 0.2, "two": 0.45})
        for name, lag in ("one", 0.2), ("two", 0.45):
            self.assertLess(np.linalg.norm(both - track({name: lag}), axis=1).max(), 0.08, name)

    def test_a_jump_in_the_times(self):
        """As when a camera begins again: the times go back or forward at once, and one picture is seconds old."""
        camera = pretend.CAMERAS["one"]
        for jump in -0.7, 0.2, -5.0:
            brain, largest, before = Brain(pretend.AREA), 0, None
            for i in range(80):
                now, off = i * 0.1, jump if 40 <= i < 48 else 0.0
                really = now - 0.25 + (off if jump == -5.0 else 0)  # An old picture shows an old place.
                body = pretend.Body((-2 + 0.6 * max(really, 0), 0.2))
                brain.saw(now, [(camera, *body.seen_by(camera))], {}, {"one": now - 0.25 + off})
                self.assertEqual(len(brain.people.all), 1, (jump, i))
                place = brain.people.all[0].at(now)
                if i > 20:
                    largest = max(largest, np.linalg.norm(place - before))
                    self.assertLess(np.linalg.norm(place - (-2 + 0.6 * now, 0.2)), 0.55, (jump, i))
                before = place
            self.assertLess(largest, 0.4, jump)

    def test_a_video_that_is_seconds_late_stops_the_robot(self):
        brain = Brain(pretend.AREA)
        for i in range(20):  # Late from the start.
            brain.saw(i * 0.1, [], {"one": []}, {"one": i * 0.1 - 2})
        self.assertEqual(brain.things, {})
        with unittest.mock.patch.object(brain.driver, "step") as step:
            brain.step(2.0)
        self.assertEqual(step.call_args.args[1].silent, ["one"])

    def test_never_far_ahead(self):
        """A video that stops, or is seconds late, must not send the dot over the whole field."""
        person = p.Person(1, 10.0, np.zeros(2), 6.0)
        person.speed = np.array([1.5, 0.0])
        self.assertLess(person.at(10.0)[0], 0.8)


class Apart(unittest.TestCase):
    """People who point, for cameras whose pictures do not come together."""

    def aims(self, times, lag, phase, pace=0.0, tries=60):
        """(right, wrong, missed) of the first spots that were read. lag, phase: how much later the second camera's
        pictures come, and are taken."""
        random, right, wrong, count = np.random.default_rng(3), 0, 0, 0
        while count < tries:
            place, spot = random.uniform([-1.5, -0.8], [1.5, 0.8]), random.uniform([-4, -3], [4, 3])
            way, turn = spot - place, random.uniform(0, math.tau)
            if not 1.3 < np.linalg.norm(way) < 3.5:
                continue
            count += 1
            looks, pictures = math.atan2(way[1], way[0]) + random.normal(0, 0.3), {}
            for i in range(25):
                for k, (name, camera) in enumerate(pretend.CAMERAS.items()):
                    taken = i * 0.1 + k * phase
                    body = pretend.Body(place + pace * (taken - 1.5) * np.array([math.cos(turn), math.sin(turn)]), looks)
                    body.right = spot if taken > 0.8 else "hang"
                    if seen := body.seen_by(camera, 1.5, random):
                        pictures.setdefault(round(taken + 0.25 + k * lag, 3), []).append((taken, camera, seen))
            people, aim = p.People(), None
            for came, those in sorted(pictures.items()):
                people.update(came, [(camera, *seen) for _, camera, seen in those],
                              {camera.name: taken for taken, camera, _ in those} if times else None)
                if aim is None and people.all:
                    aim = people.all[0].pointing(came)
            if aim is not None:
                good = np.linalg.norm(aim - spot) < 0.6
                right, wrong = right + good, wrong + (not good)
        return right / tries, wrong / tries, 1 - (right + wrong) / tries

    def test_pointing_is_read_all_the_same(self):
        for pace in 0.0, 0.5:
            for lag, phase in (0, 0), (0.05, 0), (0.1, 0), (0.2, 0), (0, 0.05), (0.12, 0.03):
                right, wrong, missed = self.aims(True, lag, phase, pace)
                self.assertGreater(right, 0.93, (pace, lag, phase))
                self.assertEqual(wrong, 0, (pace, lag, phase))

    def test_without_the_times_nothing_is_paired(self):
        person = p.Person(1, 0.0, np.zeros(2))
        for i, camera in enumerate(pretend.CAMERAS.values()):
            view = camera, *pretend.Body((0, 0)).seen_by(camera)
            sight = p.Sight(np.zeros(2), [view], i * 0.05)
            person.update(i * 0.05, sight)
            self.assertIs(person.pointing_arms(sight), sight.arms)
        self.assertEqual(person.views, {})

    def test_an_old_picture_of_an_arm_is_dropped(self):
        person = p.Person(1, 0.0, np.zeros(2))
        for (name, camera), taken, left in zip(pretend.CAMERAS.items(), (0.0, 0.6), ({"one"}, {"two"})):
            view = camera, *pretend.Body((0, 0)).seen_by(camera)
            person.update(taken, p.Sight(np.zeros(2), [view], taken, {name: taken}))
            self.assertEqual(set(person.views), left)

    def test_a_raised_hand_does_not_wait(self):
        """The other camera's last picture still shows it hanging."""
        body, person = pretend.Body((0, 0)), p.Person(1, 0.0, np.zeros(2))
        for i, (name, camera) in enumerate(pretend.CAMERAS.items()):
            body.right = "up" if i else "hang"
            person.update(i * 0.05, p.Sight(np.zeros(2), [(camera, *body.seen_by(camera))], i * 0.05, {name: i * 0.05}))
        self.assertEqual(person.ups[-1][1], 1)


class PictureTimes(unittest.TestCase):
    ZERO = "2026-12-26T06:00:00.123456789+02:00"  # As Go writes it.
    CLOCK = datetime.datetime(2026, 12, 26, 4, 0, 0, 123456, datetime.timezone.utc).timestamp()

    def times(self):
        times = view.Times("nowhere")
        times.learn({"cameras": [{"name": "one", "video_zero": self.ZERO}, {"name": "dark"}]}, 500.0, self.CLOCK + 60)
        return times

    def test_from_the_time_in_the_video(self):
        times = self.times()
        self.assertAlmostEqual(times.taken("one", 400.0, 500.0, 59.7), 499.7, places=4)
        self.assertAlmostEqual(times.taken("one", 400.0, 500.0, 50.0), 490.0, places=4)  # Really that late.
        # A camera without video, one that nobody knows, and a picture without a time count from when they came.
        for name, at in ("dark", 1.0), ("other", 1.0), ("one", None):
            self.assertEqual(times.taken(name, 400.0, 500.0, at), 500.0)

    def test_a_clock_that_is_set(self):
        """The receiver gives the 0 by the clock as it is now, so nothing moves."""
        times = self.times()
        zero = datetime.datetime.fromtimestamp(self.CLOCK + 3600, datetime.timezone.utc).isoformat()
        times.learn({"cameras": [{"name": "one", "video_zero": zero}]}, 501.0, self.CLOCK + 3600 + 61)
        self.assertAlmostEqual(times.taken("one", 400.0, 501.0, 60.7), 500.7, places=4)

    def test_a_camera_that_began_again(self):
        times = self.times()
        # What is known may still be about the video before: by its 0 this one would be a minute old, or not taken yet.
        self.assertEqual(times.taken("one", 499.0, 500.0, 0.2), 500.0)
        self.assertEqual(times.taken("one", 400.0, 500.0, 61.0), 500.0)
        times.learn({"cameras": [{"name": "one", "video_zero": self.ZERO}]}, 501.0, self.CLOCK + 2)
        self.assertAlmostEqual(times.taken("one", 499.0, 501.0, 1.7), 500.7, places=4)

    def test_an_answer_without_it_keeps_what_is_known(self):
        times = self.times()
        times.learn({"cameras": [{"name": "one"}]}, 501.0, self.CLOCK + 61)
        self.assertAlmostEqual(times.taken("one", 400.0, 501.0, 60.7), 500.7, places=4)


class Pointing(unittest.TestCase):
    def test_one_camera_is_enough(self):
        random, errors, hung = np.random.default_rng(3), [], 0
        camera = pretend.CAMERAS["one"]
        for _ in range(250):
            place, spot = random.uniform([-3, -2.5], [3, 1]), random.uniform([-4, -3], [4, 3])
            way = spot - place
            if not 1.3 < np.linalg.norm(way) < 4:
                continue
            body = pretend.Body(place, math.atan2(way[1], way[0]) + random.normal(0, 0.3), random.uniform(1.6, 1.9))
            body.right = spot
            person = None
            for i in range(12):
                seen = body.seen_by(camera, 1.5, random)
                if seen is None:
                    break
                found = p.join_views([(camera, *seen)])
                person = person or p.Person(1, 0, found[0].place)
                person.update(i / 10, found[0])
            if person is None or person.pointing(1.1) is None:
                continue
            errors.append(np.linalg.norm(person.pointing(1.1) - spot) / np.linalg.norm(way))
            hung += person.sight.arms[0].points_at is not None
        self.assertGreater(len(errors), 60)
        self.assertLess(np.median(errors), 0.12)
        self.assertLess(np.percentile(errors, 90), 0.4)
        self.assertEqual(hung, 0)


    def test_a_camera_that_guesses_the_arms_wrong(self):
        """Beside two cameras that are right, as the one behind somebody in the tent."""
        cameras = [*pretend.CAMERAS.values(), pretend.camera("back", (4.5, 3.5, 2.5), (0, 0, 0), 900)]
        for pace in (0.12, 0.35):  # Between two pictures: a fast computer, and a slow one.
            random, ups, aims, tries = np.random.default_rng(5), 0, 0, 0
            for _ in range(60):
                place = random.uniform([-1.5, -0.8], [1.5, 0.8])
                turn = random.uniform(-math.pi, math.pi)
                spot = place + 1.8 * np.array([math.cos(turn), math.sin(turn)])
                body = pretend.Body(place, turn, 1.8)
                results = []
                for arm in ("up", spot):
                    person = p.People()
                    for i in range(round(2 / pace)):
                        body.right = arm
                        seen = [(c, *s) for c in cameras[:2] if (s := body.seen_by(c, 1.5, random))]
                        body.right = "hang"
                        seen += [(c, *s) for c in cameras[2:] if (s := body.seen_by(c, 1.5, random))]
                        person.update(i * pace, seen)
                    results.append((person.all[0], i * pace, len(seen)))
                if min(count for *_, count in results) < 3:
                    continue
                tries += 1
                ups += results[0][0].hand_up(results[0][1])
                aim = results[1][0].pointing(results[1][1])
                aims += aim is not None and np.linalg.norm(aim - spot) < 0.6
            self.assertGreater(tries, 20)
            self.assertGreater(ups, 0.9 * tries, (pace, tries))
            self.assertGreater(aims, 0.7 * tries, (pace, tries))


    def test_a_raised_hand_above_the_picture(self):
        """As in the tent, near a camera: the model then puts the hand at the upper edge."""
        body = pretend.Body((0, 0))
        body.right = "up"
        views = []
        for side in (-1.7, 1.7):
            camera = pretend.camera("near", (-4, side, 3.5), (0, side / 4, 0.45), 1400)
            points, _ = body.seen_by(camera)
            self.assertLess(points[p.WRIST[1]][1], 0)
            self.assertGreater(points[p.ELBOW[1]][1], 0)
            points[:, 1] = np.maximum(points[:, 1], 0)
            views.append((camera, points, np.full(26, 0.9)))
        sight = p.Sight(np.zeros(2), views)
        p.read_arms(sight, 1.75)
        self.assertTrue(sight.arms[1].up)


    def test_a_raised_hand_from_the_tent(self):
        """Shoulder, elbow and wrist as the two cameras saw them, each second of a raised hand."""
        def tent(name, x, y, heading, down, focal):
            a, b = math.radians(heading), math.radians(down)
            ahead = np.array([math.cos(a) * math.cos(b), math.sin(a) * math.cos(b), -math.sin(b)])
            return pretend.camera(name, (x, y, 3.54), np.array([x, y, 3.54]) + ahead, focal)
        first, second = tent("one", -0.38, -3.54, -6.6, 26.7, 1485), tent("two", 0, 0, 0, 27.2, 1512)
        joints = [p.SHOULDER[1], p.ELBOW[1], p.WRIST[1]]
        for one, two in (([(196, 87), (156, 57), (129, 11)], [(1166, 66), (1144, 20), (1149, -13)]),
                         ([(208, 86), (177, 42), (161, -6)], [(1169, 65), (1149, 21), (1154, -13)]),
                         ([(206, 85), (175, 40), (163, -8)], [(1168, 66), (1150, 19), (1157, -44)]),
                         ([(204, 86), (173, 39), (161, -8)], [(1166, 67), (1146, 21), (1152, -13)]),
                         ([(204, 86), (173, 41), (160, -7)], [(1166, 67), (1147, 21), (1153, -13)])):
            views = []
            for camera, arm in ((first, one), (second, two)):
                points, scores = np.zeros((26, 2)), np.zeros(26)
                points[joints], scores[joints] = arm, 0.7
                views.append((camera, points, scores))
            for seen in (views, views[1:]):
                sight = p.Sight(np.zeros(2), seen)
                p.read_arms(sight, 1.83)
                self.assertTrue(sight.arms[1].up, one)

    def test_a_bent_raised_arm(self):
        """Parts of a vertical upper arm by which the upper arm and the forearm went up, in the tent."""
        camera = pretend.CAMERAS["one"]
        shoulder = np.array([0.0, 0.0, p.SHOULDER_HEIGHT * 1.83])
        (low, high), _ = camera.project([shoulder, shoulder + [0, 0, p.UPPER_ARM * 1.83]])
        up = high - low
        side = np.array([up[1], -up[0]])
        for upper, lower, raised in ((0.37, 0.31, True), (0.21, 0.57, True), (0.28, 0.44, True), (0.6, 0.0, True),
                                     (-0.86, -0.77, False), (0.0, 0.0, False), (0.0, 0.5, False), (0.3, 0.0, False)):
            points = np.zeros((26, 2))
            points[p.SHOULDER[1]] = low
            points[p.ELBOW[1]] = low + upper * up + 0.7 * side
            points[p.WRIST[1]] = points[p.ELBOW[1]] + lower * up + 0.3 * side
            self.assertEqual(p.upper_arm_is_up(camera, points, 1, 1.83), raised, (upper, lower))


class Words(unittest.TestCase):
    def test_understand(self):
        say = lambda text, sure=0.95: voice.understand([(word, sure) for word in text.split()])
        self.assertEqual(say("robot drive here"), "here")
        self.assertEqual(say("robot open elevator"), "elevator high")
        self.assertEqual(say("[unk] robot follow me"), "follow")
        self.assertEqual(say("stop", 0.3), "stop")
        self.assertIsNone(say("drive here"))
        self.assertIsNone(say("robot drive here", 0.5))
        self.assertIsNone(say("robot open [unk]"))
        self.assertIsNone(say("[unk]"))



class DrawnField(unittest.TestCase):
    CORNERS = [{"x": 0, "y": 0}, {"x": 9, "y": 0}, {"x": 9, "y": 5}]

    def test_keeps_only_what_the_page_needs(self):
        from follow import checked_map
        kept = checked_map({"perimeter": self.CORNERS, "closed": True, "cameras": {"pi": {"x": 1, "y": 2, "down": 20}}})
        self.assertEqual(kept, {"perimeter": self.CORNERS, "cameras": {"pi": {"x": 1, "y": 2}}})

    def test_refuses_what_is_no_field(self):
        from follow import checked_map
        for corners in (self.CORNERS[:2], self.CORNERS + [{"x": float("nan"), "y": 0}], [{"x": "a", "y": 1}] * 3):
            with self.assertRaises(ValueError):
                checked_map({"perimeter": corners, "cameras": {}})


class Page(unittest.TestCase):
    def test_status_with_a_person_and_a_thing(self):
        import threading
        from follow import Program
        field = Field(bodies=[pretend.Body((1.0, 0.5))])
        field.run(2)
        program = Program.__new__(Program)
        program.lock, program.brain, program.cameras = threading.Lock(), field.brain, field.cameras
        program.look_only, program.voice, program.speed, program.velocity = True, "off", 5.0, (0, 0, 0)
        program.spoken = []
        # As the real Things gives them, with more than the page needs.
        program.brain.things = {name: [(np.array([2.0, 1.0]), 0.8, None, None)] for name in field.cameras}
        self.assertEqual(program.status()["things"][0], [2.0, 1.0, 0.8])

if __name__ == "__main__":
    unittest.main()
