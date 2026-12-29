"""What the outputs do when the FMS is gone, and the limits of moving parts ("Without the FMS" in sdk/README.md)."""

import pytest

from galaxia.guard import OutputLimits
from test_outputs import BLACK, RED

AMBER = (255, 110, 0)


def field(env):
    """A lamp, a lamp that stays, a motor, a servo and a strip, with the changes of each."""
    dev = env.device("kit-1", "Kit")
    dev.digital_out("lamp")
    dev.digital_out("exit")
    dev.relay("motor")
    dev.pwm("servo")
    dev.led_strip("strip", 2).when_offline({"p": "solid", "c": ["#ff6e00"]})
    dev.keep_when_offline("exit")
    dev.moving("motor")
    dev.holds_place("servo")
    return dev


def value(dev, channel_id):
    return dev._channels[channel_id].value


def command(env, channel_id, payload, retain=True):
    env.fms("dev/kit-1/out/" + channel_id, payload, retain=retain)


def all_on(env):
    command(env, "lamp", {"v": 1})
    command(env, "exit", {"v": 1})
    command(env, "motor", {"v": 1, "ttl": 60_000}, retain=False)
    command(env, "servo", {"v": 0.4}, retain=False)
    command(env, "strip", {"p": "solid", "c": ["#ff0000"]})


def state(dev):
    return [value(dev, c) for c in ("lamp", "exit", "motor", "servo")] + [dev._channels["strip"].frame[0]]


def reconnect(env, dev):
    dev._client.reconnect()
    env.broker.pump()


def test_manifest_and_status_tell_the_fms_about_the_parts(env):
    dev = field(env)
    dev.counter("count")
    dev.job("count", "count")
    dev.on_limits("motor", max_on_ms=2000, min_off_ms=500)
    plain = dev.manifest()
    assert not {"kind", "place", "ota"} & set(plain)
    dev.kind, dev.place, dev.ota = "all-rounder", "R1", True
    manifest = dev.manifest()
    assert (manifest["kind"], manifest["place"], manifest["ota"]) == ("all-rounder", "R1", True)
    channels = {c["id"]: c for c in manifest["channels"]}
    assert channels["lamp"] == {"id": "lamp", "dir": "out", "type": "digital"}
    assert channels["exit"]["offline"] == "keep"
    assert channels["motor"] == {"id": "motor", "dir": "out", "type": "relay", "moving": True, "max_on_ms": 2000,
                                 "min_off_ms": 500}
    assert channels["servo"] == {"id": "servo", "dir": "out", "type": "pwm", "offline": "keep", "moving": True}
    assert channels["count"]["job"] == "count"

    env.start(dev)
    assert not {"batt", "reset", "update"} & set(env.sent(dev, "status")[-1])
    dev.battery(81.6)
    dev.update_status("37%")
    env.step(dev, 10)
    status = env.sent(dev, "status")[-1]
    assert (status["batt"], status["update"]) == (82, "37%")


def test_what_makes_no_sense_is_refused(env):
    dev = field(env)
    dev.counter("count")
    for wrong in (lambda: dev.moving("strip"), lambda: dev.on_limits("count", 100), lambda: dev.job("nothing", "lamp"),
                  lambda: dev.keep_when_offline("motor"), lambda: dev.only_while("servo", lambda: True)):
        with pytest.raises(ValueError):
            wrong()


def test_a_lost_connection(env):
    dev = field(env)
    env.start(dev)
    all_on(env)
    env.step(dev, 2000)
    assert state(dev) == [True, True, True, 0.4, RED]
    env.broker.drop("kit-1")
    env.broker.pump()
    assert state(dev) == [True, True, False, 0.4, RED]  # what moves stops at once
    env.step(dev, 990)
    assert value(dev, "lamp") and dev.fms_heard
    env.step(dev, 10)
    assert not dev.fms_heard
    assert state(dev) == [False, True, False, 0.4, AMBER]

    # On the new connection the FMS sends its retained outputs again, all but the strip's. Commands to moving parts
    # are never retained.
    env.broker.retained.pop("galaxia/v1/dev/kit-1/out/strip")
    env.broker.retained.pop("galaxia/v1/dev/kit-1/out/exit")
    reconnect(env, dev)
    env.step(dev, 1490)
    assert state(dev) == [True, True, False, 0.4, AMBER]
    env.step(dev, 20)
    assert state(dev) == [True, False, False, 0.4, BLACK]


def test_a_short_loss_does_not_blink_the_lamps(env):
    dev = field(env)
    changes = []
    dev._channels["lamp"].on_change = changes.append
    env.start(dev)
    all_on(env)
    env.broker.drop("kit-1")
    env.step(dev, 500)
    reconnect(env, dev)
    env.step(dev, 3000)
    assert changes == [True]
    assert state(dev) == [True, True, False, 0.4, RED]


def test_a_silent_fms(env):
    dev = field(env)
    played = []
    dev.sound("buzzer", on_play=played.append)
    env.start(dev)
    all_on(env)
    command(env, "buzzer", {"play": "horn"}, retain=False)
    env.step(dev, 2000)
    env.fms("field/clock", b"{}")
    env.fms_alive = False
    env.step(dev, 2500)
    assert state(dev) == [True, True, True, 0.4, RED]
    env.step(dev, 10)
    assert state(dev) == [False, True, False, 0.4, AMBER]
    # Heard again on the same connection: lamps get their last command back, what moves waits for a new one.
    env.fms("field/clock", b"{}")
    env.step(dev, 10)
    assert state(dev) == [True, True, False, 0.4, RED]
    assert played == ["horn"]
    command(env, "motor", {"v": 1, "ttl": 1000}, retain=False)
    assert value(dev, "motor")


def test_a_connection_that_stays_silent_is_made_again(env):
    dev = field(env)
    env.start(dev)
    all_on(env)
    env.fms_alive = False
    env.step(dev, 8000)
    assert len(env.broker.messages("galaxia/v1/dev/kit-1/manifest")) == 1
    env.step(dev, 20)
    assert len(env.broker.messages("galaxia/v1/dev/kit-1/manifest")) == 2
    assert dev.connected


def test_a_pending_device_has_no_fms(env):
    dev = field(env)
    assert dev._channels["strip"].frame == [AMBER] * 2  # also before the first connection
    env.start(dev, approve=False)
    env.step(dev, 5000)
    assert not dev.fms_heard and dev._channels["strip"].frame == [AMBER] * 2
    env.broker.approve("kit-1")
    env.step(dev, 10)
    assert dev.fms_heard
    all_on(env)
    # Blocked and then let in again as a new device: what it showed goes off, and nothing moves.
    env.broker.approved.discard("kit-1")
    env.broker.drop("kit-1")
    reconnect(env, dev)
    env.step(dev, 10)
    assert state(dev) == [False, True, False, 0.4, AMBER]


def test_saying_goodbye_switches_the_outputs_off(env):
    dev = field(env)
    env.start(dev)
    all_on(env)
    dev.disconnect()
    assert state(dev) == [False, True, False, 0.4, AMBER]


def test_a_moving_part_stops_when_its_command_is_not_repeated(env):
    dev = field(env)
    env.start(dev)
    for _ in range(8):
        command(env, "motor", {"v": 1, "ttl": 1000}, retain=False)
        env.step(dev, 250)
        assert value(dev, "motor")
    env.step(dev, 740)
    assert value(dev, "motor")
    env.step(dev, 10)
    assert not value(dev, "motor")
    # A command that arrives before loop() noticed that the last one ended still turns it on.
    command(env, "motor", {"v": 1, "ttl": 1000}, retain=False)
    env.clock.advance_ms(1100)
    command(env, "motor", {"v": 1, "ttl": 1000}, retain=False)
    env.step(dev, 10)
    assert value(dev, "motor")
    command(env, "motor", b"", retain=False)
    assert not value(dev, "motor")


def test_a_repeat_after_a_silence_starts_nothing(env):
    dev = field(env)
    env.start(dev)

    def ask(since):
        command(env, "motor", {"v": 1, "ttl": 1000, "since": since}, retain=False)
        env.step(dev, 10)

    ask(1794510000001)
    assert value(dev, "motor")
    env.step(dev, 1500)
    assert not value(dev, "motor")
    ask(1794510000001)
    assert not value(dev, "motor")
    # The FMS is told once for each repeat, so that it stops asking.
    assert env.sent(dev, "status")[-1]["stopped"] == {"motor": 1794510000001}
    # Not even after the board has given the FMS up and heard it again.
    env.fms_alive = False
    env.step(dev, 3000)
    env.fms_alive = True
    ask(1794510000001)
    assert not value(dev, "motor")
    ask(1794510000002)
    assert value(dev, "motor")
    env.step(dev, 10_000)
    assert "stopped" not in env.sent(dev, "status")[-1]


def test_longest_time_on_and_rest(env):
    dev = field(env)
    dev.on_limits("lamp", max_on_ms=300, min_off_ms=200)
    env.start(dev)
    command(env, "lamp", {"v": 1})
    env.step(dev, 200)
    command(env, "lamp", {"v": 1})  # repeating the command does not buy more time
    env.step(dev, 90)
    assert value(dev, "lamp")
    env.step(dev, 10)
    assert not value(dev, "lamp")
    env.step(dev, 500)
    command(env, "lamp", {"v": 1})
    assert not value(dev, "lamp")  # it has to be switched off once first
    command(env, "lamp", {"v": 0})
    command(env, "lamp", {"v": 1})
    assert value(dev, "lamp")
    command(env, "lamp", {"v": 0})
    env.step(dev, 100)
    command(env, "lamp", {"v": 1})
    assert not value(dev, "lamp")  # still resting


def test_only_while(env):
    dev = field(env)
    closed = [False]
    dev.only_while("motor", lambda: closed[0])
    env.start(dev)
    command(env, "motor", {"v": 1}, retain=False)
    assert not value(dev, "motor")
    closed[0] = True
    env.step(dev, 50)
    assert not value(dev, "motor")  # only a new command moves it
    command(env, "motor", {"v": 1}, retain=False)
    assert value(dev, "motor")
    closed[0] = False
    env.step(dev, 10)
    assert not value(dev, "motor")
    closed[0] = True
    command(env, "motor", {"v": 1}, retain=False)
    dev.only_while("motor", lambda: 1 / 0)  # an interlock that fails holds the part back
    env.step(dev, 10)
    assert not value(dev, "motor")


def test_the_end_of_a_command_does_not_use_up_the_time_on():
    limits = OutputLimits()
    limits.max_on_ms = 1000
    assert limits.ask(True, 100, 0)
    assert not limits.cut(99) and limits.cut(100) and not limits.cut(101)
    assert limits.ask(True, 5000, 200)
    assert not limits.cut(1199) and limits.cut(1200)
    assert not limits.ask(True, 0, 1300)
    limits.ask(False, 0, 1300)
    assert limits.ask(True, 0, 1300)
