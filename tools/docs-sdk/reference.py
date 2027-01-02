"""Writes the reference pages of the libraries in docs/sdk/ from their source in sdk/, and copies the wiring pictures of
examples/ into docs/images/sdk/.

    python3 tools/docs-sdk/reference.py            # writes docs/sdk/*-reference.md
    python3 tools/docs-sdk/reference.py --check    # only says whether they are up to date

Signatures, defaults and limits come from the source, and so do the descriptions where it has them. What the source does
not describe stands in words.py. A public function without a description is an error, and so is a description whose
function is gone, so the pages cannot fall behind unnoticed. It needs nothing but Python 3.10 or newer.
"""

import argparse
import ast
import pathlib
import re
import sys

sys.dont_write_bytecode = True  # words.py is read from this folder
import words

ROOT = pathlib.Path(__file__).resolve().parents[2]
SOURCE = "https://github.com/Galaxia5987/galaxia-fms/blob/main/"
WIDTH = 88  # a longer signature is written one argument per line, for a phone


class Problem(Exception):
    pass


class Words:
    """The descriptions of one library that its source does not have, and which of them were used."""

    def __init__(self, library):
        self.library = library
        self.texts = words.WORDS[library]
        self.used = set()

    def get(self, key, from_source=""):
        if key in self.texts:
            self.used.add(key)
            return self.texts[key]
        if from_source:
            return from_source
        raise Problem(f"{self.library}: {key} has no description, in the source or in words.py")

    def finish(self):
        left = set(self.texts) - self.used
        if left:
            raise Problem(f"{self.library}: words.py describes what is not in the source: {', '.join(sorted(left))}")


class Page:
    def __init__(self, title, description, source, intro):
        self.lines = [
            "---", f"title: {title}", f"description: {description}", "---", "", f"# {title}", "",
            intro, "",
            "This page is made from the source by "
            f"[tools/docs-sdk]({SOURCE}tools/docs-sdk/reference.py), from "
            + ", ".join(f"[{path.rsplit('/', 1)[1]}]({SOURCE}{path})" for path in source)
            + ". Do not change it by hand.",
            "",
        ]

    def section(self, title, text=""):
        self.lines += [f"## {title}", ""]
        if text:
            self.lines += [text, ""]

    def entry(self, name, signatures, text, language):
        self.lines += [f"### `{name}`", "", f"```{language}", *signatures, "```", "", text, ""]

    def table(self, head, rows):
        self.lines += ["| " + " | ".join(head) + " |", "|" + "---|" * len(head)]
        self.lines += ["| " + " | ".join(cell.replace("|", "\\|") for cell in row) + " |" for row in rows]
        self.lines.append("")

    def text(self):
        return "\n".join(self.lines).rstrip("\n") + "\n"


def fold(head, arguments, tail):
    """A signature on one line, or with each argument on a line of its own."""
    line = head + "(" + ", ".join(arguments) + ")" + tail
    if len(line) <= WIDTH:
        return line
    return head + "(\n    " + ",\n    ".join(arguments) + ")" + tail


def paragraph(text):
    return re.sub(r"\s+", " ", text).strip()


# Python and MicroPython


def python_arguments(function, keep_self=False):
    arguments = function.args
    plain = arguments.posonlyargs + arguments.args
    defaults = [None] * (len(plain) - len(arguments.defaults)) + arguments.defaults
    out = []
    for argument, default in zip(plain, defaults):
        if argument.arg == "self" and not keep_self:
            continue
        text = ast.unparse(argument)
        if default is not None:
            text += (" = " if argument.annotation else "=") + ast.unparse(default).replace("'", '"')
        out.append(text)
    # What comes after "*" in the device's constructor is there for the tests.
    return out


def python_doc(node):
    text = paragraph(ast.get_docstring(node) or "")
    text = text.replace("(see docs/devices.md)", "([all of them](../devices.md#field-electronics))")
    # Code in the docstrings is not always marked: a command in braces, or a name with brackets such as loop().
    return re.sub(r"(?<![`\w.])(\{\"[^}]*\}|[a-z_]+\([^()]*\))(?!`)", r"`\1`", text)


def is_property(function):
    return any(isinstance(d, ast.Name) and d.id == "property" for d in function.decorator_list)


def methods(tree, classes, name):
    """The public methods of a class by name, with those it inherits from a class of the same file."""
    found = {}
    node = classes[name]
    for base in node.bases:
        if isinstance(base, ast.Name) and base.id in classes:
            found.update(methods(tree, classes, base.id))
    for item in node.body:
        if isinstance(item, (ast.FunctionDef, ast.AsyncFunctionDef)):
            found[item.name] = item
    return found


def python_functions(page, texts, prefix, owner, functions, internal=words.INTERNAL):
    for name, function in functions.items():
        if name.startswith("_") or name in internal:
            continue
        key = prefix + name
        text = texts.get(key, python_doc(function))
        if is_property(function):
            signature = f"{owner}{name}"
        else:
            result = f" -> {ast.unparse(function.returns)}" if function.returns else ""
            wait = "await " if isinstance(function, ast.AsyncFunctionDef) else ""
            signature = fold(f"{wait}{owner}{name}", python_arguments(function), result.replace("'", ""))
        page.entry(prefix + name, [signature], text, "python")


def attributes(page, texts, prefix, names, source):
    rows = []
    for name in names:
        if not re.search(r"(self\.|^ +def )" + name + r"\b", source, re.M):
            raise Problem(f"{texts.library}: there is no {prefix}{name} in the source")
        rows.append((f"`{name}`", texts.get(prefix + name)))
    page.table(("Value", "What"), rows)


def device_library(library, page, source, channel_source):
    texts = Words(library)
    tree = ast.parse(source)
    channel_tree = ast.parse(channel_source)
    classes = {node.name: node for node in tree.body if isinstance(node, ast.ClassDef)}
    channels = {node.name: node for node in channel_tree.body if isinstance(node, ast.ClassDef)}
    device = methods(tree, classes, "Device")

    page.section("The device")
    page.entry("Device", [fold("galaxia.Device", python_arguments(device.pop("__init__")), "")],
               texts.get("Device"), "python")
    page.lines += ["Values that the program may set, before it connects:", ""]
    attributes(page, texts, "", ("kind", "place", "ota", "on_reboot"), source)

    groups = words.GROUPS
    placed = [name for _, _, names in groups for name in names]
    for name in device:
        if not name.startswith("_") and name not in placed and name not in words.INTERNAL:
            raise Problem(f"{library}: {name} is in no group of words.py")
    for title, text, names in groups:
        page.section(title, text)
        python_functions(page, texts, "", "dev.", {name: device[name] for name in names if name in device})
        values = [name for name in names if name not in device and name in texts.texts]
        if values:
            attributes(page, texts, "", values, source)

    page.section("What a channel can do",
                 "The functions above give back a channel. Keep it in a variable and use these.")
    for name, label in words.CHANNELS:
        functions = {key: value for key, value in methods(channel_tree, channels, name).items()
                     if not key.startswith("_")}
        python_functions(page, texts, label + ".", label + ".", functions, words.CHANNEL_INTERNAL)
    page.section("Values of a channel")
    attributes(page, texts, "channel.", words.CHANNEL_VALUES, channel_source)

    page.section("The state of the field", "`dev.field_state` and the callback of `on_field_state` give this.")
    attributes(page, texts, "field_state.", words.FIELD_STATE, source)
    return texts, tree, channel_tree


def python_page():
    base = "sdk/python/src/galaxia/"
    read = {name: (ROOT / base / f"{name}.py").read_text("utf-8") for name in ("device", "channels", "gpio", "led")}
    page = Page("Python library reference",
                "Every function of the Python library for field devices, with its arguments and defaults.",
                [base + "device.py", base + "channels.py", base + "gpio.py"],
                "All that the Python package `galaxia` has. To start, read [Python](python.md) first.")
    texts, tree, _ = device_library("python", page, read["device"], read["channels"])
    refused = next(node for node in tree.body if isinstance(node, ast.ClassDef) and node.name == "Refused")
    page.section("Errors")
    page.entry("Refused", ["galaxia.Refused"], texts.get("Refused", python_doc(refused)), "python")
    page.section("The pins of a Raspberry Pi",
                 "These are in `galaxia.gpio` and need gpiozero. Pins are BCM numbers. Each gives back the channel.")
    gpio = {node.name: node for node in ast.parse(read["gpio"]).body if isinstance(node, ast.FunctionDef)}
    python_functions(page, texts, "gpio.", "gpio.", gpio)
    page.section("Drawing a light strip yourself")
    led = {node.name: node for node in ast.parse(read["led"]).body if isinstance(node, ast.FunctionDef)}
    python_functions(page, texts, "galaxia.", "galaxia.", {"render": led["render"]})
    texts.finish()
    return page.text()


def micropython_page():
    path = "sdk/micropython/galaxia.py"
    source = (ROOT / path).read_text("utf-8")
    page = Page("Pico W library reference",
                "Every function of the MicroPython library for field devices, with its arguments and defaults.",
                [path],
                "All that the MicroPython module `galaxia` has. To start, read [Pico W](micropython.md) first.")
    texts, tree, _ = device_library("micropython", page, source, source)
    page.section("Drawing a light strip yourself")
    functions = {node.name: node for node in tree.body if isinstance(node, ast.FunctionDef)}
    python_functions(page, texts, "galaxia.", "galaxia.", {"render": functions["render"]})
    texts.finish()
    return page.text()


# Arduino


def split_arguments(text):
    """The arguments of a C++ declaration, split at the commas outside of brackets."""
    out, depth, start = [], 0, 0
    for i, char in enumerate(text):
        depth += (char in "(<{") - (char in ")>}")
        if char == "," and depth == 0:
            out.append(text[start:i].strip())
            start = i + 1
    last = text[start:].strip()
    return out + [last] if last else out


DECLARATION = re.compile(r"^(?:explicit )?(?:(?P<type>[\w:<>]+(?: [\w:]+)*[ &*]+))?(?P<name>\w+)\((?P<rest>.*)$")


def public_functions(source, name):
    """The public functions of a C++ class: a list of (name, declaration) in the order of the source."""
    body = re.search(r"^(?:class|struct) " + name + r"\b[^;{]*\{\n(.*?)^\};", source, re.M | re.S)
    if not body:
        raise Problem(f"arduino: there is no class {name}")
    text = re.split(r"^ private:", body.group(1), flags=re.M)[0]
    text = re.split(r"^  // Used by the channels\.", text, flags=re.M)[0]
    text = re.sub(r"//.*", "", text)
    found, depth, statement = [], 0, ""
    for line in text.split("\n"):
        if depth == 0:
            statement += " " + line.strip()
        depth += line.count("{") - line.count("}")
        if depth == 0 and (line.rstrip().endswith((";", "}", "{}"))):
            statement = re.sub(r"^\s*public:\s*", "", statement.strip())
            head = re.sub(r"\)\s*(const)?\s*(:\s*c_.*)?[;{].*$", ")", statement)
            match = DECLARATION.match(head)
            if match and "= delete" not in statement:
                arguments = split_arguments(match.group("rest")[:-1])
                result = (match.group("type") or "").strip()
                found.append((match.group("name"), result, arguments))
            statement = ""
    return found


def arduino_page():
    path = "sdk/arduino/src/Galaxia.h"
    source = (ROOT / path).read_text("utf-8")
    texts = Words("arduino")
    page = Page("ESP32 library reference",
                "Every function of the Arduino library for field devices, with its arguments and defaults.",
                [path],
                "All that the Arduino library `Galaxia` has. To start, read [ESP32](arduino.md) first.")

    def functions(owner, prefix, wanted=None):
        groups = {}
        for name, result, arguments in public_functions(source, owner):
            if name == owner and owner != "GalaxiaDevice":
                continue  # A handle is made by the device, never by the sketch.
            groups.setdefault(name, []).append((result, arguments))
        if wanted is not None:
            missing = [name for name in wanted if name not in groups]
            if missing:
                raise Problem(f"arduino: there is no {', '.join(missing)} in {owner}")
            groups = {name: groups[name] for name in wanted}
        for name, overloads in groups.items():
            signatures = [fold((result + " " if result else "") + name, arguments, "") + ";" for result, arguments in overloads]
            page.entry(prefix + name, signatures, texts.get(prefix + name), "cpp")

    placed = [name for _, _, names in words.ARDUINO_GROUPS for name in names]
    for name, _, _ in public_functions(source, "GalaxiaDevice"):
        if name not in placed:
            raise Problem(f"arduino: GalaxiaDevice::{name} is in no group of words.py")
    for title, text, names in words.ARDUINO_GROUPS:
        page.section(title, text)
        functions("GalaxiaDevice", "", names)

    page.section("What a channel can do",
                 "The functions above give back a channel. Keep it in a variable and use these. `Sound` has none.")
    for name in re.findall(r"^class (\w+) \{\n public:\n  \1\(galaxia::detail::", source, re.M):
        functions(name, name + ".")

    page.section("The state of the field", "`dev.field()` and the callback of `onFieldState` give this.")
    state = re.search(r"^struct FieldState \{\n(.*?)^\};", source, re.M | re.S).group(1)
    rows = []
    for kind, name in re.findall(r"^  (bool|char|float|int64_t) (\w+)(?:\[\d+\])? = ", state, re.M):
        kind = "text" if kind == "char" else f"`{kind}`"
        rows.append((f"`{name}`", kind, texts.get("FieldState." + name)))
    page.table(("Value", "Type", "What"), rows)
    functions("FieldState", "FieldState.")

    page.section("Limits",
                 "Change one with `build_flags = -DNAME=value` in `platformio.ini`.")
    header = source + (ROOT / "sdk/arduino/src/GalaxiaLed.h").read_text("utf-8")
    limits = re.findall(r"^#ifndef (GALAXIA_\w+)\n#define \1 (\d+)", header, re.M)
    page.table(("Name", "Default", "What"), [(f"`{n}`", v, texts.get(n)) for n, v in limits])
    texts.finish()
    return page.text()


# Robot code


def java_doc(text):
    text = re.sub(r"^\s*\* ?", "", text, flags=re.M)
    text = re.sub(r"\{@code ([^}]*)\}", r"`\1`", text)
    text = re.sub(r"\{@link #?([^}]*)\}", r"`\1`", text)
    return paragraph(text)


JAVA_METHOD = re.compile(
    r"(?:/\*\*(?P<doc>(?:(?!\*/).)*)\*/\s*)?^ +public (?P<static>static )?(?:synchronized )?(?P<type>\w+) (?P<name>\w+)"
    r"\((?P<arguments>[^)]*)\) \{", re.M | re.S)


def robot_page():
    java_path, python_path = "sdk/robot/java/galaxia/Field.java", "sdk/robot/python/galaxia_field.py"
    java = (ROOT / java_path).read_text("utf-8")
    python = ast.parse((ROOT / python_path).read_text("utf-8"))
    texts = Words("robot")
    page = Page("Robot code library reference",
                "Every function of the field library for robot code, in Java, Kotlin and Python.",
                [java_path, python_path],
                "All that the library for robot code has. To start, read [Robot code](robot-code.md) first.")

    # Each function of Java beside the one of Python: {class: {name: [(signature, doc)]}}
    methods_java, here = {"Field": {}}, "Field"
    marks = [(m.start(), m.group(1)) for m in re.finditer(r"^  public static final class (\w+) \{", java, re.M)]
    for match in JAVA_METHOD.finditer(java):
        here = "Field"
        for start, name in marks:
            if match.start("name") > start:
                here = name
        # A private helper after the last class belongs to Field and is not public, so the last class is right here.
        owner = "Field." if match.group("static") else ""
        arguments = [a.strip() for a in match.group("arguments").split(",") if a.strip()]
        signature = fold(f"{match.group('type')} {owner}{match.group('name')}", arguments, "")
        group = methods_java.setdefault(here, {}).setdefault(match.group("name"), [])
        group.append((signature, java_doc(match.group("doc") or "")))

    methods_python = {"Field": {}}
    for node in python.body:
        if isinstance(node, ast.FunctionDef) and not node.name.startswith("_"):
            methods_python["Field"][node.name] = node
        elif isinstance(node, ast.ClassDef):
            methods_python[node.name] = {item.name: item for item in node.body
                                         if isinstance(item, ast.FunctionDef) and not item.name.startswith("_")}

    def snake(name):
        return re.sub(r"(?<=[a-z])([A-Z])", lambda m: "_" + m.group(1).lower(), name)

    for owner, title in words.ROBOT_CLASSES:
        page.section(title, words.ROBOT_INTRO.get(owner, ""))
        others = dict(methods_python[owner])
        for name, overloads in methods_java[owner].items():
            twin = others.pop(snake(name), None)
            if twin is None:
                raise Problem(f"robot: {owner}.{name} is not in the Python library")
            key = owner + "." + name
            text = texts.get(key, " ".join(dict.fromkeys(doc for _, doc in overloads if doc)) or python_doc(twin))
            page.entry(key, [signature for signature, _ in overloads], text, "java")
            result = f" -> {ast.unparse(twin.returns)}" if twin.returns else ""
            call = "field." if owner == "Field" else ""
            page.lines[-2:] = ["In Python:", "", "```python",
                               fold(call + twin.name, python_arguments(twin), result.replace("'", "")), "```", "",
                               text, ""]
        if others:
            raise Problem(f"robot: {owner} has more in Python: {', '.join(others)}")
    texts.finish()
    return page.text()


PAGES = {
    "arduino-reference.md": arduino_page,
    "micropython-reference.md": micropython_page,
    "python-reference.md": python_page,
    "robot-code-reference.md": robot_page,
}


# The wiring pictures of the examples, for the page that shows them all. The site cannot reach outside docs/.


def pictures():
    for path in sorted((ROOT / "examples").glob("*/wiring.svg")):
        yield ROOT / "docs/images/sdk" / f"wiring-{path.parent.name}.svg", path.read_text("utf-8")


def main():
    parser = argparse.ArgumentParser(description="Writes the reference pages of the libraries from their source.")
    parser.add_argument("--check", action="store_true", help="write nothing, and fail if a page is out of date")
    arguments = parser.parse_args()
    try:
        files = [(ROOT / "docs/sdk" / name, make()) for name, make in PAGES.items()] + list(pictures())
    except Problem as problem:
        sys.exit(str(problem))
    old = []
    for path, text in files:
        if not path.exists() or path.read_text("utf-8") != text:
            old.append(path.name)
            if not arguments.check:
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(text, "utf-8", newline="\n")
    if arguments.check and old:
        sys.exit("Out of date: " + ", ".join(old) + ". Run python3 tools/docs-sdk/reference.py")
    print("Up to date." if arguments.check or not old else "Written: " + ", ".join(old))


if __name__ == "__main__":
    main()
