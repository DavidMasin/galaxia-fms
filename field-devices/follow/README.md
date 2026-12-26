# The robot follows you and goes where you point

A program on the driver station PC watches the [field cameras](../camera/), finds the people and the robot, and drives
the robot over NetworkTables. The robot needs no marker, and nothing leaves the computer.

**It is not a safety device.** It can be wrong, and it sees only what the cameras see. Somebody must hold the
controller, watch the robot and be ready to let go or disable it.

**Not tried yet:** counting pictures from when they were taken (see *Field map* below) was only ever tried with simulated
cameras, never with the real ones or the robot. It also changes the places the robot drives by. Do not install this
version before the follow test with the version from before it is done.

## What it does

The robot moves only **while L1 on the driver's controller is held**, in teleop. Letting go stops it, and pressing
again does not continue the drive: give the command again. Moving a stick takes over.

| Do this | Or say | The robot |
|---------|--------|-----------|
| One hand up for a second, while it stands | "Robot, follow me" | follows you, about 2 m away |
| Point at the floor for a second, once it follows you | "Robot, drive here" while you point | goes there and waits |
| | "Robot, come here" | comes to you once |
| Any raised hand while it drives, one or both (anyone) | "Stop" | stops |
| | "Robot, open elevator" / "close elevator" / "elevator middle" | moves the elevator |

One gesture counts once: lower the arm before the next one. A hand can be missed, so **the button is the real stop.** Pointing goes along the line from your eye to your
fingertip.

It drives at up to 0.8 m/s, slows down for people, and never drives towards anyone nearer than about 0.7 m from the tip
of its arm. That needs `robot_reach` in follow.json, from the robot's middle to the tip of what sticks out: **set it to the
furthest the arm can go.** The robot
stops when it loses the person, the robot, a camera or the connection. It stays inside the area that you mark.

## Set up

1. **Cameras.** They send their live video to this computer ([camera/](../camera/)) and their places are measured:
   `positions.json` from the positions tool, with the floor known. Whenever a camera moves, measure again.
2. **Install.** Copy this folder to the computer, beside `galaxia-cameras` (or put the path of `positions.json` in
   `follow.json`), and run `install.bat` once.
3. **Try without the robot.** Run `start-looking.bat`. The page opens at `http://localhost:8794`. Walk around: a
   skeleton should be drawn on you, and your dot on the map should be where you are.
   *Field map* on that page (`http://localhost:8794/map`) shows everybody live on your own drawing of the field. Give it
   the drawing once: *Copy map as JSON* in the drawing app, then *Change the drawing* here. The cameras tie the two
   together, so at least two of them have to be on the drawing under the same names.
   Pictures come late, by a quarter of a second or so. The camera program says when each was taken, and the map shows
   people where they are by now, at the speed they walk. So a dot runs on for about half a second when somebody stops
   at once. `late` in `http://localhost:8794/status.json` has how late each camera's pictures are, in seconds, without
   what the camera itself needs; a camera that is missing there counts from when its pictures came, as it is with an
   older camera program. Pictures that are more than a second old are not used, and the robot stands while a camera sends
   only such.
4. **Mark the area.** Press *Mark the area* and click its corners in the pictures. What already stood on the floor when
   the program started is **not** seen as being in the way, so leave it out. What is put down later is in the way for as
   long as it is there. After you clear something off the floor, start the program again, so that it learns the floor.
5. **The robot's program.** Put [robot/CameraDrive.kt](robot/CameraDrive.kt) in `src/main/kotlin/frc/robot/lib/`, and
   call it in `RobotContainer`:

   ```kotlin
   CameraDrive.bind(
       driverController.L1(),
       mapOf("high" to Elevator::high, "mid" to Elevator::mid, "close" to Elevator::close),
       holdElevator = { Elevator.hold() },
   )
   ```

   `holdElevator` stops the elevator where it is when L1 is let go. The elevator needs such a command; without one a
   move that has begun goes on to its end. For a first try, leave the elevator out: `CameraDrive.bind(driverController.L1())`.
6. **Drive.** Run `start-follow.bat` with an empty floor in view. Enable teleop and **drive the robot about 1.5 m by
   hand**: it is found by what moves the way its wheels say. Then hold L1 and raise a hand.

The first time with the real robot, put it on blocks, then try on a clear floor with one person holding the controller.

## Microphones

By default this computer's own microphone is used. A camera's microphone is far away and hears the tent; a headset or a
clip-on microphone on the person works much better. To use one on another computer on the field's network, set
`"other_microphones": true` in `follow.json` here, and run `start-microphone.bat` there with `ffmpeg.exe` beside it.
Only the commands above are listened for, on this computer, and no sound is kept.

## Settings: `follow.json`

Saving an area makes the file. `receiver`, `positions`, `robot` (its address), `area`, `speed` (at most 1 m/s),
`follow_distance`, `robot_radius` (middle to side with bumpers), `microphone` (true, false or a part of its name),
`other_microphones`.

## Known limits

- With an older camera program, which does not say when pictures were taken, pointing is missed or read wrong much more
  often, as an arm is then only measured by cameras whose pictures happen to come together.
- Pointing is not always read, least of all **towards** the only camera that sees you, as the arm then looks like one
  that hangs. In a simulation with this tent's three cameras about half of all pointings were taken right and a fifth
  gave a spot too far off. Watch the ring on the page, say "stop" and point again. It works best away from the cameras.
- On Windows the graphics card finds the people, about five times faster than the processor does. Without one, expect
  fewer than 5 pictures a second, which lags and misses short gestures.
- The robot's place is right to about 10 cm in simulation, and it forgets the place when the robot's own position is
  reset. It then has to be driven by hand again.

## How it works

| File | |
|------|-|
| `view.py` | The live video, when each picture was taken, and where a point in a picture is on the floor |
| `people.py` | YOLOX finds people, RTMPose their body points; places, raised hands, pointing |
| `robot.py` | What moves in front of the empty floor, matched with the robot's odometry |
| `drive.py` | Where to drive, and everything that holds it back |
| `brain.py` | Gestures and words into goals |
| `voice.py` | Speech, with Vosk and only the commands as its vocabulary |
| `link.py` | NetworkTables: `Follow/robot`, `Follow/velocity`, `Follow/elevator` |
| `follow.py`, `page.html`, `map.html` | The program and its pages, on 127.0.0.1 only |

Tests: `python test_follow.py`, on a pretend field and a pretend clock, without the models. The models all have the
Apache 2.0 licence: YOLOX-tiny and RTMPose-m from OpenMMLab, and vosk-model-small-en-us-0.15.
