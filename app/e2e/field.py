"""A simulated field for the iPhone app: the FMS, the field app, and a link to them that can be made to fail."""

import http.cookiejar
import http.server
import json
import os
import re
import select
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from contextlib import contextmanager
from dataclasses import dataclass
from pathlib import Path

REPOSITORY = Path(__file__).resolve().parents[2]
FMS_PORT = 18080
FIELD_APP_PORT = 18770
ROBOT_PORT = 15810

UP, DOWN, SILENT = "up", "down", "silent"
TLS_HANDSHAKE = b"\x16"  # The first byte of an HTTPS connection.
REQUEST = re.compile(rb"[A-Z]+ /\S* HTTP/1\.1\r\n")


@dataclass
class Fault:
    """What happens to a request: it arrives late, or is answered with an error and never arrives."""

    delay: float = 0.0
    status: int = 0


class Link:
    """Passes a port on to a program. The app connects here, so that its connection can be cut.

    "down" refuses and closes, as when the program stops. "silent" keeps connections open and passes nothing, as when
    the phone walks out of Wi-Fi range: the app only notices that if it watches the clock.
    """

    def __init__(self, port, target):
        self.port, self.target = port, target
        self.certificate = None  # A file with a certificate and its key, to take HTTPS apart. None: it passes whole.
        self.target_is_secure = True
        self.state = UP
        self.delay = 0.0  # Seconds added to every piece of data, for a slow network.
        self.moved = False  # Whether the computer has another address now: nothing answers at the usual one.
        self.handshake = 0.0  # Seconds until a new HTTPS connection is answered, as on a weak Wi-Fi.
        self.faults = {}  # Start of a request, such as "POST /api/v1/stop", to a Fault.
        self.requests = []  # What the phone asked for: (request line, headers).
        self.ages = []  # And how many seconds the connection was open by then: (request line, seconds).
        self.opened = threading.local()  # When the connection of this thread began.
        self.count, self.dead_up_to = 0, 0  # Connections so far, and up to which one nothing gets through any more.
        self.history = []  # Each connection and how far it came, to tell a phone that never asks from a field that hangs.
        self.connections = set()
        self.lock = threading.Lock()
        self.listener = None
        self.listen()

    def listen(self):
        listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(("", self.port))  # Also at the address the Mac has, where a phone finds the field by itself.
        listener.listen(64)
        self.listener = listener
        threading.Thread(target=self.accept, args=(listener,), daemon=True).start()

    def accept(self, listener):
        while True:
            try:
                phone, _ = listener.accept()
            except OSError:
                return
            if self.listener is not listener:
                phone.close()
                return
            if self.moved and phone.getsockname()[0].endswith("127.0.0.1"):
                phone.close()
                continue
            threading.Thread(target=self.connect, args=(phone,), daemon=True).start()

    def connect(self, phone):
        ends = [phone]
        self.opened.at = time.monotonic()
        self.tell("accepted")
        try:
            program = socket.create_connection(("127.0.0.1", self.target), timeout=5)
            ends.append(program)
            with self.lock:
                self.connections.update(ends)
            if self.certificate and phone.recv(1, socket.MSG_PEEK) == TLS_HANDSHAKE:
                self.tell("wants HTTPS")
                time.sleep(self.handshake)
                phone, program = self.unlock(phone, program)
                self.tell("has HTTPS")
                with self.lock:
                    self.connections.difference_update(ends)
                    ends = [phone, program]
                    self.connections.update(ends)
            self.carry(phone, program)
        except (OSError, ValueError) as problem:  # ValueError: closed from outside while waiting.
            self.tell(f"ended by {type(problem).__name__}: {problem}")
        for end in ends:
            close(end)
        with self.lock:
            self.connections.difference_update(ends)

    def tell(self, what):
        self.history.append(f"{time.strftime('%H:%M:%S')} {threading.current_thread().name} {what}")

    def unlock(self, phone, program):
        """HTTPS is taken apart here with the field's own certificate, and made again behind it, to see the requests."""
        ours = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ours.load_cert_chain(self.certificate)
        phone = ours.wrap_socket(phone, server_side=True)
        self.tell("the phone agreed")
        if self.target_is_secure:
            theirs = ssl.create_default_context()
            theirs.check_hostname, theirs.verify_mode = False, ssl.CERT_NONE  # It is this computer's own program.
            program = theirs.wrap_socket(program)
        return phone, program

    def carry(self, phone, program):
        """Both ways in one thread, as a TLS connection cannot be read and written at the same time."""
        with self.lock:
            self.count += 1
            number = self.count
        phone.settimeout(None)
        program.settimeout(None)
        other = {phone: program, program: phone}
        while True:
            waiting = [end for end in other if isinstance(end, ssl.SSLSocket) and end.pending()]
            for source in waiting or select.select(list(other), [], [])[0]:
                source.setblocking(False)
                try:
                    data = source.recv(65536)
                except (ssl.SSLWantReadError, BlockingIOError):
                    continue  # Only TLS's own housekeeping.
                finally:
                    source.setblocking(True)
                if data and number <= self.dead_up_to:
                    continue
                if not data or source is phone and REQUEST.match(data) and not self.pass_on(data, source):
                    return
                while self.state == SILENT:
                    time.sleep(0.05)
                if self.delay:
                    time.sleep(self.delay)
                other[source].sendall(data)

    def pass_on(self, data, phone):
        """Notes a request and applies the fault that is set for it. False: it was answered here."""
        line, *headers = data.split(b"\r\n\r\n")[0].decode("latin-1").split("\r\n")
        self.requests.append((line, headers))
        self.ages.append((line, time.monotonic() - self.opened.at))
        # A request starts a piece of data of its own: iOS sends the next one only after the answer.
        fault = next((each for start, each in self.faults.items() if line.startswith(start)), None)
        if fault:
            time.sleep(fault.delay)
            if fault.status:
                body = b'{"error": "The test made this fail."}'
                phone.sendall(f"HTTP/1.1 {fault.status} Fault\r\nContent-Type: application/json\r\nContent-Length: "
                              f"{len(body)}\r\nConnection: close\r\n\r\n".encode() + body)
                return False
        return True

    def lose_open_connections(self):
        """As when the phone moved to another access point: what is open is dead without a word, new ones work."""
        self.dead_up_to = self.count

    def asked(self, start):
        return [line for line, _ in self.requests if line.startswith(start)]

    def well(self):
        """No fault, no delay, and up."""
        self.faults, self.delay, self.handshake = {}, 0.0, 0.0
        self.set(UP)

    def set(self, state):
        previous, self.state = self.state, state
        if state == DOWN and previous != DOWN:
            listener, self.listener = self.listener, None
            close(listener)
            with self.lock:
                connections = list(self.connections)
            for connection in connections:
                close(connection)
        elif previous == DOWN and state != DOWN:
            self.listen()


class OtherField(http.server.ThreadingHTTPServer):
    """Another field's computer, or somebody who claims to be one. It says who it is and notes who asks what."""

    daemon_threads = True

    def __init__(self, claims_to_be="another-field"):
        self.claims_to_be = claims_to_be
        super().__init__(("127.0.0.1", 0), Stranger)
        threading.Thread(target=self.serve_forever, daemon=True).start()


class OldGalaxia(http.server.ThreadingHTTPServer):
    """A Galaxia from before accounts and HTTPS, as far as the app asks it. It lets everybody in."""

    daemon_threads = True

    def __init__(self):
        super().__init__(("127.0.0.1", 0), Old)
        threading.Thread(target=self.serve_forever, daemon=True).start()


def own_certificate(folder):
    """A certificate as anybody can make one: right in form, and not the field's."""
    path = Path(folder) / "stranger.pem"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "30", "-subj",
                    "/CN=Galaxia field", "-keyout", path, "-out", f"{path}.part"], check=True, capture_output=True)
    path.write_text(path.read_text() + Path(f"{path}.part").read_text())
    return path


class Stranger(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        known = self.path == "/api/v1/field"
        body = json.dumps({"id": self.server.claims_to_be, "name": "Another field", "hasAccounts": True, "canSetUp": False,
                           "canRequest": False} if known else {"error": "not here"}).encode()
        self.send_response(200 if known else 404)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_POST = do_GET

    def log_message(self, *_):
        pass


class Old(Stranger):
    def do_GET(self):
        known = self.path == "/api/v1/auth"
        body = json.dumps({"required": False} if known else {"error": "not here"}).encode()
        self.send_response(200 if known else 404)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_POST = do_GET


def close(connection):
    try:
        connection.shutdown(socket.SHUT_RDWR)
    except OSError:
        pass
    connection.close()


class Field:
    """The simulated field's programs. The app reaches them at `address` and `field_app_address`."""

    def __init__(self, programs, folder=None):
        self.programs = Path(programs).resolve()
        self.folder = Path(folder or tempfile.mkdtemp(prefix="galaxia-iphone-field-")).resolve()
        self.folder.mkdir(parents=True, exist_ok=True)
        self.running = []
        self.fms = Link(8080, FMS_PORT)
        self.field_app = Link(8770, FIELD_APP_PORT)
        self.address = f"http://127.0.0.1:{self.fms.port}"
        self.field_app_address = f"http://127.0.0.1:{self.field_app.port}"
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def start(self):
        subprocess.run([self.programs / "seed", self.folder / "event.db"], check=True, cwd=REPOSITORY)
        self.run_fms()
        self.run("galaxia-field", "-simulate", "-no-window", "-port", str(FIELD_APP_PORT),
                 "-profile", str(self.folder / "galaxia-field.yaml"))
        for address in (self.address, self.field_app_address):
            self.wait(address)
        self.give_address_to(None)
        self.post("/setup/schedule/generate?matchType=qualification", numScheduleBlocks=1,
                  startTime0="2026-12-27 09:00:00 AM", numMatches0=10, matchSpacingSec0=480)
        self.post("/setup/schedule/save?matchType=qualification")

    def run_fms(self):
        self.run("galaxia-fms", "-dev", "-simulate-access-point", "-no-window", "-port", str(FMS_PORT),
                 "-db", str(self.folder / "event.db"))

    def restart_fms(self):
        fms = self.running.pop(0)
        fms.terminate()
        fms.wait(timeout=20)
        self.run_fms()
        self.running.insert(0, self.running.pop())
        self.wait(self.address)

    def run(self, name, *arguments):
        # From the repository, where the FMS finds its templates and games.
        with open(self.folder / f"{name}.log", "ab") as log:
            # What they keep for their user, such as the key for HTTPS, goes into this run's own folder too.
            home = {**os.environ, "HOME": str(self.folder), "XDG_CONFIG_HOME": str(self.folder)}
            self.running.append(subprocess.Popen([self.programs / name, *arguments], cwd=REPOSITORY, env=home,
                                                 stdout=log, stderr=log))

    def wait(self, address, seconds=60):
        deadline = time.monotonic() + seconds
        while True:
            try:
                return self.opener.open(address, timeout=5).status
            except urllib.error.HTTPError:
                return None
            except OSError:
                if time.monotonic() > deadline:
                    raise RuntimeError(f"{address} did not answer. See the logs in {self.folder}.") from None
                time.sleep(0.3)

    def get(self, path):
        with self.opener.open(self.address + path, timeout=10) as answer:
            return answer.read().decode()

    def post(self, path, **values):
        data = urllib.parse.urlencode(values).encode()
        with self.opener.open(self.address + path, data, timeout=30) as answer:
            return answer.read().decode()

    def api(self, method, path, body=None, token=None):
        """Asks the FMS itself, past the link, for the test's own eyes. Returns the status and the answer."""
        request = urllib.request.Request(f"http://127.0.0.1:{FMS_PORT}{path}", method=method,
                                         data=None if body is None else json.dumps(body).encode(),
                                         headers={"Content-Type": "application/json"})
        if token:
            request.add_header("Authorization", f"Bearer {token}")
        try:
            with self.opener.open(request, timeout=10) as answer:
                text, status = answer.read(), answer.status
        except urllib.error.HTTPError as error:
            text, status = error.read(), error.code
        return status, json.loads(text) if text else None

    def give_address_to(self, stranger, has_certificate=True):
        """Another field's computer answers at this one's address from now on, over HTTPS with a certificate of its own or
        only over HTTP; None brings this field back."""
        own = next(iter((*self.folder.rglob("https-*.key"), *self.folder.rglob("field-certificate.pem"), None)))
        self.link(DOWN)
        self.fms.requests.clear()  # What is noted from here on came to whoever has the address now.
        self.fms.target = stranger.server_port if stranger else FMS_PORT
        self.fms.target_is_secure = not stranger
        if own:  # An FMS from before HTTPS has none.
            if stranger:
                own = own_certificate(self.folder) if has_certificate else None
            self.fms.certificate = own
        self.link(UP)

    @contextmanager
    def announced(self):
        """The field is found on the network by itself. Its own answers do not reach the computer it runs on."""
        saying = subprocess.Popen(["dns-sd", "-R", "Practice field", "_galaxia-fms._tcp", "local", str(self.fms.port)],
                                  stdout=subprocess.DEVNULL)
        try:
            yield
        finally:
            saying.kill()
            saying.wait()

    @contextmanager
    def robot(self, token):
        """A pretended robot (tools/pretend-robot) that the Robot page and the recordings read: 6 s of autonomous, 14 s of
        driving, 8 s of rest, again and again. `token` is of an account that may set up the field. Afterwards the field
        looks for its robot where it did before."""
        path = "/api/v1/robot/settings"
        status, before = self.api("GET", path, token=token)
        if status != 200:
            raise RuntimeError(f"This field answers {status} to {path}, so it cannot be told where a robot is.")
        before = before.get("settings", before)["address"]
        with open(self.folder / "pretend-robot.log", "ab") as log:
            program = subprocess.Popen([self.programs / "pretend-robot", "-listen", f"127.0.0.1:{ROBOT_PORT}"], stdout=log,
                                       stderr=log)
        try:
            status, answer = self.api("PATCH", path, {"address": f"127.0.0.1:{ROBOT_PORT}"}, token)
            if status != 200:
                raise RuntimeError(f"The field did not take the robot's address: {status} {answer}")
            yield
        finally:
            self.api("PATCH", path, {"address": before}, token)
            program.kill()
            program.wait()

    def link(self, state):
        self.fms.set(state)
        self.field_app.set(state)

    def well(self):
        self.fms.well()
        self.field_app.well()

    def stop(self):
        # Nothing here is worth a tidy end: the database is this run's own.
        for program in self.running:
            program.kill()
            program.wait()
