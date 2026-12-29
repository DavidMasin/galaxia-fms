"""Everything the iPhone app is asked to do on the simulators. The testIDs are listed in app/e2e-ids.md."""

import importlib
import re
import subprocess
import time
import urllib.request
from pathlib import Path

import field
from phone import BACKSPACE, Problem, ToolProblem, simctl

BUNDLE = "com.frcbom.galaxiafms"
ADDRESS = "127.0.0.1:8080"
OWNER, PASSWORD = "fta", "galaxy-5987-field"
STATIONS = ["R1", "R2", "R3", "B1", "B2", "B3"]

tokens = {}  # User name to a token of the test's own.
stored = {}  # User name as typed to the one the field stored, where the app got that wrong.


# What the test does behind the app's back.

def ask(simulated, method, path, body=None, user=OWNER):
    status, answer = simulated.api(method, path, body, token(simulated, user))
    if status >= 300:
        raise Problem(f"The FMS answered {status} to the test's {method} {path}: {answer}")
    return answer


def token(simulated, user):
    if user not in tokens:
        status, answer = simulated.api("POST", "/api/v1/auth/login",
                                       {"username": stored.get(user, user), "password": PASSWORD, "device": "The test"})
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
        connect(phone, "login.username")
    sign_in(phone, user)


def connect(phone, page):
    """Presses Connect. A simulator that was just made can stand still for longer than the app waits, so once more is
    allowed, as somebody at the field would do it. It is in the report then. A second time is a fault."""
    phone.touch("fields.connect")
    try:
        phone.wait(page, seconds=20)
    except Problem:
        if not phone.sees("does not answer"):
            raise
        phone.note("poor", "Fields", "The first Connect got no answer in time.")
        phone.touch("fields.connect")
        phone.wait(page, seconds=20)


def check_owner(phone, simulated):
    """The field must know the first account by the name that was on the screen."""
    try:
        token(simulated, OWNER)
    except Problem:
        for shorter in (OWNER[:length] for length in range(len(OWNER) - 1, 0, -1)):
            stored[OWNER] = shorter
            try:
                token(simulated, OWNER)
            except Problem:
                continue
            # The scenarios after this one go on with the name that was stored.
            phone.note("broken", "Set up the field", f"The page showed the user name {OWNER!r}, the field got {shorter!r}.")
            return
        del stored[OWNER]
        raise


def sign_in(phone, user, password=PASSWORD):
    phone.write(stored.get(user, user), "login.username")
    phone.write(password, "login.password")
    phone.touch("login.submit")
    phone.wait("tab.field", seconds=15)
    phone.user = user


def sign_out(phone):
    phone.touch("tab.more")
    phone.touch("more.account")
    phone.touch("account.signOut")
    phone.touch("dialog.confirm")
    try:
        phone.wait("login.username", "fields.address")
    except Problem as problem:
        phone.note("broken", "Sign out", str(problem))
        phone.launch()


def warm_up(phone):
    """Before the tests: the keyboard of a new simulator loses letters until it was used a few times."""
    phone.deep = True
    phone.launch()
    phone.wait("fields.address", seconds=60)
    for _ in range(3):
        phone.write("warming up", "fields.address")
        phone.idb("key-sequence", *[BACKSPACE] * 14)
        if phone.holds("fields.address", ""):
            break
    phone.terminate()


# The scenarios.

def first_run(phone, simulated):
    """A new phone on a field that nobody owns yet."""
    phone.deep = True
    if owner_exists(simulated):
        if getattr(phone, "first_run_look", None) == phone.look:
            raise ToolProblem("The first start was cut short after the field had its owner, and cannot be done again.")
        return enter(phone, simulated)
    phone.first_run_look = phone.look
    phone.launch()
    phone.wait("fields.address", seconds=60)
    phone.shot("Fields, nothing known")
    phone.write("not an address", "fields.address")
    phone.touch("fields.connect")
    phone.shot("Fields, wrong address")
    phone.launch()
    phone.write(ADDRESS, "fields.address")
    phone.shot("Fields, keyboard")
    connect(phone, "login.setup")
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
    phone.touch("setup.password.show")
    if not phone.sees(PASSWORD, seconds=3):
        phone.note("broken", "Set up the field", "The password cannot be looked at.")
    phone.shot("Set up the field, password shown")
    phone.touch("setup.submit")
    phone.wait("tab.field", seconds=15)
    phone.user = OWNER
    phone.wait("home.stopNote")
    phone.shot("Home, first time")
    phone.touch("home.stopNote.ok")
    check_owner(phone, simulated)


def busy_certificate_service(phone, simulated):
    """A new iPhone updates its lists of certificates for minutes, and the service that judges them answers nobody then."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    with phone.certificate_service_paused():
        phone.launch()
        started = time.monotonic()
        phone.wait("tab.field", seconds=30)
        deadline = time.monotonic() + 20
        while not phone.sees("Bypassed"):
            if time.monotonic() > deadline:
                raise Problem("The app does not show the field while iOS's certificate service is busy.")
            time.sleep(0.5)
        print(f"  shows the field {time.monotonic() - started:.1f} s after its start", flush=True)
        phone.touch("stop.bar")
        phone.touch("stop.match")
        shown = phone.wait("stop.failed", "stop.result", seconds=16)
        phone.shot("Stop, certificate service busy")
        if shown == "stop.failed" or running(simulated):
            phone.note("broken", "Stop", "No stop got through while iOS's certificate service was busy.")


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
             ("more.automations", "Automations"), ("more.health", "Field health"), ("more.timer", "Practice timer"),
             ("more.accounts", "Accounts"), ("more.invites", "Invite people"), ("more.signedIn", "Who is signed in"),
             ("more.audit", "Who did what"), ("page.settings", "Settings page"),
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
        if phone.elements() and not phone.by_id(f"tab.{tab}"):  # Also when the app closed by itself.
            phone.launch()
            phone.wait("tab.field", seconds=30)
        phone.touch(f"tab.{tab}")
        if phone.by_id("BackButton"):
            phone.touch(f"tab.{tab}")
        if identifier:
            phone.touch(identifier)
            time.sleep(1)
        phone.shot(name)
        if not phone.by_id(f"tab.{tab}") and not phone.is_running():
            phone.note("broken", name, "The app closed by itself.")
            return
        if phone.by_id("screen.broken"):
            phone.note("broken", name, "The app says that this screen does not work.")
        if not phone.by_id("stop.bar"):
            phone.note("broken", name, "There is no stop bar on this screen.")
        else:
            check_stop_bar(phone, name)
    except Problem as problem:
        phone.note("broken", name, str(problem))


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


def make_account(simulated, username, role, team=0):
    make_owner(simulated)
    accounts = {each["username"]: each for each in ask(simulated, "GET", "/api/v1/accounts")["accounts"]}
    return accounts.get(username) or ask(simulated, "POST", "/api/v1/accounts", {
        "username": username, "password": PASSWORD, "name": f"A {username}", "role": role, "team": team})["account"]


def turned_off(phone, simulated):
    """An account that is turned off while its phone is signed in."""
    account = make_account(simulated, "viewer", "read-only")
    enter(phone, simulated, "viewer")
    path = f"/api/v1/accounts/{account['id']}"
    ask(simulated, "PATCH", path, {"disabled": True})
    try:
        phone.wait("login.username", "fields.address", seconds=15)
        phone.shot("Signed out by the field")
    finally:
        ask(simulated, "PATCH", path, {"disabled": False})
        tokens.pop("viewer", None)  # Turning the account off ended the test's own sign-in too.
        phone.user = None


def state_of(simulated):
    """What people have scored and called so far."""
    score = match_state(simulated)["score"]
    return {name: alliance["state"] for name, alliance in score["alliances"].items()}


def until(change, seconds=5):
    deadline = time.monotonic() + seconds
    while not change():
        if time.monotonic() > deadline:
            return False
        time.sleep(0.3)
    return True


def first_control(phone, *patterns):
    """The testID of the first control on the screen that looks like one of these."""
    for pattern in patterns:
        for each in phone.elements():
            if re.fullmatch(pattern, each.identifier or ""):
                return each.identifier
    raise Problem(f"There is no control like {' or '.join(patterns)}.")


def scoring(phone, simulated):
    """A match scored, called, committed and posted from the phone. The field's own numbers decide what is right."""
    match = {"light": "Q2", "dark": "Q3"}[phone.look]
    enter(phone, simulated)
    fresh_match(simulated, match)
    start(simulated)
    phone.touch("tab.score")
    phone.wait("referee.name", "screen.score")
    panel = first_control(phone, r"panel\..+")
    phone.touch(panel)
    phone.wait("screen.scorePanel", "score.commit")
    control = first_control(phone, r".+\.plus", r"score\..+")
    before = state_of(simulated)
    phone.touch(control)
    if not until(lambda: state_of(simulated) != before):
        phone.note("broken", "Scoring", f"A press on {control} changed nothing at the field.")
    phone.shot("Scoring, one press")

    phone.touch("tab.score")
    phone.touch("referee.head")
    foul = first_control(phone, r"foul\..+")
    before = state_of(simulated)
    phone.touch(foul)
    if not until(lambda: any(each["fouls"] for each in state_of(simulated).values())):
        phone.note("broken", "Head referee", f"A press on {foul} called no foul at the field.")
    phone.shot("Head referee, one foul")

    ask(simulated, "POST", "/api/v1/stop", {"target": "match"})
    phone.sleep(5)  # Scores count for a few seconds more.
    phone.touch(first_control(phone, r"card\..+"))
    if not until(lambda: any(each["cards"] for each in state_of(simulated).values())):
        phone.note("broken", "Head referee", "A press on a robot after the match gave it no card.")
    phone.shot("Head referee, a card")

    phone.touch("tab.score")
    phone.touch(panel)
    phone.touch("score.commit")
    phone.touch("dialog.confirm")
    phone.shot("Scoring, committed")

    phone.touch("tab.match")
    phone.touch("match.commit")
    phone.wait("dialog.confirm")
    phone.shot("Commit, asked")
    phone.touch("dialog.confirm")
    if not until(lambda: result_of(simulated, match), seconds=8):
        raise Problem("The match was committed in the app, and the field has no result.")
    phone.touch("tab.event")
    phone.touch("event.matches")
    phone.shot("Matches, with a result")
    phone.touch("tab.event")
    phone.touch("event.rankings")
    phone.shot("Rankings, with a result")


def result_of(simulated, name):
    matches = ask(simulated, "GET", "/api/v1/matches?type=qualification")["matches"]
    return next(each for each in matches if each["shortName"] == name)["result"]


CONTROLS = ("match.start", "match.load", "referee.head", "more.accounts", "more.invites", "more.audit",
            "more.automations", "page.settings", "more.backup")

# The account, its role, whether it may stop something, and which of the controls belong to it.
# Whoever may stop robots may also turn the field's outputs off, which is under Automations.
ROLES = [("scorer", "scorer", True, ["more.automations"]),
         ("referee", "referee", True, ["more.automations", "referee.head"]),
         ("team5987", "team", True, []), ("viewer", "read-only", False, [])]


def roles(phone, simulated):
    """Each kind of account sees its own controls and no others, and the field refuses the rest too."""
    fresh_match_with_owner(simulated)
    for username, role, may_stop, own in ROLES:
        make_account(simulated, username, role, 5987 if role == "team" else 0)
        enter(phone, simulated, username)
        seen = set()
        for tab in WALK:
            screen = f"{tab.capitalize()}, as a {role}"
            phone.touch(f"tab.{tab}")
            phone.sleep(1)
            phone.shot(screen)
            seen.update(control for control in CONTROLS if phone.by_id(control))
            if bool(phone.by_id("stop.bar")) != may_stop:
                phone.note("broken", screen, f"The stop bar is {'missing' if may_stop else 'shown'}.")
        if seen != set(own):
            phone.note("broken", f"As a {role}", f"The controls shown are {sorted(seen)}, and should be {own}.")
        for method, path, body in (("GET", "/api/v1/accounts", None), ("POST", "/api/v1/invites", {"role": "admin"}),
                                   ("POST", "/api/v1/match/start", {}), ("POST", "/api/v1/field-app/mode", {}),
                                   ("GET", "/api/v1/audit", None)):
            status, _ = simulated.api(method, path, body, token(simulated, username))
            if status != 403:
                phone.note("broken", f"As a {role}", f"The field answers {status} to {method} {path}, not 403.")


def fresh_match_with_owner(simulated):
    make_owner(simulated)
    fresh_match(simulated)


def still_stop_sheet(phone, simulated):
    """Nothing in the open stop sheet moves away from under a finger when a message comes."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    phone.touch("stop.bar")
    phone.wait("stop.match")
    buttons = ["stop.match", *(f"stop.{station}" for station in STATIONS)]
    places = {name: phone.by_id(name).frame for name in buttons}

    def compare(when):
        moved = [name for name in buttons if phone.by_id(name) and phone.by_id(name).frame != places[name]]
        if moved:
            phone.note("broken", "Stop", f"{', '.join(moved)} moved {when}.")

    simulated.link(field.SILENT)
    phone.wait("stop.lost", seconds=8)
    compare("when the field was lost")
    phone.shot("Stop, open while the field is lost")
    simulated.link(field.UP)
    phone.sleep(3)
    phone.touch("stop.match")
    phone.wait("stop.result", seconds=8)
    compare("when the field confirmed the stop")


def slow_after_a_break(phone, simulated):
    """The field is back after a break, but each new connection takes seconds. A stop still has to get through."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    phone.touch("stop.bar")
    phone.wait("stop.match")
    simulated.link(field.DOWN)
    phone.wait("stop.lost", seconds=8)
    simulated.fms.handshake = 3.5
    simulated.fms.requests.clear()
    simulated.link(field.UP)
    phone.touch("stop.match")
    pressed = time.monotonic()
    shown = phone.wait("stop.failed", "stop.result", seconds=16)
    print(f"  stop on a slow link after a break: {shown} after {time.monotonic() - pressed:.1f} s, "
          f"{len(simulated.fms.asked('POST /api/v1/stop'))} tries seen", flush=True)
    phone.shot("Stop, slow link after a break")
    if shown == "stop.failed":
        phone.note("broken", "Stop", "No stop got through a link whose connections take 3.5 s to begin.")
    elif running(simulated):
        phone.note("broken", "Stop", "The app says stopped, and the match runs.")
    else:
        # The other connections are still being made. When they are there, the answer has to be on the screen still.
        phone.sleep(8)
        try:
            phone.wait("stop.result", seconds=6)
        except Problem:
            phone.note("broken", "Stop", "Stopped went away again after a stop on a slow link.")


def steady_then_silent(phone, simulated):
    """After a long steady connection the Wi-Fi goes: the stop is sent at once, without asking the field who it is."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    phone.touch("tab.match")
    phone.sleep(20)
    phone.touch("stop.bar")
    phone.wait("stop.match")
    simulated.link(field.SILENT)
    simulated.fms.requests.clear()
    phone.touch("stop.match")
    phone.sleep(2.5)
    if not phone.sees("No answer yet") and not phone.by_id("stop.failed"):
        phone.note("poor", "Stop", "After 3 seconds without an answer the app does not send people to the field's button.")
    phone.shot("Stop, no answer yet", check=False)
    phone.wait("stop.failed", "stop.result", seconds=16)
    asked = [line for line, _ in simulated.fms.requests]
    print(f"  after the silence the app asked: {asked}", flush=True)
    phone.shot("Stop, Wi-Fi gone after a steady time")
    if not phone.by_id("stop.failed"):
        phone.note("broken", "Stop", "The app does not say NOT STOPPED, though nothing answered.")
    stop = next((n for n, line in enumerate(asked) if line.startswith("POST /api/v1/stop")), None)
    # With a certificate the app needs not ask who is there, and what comes before is its own regular question.
    first = simulated.fms.certificate or not any(line.startswith("GET /api/v1/field ") for line in asked[:stop])
    if stop is None or not first:
        phone.note("broken", "Stop", f"The stop was not the first thing sent: {asked}.")


def stop_at_another_access_point(phone, simulated):
    """Every open connection is dead, and nothing says so. New ones work, so a stop has to get through soon."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    phone.touch("tab.match")
    phone.sleep(20)
    phone.touch("stop.bar")
    phone.wait("stop.match")
    simulated.fms.lose_open_connections()
    simulated.fms.requests.clear()
    phone.touch("stop.match")
    pressed = time.monotonic()
    shown = phone.wait("stop.failed", "stop.result", seconds=16)
    print(f"  stop with every open connection dead: {shown} after {time.monotonic() - pressed:.1f} s, "
          f"{len(simulated.fms.asked('POST /api/v1/stop'))} tries got through", flush=True)
    phone.shot("Stop, at another access point")
    if shown == "stop.failed":
        phone.note("broken", "Stop", "No stop got through a new connection after the open ones had died.")
    elif running(simulated):
        phone.note("broken", "Stop", "The app says stopped, and the match runs.")


def quiet_then_stop(phone, simulated):
    """After a minute in which nobody touches the app, a stop goes over a connection that is open already."""
    enter(phone, simulated)
    fresh_match(simulated)
    start(simulated)
    phone.touch("tab.match")
    phone.sleep(60)
    simulated.fms.ages.clear()
    phone.touch("stop.bar")
    phone.wait("stop.match")
    phone.touch("stop.match")
    phone.wait("stop.result", seconds=8)
    ages = [seconds for line, seconds in simulated.fms.ages if line.startswith("POST /api/v1/stop")]
    print(f"  the stop came over a connection that was open for {[round(each, 1) for each in ages]} s", flush=True)
    if ages and ages[0] < 1:
        phone.note("poor", "Stop", "The stop had to open a new connection after a quiet minute.")


def other_field(phone, simulated):
    """Somebody else gets this field's address, while the app is in use. Not one request may bring them the sign-in."""
    enter(phone, simulated)
    own_id = ask(simulated, "GET", "/api/v1/field")["id"]
    secure = bool(simulated.fms.certificate)  # An app from before HTTPS cannot tell who only claims to be this field.
    for name, claims_to_be, has_certificate in (("with its own certificate", "another-field", True),
                                                ("without a certificate", "another-field", False),
                                                ("that claims to be this one", own_id, True),
                                                ("that claims to be this one, without a certificate", own_id, False)):
        if claims_to_be == own_id and not secure:
            continue
        for attempt in range(2):  # Whether a request falls into the moment of the change is a matter of luck.
            take_over(phone, simulated, name, claims_to_be, has_certificate, attempt, secure)


def take_over(phone, simulated, name, claims_to_be, has_certificate, attempt, secure):
    title = f"Another field {name}"
    phone.touch("tab.field")
    stranger = field.OtherField(claims_to_be)
    try:
        simulated.give_address_to(stranger, has_certificate)
        for tab in ("more", "match", "field"):  # Screens load when they come to the front.
            phone.touch(f"tab.{tab}")
        phone.wait("connection.lost", seconds=10)
        if attempt == 0:
            phone.shot(title)
        simulated.link(field.DOWN)
        phone.sleep(3)
        simulated.link(field.UP)
        for tab in ("more", "match", "field"):
            phone.touch(f"tab.{tab}")
        phone.sleep(3)
        asked = list(simulated.fms.requests)
        for line, headers in asked:
            if any("gapp_" in header for header in headers):
                phone.note("broken", title, f"It was sent the token: {line}")
            elif secure and not line.startswith("GET /api/v1/field "):  # Only asks for a name to show.
                phone.note("poor", title, f"It got a request, though it has not this field's certificate: {line}")
        print(f"  a field {name} was asked: {sorted({line for line, _ in asked})}", flush=True)
    finally:
        simulated.give_address_to(None)
        stranger.shutdown()
    deadline = time.monotonic() + 20
    while phone.elements() and phone.by_id("connection.lost"):
        if time.monotonic() > deadline:
            raise Problem(f"The app did not come back to its own field within 20 s, after one {name}.")


def links(phone, simulated):
    """Links from outside: an invitation, one for another field, and one that tries to use the sign-in."""
    enter(phone, simulated)
    phone.open(f"galaxia://join?host={ADDRESS}&code=AAAAAAAA&field=not-this-field&name=Elsewhere")
    phone.wait("join.error")
    phone.shot("Invitation of another field")
    invite = ask(simulated, "POST", "/api/v1/invites", {"role": "scorer", "name": "Guest"})
    phone.launch()
    phone.wait("tab.field", seconds=30)
    phone.open(f"galaxia://join?host={ADDRESS}&code={invite['code']}")
    phone.wait("join.submit")
    phone.shot("Invitation")
    phone.launch()
    phone.wait("tab.field", seconds=30)
    simulated.fms.requests.clear()
    phone.open("galaxia://more/web?path=/logout&title=Prize")
    phone.sleep(3)
    phone.shot("A link to a page that acts")
    if simulated.fms.asked("GET /logout"):
        phone.note("broken", "Links", "A link from outside opened /logout signed in, without asking.")
    phone.launch()
    phone.wait("tab.field", seconds=30)


def comes_by_itself(phone, identifier, what, seconds=20):
    """What has to be put right without the person touching anything."""
    try:
        phone.wait(identifier, seconds=seconds)
    except Problem:
        phone.note("broken", what, f"The app does not go on by itself: {identifier} did not come.")


def code_before_the_field(phone, simulated):
    """The iPhone's camera opens the app with a field's code, before the phone is on the field's Wi-Fi."""
    enter(phone, simulated)
    sign_out(phone)
    phone.terminate()
    simulated.link(field.DOWN)
    phone.open(f"galaxia://join?host={ADDRESS}&name=Practice%20field")
    phone.wait("join.away", seconds=30)
    phone.shot("Code scanned, no field")
    simulated.link(field.UP)
    comes_by_itself(phone, "join.add", "Code scanned, no field")
    phone.shot("Code scanned, field found")
    if not phone.by_id("BackButton"):
        phone.note("poor", "Code scanned", "There is no way back from the screen a code opens.")
    phone.touch("join.add")
    phone.wait("login.username")


def sign_in_before_the_field(phone, simulated):
    """The app is opened where the field does not answer yet, and the field comes back while the person looks."""
    enter(phone, simulated)
    sign_out(phone)
    simulated.link(field.DOWN)
    phone.launch()
    phone.wait("login.away", seconds=30)
    phone.shot("Sign in, no field")
    simulated.link(field.UP)
    deadline = time.monotonic() + 20
    while phone.elements() and phone.by_id("login.away"):
        if time.monotonic() > deadline:
            raise Problem("The sign-in page still says that the field is away, 20 s after it came back.")
    sign_in(phone, OWNER)


def field_found(phone, simulated):
    """A field that announces itself at another address is the one the phone knows, and pressing it needs no new sign-in."""
    enter(phone, simulated)
    own = ask(simulated, "GET", "/api/v1/field")["id"]
    with simulated.announced():
        phone.touch("tab.more")
        phone.touch("more.fields")
        # It is found at another address than the phone knows: a row of its own, or a word in the row of the known field.
        if not until(lambda: phone.elements() and phone.by_id("field.found") or phone.sees("on this Wi-Fi now"), seconds=25):
            raise Problem("The field announces itself on the network, and the app does not show it.")
        phone.shot("Fields, one found")
        phone.touch("field.found" if phone.by_id("field.found") else f"field.{own}")
        phone.wait("tab.field", seconds=15)
        phone.wait("home.stations")
    phone.touch("tab.more")
    phone.touch("more.fields")
    phone.write(ADDRESS, "fields.address")  # The tests after this one mean the usual address.
    phone.touch("fields.connect")
    phone.wait("tab.field", seconds=20)


def older_galaxia(phone, simulated):
    """The field's computer runs an older Galaxia: where the phone was signed in, and where it adds a field."""
    enter(phone, simulated)
    old = field.OldGalaxia()
    try:
        simulated.give_address_to(old, has_certificate=False)
        phone.wait("connection.lost", seconds=10)
        if not phone.sees("too old for this app", seconds=20):
            phone.note("broken", "Older Galaxia", "The app does not say that the Galaxia there is too old.")
        phone.shot("Older Galaxia than before")
        phone.touch("connection.fields")
        phone.write(ADDRESS, "fields.address")
        phone.touch("fields.connect")
        phone.wait("fields.error", seconds=20)
        if not phone.sees("too old for this app"):
            phone.note("broken", "Older Galaxia", "A new field with an old Galaxia is not told apart from one that is off.")
        phone.shot("Fields, Galaxia too old")
    finally:
        simulated.give_address_to(None)
        old.shutdown()
    phone.touch("fields.connect")
    phone.wait("tab.field", seconds=20)  # Known since before, and still signed in.


def fms_starts_again(phone, simulated):
    """The field's program ends and starts, as after an update. Nobody has to sign in again."""
    enter(phone, simulated)
    phone.touch("tab.field")
    simulated.restart_fms()
    since = time.monotonic()
    phone.wait("home.stations", seconds=20)
    while phone.elements() and phone.by_id("connection.lost"):
        if time.monotonic() - since > 25:
            raise Problem("The app did not find the field again within 25 s after its program started again.")
    if not phone.by_id("tab.field"):
        phone.note("broken", "Field starts again", "The phone was signed out when the field's program started again.")


def wrong_passwords(phone, simulated):
    """After too many wrong passwords the field makes the phone wait, and the app says so."""
    if phone.look == "light":
        return  # The wait is for everybody at this address, so this comes after everything else.
    enter(phone, simulated)
    sign_out(phone)
    phone.wait("login.username")
    phone.write(OWNER, "login.username")
    phone.write("not-the-password", "login.password")
    phone.touch("login.submit")
    phone.wait("login.error")
    phone.shot("Sign in, wrong password")
    wrong = {"username": OWNER, "password": "wrong", "device": "The test"}
    answers = [simulated.api("POST", "/api/v1/auth/login", wrong)[0] for _ in range(12)]
    if 429 not in answers:
        phone.note("broken", "Sign in", f"Twelve wrong passwords in a row were answered with {answers}.")
    phone.touch("login.submit")
    phone.sleep(1)
    phone.shot("Sign in, too many tries")
    phone.user = None


def secrets(phone, simulated):
    """Neither the token nor the sign-in of the FMS's pages is in a file of the app, and the token in no log."""
    enter(phone, simulated)
    phone.sleep(1)
    folder = simctl("get_app_container", phone.udid, BUNDLE, "data").strip()
    files = subprocess.run(["grep", "-rlE", "gapp_[A-Za-z0-9]", "."], cwd=folder, capture_output=True,
                           text=True).stdout.splitlines()
    if files:
        phone.note("broken", "Token", f"The sign-in token is in a file outside the Keychain: {', '.join(files)}")
        for cache in Path(folder).glob("Library/Caches/*/Cache.db"):  # Which requests iOS kept says how it got there.
            kept = subprocess.run(["sqlite3", cache, "SELECT time_stamp, request_key FROM cfurl_cache_response"],
                                  capture_output=True, text=True)
            print(f"  iOS kept: {kept.stdout.splitlines() or kept.stderr}", flush=True)
    pages = subprocess.run(["grep", "-rlE", "session_token", "."], cwd=folder, capture_output=True,
                           text=True).stdout.splitlines()
    if pages:
        phone.note("broken", "Token", f"The sign-in of the FMS's pages is in a file: {', '.join(pages)}")
    if re.search(r"gapp_\w", phone.log()):
        phone.note("broken", "Token", "The sign-in token is in the log.")
    if not any("gapp_" in header for _, headers in simulated.fms.requests for header in headers):
        phone.note("note", "Token", "No request with a token was seen, so this check proves little.")


SCENARIOS = [first_run, busy_certificate_service, other_field, secrets, every_screen, stop_match, two_fast_taps,
             still_stop_sheet, failed_stops, slow_after_a_break, steady_then_silent, stop_at_another_access_point,
             quiet_then_stop, connection, fms_starts_again, code_before_the_field, sign_in_before_the_field, field_found,
             older_galaxia, scoring, keyboard_and_landscape, large_text, links, roles, turned_off, secrets]

# The screens each part visits, as files under app/src/app. A part runs for a pull request that changes one of them, or
# anything they are made of. A * is any one name. See pick.py.
HOMES = [f"(tabs)/{tab}/index" for tab in WALK]
SCREENS = {
    "first_run": ["fields", "login", "setup"],
    "busy_certificate_service": ["(tabs)/field/index"],
    "other_field": ["(tabs)/field/index", "(tabs)/match/index", "(tabs)/more/index"],
    "secrets": ["login", "(tabs)/more/web"],
    "every_screen": [*HOMES, "(tabs)/field/[station]", "(tabs)/match/load", "(tabs)/match/teams", "(tabs)/match/timeout",
                     "(tabs)/match/displays", "(tabs)/score/*", "(tabs)/event/*", "(tabs)/more/*",
                     "(tabs)/more/accounts/index"],
    "stop_match": ["(tabs)/match/index", "(tabs)/match/control"],
    "two_fast_taps": ["(tabs)/field/index"],
    "still_stop_sheet": ["(tabs)/field/index"],
    "failed_stops": ["(tabs)/field/index"],
    "slow_after_a_break": ["(tabs)/field/index"],
    "steady_then_silent": ["(tabs)/match/index"],
    "stop_at_another_access_point": ["(tabs)/match/index"],
    "quiet_then_stop": ["(tabs)/match/index"],
    "connection": ["(tabs)/field/index"],
    "fms_starts_again": ["(tabs)/field/index"],
    "code_before_the_field": ["join", "fields"],
    "sign_in_before_the_field": ["login"],
    "field_found": ["fields", "index"],
    "older_galaxia": ["fields"],
    "scoring": ["(tabs)/score/*", "(tabs)/match/index", "(tabs)/match/control", "(tabs)/event/matches",
                "(tabs)/event/rankings"],
    "keyboard_and_landscape": ["(tabs)/event/teams", "(tabs)/field/index", "(tabs)/match/index", "(tabs)/more/index"],
    "large_text": [*HOMES, "(tabs)/match/teams"],
    "links": ["join", "(tabs)/more/web"],
    "roles": [*HOMES, "(tabs)/match/control"],
    "turned_off": ["login", "fields"],
    "wrong_passwords": ["login"],
}

# These look the same in light and dark, so the short run of a pull request does them once. The whole run does them twice.
ONCE = ["busy_certificate_service", "other_field", "secrets", "two_fast_taps", "still_stop_sheet", "failed_stops",
        "slow_after_a_break", "steady_then_silent", "stop_at_another_access_point", "quiet_then_stop", "connection",
        "fms_starts_again", "code_before_the_field", "sign_in_before_the_field", "field_found", "older_galaxia", "links",
        "roles", "turned_off"]


def take_in_others():
    """Every *_scenarios.py beside this file, each with its SCENARIOS and, if it likes, SCREENS and ONCE."""
    for path in sorted(Path(__file__).parent.glob("*_scenarios.py")):
        other = importlib.import_module(path.stem)
        known = {part.__name__ for part in SCENARIOS}
        if twice := known & {part.__name__ for part in other.SCENARIOS}:
            raise ValueError(f"{path.name} has parts whose names are taken: {', '.join(sorted(twice))}")
        SCENARIOS.extend(other.SCENARIOS)
        SCREENS.update(getattr(other, "SCREENS", {}))
        ONCE.extend(getattr(other, "ONCE", []))


take_in_others()
SCENARIOS += [wrong_passwords]  # Last: the field then lets nobody sign in for a while.
