"""The robot's side screen, comparing two recordings, and what a newer Galaxia has beside them. Part of galaxia_scenario.py.

Goes by what the field answers: without a robot the side screen has to say "Not known" and nothing else."""

import contextlib

import galaxia_scenario as galaxia  # It takes this file in at its end: use its names only inside functions.

ROWS = {
    "/api/v1/robot/check": ("programming.check", "screen.robotCheck", "Check the robot"),
    "/api/v1/robot/code": ("programming.journal", "screen.code", "Code on the robot"),
    "/api/v1/batteries": ("programming.batteries", "screen.batteries", "Batteries"),
}


def side_screen(phone, simulated):
    """A programmer puts the phone beside the laptop: it shows the robot's word, or that there is none."""
    galaxia.enter(phone, simulated)
    token = galaxia.token(simulated, galaxia.OWNER)
    if simulated.api("GET", "/api/v1/robot", token=token)[0] == 404:
        return  # An older Galaxia. programming() looks that its row is hidden.
    with simulated.robot(token) if hasattr(simulated, "robot") else contextlib.nullcontext():
        galaxia.look(phone, "more", "more.programming", "Programming")
        look_live(phone, simulated, token)
        look_newer(phone, simulated, token)
        look_compare(phone, simulated, token)


def back(phone, there="screen.programming"):
    phone.touch("BackButton")
    phone.wait(there)


def look_live(phone, simulated, token):
    phone.touch("programming.live")
    phone.wait("live.state", seconds=15)
    phone.wait("live.battery")
    phone.sleep(2)
    connected = simulated.api("GET", "/api/v1/robot", token=token)[1]["connected"]
    phone.shot("Side screen")
    if not connected and not phone.sees("Not known"):
        phone.note("broken", "Side screen", "No robot is connected, and the screen does not say that nothing is known.")
    phone.touch("live.choose")
    phone.wait("choose.search")
    phone.shot("Side screen, choosing")
    back(phone, "live.state")
    back(phone)


def look_newer(phone, simulated, token):
    """Each row is there when the field has its route, and only then."""
    phone.sleep(3)  # The rows may come a moment later.
    for path, (row, there, name) in ROWS.items():
        has = simulated.api("GET", path, token=token)[0] not in (404, 405)
        if not has:
            if phone.by_id(row):
                phone.note("broken", "Programming", f"There is a row for {name}, and this Galaxia has none.")
            continue
        phone.touch(row)
        phone.wait(there)
        phone.sleep(1)
        phone.shot(name)
        back(phone)


def look_compare(phone, simulated, token):
    recordings = [one for one in simulated.api("GET", "/api/v1/robot/recordings", token=token)[1]["recordings"] or [] if not one["goingOn"]]
    if len(recordings) < 2:
        return
    phone.touch("programming.recordings")
    phone.touch(f"recording.{recordings[0]['id']}")
    phone.touch("recording.compare")
    phone.touch(f"compare.with.{recordings[1]['id']}")
    phone.wait("compare.differences")
    phone.shot("Two recordings compared")
    phone.touch("BackButton")
    phone.touch("BackButton")
    phone.wait("recordings.only")
    back(phone)


SCENARIOS = [side_screen]
SCREENS = {"side_screen": [f"(tabs)/more/programming/{name}" for name in ("live", "choose", "check", "code", "batteries", "compare")]}
