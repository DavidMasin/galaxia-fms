"""The demo field, and what a phone does with a field it knows. Taken in by galaxia_scenario.py."""

import field
import galaxia_scenario as galaxia  # It takes this file in at its end: use its names only inside functions.


def demo_field(phone, simulated):
    """Somebody whose field is away looks around in the demo. The real field gets nothing of that, and is still known."""
    galaxia.enter(phone, simulated)
    own = galaxia.ask(simulated, "GET", "/api/v1/field")["id"]
    try:
        simulated.link(field.DOWN)
        phone.wait("connection.lost", seconds=10)
        phone.touch("connection.fields")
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


SCENARIOS = [demo_field]
SCREENS = {"demo_field": ["fields", "index"]}
ONCE = []
