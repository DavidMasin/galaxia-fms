"""Drives an iPhone app through its screens on a simulator, against a simulated field. See README.md."""

import argparse
import importlib
import sys
import time
import traceback
from pathlib import Path

import field
from phone import Phone, Problem, ToolProblem


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app", required=True, help="The .app folder, built for the simulator")
    parser.add_argument("--programs", required=True, help="The folder with galaxia-fms, galaxia-field and pretend-robot")
    parser.add_argument("--scenario", default="probe_scenario", help="The module with BUNDLE and SCENARIOS")
    parser.add_argument("--device", default="iPhone 17")
    parser.add_argument("--ios", help="The version of iOS (the newest one on this Mac)")
    parser.add_argument("--looks", nargs="+", default=["light", "dark"], choices=["light", "dark"])
    parser.add_argument("--parts", nargs="+", help="Only these of the module's SCENARIOS, such as first_run programming")
    parser.add_argument("--short", action="store_true", help="Do what is in the module's ONCE in the first look only")
    parser.add_argument("--output", default="iphone-test-results")
    arguments = parser.parse_args()

    scenario = importlib.import_module(arguments.scenario)
    parts = scenario.SCENARIOS
    if arguments.parts:
        parts = [part for part in parts if part.__name__ in arguments.parts]
        if unknown := set(arguments.parts) - {part.__name__ for part in parts}:
            parser.error(f"there is no {', '.join(sorted(unknown))}")
    once = getattr(scenario, "ONCE", []) if arguments.short else []
    output = Path(arguments.output)
    simulated = field.Field(arguments.programs, output / "field")
    phone = None
    try:
        simulated.start()
        phone = Phone(arguments.device, scenario.BUNDLE, output, arguments.ios)
        phone.planned = [{"name": part.__name__, "look": look} for look in arguments.looks for part in parts
                         if look == arguments.looks[0] or part.__name__ not in once]
        phone.save()  # From here on the report knows what should have run, even if this Mac stops.
        phone.install(arguments.app)
        phone.wait_until_ready()
        warm_up(scenario, phone)
        for look in arguments.looks:
            phone.appearance(look)
            for part in parts:
                if look == arguments.looks[0] or part.__name__ not in once:
                    print(f"{arguments.device}, {look}: {part.__name__.replace('_', ' ')}", flush=True)
                    run_part(part, phone, simulated)
                    (output / "link.log").write_text("\n".join(simulated.fms.history))
                if look == arguments.looks[0] and part is parts[min(3, len(parts) - 1)]:
                    (output / "trust.log").write_text(phone.certificate_service_log())
            (output / f"{look}.done").touch()  # The workflow waits for this.
    finally:
        if phone:
            (output / "app.log").write_text(phone.log(minutes=60))
            print(f"The app closed by itself {len(phone.crashes())} times. Its reports are with the pictures.", flush=True)
            print(f"The simulator or its tools needed another try {len(phone.retries)} times.", flush=True)
            phone.finish()
        simulated.stop()
    return 0 if all(part["ended"] == "passed" for part in phone.parts) else 1


def warm_up(scenario, phone):
    """What the scenario does with a new simulator first. It proves nothing, so it fails nothing either."""
    if hasattr(scenario, "warm_up"):
        try:
            scenario.warm_up(phone)
        except (Problem, ToolProblem) as problem:
            phone.again(f"the simulator was not warm before the test: {problem}")


def run_part(part, phone, simulated):
    """One part of the test. Where the simulator or its tools failed, and only there, it begins once more. What the app
    did wrong, and a mistake in the test, count the first time."""
    phone.part = part.__name__
    name = part.__name__.replace("_", " ")
    before = len(broken(phone))
    start = time.monotonic()
    for attempt in range(2):
        phone.steps.clear()
        try:
            part(phone, simulated)
            if not phone.is_running():
                raise Problem("The app closed by itself.")
        except ToolProblem as problem:
            if attempt == 0:
                phone.again(f"the part began once more, as the tool failed: {problem}")
                simulated.well()
                recover(phone)
                continue
            phone.note("broken", name, str(problem), kind="tool")
        except Problem as problem:
            phone.note("broken", name, str(problem))
        except (Exception, SystemExit) as problem:  # One broken part must not hide the ones after it. The skill exits.
            traceback.print_exc()
            phone.note("broken", name, f"{type(problem).__name__}: {problem}", kind="test")
        break
    simulated.well()
    seconds = time.monotonic() - start
    ended = "broken" if len(broken(phone)) > before else "passed"
    phone.parts.append({"name": part.__name__, "look": phone.look, "seconds": round(seconds), "ended": ended})
    phone.save()
    print(f"  {ended} in {seconds:.0f} s", flush=True)


def broken(phone):
    return [each for each in phone.findings if each.severity == "broken"]


def recover(phone):
    try:
        phone.recover()
    except Exception as problem:  # The second try says what is wrong, in the report.
        print(f"  the simulator did not come back: {problem}", flush=True)


if __name__ == "__main__":
    sys.exit(main())
