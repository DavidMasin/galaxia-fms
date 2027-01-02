#!/usr/bin/env python3
"""Writes keys.md, the table of every key of a game definition, from gamedef/game.schema.json.

Run it from anywhere after the schema changes:  python3 docs/games/.make-keys.py
With --check it writes nothing and fails if keys.md is out of date.
"""
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
SCHEMA = json.loads((HERE.parent.parent / "gamedef" / "game.schema.json").read_text(encoding="utf-8"))

HEAD = """---
title: Every key of a game definition
description: Every key a Galaxia game.yaml may have, what it takes and which ones are required, made from the schema.
---

# Every key of a game definition

Every key that `game.yaml` may have, for looking one up quickly. What each one means is in the
[reference](../game-definition.md). A key that is not here is refused: `additional properties '...' not allowed`.

- `[ ]` stands for the entries of a list and `<id>` for a name you choose.
- An **id** is lowercase letters, digits and `_`. It starts with a letter and has at most 40 characters.
- An **expression** is a formula, such as `"own.balls.total >= 20"` ([how to write one](../game-definition.md#expressions)).
- A cue needs exactly one of `at`, `remaining` and `elapsed`. A derived value needs `expr` or `points`, not both. A key of
  `ranking.order` needs `expr` or `random`, not both. A trigger's `on` has exactly one entry. An `enum` element needs
  `options`.
"""

FOOT = """
This page is made from
[`gamedef/game.schema.json`](https://github.com/Galaxia5987/galaxia-fms/blob/main/gamedef/game.schema.json) by
`docs/games/.make-keys.py`. `galaxia-fms game schema` prints the same schema, for editors that check YAML while you type.
"""

NAMED = {
    "id": "id",
    "slug": "lowercase letters, digits and `-`, a letter first, at most 40",
    "color": "colour such as `\"#d32f2f\"`",
    "expr": "expression",
    "points": "number, points for each phase, or `{ expr: ... }`",
    "optionPoints": "number, or points for each phase",
}
WORDS = {"integer": "whole number", "number": "number", "string": "text", "boolean": "true or false"}


def takes(node):
    if "$ref" in node:
        return NAMED[node["$ref"].rsplit("/", 1)[1]]
    if "const" in node:
        return f"`{json.dumps(node['const'])}`"
    if "enum" in node:
        return ", ".join(f"`{value}`" for value in node["enum"])
    kind = node["type"]
    if isinstance(kind, list):
        return " or ".join(WORDS[k] for k in kind)
    if kind == "array":
        items = node["items"]
        if items.get("type") == "object":
            return "list" + (f", {node['minItems']} to {node['maxItems']} entries" if "maxItems" in node else "")
        return "list of " + takes(items)
    if kind == "object":
        return "section"
    text = WORDS[kind]
    if node.get("pattern") == "^[A-Z]$":
        return "one capital letter"
    low, high = node.get("minimum"), node.get("maximum")
    if low is not None and high is not None:
        text += f", {low} to {high}"
    elif low is not None:
        text += f", {low} or more"
    elif node.get("exclusiveMinimum") is not None:
        text += f", more than {node['exclusiveMinimum']}"
    return text


def rows(node, prefix):
    """Yields (key, what it takes, required) for everything below a section."""
    required = node.get("required", [])
    for key, child in node.get("properties", {}).items():
        path = f"{prefix}{key}"
        yield path, takes(child), key in required
        yield from below(child, path)


def below(node, path):
    if node.get("type") == "array" and node["items"].get("type") == "object":
        yield from rows(node["items"], f"{path}[ ].")
    elif node.get("type") == "object":
        extra = node.get("additionalProperties")
        if isinstance(extra, dict):
            yield f"{path}.<id>", takes(extra), False
            yield from below(extra, f"{path}.<id>")
        yield from rows(node, f"{path}.")


def table(lines):
    out = ["| Key | Takes | Required |", "|-----|-------|----------|"]
    out += [f"| `{key}` | {what} | {'yes' if needed else ''} |" for key, what, needed in lines]
    return "\n".join(out)


def page():
    top = SCHEMA["required"]
    simple, sections = [], []
    for key, node in SCHEMA["properties"].items():
        if node.get("type") in ("object", "array"):
            sections.append((key, node))
        else:
            simple.append((key, takes(node), key in top))
    parts = [HEAD, "## The top of the file\n", table(simple)]
    for key, node in sections:
        parts.append(f"\n## {key}\n")
        parts.append(("Required.\n\n" if key in top else "") + table(below(node, key)))
    return "\n".join(parts) + "\n" + FOOT


target = HERE / "keys.md"
if "--check" in sys.argv[1:]:
    if target.read_text(encoding="utf-8") != page():
        sys.exit("docs/games/keys.md is out of date: run python3 docs/games/.make-keys.py")
else:
    target.write_text(page(), encoding="utf-8", newline="\n")
