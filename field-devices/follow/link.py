"""The connection to the robot's program, over NetworkTables. The other end is robot/CameraDrive.kt."""

import time

import ntcore

FAST = ntcore.PubSubOptions(periodic=0.01, sendAll=True, keepDuplicates=True)


class Link:
    def __init__(self, address, port=0):
        self.instance = ntcore.NetworkTableInstance.create()
        self.instance.setServer(address, port)
        self.instance.startClient4("galaxia-follow")
        table = self.instance.getTable("Follow")
        self.robot = table.getDoubleArrayTopic("robot").subscribe([], FAST)
        self.velocity = table.getDoubleArrayTopic("velocity").publish(FAST)
        self.elevator = table.getStringArrayTopic("elevator").publish()
        # The robot takes only what is new, so counting must not begin again at the same number.
        self.count, self.elevator_from, self.elevator_sent = time.time(), int(time.time()), 0

    def news(self):
        """[(time, x, y, turn, held)] since the last call, on this computer's monotonic clock."""
        offset = time.monotonic() - ntcore._now() / 1e6
        return [(value.time / 1e6 + offset, *value.value[:3], value.value[3] > 0.5)
                for value in self.robot.readQueue() if len(value.value) >= 4]

    def send(self, velocity):
        self.count += 1
        self.velocity.set([*map(float, velocity), self.count])
        self.instance.flush()

    def send_elevator(self, level, count):
        if count != self.elevator_sent:
            self.elevator_sent = count
            self.elevator.set([level, str(self.elevator_from + count)])
            self.instance.flush()
