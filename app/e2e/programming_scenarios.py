"""The programming team's screens. Part of galaxia_scenario.py. Each is there only when the field has its routes, and the
row that leads to them only when it has one of them."""

import galaxia_scenario as galaxia  # It takes this file in at its end, so its names are used only in the functions.

ROUTES = {"robot": "/api/v1/robot", "computers": "/api/v1/computers", "bench": "/api/v1/bench"}


def programming(phone, simulated):
    galaxia.enter(phone, simulated)
    token = galaxia.token(simulated, galaxia.OWNER)
    # 502 is a field whose field app is off, which has the route.
    has = {name: simulated.api("GET", path, token=token)[0] in (200, 502) for name, path in ROUTES.items()}
    if not any(has.values()):
        phone.touch("tab.more")
        if phone.by_id("BackButton"):
            phone.touch("tab.more")
        phone.wait("more.devices")
        phone.sleep(3)  # The row would come a moment later.
        if phone.by_id("more.programming"):
            phone.note("broken", "More", "There is a row for programming, and this Galaxia has none of its screens.")
        phone.shot("More, without programming")
        return
    galaxia.look(phone, "more", "more.programming", "Programming")
    if has["robot"]:
        phone.wait("programming.state")
        look_in(phone, "programming.values", "values.search", "Values of the robot")
        look_in(phone, "programming.recordings", "recordings.only", "Recordings")
    if has["bench"]:
        look_in(phone, "programming.bench", "screen.bench", "Devices without a match")
    if has["computers"]:
        look_in(phone, "programming.computers", "computers.how", "New computers")


def look_in(phone, row, there, name):
    phone.touch(row)
    phone.wait(there)
    phone.sleep(1)
    phone.shot(name)
    phone.touch("BackButton")
    phone.wait("screen.programming")


SCENARIOS = [programming]
