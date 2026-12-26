"""A simulated ESP32 that runs the real firmware: QEMU, with its USB port and its connection to the FMS joined to this
program. QEMU has no Wi-Fi and no pins, so the firmware is built with GALAXIA_SIMULATED: see src/simulated_*."""

import json
import os
import queue
import socket
import struct
import subprocess
import tempfile
import threading
import time

FLASH = 4 * 1024 * 1024


class Board:
    def __init__(self, qemu, build, boot_app0, fms=("127.0.0.1", 1883), flash=None):
        self.folder = tempfile.mkdtemp(prefix="galaxia-board-")
        self.flash = flash or os.path.join(self.folder, "flash.bin")
        if flash is None:
            image = bytearray(b"\xff" * FLASH)
            for offset, path in ((0x1000, build + "/bootloader.bin"), (0x8000, build + "/partitions.bin"),
                                 (0xE000, boot_app0), (0x10000, build + "/firmware.bin")):
                with open(path, "rb") as part:
                    data = part.read()
                image[offset:offset + len(data)] = data
            with open(self.flash, "wb") as out:
                out.write(image)
        self.qemu, self.fms = qemu, fms
        self.cable = True   # False: packets go nowhere, but nothing says so, as with a pulled cable
        self.answers = queue.Queue()
        self.log = []
        self.pins = {}
        self.pin_times = []
        self.process = None
        self.start()

    def start(self):
        # Now and then QEMU raises a timer's interrupt before the system has set that timer up, which a real chip does
        # not do, and data on the serial port during the start makes it worse. So keep quiet until the firmware speaks,
        # and switch a board that did not get that far on again.
        for _ in range(5):
            self.log.clear()
            self._power_on()
            for _ in range(80):
                time.sleep(0.1)
                if any("Galaxia ready-made device" in text for _, text in self.log):
                    return
                if any("Guru Meditation" in text for _, text in self.log):
                    break
            self.power_off()
        raise RuntimeError("the simulated board did not start")

    def _power_on(self):
        usb, net = os.path.join(self.folder, "usb"), os.path.join(self.folder, "net")
        for path in (usb, net):
            if os.path.exists(path):
                os.unlink(path)
        self.process = subprocess.Popen(
            [self.qemu, "-nographic", "-monitor", "none", "-M", "esp32", "-m", "4M",
             "-drive", "file=%s,if=mtd,format=raw" % self.flash,
             "-serial", "unix:%s,server=on,wait=on" % usb, "-serial", "null",
             "-serial", "unix:%s,server=on,wait=on" % net,
             "-global", "driver=timer.esp32.timg,property=wdt_disable,value=true"],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        self.usb, self.net = self._join(usb), self._join(net)
        threading.Thread(target=self._read_usb, args=(self.usb,), daemon=True).start()
        threading.Thread(target=self._read_net, args=(self.net,), daemon=True).start()

    @staticmethod
    def _join(path):
        for _ in range(100):
            try:
                link = socket.socket(socket.AF_UNIX)
                link.connect(path)
                return link
            except OSError:
                link.close()
                time.sleep(0.05)
        raise RuntimeError("the simulated board did not start")

    def power_off(self):
        self.process.kill()
        self.process.wait()

    def set_up(self, config):
        """Gives the board its settings. It restarts by itself then; QEMU leaves a timer running through that, which a
        real chip does not, so here the restart is a power cycle."""
        answer = self.ask({"galaxia": "set", "config": config})
        if not answer["ok"]:
            return answer
        time.sleep(0.2)
        self.power_off()
        self.start()
        return answer

    def _read_usb(self, link):
        for line in link.makefile("rb"):
            text = line.decode(errors="replace").strip()
            self.log.append((time.monotonic(), text))
            if not text.startswith("{"):
                continue
            try:
                message = json.loads(text)
            except ValueError:
                continue
            if "now" in message:
                self.pins[message["pin"]] = message["now"]
                self.pin_times.append((time.monotonic(), message["pin"], message["now"], message["ms"]))
            elif "galaxia" in message or "pins" in message:
                self.answers.put(message)

    def _read_net(self, link):
        stream = link.makefile("rb")
        tcp = None
        lock = threading.Lock()

        def frame(kind, data=b""):
            with lock:
                try:
                    link.sendall(kind + struct.pack("<H", len(data)) + data)
                except OSError:
                    pass

        def hang_up(connection):
            # Closing alone would leave the other thread reading, and it would then read the next connection's data.
            try:
                connection.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
            connection.close()

        def forward(source):
            while True:
                try:
                    data = source.recv(1024)
                except OSError:
                    data = b""
                if not self.cable:
                    if not data:
                        return
                    continue
                if not data:
                    if source is tcp:
                        frame(b"C")
                    return
                frame(b"D", data)

        while True:
            try:
                head = stream.read(3)
            except OSError:
                break  # the board's power was cut
            if len(head) < 3:
                break
            size = struct.unpack("<H", head[1:])[0]
            data = stream.read(size) if size else b""
            if head[:1] == b"O":
                old, tcp = tcp, None
                if old:
                    hang_up(old)
                if not self.cable:
                    continue
                try:
                    tcp = socket.create_connection(self.fms, timeout=2)
                    tcp.settimeout(None)
                except OSError:
                    tcp = None
                    frame(b"C")
                    continue
                frame(b"O")
                threading.Thread(target=forward, args=(tcp,), daemon=True).start()
            elif head[:1] == b"C":
                old, tcp = tcp, None
                if old:
                    hang_up(old)
            elif tcp and self.cable:
                try:
                    tcp.sendall(data)
                except OSError:
                    pass
        if tcp:
            hang_up(tcp)

    def send(self, message):
        data = json.dumps(message, separators=(",", ":")).encode() + b"\n"
        # At the pace of 115200 baud, as the chip's receiver holds 128 bytes and QEMU itself does not wait for it.
        for at in range(0, len(data), 48):
            self.usb.sendall(data[at:at + 48])
            time.sleep(0.004)

    def ask(self, message, timeout=10):
        while not self.answers.empty():
            self.answers.get()
        self.send(message)
        return self.answers.get(timeout=timeout)

    def pin(self, number, value):
        """0: connected to ground; 1: open."""
        self.send({"pin": number, "v": value})

    def hello(self):
        return self.ask({"galaxia": "hello"})

    def wait(self, state, timeout=20):
        end = time.monotonic() + timeout
        last = None
        while time.monotonic() < end:
            try:
                last = self.hello().get("state")
            except queue.Empty:
                continue
            if last == state:
                return
            time.sleep(0.1)
        raise AssertionError("the board says %r, not %r; its last lines:\n%s"
                             % (last, state, "\n".join([text for _, text in self.log if not text.startswith("{")][-15:])))
