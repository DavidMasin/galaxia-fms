"""python3 report.py <folder of results> <file.md> [sheet.jpg]: one report and one sheet of pictures from every phone."""

import json
import sys
from pathlib import Path


def collect(folder):
    findings, shots = [], []
    for result in sorted(Path(folder).rglob("result.json")):
        data = json.loads(result.read_text())
        findings += data["findings"]
        shots += [{**shot, "path": result.parent / shot["file"]} for shot in data["shots"]]
    return findings, shots


def report(findings, shots):
    phones = sorted({shot["device"] for shot in shots})
    lines = ["# iPhone app on simulators", "", f"{len(shots)} pictures on {len(phones)} phones: {', '.join(phones)}.", ""]
    for severity, title in (("broken", "Broken"), ("poor", "Could be better"), ("note", "Notes")):
        grouped = {}
        for each in findings:
            if each["severity"] == severity:
                grouped.setdefault((each["screen"], each["what"]), []).append(f"{each['device']} {each['look']}")
        if grouped:
            lines += [f"## {title} ({len(grouped)})", ""]
            lines += [f"- **{screen}**: {what} _({', '.join(where)})_" for (screen, what), where in grouped.items()]
            lines.append("")
    if not findings:
        lines.append("Nothing found.")
    return "\n".join(lines) + "\n"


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


if __name__ == "__main__":
    found, pictures = collect(sys.argv[1])
    Path(sys.argv[2]).write_text(report(found, pictures))
    if len(sys.argv) > 3 and pictures:
        sheet(pictures, sys.argv[3])
