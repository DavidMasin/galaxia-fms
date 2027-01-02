---
title: Coaching from the phone
description: Run driver practice from the Galaxia app - choose the robot and driver, count cycles, read the result - and use the stopwatch without a field.
---

# Coaching from the phone

For whoever stands beside the drivers. The app's **Practice** tab runs [driver practice](practice.md) with the field. Its **stopwatch** needs no
field and no account.

> [!NOTE]
> **Tried in simulation only**, on simulated phones with a simulated robot. Tell us how it went with a real one:
> [the project's issues](https://github.com/Galaxia5987/galaxia-fms/issues).

![Two phone screens. Practice while a run is on: a big clock and the button Scored, pressed three times. After the run: 14 points, the best so far, the average cycle and the lowest battery](images/app/driver-and-coach.jpg)

## Which account the coach needs

An admin, a mentor or a field operator can run practice in the app.

> [!IMPORTANT]
> In release 1.6.1 the app shows a **Driver** and a **Programmer** only the clock and the results: "Your account can watch the practice, but not
> run it." The field itself lets them run it. So they open the FMS's own Practice page in the phone's browser,
> `http://10.0.100.5:8080/practice`, or an admin gives the coach the role Mentor.

## With the field

1. Open **Practice**. For an event it is **Driver practice** on the **Field** tab.
1. The first time, press **Choose the robot** and type its team number at a station. No schedule and no committing is needed.
1. Choose who drives and what: a drill, the whole match, a part of it, or free driving. The field remembers it.
    If the robot is not ready, the screen says what is missing.
1. Hold **Start** for a second, or **Start the clock** when the driver stations enable the robots. In that case the clock says so too:
    only the driver can stop the robot.
1. Press the big button, **Scored**, each time the robot scores. It shows the last cycle and the average. **Undo** takes the last press back. The phone
    sounds and shakes at the start, at each change, in the last three seconds and at the end, all by the field's clock.
1. After the run you see the result, whether it is the driver's best, the lowest battery and the time without a connection. Press **Add a note** if something
    is worth keeping. Hold **Start again** for the next one: nothing starts by itself.

**Practice runs** lists the runs and shows each driver's progress as a chart. Slide over it to read a run. Open a run to give it to the right
driver, change its note or remove it.

A drill that looks for a target shows the target's name under the clock. Between two targets there is nothing to
press, and a target that was reached cannot be taken back. When the field does not answer, its clock stands still and the
screen offers the stopwatch.

## The stopwatch, with no field

On a phone that is connected to no field, press **Practice stopwatch** on the app's first screen, under **Look around without a field**. With a field,
open **Stopwatch on this phone** on the Practice tab, under **Practice runs** or under **More**, **Practice timer**.

| What | How it ends |
|---|---|
| As many as you can | By itself, after 30 seconds to 10 minutes |
| Laps against the clock | With the last lap, 1 to 20 |
| Just a clock | When you stop it, or after an hour |

It counts three seconds down first. A run goes on when you look at another screen.

- **It is only a clock.** It stops no robot and tells the field nothing.
- **Its runs are only on this phone.** They are never sent to a field, and they go when the app is deleted.

## What counts as a best

The best is that of the same driver in the same exercise. Without a name there is none, and a run that was ended early does not count
where the time or the number of presses is the result. For a drill the field decides.

## Notes and sounds

To speak a note, use the microphone on the iPhone's own keyboard. The app never asks for the microphone itself.

**Sounds of this phone** play on a silent phone too. Switched off, the phone only vibrates.

## If it does not work

- **"Your account can watch the practice, but not run it."** See [which account the coach needs](#which-account-the-coach-needs).
- **"Not ready yet".** The line below it names what is missing, such as a driver station that is not connected.
- **"Another match is on the field".** Press **Go to the match** and finish it, or **Get the field ready** to take a match that has not begun off.
- **The clock stands still.** The field does not answer. Press **Use the stopwatch** to go on. Its runs stay on the phone.
- **There is no Practice.** The Galaxia on the field computer is older than 1.3.0.

## Where next

[Driver practice](practice.md) has the kinds of drills and how to make your own. [The robot on the phone](robot-on-the-phone.md) is for the programmers.
