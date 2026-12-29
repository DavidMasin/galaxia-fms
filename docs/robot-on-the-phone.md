# The robot on the phone

In the iPhone app, **Programming** (a tab, or under **More**). Nothing here enables or stops a robot. While the driver
stations are in control, which is most evenings, only the robot's own Driver Station stops it.

| Screen | What it is for | Needs |
|---|---|---|
| Side screen | The phone beside the laptop: enabled or not, battery with its last minute, and up to 6 values in big digits. **Mark this moment** is one press. The phone stays awake | Galaxia 1.3.0 |
| Compare with another (in a recording) | Two recordings over each other, from the start, autonomous or teleop, and what was different: code, battery, result | Galaxia 1.3.0 |
| Check the robot | What to look at before driving, and what to do about it | a Galaxia with `GET /api/v1/robot/check` |
| Code on the robot | What runs now, what ran before, and a note at each | `GET /api/v1/robot/code` |
| Batteries | Which one is in: press it, or scan its label. Then say yes | `GET /api/v1/batteries` |
| Measurements (in Devices without a match) | Results in groups by the code, and whether the newest is better; a stopwatch has them on its own card | `measurements` in `GET /api/v1/bench` |

- A row is there only when the field's Galaxia has it.
- Whatever the robot or a sensor said more than two seconds ago is **Not known**, and no robot state is green.
- **Choose what is shown** is kept on this phone. It starts with the values pinned on the FMS's Robot page and does not
  change that page. The field's sensors can be chosen too.
- The label of a battery holds an address. The app never opens it: only the name of a battery that the field knows counts.
- "Let in then" beside a code are the computers that could have put it on the robot. Nobody can tell which one did.
