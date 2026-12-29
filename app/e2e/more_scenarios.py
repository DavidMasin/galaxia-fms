"""The practice match, the correction of a result, field devices, logs and who may do what. Part of galaxia_scenario.py."""

import time

import galaxia_scenario as galaxia  # It takes this file in at its end, so its names are used only in the functions.
from phone import Problem


def practice_match(phone, simulated):
    """Teams typed on the phone, and only the field is believed about what is on it."""
    galaxia.enter(phone, simulated)
    galaxia.fresh_match(simulated)
    phone.touch("tab.match")
    phone.touch("match.practice")
    phone.wait("practice.load")
    phone.touch("practice.clear")
    phone.write("1577", "practice.R1")
    phone.write("1577", "practice.B1")
    phone.shot("Practice match, one team twice")
    if not phone.by_id("practice.twice"):
        phone.note("broken", "Practice match", "One team at two stations is not said to be wrong.")
    phone.write("1690", "practice.B1")
    phone.shot("Practice match")
    phone.touch("practice.load")
    phone.wait("dialog.confirm")  # A match of the schedule is on the field.
    phone.shot("Practice match, asked")
    if galaxia.match_state(simulated)["match"]["type"] == "Test":
        phone.note("broken", "Practice match", "It took the match off the field before anybody said yes.")
    phone.touch("dialog.confirm")
    phone.wait("match.start")
    match = galaxia.match_state(simulated)
    teams = match["match"]["teams"]
    if match["match"]["type"] != "Test" or teams != {"red": [1577, 0, 0], "blue": [1690, 0, 0]}:
        raise Problem(f"The field has {match['match']['type']} with {teams}, not the practice match that was typed.")
    phone.shot("Practice match, on the field")


def correct_a_result(phone, simulated):
    galaxia.enter(phone, simulated)
    galaxia.fresh_match(simulated, "Q3")
    match = galaxia.match_state(simulated)["match"]["id"]
    galaxia.ask(simulated, "POST", "/api/v1/match/start", {})
    until(simulated, "in_match")
    galaxia.ask(simulated, "POST", "/api/v1/stop", {"target": "match"})
    until(simulated, "post_match")
    galaxia.ask(simulated, "POST", "/api/v1/match/commit", {})

    def blue():
        matches = galaxia.ask(simulated, "GET", "/api/v1/matches?type=qualification")["matches"]
        return next(each for each in matches if each["id"] == match)["result"]["scores"]["blue"]

    before = blue()
    phone.touch("tab.event")
    if phone.by_id("BackButton"):
        phone.touch("tab.event")
    phone.touch("event.review")
    phone.touch("matches.kind.qualification")
    phone.touch("match.Q3")
    phone.wait("correct.score")
    phone.shot("Correct a result")
    game = galaxia.ask(simulated, "GET", "/api/v1/game")
    foul = next(each["id"] for each in game["foulTypes"] if each.get("points"))
    phone.touch(f"correct.foul.red.{foul}")
    phone.touch("correct.save")
    phone.wait("dialog.confirm")
    phone.shot("Correct a result, asked")
    if blue() != before:
        phone.note("broken", "Correct a result", "The result changed before anybody said yes.")
    phone.touch("dialog.confirm")
    phone.wait("screen.review", "matches.kind", seconds=15)
    if blue() <= before:
        raise Problem(f"Blue had {before} and has {blue()} after a foul by Red was put in.")


def until(simulated, state, seconds=20):
    deadline = time.monotonic() + seconds
    while galaxia.match_state(simulated)["state"] != state:
        if time.monotonic() > deadline:
            raise Problem(f"The field did not come to {state}.")
        time.sleep(0.3)


def devices_and_logs(phone, simulated):
    galaxia.enter(phone, simulated)
    galaxia.look(phone, "more", "more.devices", "Devices")
    phone.touch("devices.add")
    phone.wait("screen.addDevice")
    phone.shot("Add a device")
    galaxia.look(phone, "event", "event.logs", "Match logs, lately")
    phone.touch("logs.day.today")
    phone.sleep(2)
    phone.shot("Match logs, today")


def who_may_do_what(phone, simulated):
    """One more permission for one account, and the screen that shows who reaches what where the field knows it."""
    galaxia.enter(phone, simulated)
    known, _ = simulated.api("GET", "/api/v1/access", token=galaxia.token(simulated, galaxia.OWNER))
    phone.touch("tab.more")
    if phone.by_id("BackButton"):
        phone.touch("tab.more")
    phone.wait("more.accounts")
    phone.sleep(2)
    if known == 200:
        phone.touch("more.access")
        phone.wait("screen.access")
        phone.shot("Who can reach what")
        phone.touch("tab.more")
        phone.wait("more.accounts")
        phone.sleep(2)  # A touch while the page still glides back only stops it.
    elif phone.by_id("more.access"):
        phone.note("broken", "More", "There is a row for access, and this Galaxia has no such page.")
    name = next(each for each in (f"helper{number}" for number in range(1, 99)) if account(simulated, each) is None)
    phone.touch("more.accounts")
    phone.touch("accounts.add")
    phone.write(name, "accountEdit.username")
    phone.write(galaxia.PASSWORD, "accountEdit.password")
    phone.touch("accountEdit.role.scorer")
    phone.touch("accountEdit.rights")
    phone.touch("accountEdit.right.displays")
    phone.shot("Account, one permission more")
    phone.touch("accountEdit.save")
    phone.wait("accounts.add")
    made = account(simulated, name)
    if made is None or "displays" not in made["permissions"]:
        raise Problem(f"The account was made as {made}, without the permission that was turned on.")


def account(simulated, username):
    accounts = galaxia.ask(simulated, "GET", "/api/v1/accounts")["accounts"]
    return next((each for each in accounts if each["username"] == username), None)


SCENARIOS = [practice_match, correct_a_result, devices_and_logs, who_may_do_what]
SCREENS = {
    "practice_match": ["(tabs)/match/practice", "(tabs)/match/index", "(tabs)/match/control"],
    "correct_a_result": ["(tabs)/event/review", "(tabs)/event/matches", "(tabs)/event/match/[id]",
                         "(tabs)/event/correct/[id]"],
    "devices_and_logs": ["(tabs)/more/devices", "(tabs)/more/add-device", "(tabs)/event/logs"],
    "who_may_do_what": ["(tabs)/more/index", "(tabs)/more/access/index", "(tabs)/more/accounts/*"],
}
ONCE = ["correct_a_result", "who_may_do_what"]
