"""The demo field, and what a phone does with a field it knows. Taken in by galaxia_scenario.py."""

import time

import field
import galaxia_scenario as galaxia  # It takes this file in at its end: use its names only inside functions.
from phone import Problem


def demo_field(phone, simulated):
    """Somebody whose field is away looks around in the demo. The real field gets nothing of that, and is still known."""
    galaxia.enter(phone, simulated)
    own = galaxia.ask(simulated, "GET", "/api/v1/field")["id"]
    try:
        simulated.link(field.DOWN)
        phone.wait("connection.lost", seconds=10)
        phone.touch("connection.fields")
        phone.wait("screen.fields")
        phone.touch("fields.stopwatch")  # Needs no field either.
        phone.wait("stopwatch.start")
        phone.touch("BackButton")
        phone.touch("fields.demo")
        phone.wait("demo.line", seconds=10)
    finally:
        simulated.link(field.UP)
    phone.sleep(1)
    simulated.fms.requests.clear()
    for tab in ("field", "match", "programming", "score", "more"):
        phone.touch(f"tab.{tab}")
        phone.sleep(1)
        phone.shot(f"Demo, {tab}")
        if not phone.by_id("demo.line"):
            phone.note("broken", f"Demo, {tab}", "Nothing says that this is the demo.")
    phone.touch("stop.bar")
    phone.wait("stop.match")
    phone.sleep(1)  # Just opened, the sheet takes no press.
    phone.touch("stop.match")
    phone.wait("stop.failed", seconds=10)
    phone.shot("Demo, stop")
    if not phone.sees("this stops nothing"):
        phone.note("broken", "Demo, stop", "The demo does not say that it stops nothing.")
    phone.sleep(1)
    phone.touch("stop.close")
    asked = sorted({line for line, _ in simulated.fms.requests})
    if asked:
        phone.note("broken", "Demo", f"The real field was asked while the demo was open: {asked}")
    phone.touch("demo.leave")
    phone.touch("dialog.confirm")
    phone.touch(f"field.{own}")
    phone.wait("tab.field", seconds=20)  # Still signed in.
    if phone.by_id("demo.line"):
        phone.note("broken", "Demo", "It is still there after leaving it.")


def field_moves(phone, simulated):
    """The field's computer gets another address while the app is in use. The app goes on there alone, still signed in."""
    galaxia.enter(phone, simulated)
    phone.touch("tab.field")
    try:
        with simulated.announced():
            simulated.link(field.DOWN)
            simulated.fms.moved = True
            simulated.link(field.UP)
            phone.wait("connection.lost", seconds=10)
            simulated.fms.requests.clear()
            deadline = time.monotonic() + 40
            while phone.elements() and phone.by_id("connection.lost"):
                if time.monotonic() > deadline:
                    raise Problem("The app did not find its field at the new address within 40 s.")
            phone.wait("home.stations")
            phone.touch("tab.more")
            phone.touch("more.account")  # Asks the field, with the sign-in.
            phone.wait("account.signOut")
            phone.shot("Account, field at another address")
            if not any("gapp_" in header for _, headers in simulated.fms.requests for header in headers):
                phone.note("broken", "Field at another address", "Nothing was asked there with the sign-in.")
    finally:
        simulated.fms.moved = False
    phone.touch("tab.more")
    phone.touch("more.fields")
    phone.write(galaxia.ADDRESS, "fields.address")  # The tests after this one mean the usual address.
    phone.touch("fields.connect")
    phone.wait("tab.field", seconds=20)


SCENARIOS = [demo_field, field_moves]
SCREENS = {"demo_field": ["fields", "index"], "field_moves": ["fields", "index"]}
ONCE = []
