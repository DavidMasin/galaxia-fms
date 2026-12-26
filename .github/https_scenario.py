import re
import time
import urllib.request

import field
from galaxia_scenario import *  # noqa: F403
from phone import Problem
import galaxia_scenario as g

BUNDLE = g.BUNDLE


def certificate_file(simulated):
    return simulated.folder / "field-certificate.pem"


def typed(phone, simulated):
    g.first_run(phone, simulated)
    phone.shot("Home over HTTPS")
    if simulated.fms.requests:
        raise Problem(f"Went without encryption: {[line for line, _ in simulated.fms.requests]}")


def pages(phone, simulated):
    g.enter(phone, simulated)
    for path in ("/setup/field_testing", "/setup/displays", "/field_control"):
        phone.open(f"galaxia://more/web?path={path}")
        time.sleep(8)
        phone.shot("Page " + path.replace("/", " "), check=False)
        phone.elements()
        print(path, phone.words()[:1500], flush=True)
        if "Lost the connection" in str(phone.words()):
            phone.note("broken", path, "The page's websocket does not connect.")


def other_certificate(phone, simulated):
    g.enter(phone, simulated)
    path = certificate_file(simulated)
    kept = path.read_bytes()
    before = len(simulated.running)
    fms = simulated.running[0]
    fms.kill(); fms.wait()
    path.unlink()
    arguments = ["-dev", "-simulate-access-point", "-no-window", "-port", str(field.FMS_PORT), "-db", str(simulated.folder / "event.db")]
    simulated.run("galaxia-fms", *arguments)
    time.sleep(12)
    phone.shot("Another certificate", check=False)
    phone.elements()
    print("other certificate:", phone.words()[:1500], flush=True)
    log = (simulated.folder / "galaxia-fms.log").read_text()[-3000:]
    print(log, flush=True)
    impostor = simulated.running.pop()
    impostor.kill(); impostor.wait()
    path.write_bytes(kept)
    simulated.run("galaxia-fms", *arguments)
    phone.elements()
    deadline = time.time() + 40
    while time.time() < deadline:
        phone.elements()
        if "certificate" not in str(phone.words()).lower() and "Another field" not in str(phone.words()):
            break
        time.sleep(1)
    phone.shot("The right one is back", check=False)


def scanned(phone, simulated):
    g.enter(phone, simulated)
    page = urllib.request.urlopen(f"http://127.0.0.1:{field.FMS_PORT}/api/v1/field", timeout=10).read()
    identity = re.search(rb'"id": ?"([^"]+)"', page).group(1).decode()
    phone.open(f"galaxia://join?host=127.0.0.1:8080&field={identity}&name=Practice&cert={'A' * 43}")
    time.sleep(4)
    phone.shot("Scanned a code with another certificate", check=False)
    phone.elements()
    print("wrong code:", phone.words()[:800], flush=True)


SCENARIOS = [typed, g.stop_match, g.scoring, pages, other_certificate, scanned]
