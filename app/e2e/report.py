"""python3 report.py <folder of results> <file.md> [sheet.jpg] [--page file.html] [--devices '["iPhone 17"]'] [--why text]:
one report from every phone: what went wrong, with its picture and what was done before it, and one sheet of all pictures."""

import argparse
import base64
import html
import io
import json
import sys
from collections import Counter
from pathlib import Path

WHO = {"app": "The app", "tool": "The simulator or its tools, so this was NOT TESTED", "test": "The test itself"}


def collect(folder):
    """What each phone wrote, by the name of its device."""
    results = {}
    for path in sorted(Path(folder).rglob("result.json")):
        result = json.loads(path.read_text())
        for shot in result["shots"]:
            shot["path"] = path.parent / shot["file"]
        result["folder"] = path.parent
        results[result["device"]] = result
    return results


def missing(results, devices):
    """What should have run and did not. Nothing of that is ever counted as passed."""
    lines = [f"{device}: no result came from its Mac." for device in devices if device not in results]
    for device, result in results.items():
        ran = Counter((part["name"], part["look"]) for part in result["parts"])
        planned = Counter((part["name"], part["look"]) for part in result["planned"])
        if left := planned - ran:
            lines.append(f"{device}: did not get to {', '.join(f'{name} ({look})' for name, look in left)}.")
        if not planned:
            lines.append(f"{device}: ran nothing.")
    return lines


def broken(results):
    return [(result, each) for result in results.values() for each in result["findings"] if each["severity"] == "broken"]


def verdict(results, devices):
    if broken(results) or missing(results, devices) or not results:
        return "RED"
    return "GREEN"


def title(results, devices):
    """Says how much it is that is green: a few parts on one phone are not the app."""
    names = {part["name"] for result in results.values() for part in result["planned"]}
    return f"{verdict(results, devices)}, {len(names)} parts of the test on {len(results)} of the 4 devices"


def summary(results, devices, why=""):
    lines = [f"# iPhone app on simulators: {title(results, devices)}", ""]
    if why:
        lines += [f"What ran: {why}", ""]
    lines += ["| Phone | Light | Dark | Tool tried again |", "|---|---|---|---|"]
    for device, result in results.items():
        cells = []
        for look in ("light", "dark"):
            parts = [part for part in result["parts"] if part["look"] == look]
            planned = sum(part["look"] == look for part in result["planned"])
            passed = sum(part["ended"] == "passed" for part in parts)
            minutes = sum(part["seconds"] for part in parts) / 60
            cells.append(f"{passed} of {planned} passed, {minutes:.0f} min" if planned else "not asked for")
        lines.append(f"| {device} | {' | '.join(cells)} | {len(result['retries'])} |")
    lines.append("")
    if left := missing(results, devices):
        lines += ["## Did not run", "", *(f"- {line}" for line in left), ""]
    return lines


def report(results, devices=(), why=""):
    lines = summary(results, devices, why)
    if faults := broken(results):
        lines += [f"## Broken ({len(faults)})", ""]
        for result, each in faults:
            lines += [f"### {each['screen']}, {each['device']}, {each['look']}", "", f"{WHO[each['kind']]}: {each['what']}",
                      "", f"Part `{each['part']}`, picture `{each['picture'] or 'none'}`. Before it:", "",
                      *(f"- {step}" for step in each["steps"]), ""]
    for severity, title in (("poor", "Could be better"), ("note", "Notes")):
        grouped = {}
        for result in results.values():
            for each in result["findings"]:
                if each["severity"] == severity:
                    grouped.setdefault((each["screen"], each["what"]), []).append(f"{each['device']} {each['look']}")
        if grouped:
            lines += [f"## {title} ({len(grouped)})", ""]
            lines += [f"- **{screen}**: {what} _({', '.join(where)})_" for (screen, what), where in grouped.items()]
            lines.append("")
    retries = [(device, each) for device, result in results.items() for each in result["retries"]]
    if retries:
        lines += [f"## Where the tool needed another try ({len(retries)})", "", "Taken for failures of the tool, as the "
                  "next try worked. The same one on every phone, or in every run, is not chance: look for its cause, "
                  "which can be the app.", ""]
        lines += [f"- {device}, {each['look']}, `{each['part'] or 'before the test'}`: {each['what']}"
                  for device, each in retries]
        lines.append("")
    return "\n".join(lines) + "\n"


def page(results, devices=(), why=""):
    """The same for a browser, with the picture beside each fault. One file, which needs nothing else."""
    from PIL import Image

    def words(text):
        return html.escape(str(text))

    body = [f"<h1>iPhone app on simulators: {title(results, devices)}</h1>", f"<p>{words(why)}</p>"]
    body += [f"<p>{words(line)}</p>" for line in missing(results, devices)]
    for result, each in broken(results):
        picture = ""
        if each["picture"] and (path := result["folder"] / each["picture"]).exists():
            with Image.open(path) as image:
                small = image.convert("RGB")
                small.thumbnail((900, 900))
                kept = io.BytesIO()
                small.save(kept, "JPEG", quality=80)
            picture = f'<img alt="" src="data:image/jpeg;base64,{base64.b64encode(kept.getvalue()).decode()}">'
        steps = "".join(f"<li>{words(step)}</li>" for step in each["steps"])
        body.append(f"<section>{picture}<div><h2>{words(each['screen'])}</h2><p>{words(each['device'])}, "
                    f"{words(each['look'])}, part <code>{words(each['part'])}</code></p><p><b>{words(WHO[each['kind']])}:</b> "
                    f"{words(each['what'])}</p><p>Before it:</p><ol>{steps}</ol></div></section>")
    if not broken(results):
        body.append("<p>Nothing is broken in what ran. The other notes are in report.md.</p>")
    return ("<!DOCTYPE html><html lang=en><meta charset=utf-8><meta name=viewport content='width=device-width'>"
            "<title>iPhone app on simulators</title><style>body{font:16px/1.5 system-ui;margin:24px;max-width:1100px;"
            "color:#1a2530;background:#fff}section{display:flex;gap:24px;border-top:1px solid #aab;padding:20px 0;"
            "flex-wrap:wrap}section div{flex:1 1 400px}img{max-height:600px;border:1px solid #aab}</style>"
            + "\n".join(body) + "</html>\n")


def sheet(shots, path, height=700, widest=16000):
    """Rows for each phone and look, a column for each picture. A JPEG side ends at 65500 points, so long rows go on below."""
    from PIL import Image, ImageDraw, ImageFont

    rows = {}
    for shot in shots:
        rows.setdefault((shot["device"], shot["look"]), []).append(shot)
    font = ImageFont.load_default(18)
    pictures = []
    for (device, look), row in rows.items():
        cells, width = [], 16
        pictures.append((f"{device}, {look}", cells))
        for shot in row:
            with Image.open(shot["path"]) as image:
                small = image.convert("RGB").resize((round(image.width * height / image.height), height))
            if cells and width + small.width + 16 > widest:
                cells, width = [], 16
                pictures.append((f"{device}, {look}, continued", cells))
            cells.append((small, shot))
            width += small.width + 16
    width = max(sum(image.width + 16 for image, _ in cells) for _, cells in pictures) + 16
    page = Image.new("RGB", (width, len(pictures) * (height + 64)), "#777")
    draw = ImageDraw.Draw(page)
    for index, (title, cells) in enumerate(pictures):
        x, y = 16, index * (height + 64)
        draw.text((x, y + 6), title, "white", font)
        for image, shot in cells:
            draw.text((x, y + 30), shot["screen"][:34], "white", font)
            page.paste(image, (x, y + 56))
            x += image.width + 16
    page.save(path, quality=85)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder")
    parser.add_argument("report")
    parser.add_argument("sheet", nargs="?")
    parser.add_argument("--page")
    parser.add_argument("--devices", type=json.loads, default=[], help="The phones that should have run, as JSON")
    parser.add_argument("--why", default="", help="Which parts ran, and why these")
    arguments = parser.parse_args()
    results = collect(arguments.folder)
    Path(arguments.report).write_text(report(results, arguments.devices, arguments.why))
    if arguments.page:
        Path(arguments.page).write_text(page(results, arguments.devices, arguments.why))
    shots = [shot for result in results.values() for shot in result["shots"]]
    if arguments.sheet and shots:
        sheet(shots, arguments.sheet)


if __name__ == "__main__":
    sys.exit(main())
