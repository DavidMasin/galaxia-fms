"""python3 pick.py <commit before> [output file]: which parts of the simulator test a change of the app needs.

A part names the screens it visits (SCREENS in the scenario files). It is needed when one of them changed, or anything they
are made of, followed through the imports. What is around every screen (the tabs, the stop bar, the client, the words)
needs all parts, and so does what cannot be followed, such as a package or the native half."""

import importlib
import json
import re
import subprocess
import sys
from pathlib import Path

APP = Path(__file__).resolve().parents[1]
ALWAYS = ["first_run", "stop_match"]  # The way in and the stop, whatever changed.
AROUND = ["_layout.tsx", "(tabs)/_layout.tsx"]  # What every screen is shown in: sign-in, connection, stop bar, tabs.
# Read by people or by other checks, and not in the app.
NOT_IN_THE_APP = re.compile(r"(.+\.test\.tsx?|.+\.md|jest\.config\.js|eslint\.config\.js|eas\.json|modules/[^/]+/test/.+"
                            r"|e2e/(pick|report)(_test)?\.py|e2e/phone_test\.py|e2e/field_test\.py)")
IMPORT = re.compile(r"""(?:\bfrom|\bimport|\brequire\(|\bimport\()\s*['"]([^'"]+)['"]""")
PLACES = {"@/": "src/", "@assets/": "assets/", "@modules/": "modules/"}  # As in tsconfig.json.


def imports(path):
    """The app's own files that this one is made of. Raises LookupError for one that cannot be found."""
    found = set()
    for name in IMPORT.findall((APP / path).read_text()):
        place = next((place for place in PLACES if name.startswith(place)), None)
        if place:
            wanted = APP / PLACES[place] / name.removeprefix(place)
        elif name.startswith("."):
            wanted = (APP / path).parent / name
        else:
            continue  # A package. Their versions are in package.json.
        endings = ("", ".ts", ".tsx", ".js", ".ios.ts", ".ios.tsx", "/index.ts", "/index.tsx")
        files = [Path(f"{wanted}{ending}") for ending in endings]
        file = next((each for each in files if each.is_file()), None)
        if not file:
            raise LookupError(f"{path} imports {name}, which is not there")
        found.add(file.resolve().relative_to(APP).as_posix())
    return found


def made_of(paths):
    """These files and everything they import, however far away."""
    known, waiting = set(), list(paths)
    while waiting:
        path = waiting.pop()
        if path in known:
            continue
        known.add(path)
        if path.endswith((".ts", ".tsx")):
            waiting += imports(path)
    return known


def screen_files(pattern):
    """The files of a name in SCREENS, with the layouts they are shown in."""
    wanted = re.compile("[^/]*".join(re.escape(piece) for piece in pattern.split("*")) + r"\.tsx")
    root = APP / "src/app"
    names = [path.relative_to(root).as_posix() for path in sorted(root.rglob("*.tsx"))]
    files = {name for name in names if wanted.fullmatch(name)}
    for name in list(files):
        layouts = (parent / "_layout.tsx" for parent in Path(name).parents)
        files |= {layout.as_posix() for layout in layouts if layout.as_posix() in names}
    return {f"src/app/{name}" for name in files}


def pick(changed, parts, screens):
    """The parts that this change needs, in their order, and in words why. `changed` holds paths below app/."""
    everything = [part.__name__ for part in parts]
    changed = [path for path in changed if not NOT_IN_THE_APP.fullmatch(path)]
    if not changed:
        return [], "Nothing that is in the app or its test changed."
    needed = set()
    for path in changed:
        if match := re.fullmatch(r"e2e/(\w+_scenarios)\.py", path):
            if (APP / path).is_file():
                needed |= {part.__name__ for part in parts if part.__module__ == match[1]}
        elif not path.startswith("src/"):
            return everything, f"{path} changed, which is under everything."
    source = {path for path in changed if path.startswith("src/")}
    try:
        around = made_of(f"src/app/{name}" for name in AROUND)
        if shared := sorted(source & around):
            return everything, f"{shared[0]} changed, which is around every screen."
        reached = set()
        for part in everything:
            files = made_of(set().union(*map(screen_files, screens.get(part, []))))
            reached |= files
            if part not in screens or files & source:
                needed.add(part)
    except LookupError as problem:
        return everything, f"{problem}."
    unseen = {path for path in source - reached if (APP / path).is_file()}
    why = f"{len(needed)} of {len(everything)} parts visit what changed."
    if unseen:
        why += f" No part visits {', '.join(sorted(unseen))}."
    return [part for part in everything if part in needed or part in ALWAYS], why


def main():
    scenario = importlib.import_module("galaxia_scenario")
    # A file that moved away counts at its old place too.
    changed = subprocess.run(["git", "diff", "--name-only", "--no-renames", "-z", sys.argv[1], "HEAD", "--", ".",
                              "../.github/workflows/iphone.yml"], cwd=APP, check=True, capture_output=True,
                             text=True).stdout.split("\0")
    changed = [path.removeprefix("app/") for path in changed if path]
    parts, why = pick(changed, scenario.SCENARIOS, scenario.SCREENS)
    print(json.dumps({"why": why, "parts": parts}, indent=1))
    if len(sys.argv) > 2:
        # The small app tests the tests, so it is needed when they changed.
        probe = any(re.fullmatch(r"e2e/((phone|field|run|probe_scenario)\.py|probe/.+)", path) for path in changed)
        with open(sys.argv[2], "a") as output:
            output.write(f"parts={' '.join(parts)}\nwhy={why}\nprobe={str(probe).lower()}\n")


if __name__ == "__main__":
    main()
