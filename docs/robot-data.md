# The robot page

**Run > Robot** in Galaxia FMS is for the people who work on the robot's code. It shows what the robot says of itself
now, and it keeps a recording of every time the robot is enabled, so that a change in the code can be compared with how
it was before.

It works in normal mode and in FMS mode. It **only reads**: Galaxia has no way to write to the robot from here, so
nothing on the page can enable or stop it. In normal mode the robot is stopped at its own Driver Station (Enter disables,
the space bar is the emergency stop). In a match the field's stops work as always.

## The first time

1. Open **Run > Robot**. With one team on the team list, that team's robot is read by itself, and otherwise the
   team that Galaxia Field has for normal mode. The page says which it was. For another one press **Settings** and enter the
   team.
2. Turn the robot on. The page says **Disabled, says the robot** when it is connected.
3. In **All values** press **Pin** beside the values you work on. They are drawn as graphs.

If it says **Not connected** in normal mode while the robot is on, the field computer probably has no address on the robot's
network. Galaxia never adds one by itself. Open **It is on, and the field is in normal mode** on the page: it has the command to
add one, `10.TE.AM.250`, and the one to take it off. **Take it off before you change to FMS mode.** There each team's network is
behind the access point, and with that address the field computer would look for the team's driver station in the wrong place.

For a robot that is not at its team's address,
or a simulated one, enter its address in **Settings**, such as `localhost` or `10.0.100.20:5810`. It has
to be on a local network; names and addresses on the internet are refused.

## What the page shows

![The Robot page with four pinned values and the list of recordings](images/robot/robot-page.jpg)

- **Enabled or disabled**, the mode and the battery, as the robot says it, a fraction of a second late. After two seconds
  without a word from the robot the page says **Not known**. Never go near a robot because of this page.
- **Code**: the Git commit and branch that run, and whether they were built with changes that were not committed. The
  program has to publish them under `Metadata` (`GitSHA`, `GitBranch`, `GitDirty` and so on), as AdvantageKit's templates
  do with the file that the gversion plugin makes.
- **Warnings**: WPILib's `Alert`s, and your own limits. A limit is set in **Settings**: a value, above or below a number,
  or on or off. It is for watching only and stops nothing.
- **Pinned values**: graphs of the last 30 seconds. Lists and poses are taken apart: `/Robot/Pose#x`, `/Robot/Pose#degrees`,
  `/Robot/Currents#0`.
- **Who has it**: a note, so that two people do not put code on the robot at once. It stops nobody, and goes after three
  hours.
- **What the program prints**: topics named `Console`, as logging libraries make them.

## Recordings

A recording starts when the robot is enabled and ends three seconds after it is disabled, so autonomous and driving after
each other are one. A touch shorter than a second is not kept. **Keep recording when disabled** goes on until you end it.
**Mark this moment** keeps the moment of the press; what you type comes after.

On the page of a recording:

![Two recordings laid over each other](images/robot/compare-two.jpg)

- Give it a name, a note, and **Worked** or **Did not**. It is saved while you type.
- **Compare with** lays another recording over it, from the start, from autonomous or from driving. **Compare two** in the
  list does the same for two that you tick.
- Drag over a graph to look closer. **Show all of it** goes back.
- **Download for AdvantageScope** gives a `.wpilog` file. **CSV** gives the values of the graphs as a table.
- What is shown is in the page's address, so you can send the address to somebody on the field's network.

What the field's own devices saw and did meanwhile is in the recording too, as `/Field/<device>/<channel>`, and the field's
stopwatches as `/Field/stopwatch/<name>`. A recording also knows the practice runs that went on in it and
who drove; `/robot?run=<id>` lists those of one run.

The recordings are in the folder `robot` beside the field's database. They take at most 5 GB: the oldest **without a star**
go first. Both can be changed in **Settings**. They are not part of the field's [backup](backup.md): download the ones you
want to keep elsewhere.

## Good to know

- Values that a program does not publish cannot be shown. **DogLog** stops publishing while the robot is connected to a field
  unless its options have `withNtPublish(true)`. **AdvantageKit** needs an `NT4Publisher`.
- In a qualification or playoff match the robots are left alone, so nothing is read or recorded. Practice and test matches
  are recorded.
- One robot is read at a time.
- Pinned values are read 50 times a second, the others 10 times. That costs the robot's network
  very little, but count it in if you measure the network.

## Who may do what

| | Needs the permission |
|---|---|
| See the page, write notes, marks, pins and limits | Reach the robot |
| Choose the robot, switch recording off, delete recordings | Put code on the robot |

A team's account sees only its own team's robot and recordings. The activity log says who changed what.

## For programs

`/api/v1/robot` and the routes under it ([openapi.yaml](openapi.yaml)) give everything the page shows. The events
`robot.connected`, `robot.enabled`, `robot.disabled`, `robot.alert`, `robot.limit` and `robot.recording_saved` go to
[webhooks](webhooks.md) and [automations](automation.md). They are what the robot said a moment ago: never take one as proof
that a robot cannot move, and never let one move a part of the field.

## Try it without a robot

    go run ./tools/pretend-robot

Then enter `localhost` as the address in **Settings**. It is a program that is enabled for 20 seconds, disabled for 8, and so
on, with an arm that is tuned a little better each time.
