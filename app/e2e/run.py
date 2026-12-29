"""Drives an iPhone app through its screens on a simulator, against a simulated field. See README.md."""

import argparse
import importlib
import sys
import time
import traceback
from pathlib import Path

import field
from phone import Phone, Problem


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--app", required=True, help="The .app folder, built for the simulator")
    parser.add_argument("--programs", required=True, help="The folder with galaxia-fms and galaxia-field")
    parser.add_argument("--scenario", default="probe_scenario", help="The module with BUNDLE and SCENARIOS")
    parser.add_argument("--device", default="iPhone 17")
    parser.add_argument("--ios", help="The version of iOS (the newest one on this Mac)")
    parser.add_argument("--looks", nargs="+", default=["light", "dark"], choices=["light", "dark"])
    parser.add_argument("--parts", nargs="+", help="Only these of the module's SCENARIOS, such as first_run programming")
    parser.add_argument("--output", default="iphone-test-results")
    arguments = parser.parse_args()

    scenario = importlib.import_module(arguments.scenario)
    parts = scenario.SCENARIOS
    if arguments.parts:
        parts = [part for part in parts if part.__name__ in arguments.parts]
        if unknown := set(arguments.parts) - {part.__name__ for part in parts}:
            parser.error(f"there is no {', '.join(sorted(unknown))}")
    output = Path(arguments.output)
    simulated = field.Field(arguments.programs, output / "field")
    phone = None
    failed = False
    try:
        simulated.start()
        phone = Phone(arguments.device, scenario.BUNDLE, output, arguments.ios)
        phone.install(arguments.app)
        phone.wait_until_ready()
        for look in arguments.looks:
            phone.appearance(look)
            for part in parts:
                name = part.__name__.replace("_", " ")
                print(f"{arguments.device}, {look}: {name}", flush=True)
                start = time.monotonic()
                try:
                    part(phone, simulated)
                    if not phone.is_running():
                        raise Problem("The app closed by itself.")
                    print(f"  done in {time.monotonic() - start:.0f} s", flush=True)
                except (Exception, SystemExit) as problem:  # One broken screen must not hide the ones after it. The skill exits.
                    failed = True
                    if not isinstance(problem, Problem):
                        traceback.print_exc()
                    phone.note("broken", name, str(problem))
                    phone.shot(f"{name} went wrong", check=False)
                finally:
                    simulated.well()
                    phone.save()
                    (output / "link.log").write_text("\n".join(simulated.fms.history))
                if look == arguments.looks[0] and part is parts[min(3, len(parts) - 1)]:
                    (output / "trust.log").write_text(phone.certificate_service_log())
            (output / f"{look}.done").touch()  # The workflow waits for this.
    finally:
        if phone:
            (output / "app.log").write_text(phone.log(minutes=60))
            print(f"The app closed by itself {len(phone.crashes())} times. Its reports are with the pictures.", flush=True)
            phone.finish()
        simulated.stop()
    return 1 if failed or any(each.severity == "broken" for each in phone.findings) else 0


if __name__ == "__main__":
    sys.exit(main())
