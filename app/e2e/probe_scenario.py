"""The tour of the probe app, which shows that the simulator, the field and the link between them work."""

import field

BUNDLE = "org.galaxia.probe"
LOST = "No connection to the field"


def tour(phone, simulated):
    phone.launch()
    phone.find("Connected", 90)  # The first look after a start of the simulator is slow.
    phone.shot("Status")
    phone.tap("Matches")
    phone.find("Q1")
    phone.shot("Matches")
    phone.tap("Q3")
    phone.find("Q3:")
    phone.shot("One match")


def connection(phone, simulated):
    phone.launch()
    phone.find("Connected", 30)
    for state in (field.DOWN, field.SILENT):
        simulated.link(state)
        phone.find(LOST, 8)
        phone.shot(f"Connection {state}")
        simulated.link(field.UP)
        phone.find("Connected", 8)
    phone.fill("http://127.0.0.1:1", identifier="address")
    phone.tap("Use this address")
    phone.find(LOST, 8)
    phone.shot("Wrong address")


SCENARIOS = [tour, connection]
