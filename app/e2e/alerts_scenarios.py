"""The field's notices. Part of galaxia_scenario.py. An older Galaxia keeps none, and then there is no row for them."""

import galaxia_scenario as galaxia  # It takes this file in at its end, so its names are used only in the functions.


def notices(phone, simulated):
    """Somebody opens the list from More, which makes its notices seen, and reads what the phone can do by itself."""
    galaxia.enter(phone, simulated)
    token = galaxia.token(simulated, galaxia.OWNER)
    status, field = simulated.api("GET", "/api/v1/notices", token=token)
    if status == 404:
        phone.touch("tab.more")
        phone.wait("more.devices")
        if phone.by_id("more.notices"):
            phone.note("broken", "More", "There is a row for notices, and this Galaxia keeps none.")
        return
    galaxia.look(phone, "more", "more.notices", "Notices")
    if field["notices"]:
        phone.wait("notices.list")
        newest = field["notices"][0]["id"]
        if not galaxia.until(lambda: simulated.api("GET", "/api/v1/notices", token=token)[1]["seen"] >= newest):
            phone.note("broken", "Notices", "The list was opened, and the field still counts its notices as new.")
    else:
        phone.wait("notices.none")
    # The switch itself is not pressed: iOS then asks a question that lies over every other part of the test.
    phone.touch("notices.phone")
    phone.wait("noticesPhone.switch")
    phone.shot("Notices on this phone")


SCENARIOS = [notices]
SCREENS = {"notices": ["(tabs)/more/notices/index", "(tabs)/more/notices/phone"]}
ONCE = []
