"""Understands a few spoken commands, on this computer alone. Nothing that is heard is kept or sent anywhere."""

import json
import os
import re
import socketserver
import threading
import time

RATE = 16000
PORT = 8793
WAKE = "robot"

# What can be said after "robot", and what it means.
COMMANDS = {
    "follow": ["follow me", "come with me"],
    "come": ["come here", "come to me"],
    "here": ["drive here", "drive there", "go here", "go there", "go to that place"],
    "stop": ["stop", "stay", "wait"],
    "elevator high": ["open elevator", "open the elevator", "elevator up", "raise the elevator"],
    "elevator mid": ["elevator middle", "elevator half"],
    "elevator close": ["close elevator", "close the elevator", "elevator down", "lower the elevator"],
}
MEANING = {f"{WAKE} {phrase}": command for command, phrases in COMMANDS.items() for phrase in phrases}
MEANING["stop"] = "stop"  # The one command that needs no "robot" before it.
MEANING["stop stop"] = MEANING["stop stop stop"] = "stop"


def understand(words, least=0.75):
    """The command in what was heard, or None. words: [(word, how sure 0-1)]"""
    text = [word for word, _ in words]
    sure = dict(enumerate(score for _, score in words))
    if "stop" in text:  # Better to stop once too often.
        return "stop"
    if "[unk]" in text:  # Other talk around it: this was not said to the robot.
        while text and text[0] == "[unk]":
            text = text[1:]
            sure = {i - 1: score for i, score in sure.items() if i}
        if "[unk]" in text:
            return None
    command = MEANING.get(" ".join(text))
    return command if command and min(sure.values()) >= least else None


class Listener:
    """Turns sound from one microphone into commands."""

    def __init__(self, model, heard):
        import vosk
        self.recognizer = vosk.KaldiRecognizer(model, RATE, json.dumps(sorted(MEANING) + ["[unk]"]))
        self.recognizer.SetWords(True)
        self.heard, self.stopped = heard, False

    def __call__(self, sound):
        """sound: 16 bit samples, one channel, 16000 a second."""
        if self.recognizer.AcceptWaveform(sound):
            words = json.loads(self.recognizer.Result()).get("result", [])
            command = understand([(word["word"], word["conf"]) for word in words])
            if command and not (command == "stop" and self.stopped):
                self.heard(command)
            self.stopped = False
        elif not self.stopped and re.search(r"\bstop\b", json.loads(self.recognizer.PartialResult())["partial"]):
            self.stopped = True  # Do not wait for the end of the sentence.
            self.heard("stop")


class Voice:
    """Listens to this computer's microphone, and to those that others on the field's network send."""

    def __init__(self, folder, heard):
        import vosk
        vosk.SetLogLevel(-1)
        self.model, self.tell, self.last = vosk.Model(str(folder)), heard, (None, 0)
        self.lock = threading.Lock()

    def heard(self, command):
        with self.lock:  # Two microphones can hear the same sentence.
            now = time.monotonic()
            if command == self.last[0] and now - self.last[1] < 1.5:
                return
            self.last = (command, now)
        self.tell(command)

    def listen_here(self, device=None):
        import sounddevice
        listener = Listener(self.model, self.heard)
        stream = sounddevice.RawInputStream(samplerate=RATE, blocksize=RATE // 10, device=device, dtype="int16",
                                            channels=1, callback=lambda data, *_: listener(bytes(data)))
        stream.start()
        return stream

    def listen_to_others(self, port=PORT):
        voice = self

        class Microphone(socketserver.BaseRequestHandler):
            def handle(self):
                listener = Listener(voice.model, voice.heard)
                self.request.settimeout(10)
                rest = b""
                try:
                    while data := self.request.recv(3200):
                        data = rest + data
                        even = len(data) // 2 * 2
                        rest = data[even:]
                        listener(data[:even])
                except OSError:
                    pass

        class Server(socketserver.ThreadingTCPServer):
            allow_reuse_address, daemon_threads = os.name != "nt", True

            def verify_request(self, request, address):
                return address[0].startswith(("10.0.100.", "127."))

        server = Server(("0.0.0.0", port), Microphone)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        return server
