"""The coach's stopwatch, which needs no field, and what stays of a run of the field. Part of galaxia_scenario.py."""

import galaxia_scenario as galaxia  # It takes this file in at its end, so its names are used only in the functions.


def switch_sounds(phone):
    """The row of the sounds is one switch: VoiceOver finds it, and a finger on it changes what VoiceOver says of it."""
    before = phone.reach("practice.sounds").value
    phone.touch("practice.sounds")
    phone.elements()
    row = phone.by_id("practice.sounds")
    after = row and row.value
    if after == before:
        phone.note("broken", "Stopwatch", f"The switch of the sounds says {before!r} before and {after!r} after a touch.")
    phone.touch("practice.sounds")


def stopwatch(phone, simulated):
    """Two laps are timed and kept on the phone, with a note, and the field is told nothing of it."""
    galaxia.enter(phone, simulated)
    phone.touch("tab.more")
    phone.wait("more.timer")
    phone.touch("more.timer")
    phone.wait("practice.stopwatch", seconds=15)
    phone.touch("practice.stopwatch")
    phone.wait("stopwatch.start")
    switch_sounds(phone)
    phone.touch("stopwatch.kind.race")
    phone.touch("stopwatch.amount.1")
    phone.shot("Stopwatch, ready")
    known, before = simulated.api("GET", "/api/v1/practice/runs", token=galaxia.token(simulated, galaxia.OWNER))
    phone.touch("stopwatch.start")
    phone.wait("stopwatch.press", seconds=10)
    phone.sleep(5)  # The count-in, and a lap.
    phone.shot("Stopwatch, running")
    phone.touch("stopwatch.press")
    phone.wait("stopwatch.last", seconds=10)
    phone.shot("Stopwatch, over")
    phone.touch("stopwatch.note")
    phone.wait("stopwatch.note.field")
    phone.write("Late into the gate", "stopwatch.note.field")
    phone.touch("stopwatch.note.save")
    phone.wait("stopwatch.note.text")
    phone.touch("practice.phoneRuns")
    phone.wait("phoneRuns.onlyHere")
    phone.shot("Runs on this phone")
    if known == 200:
        after = galaxia.ask(simulated, "GET", "/api/v1/practice/runs")
        if after != before:
            phone.note("broken", "Stopwatch", "The field has a run of the stopwatch, which says that it is only on the phone.")


SCENARIOS = [stopwatch]
SCREENS = {"stopwatch": ["stopwatch/index", "stopwatch/runs", "(tabs)/more/timer"]}
