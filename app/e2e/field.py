"""A simulated field for the iPhone app: the FMS, the field app, and a link to them that can be made to fail."""

import http.cookiejar
import socket
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

REPOSITORY = Path(__file__).resolve().parents[2]
FMS_PORT = 18080
FIELD_APP_PORT = 18770
TEAMS = [5987, 5990, 1690, 2630, 3339, 4590, 5951, 1577, 3075, 3316, 4320, 5635]

UP, DOWN, SILENT = "up", "down", "silent"


class Link:
    """Passes a port on to a program. The app connects here, so that its connection can be cut.

    "down" refuses and closes, as when the program stops. "silent" keeps connections open and passes nothing, as when
    the phone walks out of Wi-Fi range: the app only notices that if it watches the clock.
    """

    def __init__(self, port, target):
        self.port, self.target = port, target
        self.state = UP
        self.delay = 0.0  # Seconds added to every piece of data, for a slow network.
        self.connections = set()
        self.lock = threading.Lock()
        self.listener = None
        self.listen()

    def listen(self):
        listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(("127.0.0.1", self.port))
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
            threading.Thread(target=self.connect, args=(phone,), daemon=True).start()

    def connect(self, phone):
        try:
            program = socket.create_connection(("127.0.0.1", self.target), timeout=5)
        except OSError:
            phone.close()
            return
        program.settimeout(None)
        with self.lock:
            self.connections.update((phone, program))
        threading.Thread(target=self.copy, args=(phone, program), daemon=True).start()
        self.copy(program, phone)

    def copy(self, source, destination):
        try:
            while data := source.recv(65536):
                while self.state == SILENT:
                    time.sleep(0.05)
                if self.delay:
                    time.sleep(self.delay)
                destination.sendall(data)
        except OSError:
            pass
        for end in (source, destination):
            close(end)
            with self.lock:
                self.connections.discard(end)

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
        self.run("galaxia-fms", "-dev", "-simulate-access-point", "-no-window", "-port", str(FMS_PORT),
                 "-db", str(self.folder / "event.db"))
        self.run("galaxia-field", "-simulate", "-no-window", "-port", str(FIELD_APP_PORT),
                 "-profile", str(self.folder / "galaxia-field.yaml"))
        for address in (self.address, self.field_app_address):
            self.wait(address)
        self.post("/setup/teams", teamNumbers="\r\n".join(map(str, TEAMS)))
        self.post("/setup/schedule/generate?matchType=qualification", numScheduleBlocks=1,
                  startTime0="2026-12-27 09:00:00 AM", numMatches0=10, matchSpacingSec0=480)
        self.post("/setup/schedule/save?matchType=qualification")

    def run(self, name, *arguments):
        # From the repository, where the FMS finds its templates and games.
        with open(self.folder / f"{name}.log", "ab") as log:
            self.running.append(subprocess.Popen([self.programs / name, *arguments], cwd=REPOSITORY,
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

    def link(self, state):
        self.fms.set(state)
        self.field_app.set(state)

    def stop(self):
        for program in self.running:
            program.terminate()
        for program in self.running:
            try:
                program.wait(10)
            except subprocess.TimeoutExpired:
                program.kill()
