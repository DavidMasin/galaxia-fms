#!/usr/bin/env python3
"""Writes docs/api/command-line.md: every program of Galaxia with its commands, options and defaults.

    python3 tools/docs-gen/command_line.py           write the page
    python3 tools/docs-gen/command_line.py --check   write nothing, and fail if the page is not what the programs say

It builds the programs into a temporary folder and asks each one with -help, so it needs Go. Nothing is installed.
What a program is for is written here; the options come from the program alone.
"""

import json
import os
import re
import subprocess
import sys
import tempfile
import zipfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PAGE = ROOT / "docs/api/command-line.md"

# Program, what it is, and its commands: arguments before -help, how it is written, what it does. No arguments before
# -help means the program itself; with "help" among them, -help is left out. None: the command has no options of its own
# and is not run.
PROGRAMS = [
    ("galaxia-fms", "The field management system. Its pages are at `http://localhost:8080` once it runs.", [
        ([], "galaxia-fms", "Runs the field."),
        (["game", "help"], "galaxia-fms game", "Works on game files and never starts the field. See [Games](../game-definition.md)."),
        (["device", "help"], "galaxia-fms device", "Pretends to be a field device of a running FMS. See [Devices](../devices.md)."),
    ]),
    ("galaxia-field", "Galaxia Field, the app of the field computer. Its page is at `http://localhost:8770`.", [
        ([], "galaxia-field", "Runs the app."),
    ]),
    ("galaxia-ds", "Galaxia Driver Station, the app of the driver station computer.", [
        ([], "galaxia-ds", "Runs the app."),
    ]),
    ("galaxia-camera", "Sends, receives and records the field's cameras. See [Cameras](../cameras.md).", [
        (["start"], "galaxia-camera start", "Sets the computer up as one of the field's and opens the camera page. On Windows a double click does the same."),
        (["run"], "galaxia-camera run", "Does the work in this window. A Raspberry Pi runs this."),
        (["card"], "galaxia-camera card", "Makes a Raspberry Pi's SD card into a field camera's."),
        (None, "galaxia-camera check", "Says what works on this computer and what does not."),
        (["demo"], "galaxia-camera demo", "Runs a receiver with simulated cameras, to try things out."),
        (["receive"], "galaxia-camera receive", "Only receives and records."),
        (["send"], "galaxia-camera send", "Only sends."),
        (None, "galaxia-camera list", "Lists the cameras of this computer."),
        (None, "galaxia-camera compare <before.jpg> <now.jpg>...", "Says whether a camera moved between two pictures."),
        (["doglog", "check"], "galaxia-camera doglog check", "Compares the recordings here, the files in the storage and DogLog's list. See [DogLog](../doglog.md)."),
        (["doglog", "repair"], "galaxia-camera doglog repair", "The same, then shows what can be mended and asks before doing it."),
        (["doglog", "push"], "galaxia-camera doglog push", "Sends the recordings that were never sent, the newest first."),
    ]),
    ("galaxia-stream", "Streams the field's cameras through OBS. See [Live stream](../live-stream.md).", [
        ([], "galaxia-stream", "Runs the program."),
    ]),
    ("galaxia-guard", "Keeps other computers of the field out of the computer it runs on, as the field's list says. See [Computers](../computers.md).", [
        (None, "galaxia-guard", "Without a command it puts itself on the computer, or says how things stand if it is there already."),
        (["install"], "galaxia-guard install", "Puts it on the computer."),
        (None, "galaxia-guard confirm <code>", "Says that the field computer shows the same code."),
        (["status"], "galaxia-guard status", "Says how things stand."),
        (None, "galaxia-guard remove", "Takes it off. The computer is then as open as before."),
        (["run"], "galaxia-guard run", "What the installed one does."),
    ]),
    ("galaxia-join", "Brings a laptop to the field's robot, for whoever writes the robot's code. See [A new computer to the robot](../joining.md).", [
        (None, "galaxia-join", "Without a command it puts itself on the computer, or opens its page if it is there already."),
        (["add"], "galaxia-join add", "Puts it on the computer."),
        (None, "galaxia-join remove", "Takes it off."),
        (["run"], "galaxia-join run", "What the installed one does."),
    ]),
    ("galaxia-relay", "Helps to drive the robot from home: it runs on the field computer and lets the robot reach Tailscale.", [
        ([], "galaxia-relay", "Runs the program."),
    ]),
    ("galaxia-setup", "The setup program of the field computer (`galaxia-field-setup.exe`) and of the driver station computer (`galaxia-ds-setup.exe`). It is for Windows. See [Installing](../installing.md).", [
        ([], "galaxia-field-setup.exe, galaxia-ds-setup.exe", "Installs Galaxia. With no options it opens a window and asks."),
        (None, "galaxia-setup back [-quiet]", "On a computer with Galaxia installed: goes back to the version before."),
        (None, "galaxia-setup uninstall [-quiet]", "Takes Galaxia off the computer."),
    ]),
    ("galaxia-cameras-setup", "The setup program of the cameras, `galaxia-cameras-setup.exe`. It is for Windows.", [
        ([], "galaxia-cameras-setup.exe", "Installs the camera program."),
    ]),
    ("galaxia-device-setup", "Puts the software of a field device on its board. See [Devices](../devices.md).", [
        ([], "galaxia-device-setup", "Opens its page in the browser."),
    ]),
    ("galaxia-sc-setup", "Makes the SD card of a pretend SystemCore, a Raspberry Pi that stands in for the robot's controller.", [
        ([], "galaxia-sc-setup [image file or card drive]", "Asks for what is not given. Writing a card erases it."),
    ]),
    ("galaxia-sc-agent", "Runs on that Raspberry Pi, where the setup put it. It is started by the system and seldom by hand.", [
        (["voltage"], "galaxia-sc-agent voltage", "Reports the battery's voltage."),
        (["rsl"], "galaxia-sc-agent rsl", "Runs the robot signal light."),
        (["nt-dump"], "galaxia-sc-agent nt-dump", "Prints NetworkTables values, to look for a fault."),
    ]),
    ("galaxia-sign", "Signs a release, so that the Update button accepts it. Only for whoever publishes Galaxia.", [
        ([], "galaxia-sign", "Signs a release."),
    ]),
]

# Flags of Go's flag package, as -help prints them.
OPTION = re.compile(r"^  -(\S+)(?: (\S+))?(?:\t(.*))?$")


def build(folder):
    """Builds every program. The setup program needs a package inside to have options, so it gets an empty one."""
    package = folder / "package.zip"
    with zipfile.ZipFile(package, "w") as archive:
        archive.writestr("release.json", json.dumps({"version": "0.0.0", "kind": "field-pc", "files": {}}))
    overlay = folder / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(ROOT / "cmd/galaxia-setup/payload/package.zip"): str(package)}}))
    out = folder / "bin"
    out.mkdir()
    subprocess.run(["go", "build", "-overlay", str(overlay), "-o", f"{out}/", ".", "./cmd/..."], cwd=ROOT, check=True)
    return out


def ask(out, home, program, arguments):
    environment = {**os.environ, "HOME": str(home), "XDG_CONFIG_HOME": "", "LOCALAPPDATA": "", "APPDATA": ""}
    answer = subprocess.run([str(out / program), *arguments, *([] if "help" in arguments else ["-help"])], cwd=home, env=environment, text=True,
                            stdin=subprocess.DEVNULL, capture_output=True, timeout=30)
    words = answer.stdout + answer.stderr
    # A default that is a folder of this computer is another one on the reader's.
    for folder, name in ((str(out), "<the program's folder>"), (str(home), "<your user folder>")):
        words = words.replace(folder, name)
    return words


def cell(words):
    return re.sub(r"([<*_])", r"\\\1", words).replace("|", "\\|")


def options(words):
    """The options in an answer, as (name, kind, meaning, default)."""
    found = []
    for line in words.splitlines():
        if match := OPTION.match(line):
            found.append([match[1], match[2] or "", match[3] or ""])
        elif found and line.startswith("    \t"):
            found[-1][2] = (found[-1][2] + " " + line.strip()).strip()
    result = []
    for name, kind, meaning in found:
        default = ""
        if match := re.search(r" \(default ((?:\"[^\"]*\"|[^()\s]+))\)$", meaning):
            default, meaning = match[1].strip('"'), meaning[:match.start()]
            default = "on" if not kind and default == "true" else default
        elif not kind:
            default = "off"
        result.append((name, kind, meaning, default))
    return result


def write(out, home):
    lines = ["---", "title: Command line",
             "description: Every program of Galaxia FMS with its commands, options and their defaults.", "---", "",
             "<!-- Written by tools/docs-gen/command_line.py from what each program says. Change that script or the program,",
             "not this page. -->", "", "# Command line", "",
             "Every program of Galaxia, its commands and its options. This page is for somebody who starts a program from a",
             "terminal, a script or a shortcut. To run a field you need none of it: the setup programs make the icons.", "",
             "Write an option with one dash or two, and its value after a space or an equals sign: `-port 8081`,",
             "`--port=8081`. An option that is on or off needs the equals sign to turn it off: `-start-fms=false`.",
             "`-help` shows a program's options; for a program with commands, write the command first. On Windows the names",
             "end in `.exe`.", "",
             "> [!NOTE]",
             "> The defaults are those on Linux. On Windows the folders are others, and `-help` shows yours. The setup",
             "> programs and the apps' windows are for Windows; on Linux and a Mac the programs are built from source.", ""]
    jobs = [(program, arguments) for program, _, commands in PROGRAMS for arguments, *_ in commands if arguments is not None]
    with ThreadPoolExecutor() as pool:
        answers = dict(zip(((p, tuple(a)) for p, a in jobs), pool.map(lambda job: ask(out, home, *job), jobs)))
    for program, about, commands in PROGRAMS:
        lines += [f"## {program}", "", about, ""]
        for arguments, name, does in commands:
            if len(commands) > 1:
                lines += [f"### `{name}`", ""]
            lines += [does, ""]
            if arguments is None:
                continue
            words = answers[program, tuple(arguments)]
            found = options(words)
            if found:
                lines += ["| Option | Value | Default | Meaning |", "|---|---|---|---|"]
                lines += [f"| `-{option}` | {kind or 'on or off'} | {f'`{default}`' if default else ''} | {cell(meaning)} |"
                          for option, kind, meaning, default in found]
                lines.append("")
            elif words.strip():
                lines += ["```text", words.strip("\n"), "```", ""]
            else:
                sys.exit(f"{name} -help says nothing")
    return "\n".join(lines).rstrip() + "\n"


def main():
    known = {program for program, *_ in PROGRAMS}
    there = {"galaxia-fms"} | {each.name for each in (ROOT / "cmd").iterdir() if each.is_dir()}
    if known != there:
        sys.exit(f"PROGRAMS in {Path(__file__).name} and cmd/ differ: {', '.join(sorted(known ^ there))}")
    with tempfile.TemporaryDirectory() as folder:
        folder = Path(folder)
        (folder / "home").mkdir()
        page = write(build(folder), folder / "home")
    if "--check" in sys.argv[1:]:
        if PAGE.read_text() != page:
            sys.exit("docs/api/command-line.md is not what the programs say: run tools/docs-gen/command_line.py")
    else:
        PAGE.write_text(page)


main()
