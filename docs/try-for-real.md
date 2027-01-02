---
title: Try films and DogLog for real
description: A step list for the first evening with real cameras, a real robot and the real DogLog, in the order that finds big mistakes first.
---

# Try for real: films and DogLog

> [!NOTE]
> **This is the list for the first real try.** Everything so far was tried with a pretended robot, pretended cameras and a
> pretended DogLog. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

This page is for whoever has the cameras and the robot and tries the films and DogLog for the first time. You need
[the cameras set up](cameras.md), a robot, and for part C the accounts that [Galaxia and DogLog](doglog/overview.md) names. These steps are in the order that finds the largest mistakes first. Each part works without the ones after it.

> [!WARNING]
> The robot moves in many of these steps. Keep people away from it, and keep the Driver Station's own stop and the robot's
> main breaker within reach. Recording and DogLog stop nothing.

Tell the people at the field that they are filmed. Write down what differs from what stands here.

## A. The films, on the driver station PC (about 20 minutes)

1. **If your field has accounts:** in the FMS open **Setup**, **Accounts**, and make an API token with the role **Team**. Run `galaxia-cameras-setup.exe` on the driver station computer and give it there. Without it no enable is filmed, and the light says so.
2. Open `http://localhost:8791`. The light says **Ready** with the number of your cameras.
3. Enable the robot for ten seconds. Within two seconds the light is red. Disable. Some seconds later it says **Saved**.
4. Press **Recordings** in Galaxia Driver Station. The recording is at the top, and its film begins 3 seconds before the robot moves.
5. Do autonomous and then driving without a pause: one recording. Enable and disable at once: a small one. Close the camera program, enable, start it again: an entry that says why it has no film.
6. **All cameras:** wave in front of two cameras, press **Back 30 seconds**, and go picture by picture with **,** and **.** The hand is at the same place in both, one picture apart at most.
7. **How late is each camera?** Film the robot being enabled with its signal light in the picture. In **Graphs**, **Film and log**, go to the first picture in which the light changes, press **Enabled in this picture**, **Save**. Once for each camera. This is the largest unknown of all.
8. Press E-STOP in Galaxia Driver Station while the recordings are open. It has to work as always.
9. Take the robot's USB drive, press **Open a log file**, and drop the newest `.wpilog`. It finds its films. If the arm moves earlier in the film than in the value, slide it and note by how much.
10. Look at Task Manager while three cameras record and you play a recording. Note the processor's percent.

## B. Blur, before anything leaves the PC (10 minutes)

1. On the cameras page press **Blur**, draw an area on one camera, record 20 seconds, and look that it is covered.
2. Turn on faces. Walk past at 3, 6 and 10 metres, facing the camera. Look for pictures in which your face shows. Finding faces misses some: decide whether that is enough for you.

## C. DogLog (30 minutes, once)

You need an account at Cloudflare with R2 turned on, and to be admin of your DogLog team.

1. Open `http://localhost:8791/doglog` and follow its steps 1 to 5. Then **Check everything**: seven times **Works**. If a line says something else, write down its words.
2. Read what goes out, and give cameras that carry a person's name another one. Press **Send recordings to DogLog**.
3. Enable the robot for 20 seconds. The recording says waiting, copying, then that it is in DogLog. Open it in DogLog Studio: one run, with its log and one film for each camera.
4. **Does the film fit the log in Studio?** Go to the enable. The robot's light and the value change at the same moment, about 30 ms apart at most after step 7 of part A.
5. **Is the smaller film good enough** to see what the arm does? If not, choose **As recorded** on the DogLog page.
6. Pull out the internet cable, enable once more, wait a minute, put it back. The run comes by itself within 5 minutes.
7. Delete one recording. Its run is gone in Studio, and its folder in Cloudflare.

## D. DogLog Studio on the same PC (5 minutes)

1. With Studio open and signed in, press **Open in DogLog Studio** on a recording. Studio shows that run at the same second. Then try **Follow Studio**.
2. If the button does nothing, these two commands in a terminal say whether Studio's own command works. `<run>` is the last part of the run's address in Studio:

    - `doglog source update --run-id <run>`, or `doglog source update --path <file.wpilog>` for a file on this PC
    - `doglog timeline update --time <seconds>`

    Do not use `doglog tunable update`: it writes to the robot.

## E. With a livestream (15 minutes, unlisted)

1. On `http://localhost:8792` press **Test the internet**, then **Check everything**.
2. Stream unlisted for ten minutes, and enable the robot a few times. The health line stays good with 0.0% dropped, and uploads to DogLog are slow meanwhile.
3. End the stream. Within a minute the uploads go fast. Leave the PC on until the DogLog page says that nothing waits.

## F. When you have time

1. **The robot's own logs:** FMS, **Run**, **Robot**, **Settings**, tick **Fetch the robot's own log**, and press **Save this and look at the robot** with the robot disabled. Enable once, wait half a minute, download it from the recording. Then enable again five seconds after disabling: the robot has to drive as always.
2. **A clip to your phone:** in **Graphs** press **Save to share...**, one camera, then all of them. Send both and play them on the phone.
3. **Compare:** one autonomous, a small change in the code, the same autonomous again. Then **What broke it?**
4. **Room in the cloud:** choose 1 GB. If films would leave, it asks first, and one that is marked **Keep** never leaves. Choose 9 GB again.

## Go back

Turn off **Send recordings to DogLog** on the DogLog page: nothing more is sent, and what is in the bucket stays. To stop filming every enable: cameras page, **Recordings**, **Change**. The camera program's older folder still works with the films that are there.

## Where to go next

- [What is sent, and how to mend it](doglog/sending.md), when a run is missing in DogLog.
- [What the cameras' warnings mean](cameras.md#what-the-warnings-mean), when a film is missing.
- Tell us what differed: [the issues on GitHub](https://github.com/Galaxia5987/galaxia-fms/issues).
