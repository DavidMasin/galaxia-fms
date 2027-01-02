---
title: "The field cameras: which page is for what"
description: Which camera page is for what, the first setup by hand, what the warnings mean, what is recorded, and the replay with the robot's values.
---

# The field cameras: which page is for what

Several programs work with the field cameras, and each has a page. This guide is for whoever looks after the cameras: which page is
for what, how to set them up by hand, what the warnings mean, and what is recorded. New here? Begin with
[the first picture](cameras/overview.md#the-first-picture).

> [!NOTE]
> An early version showed three real USB cameras on a real field in December 2026. The setup, the recordings, the replay and *Aim the
> cameras* have run with **simulated cameras only**. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

The bar at the top of the pages goes from one to the
other. A green dot means that the program runs; click one without a dot to see how to start it.

![The cameras page: six simulated cameras, some of them looking at a pretend field, the recording light, and the bar at the top](images/cameras-page.jpg)

## What runs where

| Page | What for | On which computer | Starts |
|------|----------|-------------------|--------|
| **Cameras** [:8791](http://localhost:8791) | Look at the field: live, two minutes back, the map, recordings | Driver station computer | By itself |
| **Camera setup** [:8793](http://localhost:8793) | Choose that computer's cameras; add a phone, a network camera or a Raspberry Pi | Each computer with cameras, and the driver station computer | By itself |
| **Robot follow** [:8794](http://localhost:8794) | Find people and the robot, let it follow | Driver station computer | `start-looking.bat`, or `start-follow.bat` to drive |
| **Live stream** [:8792](http://localhost:8792) | Put the cameras on YouTube through OBS | Driver station computer | By itself, if `galaxia-stream.exe` is beside `galaxia-camera.exe` when `start-receiver.bat` runs. It never goes live by itself |
| **3D field** [:8791/field3d](http://localhost:8791/field3d) | The robot and the balls live in 3D, or in a recording | Driver station computer | By itself, once it was set up and turned on there |
| **Measure places** [:8795](http://localhost:8795) | Work out where the cameras hang | Driver station computer | `positions\measure.bat`, only after one was moved |
| **FMS**, Run → Cameras | Which cameras are live, during a match | Field computer, in FMS mode | With the FMS |

Each page opens only on the computer that its program runs on; the FMS is open to the field's network. "By itself" is
when somebody signs in to Windows, once it was set up as below. A Raspberry Pi with a camera needs only power and the network.

The same thing has the same name everywhere:

- **The driver station computer** gets the pictures of all cameras (10.0.100.20; [and in FMS mode?](cameras/choosing-and-placing.md#cameras-and-fms-mode)). **The field computer**
    (10.0.100.5) runs the FMS, and can have cameras of its own. The pages call them "the driver station PC" and "the field PC".
- **The camera program** is `galaxia-camera.exe`, the same one on every computer.
- **The follow program** watches people and the robot. **The stream program** drives OBS.

## The first time, in this order

**These steps are the way by hand.** The easy way is [the first picture](cameras/overview.md#the-first-picture): there
`galaxia-cameras-setup.exe` does steps 2 and 3, and you can go on here at step 4. By hand it goes with the `galaxia-cameras` folder made for the field's computers. The folder `galaxia-try-at-home` is something else:
it is for one computer at home, with pretend cameras, and must not run on the driver station computer while the real ones do.

1. Turn on the field's network and the computers. An older `galaxia-cameras` folder stays as it is, for the way back: put
    the new one beside it, and close the windows of the old camera program.
2. **Driver station computer:** run `start-receiver.bat` in the `galaxia-cameras` folder. Windows asks once whether the other
    computers' cameras may come in: say yes. The cameras page opens.
3. **Field computer:** run `start-camera.bat`. The cameras page asks about it once: *Let it in*. Its cameras show up within half a minute.
    The camera setup page on each computer says at its top the one thing to do next, until it says **Everything works**.
4. **Raspberry Pi:** turn it on. One that was set up before keeps working; put the new version on it later
    ([how](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md#set-up)).
5. **On the cameras page**, look at each camera: is it the one its name says? The cameras of the field computer are
    called `field-pc`, `field-pc-2` and so on, and the measured places go by these names. *Settings* on a camera gives it a label for people without changing that name.
6. Restart one computer and sign in. Its cameras have to come back without a click.
7. If you want the map: run `start-looking.bat`. Walk around: your dot has to be where you are. Then the rest of the
    [follow guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/follow/README.md).
8. If you want to stream: the [live stream guide](live-stream.md). *Check everything* on its page tries each part without
    going live.

**Where the files are:** `start-receiver.bat`, `start-camera.bat` and `check.bat` are in your `galaxia-cameras` folder, or in
`%LOCALAPPDATA%\Programs\Galaxia cameras` if you used `galaxia-cameras-setup.exe`. **Galaxia Camera Setup** in the Start menu
starts the camera program too.

Later, turning the computers on and signing in is enough for the cameras. Start the follow program when you need it.

## More cameras

Which camera fits, and where to hang it: [Choose and place the cameras](cameras/choosing-and-placing.md).

- **USB:** plug it into a computer that is set up. It shows up by itself.
- **Phone:** press *Add a camera* on the cameras page, then *Use a phone as a camera*, and scan the code. No app is needed.
    Its page has to stay open, so give the phone a charger.
- **Network camera:** on the camera setup page, *Look for network cameras*, then its name and password.
- **Raspberry Pi:** *Add a Raspberry Pi with a camera* on the camera setup page makes its card.

Up to 12 are advised; the program takes 16. How each works is in the [cameras guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md#more-cameras).

## The field in 3D

**3D field** on the cameras page shows where the robot and the balls are, live or in a recording. It works them out from the
cameras' pictures, on the driver station computer only, and sends nothing to the robot or the FMS. It is not the follow program and
cannot drive.

![The robot and the balls of a pretend field in 3D](images/field-3d.jpg)

1. It needs the measured places and the drawing of the field, the same two files as *Aim the cameras* below. If it asks for them, give
    them there, while the cameras still hang as they were measured.
2. Press **Set it up and turn it on**, once, and not during a match. It needs Python 3.12 or newer and the internet.
3. Choose a **recording** first, at the bottom: see whether the robot and the balls are where the film shows them. Then
    **Live cameras**.

It was tried with pretend cameras only. Step by step: [The field in 3D](cameras/field-3d.md). What it can and cannot see, and how to change to a new game, is in its
[guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/tracker/README.md).

## Tilt the cameras to see the most of the field

*Aim the cameras* on the cameras page says for each camera whether to tilt it up or down, by about how much, and what part of the
field's floor it sees now and could see. It follows the camera while you turn it: move it a little, wait a second, and stop at
**Leave it like this**.

1. It needs the measured places and the drawing of the field. *Measure places* gives it the places by itself. For places from
    before, press *Measured places* and choose `positions.json` and `field-map.json`, **while the cameras still hang as they were
    measured**: how far they are turned is counted from then.
2. Click a camera to make it large and tick *Say it aloud*, if you cannot see the screen from the ladder.
3. *Whole people, not only the floor* counts only the places where a person of 1.90 m would be in the picture from feet to head.
    It often says the opposite: the most floor cuts off the heads of people far away. The follow program works best with whole people.
4. Afterwards measure the places again. Until then the page asks *Has it moved?*, and the map and the follow program are wrong.

If it says **I cannot tell how it is turned now**, the picture is too dark, too different or turned by more than about 30°.

## What stays off until you turn it on

| What | Where |
|------|-------|
| **Lock exposure and focus**, so that the picture does not change when somebody walks by. USB cameras only | *Settings* on a camera, or the camera setup page |
| **Protect the card** of a Raspberry Pi, so that a pulled plug cannot damage it | In the form that makes its card, or [on the Pi](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md#set-up) |
| **A short film of each match**, up to 90 seconds | The live stream page, under *Match* |
| **Going live** | The live stream page. It asks a second time |

## What the warnings mean

At the top of the cameras page stands how many cameras are live. A camera that is well has a green dot before its name and nothing
else; point at it for its numbers. One that shows nothing says why, with a button where one can help. The camera programs on the
computers use the same sentences, and so does `check.bat`.

| It says | What it means | What to do |
|---------|---------------|------------|
| **Off since 14:05** | No picture has come since then. The sentence below it says why, if the program knows | Its computer, its cable, then *Settings* → *Start it again* |
| **Not plugged in** | Its computer runs and does not see the camera | Plug it in again; it comes back by itself |
| **The camera keeps stopping** | It has failed several times in a row, for no reason that the program knows | Another USB port, no hub, a shorter cable. A network camera: its cable or Wi-Fi |
| **This USB port carries too much already** | Two cameras share one hub or port | One of them into another port of the computer itself |
| **A part of the camera program is missing** | ffmpeg is gone from that computer, by its virus scanner for example | Run `galaxia-camera` from the `galaxia-cameras` folder again |
| **This computer is on another network** (camera setup page) | It has no address that begins with 10.0.100 | The field's switch or Wi-Fi |
| **Has it moved?** | The camera sees something else than when its place was measured, or it is in another port. The map and the follow program may be wrong | *Compare*, below |
| **2.5 s late**, on a dimmed picture | What it shows is not the field now. From about 3 seconds on it is not shown at all. The network, or that camera's computer, is too slow | A cable in place of Wi-Fi, fewer cameras on that computer |
| **Starting again** | The camera program starts that camera anew, for the reason below it: it hung, or came too late | Wait half a minute. If it keeps happening, as above |
| **... wants to send pictures** | A camera computer is new here, or has got its own key | Compare the code with the one on that computer's camera setup page, then *Let it in*. If you did not set one up, *Not now* |
| **Windows' firewall keeps out the cameras** | The cameras of the other computers cannot come in | *Open the setup page*, then *Let them in* |
| **The Pi gets too little power** | It can drop off the network, and its card can break | Its own power supply, a short cable |
| **Recordings: ... nearly full** | From 10 GB free. Below 5 GB nothing is recorded | Make room on the disk |
| **The robot is not recorded when it is enabled**, on *Recordings* | The FMS does not answer, is older than 1.3.0, or does not let the camera program ask about the robot | What the sentence says: the FMS's computer, its version, or a token of the Team role |
| **... enables have no film**, on *Recordings* | Afterwards the FMS told of enables that nothing was recorded of. A click shows when and why | If the camera program did not run: `start-receiver.bat` |
| **The camera program has stopped** | Nothing comes to this page | It starts again by itself. If not within half a minute, `start-receiver.bat` |
| **The camera program on ... does not report any more** (in the FMS) | The FMS has heard nothing from the driver station computer for 10 seconds | `start-receiver.bat` there, or the network between the two PCs |
| **Stop did not arrive** | The follow program did not get the Stop | **Let go of L1**, or disable the robot |

*Compare* shows the picture from before and the one of now in turn. If the floor and the walls stay still, press *It looks at the
same place*. If they jump, turn the camera back until they fit, or measure the places again. Do not let the robot follow
anybody before that.

![Compare: it says that the picture is shifted, and shows the picture of now, which takes turns with the one from before](images/cameras-compare.jpg)

Every message, also those of the camera setup page, is in [If there is no picture](cameras/no-picture.md). If something else is wrong, run `check.bat` in `galaxia-cameras` on the computer that has the trouble. It goes through
everything and says what to do.

## Matches and practice are recorded

Every match, every practice run and **every other time the robot is enabled** is recorded on the driver station computer, and in normal mode
also the field app's practice timer. In FMS mode the films may be from that computer's own cameras only
([why](cameras/choosing-and-placing.md#cameras-and-fms-mode)). Without a camera there is still a recording, with the robot's data only. Tell the people at the
field that they are recorded.

A film of an enable begins 3 seconds before it and ends 5 seconds after the robot is disabled. A new enable within those 5 seconds,
as driving after autonomous, is in the same film. After 20 minutes it goes on in a new film, "part 2". While somebody records by hand
each enable still gets a film of its own; during a match or a run there is only that one.

**No enable is left out.** What was too short to be seen, or came while the network was gone, is saved a few seconds later from the last
minute, which the cameras keep in memory. Under a second it is a small entry in the list. If that minute is over too, or no camera
was on, there is an entry with the robot's data that says why it has no film. The one thing nobody can tell is an enable that began
and ended while the FMS itself was not running. What each reason means: [Enables that left no film](cameras/missing-films.md).

*Recordings* on the cameras page says how full it is, what goes when, and how many evenings like the last ones fit. If an enable could not be
recorded, it says so and why. **Change** there chooses:

| Choice | At first |
|--------|----------|
| Record every time the robot is enabled, also without a match or practice | On. A computer whose settings are from before that stays as it was, and the page asks once |
| Room for recordings. Above it the oldest go, films of enables before those of runs and matches. With 0 nothing goes, and recording stops when the disk has less than 5 GB free | 100 GB, about 17 hours of film from 3 cameras |
| Days to keep them | No limit |

When something else fills the disk and less than 10 GB is free, films of enables from earlier days go too, so that tonight's can still be
recorded. Matches and practice runs do not go for that.

A recording marked **Keep** never goes by itself, and neither do clips and what you record by hand.

## Replay: the film and the robot's values on one time line

On the driver station computer, *Replay with data* at a recording opens `http://localhost:8791/recordings/review`.

![Two recordings of a pretend robot beside each other, lined up at the start of autonomous](images/replay-two-runs.jpg)

- **The films are above the graphs, and both stand at the same moment.** Click or drag on a graph to go there. K plays and
    pauses; the arrows go one second, with Shift a tenth, and `,` and `.` one picture. The speed goes down to 0.1×.
- **Values:** the battery, what is pinned on the FMS's Robot page, limits that were passed, and the field's sensors. *Show another value*
    adds any other that the robot told; × takes one away. This computer remembers the choice.
- **Moments** at the side: the match's phases, *Mark* pressed during the run, the robot's alerts, a sensor that saw something, the lowest
    battery. A click goes to 2 seconds before it. `[` and `]` go from one to the next.
- **beside** puts a second run next to the first one, lined up at the start of the same phase or at the moment the robot was enabled.
- **One autonomous over many codes:** [Compare autonomous](compare-autonomous.md) shows its runs, what worked, and what changed.
- **A clip:** *Clip starts here*, *Clip ends here*, a name, *Save clip*. From 1 second to 10 minutes; it has an ordinary video for each
    camera to download, and the graphs of that time.

The robot's values come from the FMS's own recordings of the robot (Run, Robot) some seconds after the end, and are then kept beside
the film. The robot has to be known there: without that a recording has the film and the match only. Nothing on this page reaches the robot.
How exact the two fit is in the [cameras guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md#the-film-and-what-the-robots-did-together).

**Who sees it:** the page opens only on the driver station computer, and the films never leave it by themselves. The driver's name
of a run is kept beside its film: *Clear Practice Data* in the FMS does not delete it here, so delete the recording too.

### Check that a film fits the robot's log

The program compares the clocks of this computer, the FMS and the robot by itself, and is right to within a tenth of a second.
What it cannot know is how long a camera needs until its picture reaches the computer: more for a network camera than for
one on USB. Check each camera once, in a minute:

1. Film the robot while it is enabled, with its signal light in the picture.
2. Open that recording in *Replay* and, at the bottom, *Film and log*. Press *Go to the enable*.
3. Step with the keys `,` and `.` to the first picture in which the signal light changes, and press *Enabled in this picture*.
4. Look at it once more with *Go to the enable*, and press *Save*. With the tick it goes for what this camera films from now
    on too. *◂ Film* and *Film ▸* move it by one picture.

Below the title it says how sure the program is, and why when it is a guess.

## More

- [The Recordings window](cameras/recordings-window.md) in Galaxia Driver Station
- [Blur](blur.md): areas and faces that nobody is to see in a recording
- [Cameras](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md): adding cameras, Raspberry Pis, phones, who may look
- [Measuring the places](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/positions/README.md)
- [The field in 3D](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/tracker/README.md)
- [The robot that follows a person](cameras/robot-follow.md): what it does, and its limits. It is not a safety device
- [Live stream](live-stream.md)
- [What the FMS computer does](field-modes.md)
