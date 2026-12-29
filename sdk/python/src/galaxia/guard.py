"""What keeps an output from staying on: a command's time to live, a longest time on and a shortest rest."""


class OutputLimits:
    """The same rules as OutputLimits in the Arduino SDK (sdk/arduino/src/GalaxiaGuard.h)."""

    def __init__(self):
        self.moving = False
        self.holds = False  # a position, such as a servo's: without the FMS it stays where it is
        self.max_on_ms = 0  # the longest time on; 0: no limit
        self.min_off_ms = 0  # the shortest rest after having been on
        self._off_at = None  # when the time is up; None: no end to it
        self._spends = False
        self._on = False
        self._spent = False
        self._movement = 0  # the FMS's movement that the output is on for (the command's "since"); 0: not said
        self.ended = 0  # the last movement that stopped because the FMS did not repeat its command in time
        self.refused = False  # the FMS goes on asking for that movement; the status tells it
        self._on_since = 0
        self._off_since = None  # None: it has not been on yet

    @property
    def restless(self):
        """A part that must not be switched on again by itself, only by a new command."""
        return self.moving or self.max_on_ms > 0

    def manifest(self):
        entry = {}
        if self.moving:
            entry["moving"] = True
        if self.max_on_ms > 0:
            entry["max_on_ms"] = self.max_on_ms
        if self.min_off_ms > 0:
            entry["min_off_ms"] = self.min_off_ms
        return entry

    def ask(self, on, ttl_ms, now_ms, movement=0):
        """A command to be on or off, with the time the command is good for (0: until the next one) and the movement
        it belongs to (0: not said). Returns whether the output is to be on."""
        if not on:
            if self._on:
                self._off_since = now_ms
            self._on = False
            self._spent = False
            self._off_at = None
            return False
        if self.holds:
            ttl_ms = 0
        if self._spent:
            return False  # used up its time: the FMS has to switch it off once first
        if movement and movement == self.ended:
            self.refused = True
            return False  # repeated after a silence: nobody asked anew
        self._movement = movement
        if not self._on:
            if self._off_since is not None and now_ms - self._off_since < self.min_off_ms:
                return False
            self._on = True
            self._on_since = now_ms
        # Which comes first: the end of this command, or the longest time on.
        limit = self._on_since + self.max_on_ms if self.max_on_ms > 0 else None
        end = now_ms + ttl_ms if ttl_ms > 0 else None
        self._spends = limit is not None and (end is None or limit <= end)
        self._off_at = limit if self._spends else end
        return True

    def cut(self, now_ms):
        """True once, when the time is up: the output is off from now on."""
        if self._off_at is None or now_ms < self._off_at:
            return False
        self._off_at = None
        self._on = False
        self._off_since = now_ms
        self._spent = self._spends
        if not self._spends:
            self.ended, self.refused = self._movement, False
        return True
