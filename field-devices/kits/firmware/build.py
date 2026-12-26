"""Builds the ready-made devices' firmware and puts it into images/, where galaxia-device-setup takes it from.

    pip install platformio
    python build.py            build it and write images/
    python build.py --check    only say whether images/ was built from the sources as they are now

Run it and commit images/ after every change to the firmware or to sdk/arduino/src, so that somebody without PlatformIO
gets what the sources say."""

import argparse
import gzip
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
SDK = os.path.normpath(os.path.join(HERE, "..", "..", "..", "sdk", "arduino"))
IMAGES = os.path.join(HERE, "images")
MANIFEST = os.path.join(IMAGES, "images.json")
# Each image goes to its own place, so that loading a board again leaves its settings and its token (0x9000) alone.
OFFSETS = {"bootloader.bin": 0x1000, "partitions.bin": 0x8000, "boot_app0.bin": 0xE000, "firmware.bin": 0x10000}
SETTINGS = (0x9000, 0xE000)


def sources():
    files = [os.path.join(HERE, "platformio.ini"), os.path.join(SDK, "library.json")]
    for folder in (os.path.join(HERE, "src"), os.path.join(SDK, "src")):
        files += [os.path.join(folder, name) for name in os.listdir(folder)]
    return sorted(os.path.relpath(path, HERE).replace(os.sep, "/") for path in files)


def fingerprint():
    digest = hashlib.sha256()
    for name in sources():
        with open(os.path.join(HERE, name), "rb") as source:
            text = source.read().replace(b"\r\n", b"\n")
        digest.update(("%s %d\n" % (name, len(text))).encode() + text)
    return digest.hexdigest()


def version():
    with open(os.path.join(HERE, "src", "kit.h"), encoding="utf-8") as header:
        return re.search(r'#define KIT_FIRMWARE "([^"]+)"', header.read()).group(1)


def check():
    try:
        with open(MANIFEST, encoding="utf-8") as recorded:
            current = json.load(recorded)["sources"] == fingerprint()
    except (OSError, ValueError, KeyError):
        current = False
    if not current:
        print("images/ was not built from these sources. Run field-devices/kits/firmware/build.py and commit images/.")
        return 1
    print("images/ is up to date.")
    return 0


def build():
    pio = shutil.which("pio")
    command = [pio] if pio else [sys.executable, "-m", "platformio"]
    subprocess.run(command + ["run", "-e", "esp32", "-d", HERE], check=True)
    folder = os.path.join(os.environ.get("PLATFORMIO_BUILD_DIR") or os.path.join(HERE, ".pio", "build"), "esp32")
    core = os.environ.get("PLATFORMIO_CORE_DIR") or os.path.expanduser("~/.platformio")
    boot_app0 = os.path.join(core, "packages", "framework-arduinoespressif32", "tools", "partitions", "boot_app0.bin")

    files, ends = [], 0
    os.makedirs(IMAGES, exist_ok=True)
    for name, offset in OFFSETS.items():
        with open(boot_app0 if name == "boot_app0.bin" else os.path.join(folder, name), "rb") as image:
            data = image.read()
        end = offset + len(data)
        if offset < ends or (offset < SETTINGS[1] and end > SETTINGS[0]):
            raise SystemExit("%s does not fit in its place in the flash" % name)
        ends = end
        files.append({"name": name, "offset": offset, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()})
        if name == "firmware.bin":
            name, data = name + ".gz", gzip.compress(data, 9, mtime=0)
        with open(os.path.join(IMAGES, name), "wb") as out:
            out.write(data)
        print("%-16s at 0x%-6x %8d bytes" % (name, offset, len(data)))
    with open(MANIFEST, "w", encoding="utf-8", newline="\n") as out:
        json.dump({"version": version(), "sources": fingerprint(), "files": files}, out, indent=2)
        out.write("\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--check", action="store_true")
    if parser.parse_args().check:
        sys.exit(check())
    build()
