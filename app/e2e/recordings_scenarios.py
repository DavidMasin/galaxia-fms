"""The films of the field's cameras. Part of galaxia_scenario.py. Without a camera computer there is no row for them."""

import datetime

import galaxia_scenario as galaxia  # It takes this file in at its end, so its names are used only in the functions.


def report():
    """What a camera program tells the field. Its films stay where they are, so a report is all there is to see."""
    started = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(minutes=5)).isoformat()
    film = {"kind": "enable", "match": "Robot enabled", "started": started, "seconds": 21, "cameras": ["corner"]}
    return {
        "computer": "Camera computer", "recorder": True,
        "cameras": [{"name": "corner", "label": "Red corner", "live": True, "state": "live"}],
        "recordings": [{**film, "id": "film-1", "kept": True}],
    }


def films(phone, simulated):
    """Somebody looks at what the cameras recorded, and at the button that marks a moment."""
    galaxia.enter(phone, simulated)
    token = galaxia.token(simulated, galaxia.OWNER)
    status = simulated.api("POST", "/api/v1/cameras", report(), token=token)[0]
    if status not in (200, 204):
        raise AssertionError(f"The field did not take a camera program's report: {status}")
    try:
        galaxia.look(phone, "more", "more.films", "Films")
        phone.wait("film.film-1")
        phone.touch("film.film-1")
        phone.wait("film.cameras")
        phone.shot("One film")
    finally:
        # The next part finds a computer without cameras and films, and so no row.
        simulated.api("POST", "/api/v1/cameras", {"computer": "Camera computer"}, token=token)


SCENARIOS = [films]
SCREENS = {"films": ["(tabs)/more/recordings/index", "(tabs)/more/recordings/[id]"]}
ONCE = []
