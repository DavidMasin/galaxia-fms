"""Writes docs/devices/ready-made-list.md from the catalog of the ready-made devices, and copies their wiring drawings.

Run it after a change in field-devices/kits/, from anywhere:  python3 docs/devices/list_kits.py
With --check it writes nothing and ends with an error if the page or a drawing is out of date.
It needs PyYAML, which the environment of tools/docs-site/build.sh (.docs-venv) has.
"""

import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
KITS = ROOT / "field-devices" / "kits"
PAGE = ROOT / "docs" / "devices" / "ready-made-list.md"
PICTURES = ROOT / "docs" / "images" / "devices" / "kits"
SOURCE = "https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/kits"

# The order of the groups is that of kits.go.
GROUPS = re.search(r"var Groups = \[\]string\{(.*?)\}", (KITS / "kits.go").read_text()).group(1)
GROUPS = re.findall(r'"([^"]+)"', GROUPS)
BOARDS = {"devkit": "ESP32 DevKit (Wi-Fi)", "eth": "WT32-ETH01 (network cable)"}
PLACES = {"station": "a driver station", "alliance": "one alliance's side", "field": "the field as a whole"}

HEAD = """---
title: All ready-made devices
description: Every ready-made field device of Galaxia, with its wiring drawing, what it does and the parts it needs.
---

<!-- Written by docs/devices/list_kits.py from field-devices/kits/. Do not edit: change the catalog and run it again. -->

# All ready-made devices

What you can build without programming, for the person choosing what the field needs. [Ready-made devices](ready-made.md)
says how to load a board and add it to the field; [Build your field's electronics](../electronics/index.md) is about
boards, power and wiring.

> [!NOTE]
> **Nobody has built any of these yet.** The program of the boards ran on a simulated ESP32 and the drawings were made
> by a program. Build **First try** on a breadboard first. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

> [!WARNING]
> Wire with all power off. An ESP32's pins take 3.3 V, never 5 V. The stop buttons here are an extra stop, never the only
> one. Anything that moves needs a cover, and a fuse or plug that you pull before you reach in.

> [!IMPORTANT]
> Some drawings feed a short LED strip from the 5 V pin of an ESP32 DevKit, behind its USB charger, such as the Goal counter.
> Give a strip its own 5 V supply instead, with its ground joined to the board's.

Each drawing is for the board that suits the device best. The link under it has the full parts list with notes, and the
drawing for the other board if there is one.
"""


def bought(kit_id, board):
    """The parts to buy for one board, from the kit's own page: [(count, name)], the same part added up."""
    text = (KITS / "devices" / f"{kit_id}.md").read_text()
    sections = re.split(r"^## ", text, flags=re.M)
    section = next(s for s in sections if s.startswith(BOARDS[board].split(" (")[0]))
    counts = {}
    for count, cell in re.findall(r"^\| (\d+) \| (.*?) \| [^|]* \|$", section, flags=re.M):
        name = cell.split(". ")[0].rstrip(".")
        counts[name] = counts.get(name, 0) + int(count)
    return [(count, name) for name, count in counts.items()]


def entry(kit_id, kit, drawings):
    lines = [f"### {kit['title']}", "", kit["summary"], ""]
    boards = kit["boards"]
    if not kit["parts"]:
        lines += ["No drawing here: `galaxia-device-setup` draws the wiring for the parts you choose.", ""]
    else:
        drawing = f"{kit_id}-{boards[0]}.svg"
        drawings[drawing] = (KITS / "devices" / drawing).read_bytes()
        lines += [f"![Wiring of the {kit['title'].lower()} on the {BOARDS[boards[0]]}](../images/devices/kits/{drawing})", ""]
        has = [p["name"] + (" (optional)" if p.get("optional") else "") for p in kit["parts"]]
        lines += [f"- **It has:** {', '.join(has)}"]
    lines += [f"- **Board:** {' or '.join(BOARDS[b] for b in boards)}"]
    if kit.get("place"):
        lines += [f"- **For:** {PLACES[kit['place']]}"]
    if kit.get("volts"):
        lines += [f"- **Its own supply:** {kit['volts']} V, {kit['amps']} A"]
    if kit["parts"]:
        parts = [(f"{count} × " if count > 1 else "") + name for count, name in bought(kit_id, boards[0])]
        lines += [f"- **Parts:** {'; '.join(parts)}"]
    lines += [f"- **Without the FMS:** {' '.join(kit['without_fms'].split())}", ""]
    lines += ["Look out for:", ""] + [f"- {line}" for line in kit["build"]] + [""]
    if kit["parts"]:
        lines += [f"[Full parts list and every drawing]({SOURCE}/devices/{kit_id}.md)", ""]
    return lines


def main():
    kits = {path.stem: yaml.safe_load(path.read_text()) for path in sorted((KITS / "catalog").glob("*.yaml"))}
    lines, drawings = [HEAD], {}
    for group in GROUPS:
        lines += [f"## {group}", ""]
        for kit_id, kit in kits.items():
            if kit["group"] == group:
                lines += entry(kit_id, kit, drawings)
    wanted = {PICTURES / name: data for name, data in drawings.items()}
    wanted[PAGE] = ("\n".join(lines).rstrip() + "\n").encode()
    stale = [path for path in PICTURES.glob("*.svg") if path not in wanted]
    changed = [path for path, data in wanted.items() if not path.exists() or path.read_bytes() != data]
    if "--check" in sys.argv:
        for path in changed + stale:
            print("out of date:", path.relative_to(ROOT))
        sys.exit(1 if changed or stale else 0)
    PICTURES.mkdir(parents=True, exist_ok=True)
    for path in stale:
        path.unlink()
    for path in changed:
        path.write_bytes(wanted[path])
    print(f"{len(kits)} devices, {len(changed)} files written, {len(stale)} removed")


if __name__ == "__main__":
    main()
