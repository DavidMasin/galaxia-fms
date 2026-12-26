"""Everything the iPhone app is asked to do on the simulators. The testIDs are listed in app/e2e-ids.md."""

import re
import subprocess
import time
import urllib.request

import field
from phone import Problem, simctl

BUNDLE = "com.frcbom.galaxiafms"
ADDRESS = "127.0.0.1:8080"
OWNER, PASSWORD = "fta", "galaxy-5987-field"
STATIONS = ["R1", "R2", "R3", "B1", "B2", "B3"]

tokens = {}  # User name to a token of the test's own.


# What the test does behind the app's back.

def ask(simulated, method, path, body=None, user=OWNER):
    status, answer = simulated.api(method, path, body, token(simulated, user))
    if status >= 300:
        raise Problem(f"The FMS answered {status} to the test's {method} {path}: {answer}")
    return answer


def token(simulated, user):
    if user not in tokens:
        status, answer = simulated.api("POST", "/api/v1/auth/login",
                                       {"username": user, "password": PASSWORD, "device": "The test"})
        if status != 200:
            raise Problem(f"The test could not sign in as {user}: {status} {answer}")
        tokens[user] = answer["token"]
    return tokens[user]


def owner_exists(simulated):
    return simulated.api("GET", "/api/v1/field")[1]["hasAccounts"]


def make_owner(simulated):
    if not owner_exists(simulated):
        simulated.api("POST", "/api/v1/auth/setup", {
            "username": OWNER, "password": PASSWORD, "name": "Field tester", "device": "The test"})


def match_state(simulated):
    return ask(simulated, "GET", "/api/v1/match")


def fresh_match(simulated, name="Q1"):
    """A match on the field that can start: every station is bypassed, as there are no robots."""
    ask(simulated, "POST", "/api/v1/stop", {"target": "match"})
    if match_state(simulated)["state"] == "post_match":
        ask(simulated, "POST", "/api/v1/match/discard", {})
    matches = ask(simulated, "GET", "/api/v1/matches?type=qualification")["matches"]
    chosen = next(each for each in matches if each["shortName"] == name)
    ask(simulated, "POST", "/api/v1/match/load", {"data": {"MatchId": chosen["id"]}})
    for station in STATIONS:
        ask(simulated, "POST", "/api/v1/match/bypass", {"data": station})


# The way in.

def enter(phone, simulated, user=OWNER):
    """The app's home, signed in as this user, from wherever it is."""
    make_owner(simulated)
    phone.deep = True
    phone.launch()
    where = phone.wait("tab.field", "login.username", "fields.address", seconds=40)
    if where == "tab.field":
        if getattr(phone, "user", None) == user:
            return
        sign_out(phone)
        where = phone.wait("login.username", "fields.address")
    if where == "fields.address":
        phone.write(ADDRESS, "fields.address")
        phone.touch("fields.connect")
    sign_in(phone, user)


def sign_in(phone, user, password=PASSWORD):
    phone.write(user, "login.username")
    phone.write(password, "login.password")
    phone.touch("login.submit")
    phone.wait("tab.field", seconds=15)
    phone.user = user


def sign_out(phone):
    phone.touch("tab.more")
    phone.touch("more.account")
    phone.touch("account.signOut")
    phone.touch("dialog.confirm")


# The scenarios.

def first_run(phone, simulated):
    """A new phone on a field that nobody owns yet."""
    phone.deep = True
    if owner_exists(simulated):
        return enter(phone, simulated)
    phone.launch()
    phone.wait("fields.address", seconds=60)
    phone.shot("Fields, nothing known")
    phone.write("not an address", "fields.address")
    phone.touch("fields.connect")
    phone.shot("Fields, wrong address")
    phone.launch()
    phone.write(ADDRESS, "fields.address")
    phone.shot("Fields, keyboard")
    phone.touch("fields.connect")
    phone.wait("login.setup")
    phone.shot("Sign in, nobody owns the field")
    phone.touch("login.setup")
    phone.wait("setup.code")
    phone.shot("Set up the field")
    page = urllib.request.urlopen(f"http://127.0.0.1:{field.FMS_PORT}/setup/users", timeout=10).read().decode()
    code = re.search(r"Setup code <code[^>]*>([^<]+)<", page).group(1)
    for value, identifier in ((code, "setup.code"), ("Practice field", "setup.fieldName"), ("Field tester", "setup.name"),
                              (OWNER, "setup.username"), (PASSWORD, "setup.password")):
        phone.write(value, identifier)
    phone.shot("Set up the field, filled in")
    phone.touch("setup.submit")
    phone.wait("tab.field", seconds=15)
    phone.user = OWNER
    phone.wait("home.stopNote")
    phone.shot("Home, first time")
    phone.touch("home.stopNote.ok")


# Tab, what to press there, and the name of the picture. The stop bar has to be on every one of these.
WALK = {
    "field": [("station.R1", "Station"), ("home.cameras", "Cameras"), ("home.mode", "Field mode"),
              ("home.devices", "Devices")],
    "match": [("match.load", "Load a match"), ("match.teams", "Change teams"), ("match.timeout", "Timeout"),
              ("match.displays", "Displays")],
    "score": [("referee.head", "Head referee"), ("referee.line", "Line referee")],
    "event": [("event.matches", "Matches"), ("event.rankings", "Rankings"), ("event.alliances", "Alliances"),
              ("event.teams", "Teams"), ("event.queue", "Practice queue"), ("event.logs", "Match logs"),
              ("event.review", "Match review")],
    "more": [("more.account", "My account"), ("more.fields", "Fields"), ("more.devices", "Devices, from More"),
             ("more.automations", "Automations"), ("more.timer", "Practice timer"), ("more.accounts", "Accounts"),
             ("more.invites", "Invite people"), ("more.audit", "Who did what"), ("page.settings", "Settings page"),
             ("more.about", "About")],
}


def every_screen(phone, simulated):
    enter(phone, simulated)
    fresh_match(simulated)
    for tab, rows in WALK.items():
        look(phone, tab, None, tab.capitalize())
        for identifier, name in rows:
            look(phone, tab, identifier, name)
    phone.touch("tab.score")
    phone.wait("screen.score", "referee.name")
    for panel in [each.identifier for each in phone.elements() if (each.identifier or "").startswith("panel.")][:2]:
        look(phone, "score", panel, f"Scoring {panel}")


def look(phone, tab, identifier, name):
    """One screen. A broken one is noted, and the walk goes on."""
    try:
        if phone.sees("Fields") and not phone.by_id(f"tab.{tab}"):
            phone.launch()
            phone.wait("tab.field", seconds=30)
        phone.touch(f"tab.{tab}")
        if phone.by_id("BackButton"):
            phone.touch(f"tab.{tab}")
        if identifier:
            phone.touch(identifier)
            time.sleep(1)
        phone.shot(name)
        if not phone.by_id("stop.bar"):
            phone.note("broken", name, "There is no stop bar on this screen.")
        else:
            check_stop_bar(phone, name)
    except Problem as problem:
        phone.note("broken", name, str(problem))
        phone.shot(f"{name} went wrong", check=False)


def check_stop_bar(phone, screen):
    elements = phone.navigator.list_elements()
    size, bar = elements[0].frame, phone.by_id("stop.bar").frame
    end = bar["y"] + bar["height"]
    limit = min(size["height"], phone.view()[1] + bar["height"] + 1)
    if bar["height"] < 44 or bar["y"] < 0 or end > limit + 1:
        phone.note("broken", screen, f"The stop bar is out of reach: from {bar['y']:.0f} to {end:.0f}, and a finger "
                                     f"reaches to {limit:.0f}.")


def stop_match(phone, simulated):
    """Start a match with a held finger, stop it, and believe only the field."""
    enter(phone, simulated)
    fresh_match(simulated)
    phone.touch("tab.match")
    phone.touch("match.start")  # A tap must not start anything.
    phone.sleep(1.5)
    if running(simulated):
        phone.note("broken", "Match", "A tap on Start started the match. It has to be held.")
    phone.shot("Match, ready")
    phone.hold("match.start")
    wait_running(simulated)
    phone.shot("Match, running")
    phone.touch("stop.bar")
    phone.wait("stop.match")
    phone.shot("Stop, open")
    if not running(simulated):
        phone.note("broken", "Stop", "Opening the stop screen stopped the match already.")
    phone.touch("stop.match")
    phone.wait("stop.result", seconds=6)
    phone.shot("Stop, stopped")
    if running(simulated):
        raise Problem("The app says the match is stopped, and the field says it still runs.")
    phone.touch("stop.close")
    phone.wait("match.discard")
    phone.shot("Match, over")
    phone.hold("match.discard", 0.2)
    phone.wait("dialog.confirm")
    phone.shot("Discard, asked")
    phone.touch("dialog.cancel")


def running(simulated):
    return match_state(simulated)["state"] in ("countdown", "in_match")


def wait_running(simulated, seconds=12):
    """Past the countdown, as stopping that only takes the match back to before its start."""
    deadline = time.monotonic() + seconds
    while match_state(simulated)["state"] != "in_match":
        if time.monotonic() > deadline:
            raise Problem(f"The match did not start: it is {match_state(simulated)['state']}.")
        time.sleep(0.2)


def start(simulated):
    ask(simulated, "POST", "/api/v1/match/start", {"data": {"MuteMatchSounds": True}})
    wait_running(simulated)


def two_fast_taps(phone, simulated):
    """Two fast taps on the bar open the stop screen, and stop nothing."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    x, y = phone.reach("stop.bar").center
    simulated.fms.requests.clear()
    phone.script("gesture.py", "--double-tap", f"{x},{y}")
    phone.wait("stop.match")
    if simulated.fms.asked("POST /api/v1/stop"):
        phone.note("broken", "Stop", "Two fast taps on the stop bar stopped something.")
    phone.touch("stop.close")


def failed_stops(phone, simulated):
    """The stop is late, refused, or never arrives. The app may never say that it stopped then."""
    stop = "POST /api/v1/stop"
    for name, seconds, break_it in (
            ("answered with an error", 8, lambda: simulated.fms.faults.update({stop: field.Fault(status=500)})),
            ("answered too late", 16, lambda: simulated.fms.faults.update({stop: field.Fault(delay=3)})),
            ("field off", 14, lambda: simulated.link(field.DOWN)),
            ("Wi-Fi gone", 16, lambda: simulated.link(field.SILENT))):
        enter(phone, simulated)
        fresh_match(simulated)
        start(simulated)
        phone.touch("stop.bar")
        phone.wait("stop.match")
        simulated.fms.requests.clear()
        break_it()
        phone.touch("stop.match")
        pressed = time.monotonic()
        try:
            shown = phone.wait("stop.failed", "stop.result", seconds=seconds)
            phone.shot(f"Stop, {name}")
            tries = len(simulated.fms.asked(stop))
            print(f"  stop {name}: {shown} after {time.monotonic() - pressed:.1f} s, {tries} tries seen", flush=True)
            if shown == "stop.result" and running(simulated):
                phone.note("broken", f"Stop, {name}", "The app says stopped, and the match runs.")
        except Problem as problem:
            phone.note("broken", f"Stop, {name}", str(problem))
        simulated.well()
        phone.touch("stop.again") if phone.by_id("stop.again") else None
        try:
            phone.wait("stop.result", seconds=12)
        except Problem as problem:
            phone.note("broken", f"Stop again, {name}", str(problem))


def connection(phone, simulated):
    enter(phone, simulated)
    phone.touch("tab.field")
    for state, name in ((field.DOWN, "field off"), (field.SILENT, "Wi-Fi gone")):
        simulated.link(state)
        phone.sleep(2.5)
        phone.shot(f"Home, {name}", check=False)
        lost = phone.by_id("connection.lost") if phone.elements() else None
        if not lost:
            phone.note("poor", f"Home, {name}", "The app does not say within about 3 seconds that the field is gone.")
            phone.wait("connection.lost", seconds=10)
        simulated.link(field.UP)
        since = time.monotonic()
        while phone.elements() and phone.by_id("connection.lost"):
            if time.monotonic() - since > 20:
                raise Problem(f"The app did not find the field again within 20 s ({name}).")
        print(f"  back after {time.monotonic() - since:.1f} s ({name})", flush=True)


def large_text(phone, simulated):
    enter(phone, simulated)
    phone.text_size("AX5")
    try:
        for tab in WALK:
            look(phone, tab, None, f"{tab.capitalize()}, largest text")
        look(phone, "match", "match.teams", "Change teams, largest text")
        phone.touch("stop.bar")
        phone.wait("stop.match")
        phone.shot("Stop, largest text")
        phone.reach("stop.B3")
        phone.touch("stop.close")
    finally:
        phone.text_size("L")


def keyboard_and_landscape(phone, simulated):
    enter(phone, simulated)
    phone.touch("tab.event")
    phone.touch("event.teams")
    phone.touch("teams.search")
    phone.sleep(1)
    phone.shot("Teams, keyboard")
    if phone.by_id("stop.bar"):
        check_stop_bar(phone, "Teams, keyboard")
    else:
        phone.note("broken", "Teams, keyboard", "There is no stop bar while the keyboard is up.")
    phone.launch()
    phone.wait("tab.field", seconds=30)
    phone.script("gesture.py", "--rotate", "landscape-left")
    try:
        phone.sleep(2)
        for tab in ("field", "match", "more"):
            look(phone, tab, None, f"{tab.capitalize()}, landscape")
        phone.touch("stop.bar")
        phone.wait("stop.match")
        phone.shot("Stop, landscape")
        phone.touch("stop.close")
    finally:
        phone.script("gesture.py", "--rotate", "portrait")


def viewer(phone, simulated):
    """A viewer sees no control, and is refused one."""
    make_owner(simulated)
    accounts = {each["username"]: each for each in ask(simulated, "GET", "/api/v1/accounts")["accounts"]}
    if "viewer" not in accounts:
        accounts["viewer"] = ask(simulated, "POST", "/api/v1/accounts", {
            "username": "viewer", "password": PASSWORD, "name": "A viewer", "role": "read-only", "team": 0})["account"]
    enter(phone, simulated, "viewer")
    for tab in WALK:
        phone.touch(f"tab.{tab}")
        phone.shot(f"{tab.capitalize()}, as a viewer")
        for control in ("stop.bar", "match.start", "match.load", "more.accounts", "more.invites", "referee.head"):
            if phone.by_id(control):
                phone.note("broken", f"{tab.capitalize()}, as a viewer", f"A viewer is shown {control}.")
    # Turned off while signed in.
    path = f"/api/v1/accounts/{accounts['viewer']['id']}"
    ask(simulated, "PATCH", path, {"disabled": True})
    try:
        phone.wait("login.username", "fields.address", seconds=15)
        phone.shot("Signed out by the field")
    finally:
        ask(simulated, "PATCH", path, {"disabled": False})
        phone.user = None


def secrets(phone, simulated):
    """The token is in no file of the app and in no log."""
    enter(phone, simulated)
    phone.sleep(1)
    folder = simctl("get_app_container", phone.udid, BUNDLE, "data").strip()
    if subprocess.run(["grep", "-rlE", "gapp_[A-Za-z0-9]", folder], capture_output=True, text=True).stdout.strip():
        phone.note("broken", "Token", "The sign-in token is in a file of the app, outside the Keychain.")
    if re.search(r"gapp_\w", phone.log()):
        phone.note("broken", "Token", "The sign-in token is in the log.")
    if not any("gapp_" in header for _, headers in simulated.fms.requests for header in headers):
        phone.note("note", "Token", "No request with a token was seen, so this check proves little.")


SCENARIOS = [first_run, every_screen, stop_match, two_fast_taps, failed_stops, connection, keyboard_and_landscape,
             large_text, viewer, secrets]
