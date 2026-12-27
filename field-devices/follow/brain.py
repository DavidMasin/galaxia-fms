"""Puts it together: what the cameras and microphones tell, into what the robot should do."""

import time

import numpy as np

import drive
from people import People
from robot import Finder

ELEVATOR = {"elevator high": "high", "elevator mid": "mid", "elevator close": "close"}


TOO_OLD = 1.0  # Seconds. A picture that was taken longer ago says nothing about now.


class Brain:
    """Everything here is told the time, so that the tests can run on a pretend clock."""

    def __init__(self, area, limits=None, say=lambda text: None):
        self.people, self.finder, self.driver = People(), Finder(), drive.Driver(area, limits)
        self.finder.radius, self.finder.reach = self.driver.limits.radius, self.driver.limits.reach
        self.things, self.pictures = {}, {}  # Camera -> its things; -> when its last picture came.
        self.late = {}  # Camera -> how old its last picture was when it came, where that is known.
        self.leader, self.leader_place = None, None
        self.held, self.odometry_at = False, -np.inf
        self.elevator, self.elevator_count = "", 0
        self.reasons, self.log, self.say = [], [], say

    # --- What comes in ---

    def told(self, now, x, y, turn, held):
        """The robot's own position, and whether the button on its controller is held."""
        self.odometry_at, self.held = now, held
        self.finder.odometry(now, x, y, turn)

    def saw(self, now, found, things, taken=None):
        """found: [(camera, points, scores)] of all cameras; things: camera name -> what Things gave; taken: camera name
        -> when its picture was taken, where that is known. Gestures, and whether a camera or a person is still there,
        go by now, when the pictures came. Only places go by when they were taken."""
        taken = taken or {}
        self.late.update({name: now - when for name, when in taken.items()})
        old = {name for name, when in taken.items() if now - when > TOO_OLD}
        for name in old:
            self.pictures.setdefault(name, taken[name])  # From then on it is a camera that has gone quiet: a blind spot.
        found = [one for one in found if one[0].name not in old]
        things = {name: those for name, those in things.items() if name not in old}
        self.people.update(now, found, taken)
        for name, those in things.items():
            self.pictures[name] = now
            if name not in taken:
                self.late.pop(name, None)
            self.things[name] = self.finder.things(now, name, those, taken.get(name))
        self.gestures(now)

    def heard(self, now, command):
        self.note(now, f'Heard "{command}".')
        if command == "stop":
            self.stop(now)
        elif command in ELEVATOR:
            if not self.held:
                self.tell(now, "Hold the button first.")
                return
            self.elevator, self.elevator_count = ELEVATOR[command], self.elevator_count + 1
            self.tell(now, f"Elevator {self.elevator}.")
        elif command in ("follow", "come"):
            person = self.speaker(now)
            if person is None:
                self.tell(now, "I do not know who said that. Raise one hand.")
            elif command == "follow":
                self.follow(now, person)
            else:
                person.used = True
                self.go(now, person.place, "Coming.", self.driver.limits.follow_distance)
        elif command == "here":
            aims = [(person, spot) for person in self.people.all if now - person.seen < 1
                    and (spot := person.pointing(now, hold=0.5)) is not None]
            mine = [aim for aim in aims if aim[0].number == self.leader] or aims
            if len(mine) == 1:
                self.leader = mine[0][0].number
                mine[0][0].used = True
                self.there(now, *mine[0])
            else:
                self.tell(now, "I do not see where you point." if not mine else "Several people point.")

    def speaker(self, now):
        """Who gives the commands: the leader, or the only one there is."""
        here = [person for person in self.people.all if now - person.seen < 1]
        leader = [person for person in here if person.number == self.leader]
        return leader[0] if leader else here[0] if len(here) == 1 else None

    # --- What it means ---

    def gestures(self, now):
        fresh = [person for person in self.people.all if person.seen == now]
        # Anyone may stop it. Of two raised hands sometimes only one is seen, so while it drives, one is enough.
        drives = self.driver.goal.mode != drive.WAIT
        if any(person.both_up(now) or drives and person.any_up(now) for person in fresh):
            if self.driver.goal.mode != drive.WAIT:
                self.stop(now)
            return
        for person in fresh:
            if person.hand_up(now):
                self.follow(now, person)
                return
        leader = self.people.get(self.leader)
        if leader is None or leader.seen != now:
            return
        spot = leader.pointing(now)
        if spot is not None and not leader.used:
            leader.used = True
            self.there(now, leader, spot)

    def follow(self, now, person):
        person.ups, person.answered, person.used = [], True, True  # One gesture counts once.
        self.leader = person.number
        if self.ready(now):
            self.driver.follow(person.number)
            self.tell(now, "Following you.")

    def there(self, now, person, spot):
        # In the tent, one camera alone was once 4 m off with a spot 5 m away, and right with spots 3 m away.
        if not person.sure and np.linalg.norm(spot - person.place) > 3.5:
            self.tell(now, "I cannot see well where you point. Point at the floor nearer to you.")
        else:
            self.go(now, spot, "Going there.")

    def go(self, now, spot, words, distance=0.0):
        if self.ready(now):
            self.tell(now, words if self.driver.go(spot, distance) else "That is outside my area.")

    def stop(self, now):
        for person in self.people.all:
            person.answered = person.used = True  # An arm that is still stretched out must not start it again.
        self.driver.wait()
        self.tell(now, "Stopped.")

    def is_hand(self, now, camera, place, width, cut):
        """Whether a thing that is cut off by the picture's edge is a person's arm that reaches into the picture. It is
        above the floor, so it seems to lie behind them. The person keeps the robot away anyway."""
        eye = self.finder.cameras.get(camera)
        if not cut or eye is None or width > 1.0:
            return False
        eye, way = eye[:2], place - eye[:2]
        for person in self.people.all:
            if now - person.seen < 1:
                along = np.clip((person.place - eye) @ way / (way @ way), 0, 1)
                if np.linalg.norm(eye + way * along - person.place) < 1.0:
                    return True
        return False

    def ready(self, now):
        if not self.held:
            self.tell(now, "Hold the button first.")
        return self.held

    # --- What goes out ---

    def step(self, now):
        """The robot's velocity now: (forward, left, turn)."""
        # A camera that is quiet from the start is not used; one that goes quiet is a blind spot.
        silent = [name for name, at in self.pictures.items() if now - at > 0.8]
        leader = self.people.get(self.leader)
        if leader is not None:
            self.leader_place = (leader.at(now), now - leader.seen)
        elif self.leader_place is not None:
            self.leader_place = None
            self.leader = None
            if self.driver.goal.mode == drive.FOLLOW:
                self.driver.wait()
                self.tell(now, "I lost you. Raise one hand again.")
        unseen_time, unseen_way = self.finder.unseen(now)
        mode = self.driver.goal.mode
        velocity = self.driver.step(now, drive.World(
            pose=self.finder.pose(), held=self.held, odometry_age=now - self.odometry_at, unseen_time=unseen_time,
            unseen_way=unseen_way, silent=silent,
            # The place they were last seen at counts as much as where they should be by now: they may have stopped.
            people=[(place, person.speed) for person in self.people.all if now - person.seen < 2
                    for place in (person.place, person.at(now))],
            things=[thing[:2] for name, things in self.things.items() for thing in things
                    if not self.is_hand(now, name, *thing)], leader=self.leader_place))
        if mode == drive.GO and self.driver.goal.mode == drive.WAIT and self.driver.says == "I am there.":
            self.tell(now, "I am there.")
        return velocity

    @property
    def says(self):
        if self.finder.why and self.driver.says.startswith("I do not know yet"):
            return self.finder.why
        return self.driver.says

    def tell(self, now, text):
        self.note(now, text)
        self.say(text)

    def note(self, now, text):
        self.log.append((time.strftime("%H:%M:%S"), text))
        del self.log[:-30]
