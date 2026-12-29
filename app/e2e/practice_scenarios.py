"""A driver's practice from the phone. Part of galaxia_scenario.py."""

import galaxia_scenario as galaxia  # It takes this file in at its end, so its names are used only in the functions.
from phone import Problem


def practice(simulated):
    return galaxia.ask(simulated, "GET", "/api/v1/practice")


def drivers_in_control(simulated, enabled):
    galaxia.ask(simulated, "POST", "/setup/field/driver_station_control", {"enabled": enabled})


def driver_practice(phone, simulated):
    """There are no robots here, so the driver stations are in control, and a run is a clock."""
    galaxia.enter(phone, simulated)
    known, _ = simulated.api("GET", "/api/v1/practice", token=galaxia.token(simulated, galaxia.OWNER))
    if known == 404:
        if not phone.by_id("tab.event") or phone.by_id("home.practice"):
            phone.note("broken", "Tabs", "This field has no practice, and the tabs are not as they were.")
        return
    galaxia.fresh_match(simulated)
    drivers_in_control(simulated, True)
    try:
        galaxia.ask(simulated, "PUT", "/api/v1/field-use", {"use": "practice"})
        galaxia.ask(simulated, "POST", "/api/v1/practice/setup", {"teams": {"R1": 5987}, "driver": "Noa"})
        galaxia.ask(simulated, "POST", "/api/v1/practice/next", {})
        run_one(phone, simulated)
    finally:
        if practice(simulated)["state"] in ("countdown", "running"):
            galaxia.ask(simulated, "POST", "/api/v1/practice/stop", {})
        galaxia.ask(simulated, "PUT", "/api/v1/field-use", {"use": "event"})
        drivers_in_control(simulated, False)


def run_one(phone, simulated):
    phone.touch("tab.match")
    phone.wait("drive.start", seconds=15)
    phone.shot("Practice, ready")
    phone.touch("drive.start")  # A tap must not start anything.
    phone.sleep(1.5)
    if practice(simulated)["state"] in ("countdown", "running"):
        phone.note("broken", "Practice", "A tap on Start started the run. It has to be held.")
    phone.hold("drive.start")
    phone.wait("drive.mark", seconds=20)
    for _ in range(3):
        phone.touch("drive.mark")
        phone.sleep(1)
    phone.shot("Practice, running")
    marks = practice(simulated)["marks"]
    if len(marks) != 3:
        phone.note("broken", "Practice", f"Scored was tapped three times, and the field counted {len(marks)}.")
    phone.touch("drive.end")
    phone.wait("drive.last")
    phone.shot("Practice, over")
    run = galaxia.ask(simulated, "GET", "/api/v1/practice/runs")["runs"][0]
    if run["driver"] != "Noa" or not run["stopped"]:
        raise Problem(f"The field kept another run than the one that was driven: {run}")
    phone.touch("drive.runs")
    phone.wait("runs.summary")
    phone.shot("Practice runs")
    phone.touch(f"run.{run['id']}")
    phone.wait("run.numbers")
    phone.shot("Practice run")


SCENARIOS = [driver_practice]
SCREENS = {"driver_practice": ["(tabs)/match/index", "(tabs)/match/drive", "(tabs)/match/runs", "(tabs)/match/run/[id]"]}
