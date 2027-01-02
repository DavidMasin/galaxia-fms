#!/usr/bin/env python3
"""Writes the API reference of the documentation site from docs/openapi.yaml.

    python3 tools/docs-gen/api.py           write docs/api/reference/
    python3 tools/docs-gen/api.py --check   write nothing, and fail if what is there is older than openapi.yaml

It also fails if docs/api/events.md does not name an event that the FMS publishes. It only reads the program's code.
It needs PyYAML, which the site's own environment has: .docs-venv/bin/python tools/docs-gen/api.py
"""

import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
SPEC = ROOT / "docs/openapi.yaml"
OUT = ROOT / "docs/api/reference"
METHODS = ("get", "post", "put", "patch", "delete")
REPOSITORY = "https://github.com/Galaxia5987/galaxia-fms/blob/main/"

# File, title, one line about it, and the first part of the paths (after /api/v1/) that belong there.
GROUPS = [
    ("server", "The server", "the clock, health, this description as a file, who a request comes from, the field's name and the roles",
     "time health openapi.yaml openapi.json auth field roles setup"),
    ("matches", "Matches, teams and results", "the match on the field, running it, the schedule, rankings, teams, exports and stops",
     "match matches rankings teams alliances exports stop app backup match_logs diagnostics"),
    ("events", "Events and the journal", "what happened on the field, asked for or streamed",
     "events journal"),
    ("games", "Games", "the active game and the game definitions", "game games"),
    ("sign-in", "Sign-in, accounts and invites", "signing an app in, accounts, invites and the record of who did what",
     "auth/ accounts invites audit"),
    ("access", "Who can reach what", "the devices and computers on the field's network, and what each can reach",
     "access computers join"),
    ("devices", "Field devices", "field devices, their jobs, firmware and moving parts",
     "devices device-check device-firmware device-kits device-motion"),
    ("automations", "Automations and the field's outputs", "what the field does by itself, and switching its outputs off",
     "automations field_control"),
    ("practice", "Driver practice", "practice runs, drills and what the field is used for", "practice field-use"),
    ("programming", "The Programming page", "sensors, outputs and stopwatches for the people who write the robot's code", "bench"),
    ("robot", "The robot and its batteries", "the robot's values, recordings, code and batteries", "robot batteries"),
    ("cameras", "Cameras", "the field's cameras", "cameras"),
    ("webhooks", "Webhooks", "adding webhooks and reading their delivery log", "webhooks"),
    ("notices", "Notices", "the list of what somebody at the field should know now", "notices"),
    ("field-app", "Galaxia Field", "a fixed list of routes that the FMS passes on to Galaxia Field", "field-app"),
]

problems = []


def group_of(path):
    """The page a path belongs to. The longest match wins, so "auth/" can lie apart from "auth"."""
    rest = path.removeprefix("/api/v1/")
    best = None
    for name, _, _, prefixes in GROUPS:
        for prefix in prefixes.split():
            if rest == prefix or rest.startswith(prefix if prefix.endswith("/") else prefix + "/"):
                if best is None or len(prefix) > len(best[1]):
                    best = (name, prefix)
    if best is None:
        problems.append(f"{path} belongs to no page: add it to GROUPS in tools/docs-gen/api.py")
        return ""
    return best[0]


def text(value, cell=False):
    """A description as Markdown: signs that Markdown or HTML would take for their own are escaped."""
    value = " ".join(str(value or "").split())
    parts = re.split(r"(`[^`]*`)", value)
    for i in range(0, len(parts), 2):
        part = re.sub(r"([<*_\[\]])", r"\\\1", parts[i])
        part = re.sub(r"docs/([a-z0-9-]+)\.md", r"[\1](../../\1.md)", part)
        parts[i] = part
    value = "".join(parts)
    return value.replace("|", "\\|") if cell else value


def anchor(name):
    return name.lower()


def type_of(schema):
    """What a value is, in a few words, with links to the shapes."""
    if not schema:
        return "anything"
    if "$ref" in schema:
        name = schema["$ref"].rsplit("/", 1)[1]
        return f"[{name}](shapes.md#{anchor(name)})"
    for key in ("oneOf", "anyOf"):
        if key in schema:
            return " or ".join(dict.fromkeys(type_of(each) for each in schema[key]))
    if "allOf" in schema:
        names = [type_of(each) for each in schema["allOf"] if "$ref" in each]
        return " and ".join(names) + (" with more" if len(names) < len(schema["allOf"]) else "")
    if "enum" in schema:
        return "one of " + ", ".join(f"`{each}`" if each != "" else "empty" for each in schema["enum"])
    kind = schema.get("type", "anything")
    kinds = kind if isinstance(kind, list) else [kind]
    words = []
    for kind in kinds:
        if kind == "array":
            words.append("list of " + type_of(schema.get("items")))
        elif kind == "object" and isinstance(schema.get("additionalProperties"), dict) and not schema.get("properties"):
            words.append("object of " + type_of(schema["additionalProperties"]))
        elif kind == "string" and schema.get("format") == "date-time":
            words.append("time")
        else:
            words.append(str(kind))
    return " or ".join(words)


def notes_of(schema):
    """The description of a value and its limits."""
    words = [text(schema.get("description"), cell=True)] if schema.get("description") else []
    if "minimum" in schema and "maximum" in schema:
        words.append(f"From {schema['minimum']} to {schema['maximum']}")
    elif "minimum" in schema:
        words.append(f"At least {schema['minimum']}")
    elif "maximum" in schema:
        words.append(f"At most {schema['maximum']}")
    if "maxLength" in schema:
        words.append(f"At most {schema['maxLength']} characters")
    if "pattern" in schema:
        words.append("Pattern `" + schema["pattern"].replace("|", "\\|") + "`")
    if "default" in schema:
        default = schema["default"]
        words.append("Default `" + (str(default).lower() if isinstance(default, bool) else str(default)) + "`")
    return ". ".join(word.rstrip(".") for word in words)


def parts_of(schema):
    """The schemas that can hold fields of their own: the value, the items of a list, the parts of a mixture."""
    if not schema or "$ref" in schema:
        return []
    found = []
    for key in ("oneOf", "anyOf", "allOf"):
        for each in schema.get(key, []):
            found += parts_of(each)
    if "properties" in schema:
        found.append(("", schema))
    if isinstance(schema.get("items"), dict):
        found += [("[]" + way, each) for way, each in parts_of(schema["items"])]
    if isinstance(schema.get("additionalProperties"), dict):
        found += [(".*" + way, each) for way, each in parts_of(schema["additionalProperties"])]
    return found


def rows_of(schema, prefix=""):
    rows = []
    for way, part in parts_of(schema):
        start = prefix + way
        for name, field in part["properties"].items():
            path = (start + "." if start else "") + name
            needed = name in part.get("required", [])
            rows.append((path, type_of(field), needed, notes_of(field)))
            rows += rows_of(field, path)
    return rows


def fields(schema, needed_word):
    rows = rows_of(schema)
    if not rows:
        return []
    lines = [f"| Field | Type | {needed_word} | Meaning |", "|---|---|---|---|"]
    lines += [f"| `{path}` | {kind} | {'yes' if needed else ''} | {notes} |" for path, kind, needed, notes in rows]
    return lines + [""]


def value(schema, needed_word):
    """A whole value: its type in a line if it is not a plain object, then its fields."""
    lines = []
    if "properties" not in (schema or {}):
        lines += [f"It is {type_of(schema)}.", ""]
    return lines + fields(schema, needed_word)


def content(body, needed_word):
    lines = []
    for kind, media in (body.get("content") or {}).items():
        if kind != "application/json":
            lines += [f"As `{kind}`.", ""]
            if not rows_of(media.get("schema")):
                continue
        lines += value(media.get("schema"), needed_word)
    return lines


def resolve(spec, item):
    while "$ref" in item:
        target = spec
        for step in item["$ref"].removeprefix("#/").split("/"):
            target = target[step]
        item = target
    return item


def operation(spec, method, path, shared, op):
    lines = [f"## {text(op['summary'])}", "", "```http", f"{method.upper()} {path}", "```", ""]
    if op.get("description"):
        lines += [text(op["description"]), ""]
    if "security" in op:
        if op["security"] == [{}]:
            lines += ["Needs no login.", ""]
        elif any("deviceToken" in each for each in op["security"]):
            lines += ["Needs the device's own token, sent as `Authorization: Bearer <token>`.", ""]
    parameters = [resolve(spec, each) for each in shared + op.get("parameters", [])]
    if parameters:
        lines += ["| Parameter | Where | Type | Needed | Meaning |", "|---|---|---|---|---|"]
        for each in parameters:
            schema = each.get("schema", {})
            notes = notes_of({**schema, "description": each.get("description") or schema.get("description")})
            where = {"path": "address", "query": "query", "header": "header"}[each["in"]]
            lines.append(f"| `{each['name']}` | {where} | {type_of(schema)} | {'yes' if each.get('required') else ''} "
                         f"| {notes} |")
        lines.append("")
    if "requestBody" in op:
        body = resolve(spec, op["requestBody"])
        lines += ["**Send**" + ("" if body.get("required") else " (may be left out)"), ""] + content(body, "Needed")
    errors, otherwise = [], ""
    for code, answer in op["responses"].items():
        if answer.get("$ref") == "#/components/responses/Error":
            errors.append(f"`{code}`")
            continue
        answer = resolve(spec, answer)
        if code == "default":
            otherwise = text(answer.get("description"))
            continue
        lines += [f"**Answer `{code}`**: {text(answer.get('description'))}", ""] + content(answer, "Always there")
    if otherwise:
        lines += [f"**Any other answer**: {otherwise}", ""]
    if errors:
        lines += [f"[Errors](../index.md#errors): {', '.join(errors)}", ""]
    return lines


def page(title, description, body):
    if len(description) > 160:
        problems.append(f"the description of {title} is longer than 160 characters")
    head = ["---", f'title: "{title}"', f'description: "{description}"', "---", "",
            "<!-- Written by tools/docs-gen/api.py from docs/openapi.yaml. Change that file, not this one. -->", "",
            f"# {title}", ""]
    return "\n".join(head + body).rstrip() + "\n"


def build(spec):
    by_group = {name: [] for name, *_ in GROUPS}
    counts = dict.fromkeys(by_group, 0)
    listing = {name: [] for name in by_group}
    for path, item in spec["paths"].items():
        group = group_of(path)
        if not group:
            continue
        for method in METHODS:
            if method in item:
                op = item[method]
                by_group[group] += operation(spec, method, path, item.get("parameters", []), op)
                counts[group] += 1
                listing[group].append((method, path, op["summary"]))
    files = {}
    total = sum(counts.values())
    index = [f"Every route of the version 1 API: {total} of them. The pages are written from",
             f"[openapi.yaml]({REPOSITORY}docs/openapi.yaml), which a test of the FMS compares with the routes it really",
             "has. A running FMS gives out the same file at `/api/v1/openapi.yaml` and `/api/v1/openapi.json`, for a",
             "program that makes a client from it.", "",
             "Start with [The API](../index.md) for the address, signing in and errors.", ""]
    for name, title, about, _ in GROUPS:
        index += [f"## {title}", "", f"[{title}]({name}.md): {about}.", "", "| Route | What it does |", "|---|---|"]
        index += [f"| `{method.upper()} {path}` | {text(summary, cell=True)} |" for method, path, summary in listing[name]]
        index.append("")
        intro = [about[0].upper() + about[1:] + ". The address, signing in and errors are on [The API](../index.md).", ""]
        # A guide can have the same name, and a search shows both.
        files[f"{name}.md"] = page("API: " + (title if title.startswith("Galaxia") else title[0].lower() + title[1:]), f"Galaxia FMS API: {about}.", intro + by_group[name])
    files["index.md"] = page("API reference", "Every route of the Galaxia FMS API, with what to send and what comes back.", index)

    shapes = ["Objects that several routes send or take. `[]` in a field's name stands for each item of a list, and `*` for",
              "each name of an object.", ""]
    for name, schema in sorted(spec["components"]["schemas"].items(), key=lambda each: each[0].lower()):
        shapes += [f"## {name}", ""]
        if schema.get("description"):
            shapes += [text(schema["description"]), ""]
        shapes += value(schema, "Always there")
    files["shapes.md"] = page("API: shapes", "The objects that the routes of the Galaxia FMS API send and take, field by field.", shapes)
    return files


# What puts an event on the bus: the bus itself, the devices' manager and the robot's recorder.
PUBLISHES = re.compile(r'(?:[Bb]us\.Publish|\bm\.emit|recorder\.tell)\(\s*"([a-z_]+\.[a-z_]+)"')
NAMED = re.compile(r'(?:eventType, \w+ :?= |eventType :?= |kind :?= )"((?:match|camera)\.[a-z_]+)"')
LISTED = re.compile(r'\{Type: "([a-z_.]+)"')


def published_events():
    found = set(LISTED.findall((ROOT / "webhook/webhook.go").read_text()))
    for folder in ("field", "web", "device", "battery", "bench", "robotdata", "automation"):
        for file in (ROOT / folder).glob("*.go"):
            if not file.name.endswith("_test.go"):
                source = file.read_text()
                found |= set(PUBLISHES.findall(source)) | set(NAMED.findall(source))
    return found


def check_events():
    events = (ROOT / "docs/api/events.md").read_text()
    for name in sorted(published_events()):
        if f"`{name}`" not in events:
            problems.append(f"docs/api/events.md does not name the event {name}")


def main():
    files = build(yaml.safe_load(SPEC.read_text()))
    check_events()
    there = {each.name for each in OUT.glob("*.md")} if OUT.exists() else set()
    if "--check" in sys.argv[1:]:
        for name, body in files.items():
            if name not in there or (OUT / name).read_text() != body:
                problems.append(f"docs/api/reference/{name} is older than docs/openapi.yaml: run tools/docs-gen/api.py")
        problems.extend(f"docs/api/reference/{name} is not written any more: delete it" for name in there - set(files))
    else:
        OUT.mkdir(parents=True, exist_ok=True)
        for name, body in files.items():
            (OUT / name).write_text(body)
        for name in there - set(files):
            (OUT / name).unlink()
    for problem in problems:
        print(problem, file=sys.stderr)
    sys.exit(1 if problems else 0)


main()
