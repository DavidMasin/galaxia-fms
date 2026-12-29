"""Walks the Android app through its first screens against a simulated field, and gives the field's address to somebody
else: python3 run.py --programs <folder with galaxia-fms, galaxia-field and seed> --output <folder>. The app is installed."""

import argparse
import re
import subprocess
import sys
import time
import traceback
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "e2e"))
import field  # noqa: E402  The iPhone tests' own simulated field.
from android import APP, Phone, Problem  # noqa: E402

ADDRESS = "10.0.2.2:8080"  # The computer that an emulator runs on.
OWNER, PASSWORD = "fta", "galaxy-5987-field"


def until(change, what, seconds=10):
    end = time.monotonic() + seconds
    while not change():
        if time.monotonic() > end:
            raise Problem(what)
        time.sleep(0.3)


def token(simulated):
    status, answer = simulated.api("POST", "/api/v1/auth/login",
                                   {"username": OWNER, "password": PASSWORD, "device": "The test"})
    if status != 200:
        raise Problem(f"The test could not sign in: {status} {answer}")
    return answer["token"]


def sent_a_token(simulated):
    return any("gapp_" in header for _, headers in list(simulated.fms.requests) for header in headers)


def first_run(phone, simulated):
    """A new phone on a field that nobody owns yet: finds out whose certificate is there, and makes the first account."""
    phone.shell(f"pm clear {APP}")
    phone.launch()
    phone.wait("fields.address", seconds=60)
    phone.shot("Fields")
    phone.write(ADDRESS, "fields.address")
    phone.hide_keyboard()
    phone.touch("fields.connect")
    phone.wait("login.setup", seconds=20)
    phone.shot("Sign in, nobody owns the field")
    phone.touch("login.setup")
    phone.wait("setup.code")
    page = urllib.request.urlopen(f"http://127.0.0.1:{field.FMS_PORT}/setup/users", timeout=10).read().decode()
    code = re.search(r"Setup code <code[^>]*>([^<]+)<", page).group(1)
    for value, identifier in ((code, "setup.code"), ("Practice field", "setup.fieldName"), ("Field tester", "setup.name"),
                              (OWNER, "setup.username"), (PASSWORD, "setup.password")):
        phone.write(value, identifier)
    phone.shot("Set up the field, keyboard")
    phone.hide_keyboard()
    phone.touch("setup.submit")
    phone.wait("tab.field", seconds=20)
    phone.wait("home.stopNote")
    phone.shot("Home, first time")
    phone.touch("home.stopNote.ok")
    token(simulated)  # The field knows the account as it was typed.
    if not simulated.fms.certificate:
        raise Problem("The simulated field had no certificate, so this proves nothing.")


def stays_signed_in(phone, simulated):
    """The token comes out of Android's own store again after the app was ended."""
    phone.launch()
    phone.wait("stop.bar", seconds=30)


def tabs(phone, simulated):
    """Each tab, light and dark, always with the stop bar."""
    for dark in (False, True):
        phone.dark(dark)
        time.sleep(2 * phone.slow)
        for tab in ("match", "score", "event", "more", "field"):
            phone.touch(f"tab.{tab}")
            phone.wait("stop.bar")
            time.sleep(1)
            phone.shot(f"{tab.capitalize()}, {'dark' if dark else 'light'}")
    phone.dark(False)


def back_button(phone, simulated):
    """Android's own Back leads out of a page of a tab, and does not close the app from there."""
    phone.touch("tab.more")
    phone.touch("more.account")
    phone.wait("screen.account")
    phone.back()
    phone.wait("screen.more")


def keyboard(phone, simulated):
    """The keyboard covers neither the stop bar nor the box that is typed in."""
    phone.touch("tab.event")
    phone.touch("event.teams")
    phone.write("59", "teams.search")
    if not phone.keyboard():
        raise Problem("There was no keyboard to try this with.")
    phone.shot("Keyboard")
    top = phone.keyboard_top()
    if top == phone.height:
        raise Problem("Android does not say where its keyboard is.")
    for wanted in ("stop.bar", "teams.search"):
        found = phone.find(wanted)
        if not found or found.bottom > top + 2:
            raise Problem(f"The keyboard begins at {top} and covers {wanted}, which ends at {found and found.bottom}.")
    phone.back()


def field_page(phone, simulated):
    """A page of the FMS, signed in, over HTTPS with the field's own certificate, with its live connection."""
    phone.touch("tab.more")
    simulated.fms.requests.clear()
    phone.touch("page.settings", seconds=30)
    phone.wait("'Save All Settings", seconds=30)
    phone.shot("Settings page")
    if simulated.fms.asked("GET /login"):
        raise Problem("The page was not signed in.")
    phone.back()
    phone.wait("screen.more")
    phone.touch("page.displays")
    until(lambda: simulated.fms.asked("GET /setup/displays/websocket"), "The page has no live connection.", 30 * phone.slow)
    time.sleep(2 * phone.slow)  # It draws its codes after that.
    phone.shot("Displays page")
    phone.back()
    phone.wait("screen.more")


def stop(phone, simulated):
    """A running match, stopped from the phone. Only the field's word counts."""
    mine = token(simulated)

    def ask(method, path, body=None):
        status, answer = simulated.api(method, path, body, mine)
        if status >= 300:
            raise Problem(f"The FMS answered {status} to the test's {path}: {answer}")
        return answer
    match = next(each for each in ask("GET", "/api/v1/matches?type=qualification")["matches"] if each["shortName"] == "Q1")
    ask("POST", "/api/v1/match/load", {"data": {"MatchId": match["id"]}})
    for station in ("R1", "R2", "R3", "B1", "B2", "B3"):
        ask("POST", "/api/v1/match/bypass", {"data": station})
    phone.touch("tab.match")
    phone.touch("match.start")  # A tap must not start anything.
    time.sleep(1.5)
    if ask("GET", "/api/v1/match")["state"] in ("countdown", "in_match"):
        raise Problem("A tap on Start started the match. It has to be held.")
    # What is on the screen cannot be read while a clock runs on it, so the places to tap are looked up before.
    bar = phone.reach("stop.bar").middle
    phone.tap(bar)
    button = phone.reach("stop.match").middle
    phone.touch("stop.close")
    phone.wait("match.start")
    ask("POST", "/api/v1/match/start", {"data": {"MuteMatchSounds": True}})
    until(lambda: ask("GET", "/api/v1/match")["state"] == "in_match", "The match did not start.", 20)
    phone.tap(bar)
    time.sleep(1 * phone.slow)
    phone.tap(button)
    until(lambda: ask("GET", "/api/v1/match")["state"] != "in_match", "The field did not stop the match.", 5 * phone.slow)
    phone.wait("stop.result", seconds=8)
    phone.shot("Stop, stopped")
    phone.touch("stop.close")


def another_certificate(phone, simulated):
    """Somebody else has the field's address, with a certificate of their own, and once without any. They get no token,
    whether the app is in use or starts then."""
    own_id = simulated.api("GET", "/api/v1/field")[1]["id"]
    phone.touch("tab.field")
    for has_certificate in (True, False):
        stranger = field.OtherField(own_id)
        try:
            simulated.give_address_to(stranger, has_certificate)
            for tab in ("more", "match", "field"):
                phone.touch(f"tab.{tab}")
            phone.wait("connection.lost", seconds=15)
            phone.shot(f"Another computer has the address, {'other' if has_certificate else 'no'} certificate")
            phone.launch()
            phone.wait("connection.lost", "login.username", "fields.address", seconds=40)
            time.sleep(3)
            for line, headers in list(simulated.fms.requests):
                if any("gapp_" in header or header.lower().startswith("authorization") for header in headers):
                    raise Problem(f"It was sent the token: {line}")
                if line.startswith("POST"):
                    raise Problem(f"It was sent something that is for the field: {line}")
            print(f"  it was asked {sorted({line for line, _ in simulated.fms.requests})}", flush=True)
        finally:
            simulated.give_address_to(None)
            stranger.shutdown()
        until(lambda: sent_a_token(simulated), "The app did not come back to its own field at its address.", 40 * phone.slow)
        phone.wait("stop.bar", seconds=40)


def trusted_certificate(folder):
    """A certificate for the field's address, from an authority: (the authority's file, the name Android wants for it, the
    certificate with its key)."""
    def openssl(*arguments):
        return subprocess.run(["openssl", *arguments], cwd=folder, check=True, capture_output=True, text=True).stdout
    openssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "30", "-subj", "/CN=The test's authority",
            "-addext", "keyUsage=critical,keyCertSign", "-keyout", "authority.key", "-out", "authority.pem")
    openssl("req", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=10.0.2.2", "-keyout", "trusted.key", "-out", "trusted.csr")
    (folder / "trusted.txt").write_text(f"subjectAltName=IP:{ADDRESS.split(':')[0]}\nextendedKeyUsage=serverAuth\n")
    openssl("x509", "-req", "-in", "trusted.csr", "-CA", "authority.pem", "-CAkey", "authority.key", "-CAcreateserial",
            "-days", "30", "-extfile", "trusted.txt", "-out", "trusted.pem")
    both = folder / "trusted-with-key.pem"
    both.write_text((folder / "trusted.key").read_text() + (folder / "trusted.pem").read_text())
    name = openssl("x509", "-in", "authority.pem", "-noout", "-subject_hash_old").strip()
    return folder / "authority.pem", f"{name}.0", both


def page_from_a_trusted_computer(phone, simulated):
    """Somebody else takes the field's address just before one of its pages is opened, with a certificate that Android
    trusts. The page's sign-in must not reach them. Android's own test browser shows that it is trusted."""
    authority, name, theirs = trusted_certificate(simulated.folder)
    own = simulated.fms.certificate
    phone.trust(authority, name)
    try:
        simulated.fms.certificate = theirs
        simulated.fms.requests.clear()
        phone.shell(f"am start -W -n org.chromium.webview_shell/.WebViewBrowserActivity -d https://{ADDRESS}/login")
        until(lambda: simulated.fms.asked("GET /login"), "Android does not trust the test's authority, so this proves nothing.",
              20 * phone.slow)
        phone.shell("am force-stop org.chromium.webview_shell")

        simulated.fms.certificate = own
        phone.shell(f"am force-stop {APP}")  # It is to know of the authority too.
        phone.launch()
        phone.touch("tab.more", seconds=40)
        page = phone.reach("page.settings").middle
        simulated.fms.requests.clear()
        phone.tap(page)
        end = time.monotonic() + 15 * phone.slow
        while not simulated.fms.asked("POST /api/v1/auth/web-session") and time.monotonic() < end:
            time.sleep(0.001)
        simulated.fms.certificate = theirs
        if not simulated.fms.asked("POST /api/v1/auth/web-session"):
            raise Problem("The app did not ask for a page, so this proves nothing.")
        phone.wait("'Try again", seconds=20)
        phone.shot("A page from a computer that Android trusts")
        if simulated.fms.asked("GET /app/open"):
            raise Problem("Somebody else got the page's sign-in.")
    finally:
        simulated.fms.certificate = own
    phone.back()
    phone.wait("stop.bar", seconds=40)


def nothing_left(phone, simulated):
    """Neither the token nor the sign-in of the FMS's pages is in a file or a log. Needs an emulator that lets adb be root."""
    phone.launch()
    phone.wait("stop.bar", seconds=30)
    phone.become_root()
    folder = f"/data/data/{APP}"
    if not phone.shell(f"ls {folder}").strip():
        raise Problem("The app's files could not be looked at.")
    found = phone.shell(f"grep -rlE 'gapp_[A-Za-z0-9]|session_token' {folder} 2>/dev/null || true").split()
    if found:
        raise Problem(f"A sign-in is in {', '.join(found)}")
    if re.search(r"gapp_\w", phone.adb("logcat", "-d")):
        raise Problem("The token is in the log.")
    if not sent_a_token(simulated):
        raise Problem("No request with a token was seen, so this proves nothing.")


PARTS = [first_run, stays_signed_in, tabs, back_button, keyboard, field_page, stop, another_certificate,
         page_from_a_trusted_computer, nothing_left]


def main():
    options = argparse.ArgumentParser(description=__doc__)
    options.add_argument("--programs", required=True)
    options.add_argument("--output", default="android-test-results")
    options.add_argument("--slow", type=float, default=1.0, help="how many times longer to wait, without KVM")
    options.add_argument("--parts", nargs="*")
    options = options.parse_args()
    phone = Phone(options.output, options.slow)
    simulated = field.Field(options.programs)
    failed = []
    try:
        simulated.start()
        # The FMS tells the network where it is itself. An app that lost its field finds it there and goes on, past the link
        # that the test has at the field's address: nothing would then be seen of what the app sends.
        phone.keep_from(field.FMS_PORT)
        phone.adb("logcat", "-c")
        for part in PARTS:
            if options.parts and part.__name__ not in options.parts:
                continue
            started = time.monotonic()
            try:
                part(phone, simulated)
                said = "ok"
            except (Problem, OSError, subprocess.SubprocessError, StopIteration, AttributeError) as problem:
                said = f"WRONG: {problem}"
                failed.append(part.__name__)
                traceback.print_exc()
            finally:
                simulated.well()
            print(f"{part.__name__}: {said} ({time.monotonic() - started:.0f} s)", flush=True)
            if failed == ["first_run"]:
                break  # Nothing after it can work.
    finally:
        (phone.output / "logcat.txt").write_text(phone.adb("logcat", "-d"))
        simulated.stop()
    print("All of it works." if not failed else f"Wrong: {', '.join(failed)}")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
