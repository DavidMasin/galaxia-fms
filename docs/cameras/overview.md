---
title: Cameras and recordings
description: What the field cameras give you, and the shortest way from a USB camera to the first picture and the first recording.
---

# Cameras and recordings

Galaxia shows the cameras around your field on one page and records the robot by itself. This page is for whoever sets that up:
what you get, and the shortest way to the first picture.

> [!NOTE]
> **Tried in simulation, with one exception.** In December 2026 an early version showed three real USB cameras on a real field, one
> of them on a Raspberry Pi. Everything that came after it, such as the setup program, the recordings and the pages for them, has
> run with simulated cameras only. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

![The cameras page with six simulated cameras, some of them looking at a pretend field, and the red recording light](../images/cameras-page.jpg)

## What you get

| What | Where to read on |
|------|------------------|
| **Live:** every camera on one page, and the last two minutes again | [Which page is for what](../cameras.md) |
| **A film of every match, practice run and enable**, made by itself | [Matches and practice are recorded](../cameras.md#matches-and-practice-are-recorded) |
| **The film and the robot's values** on one time line, and two runs side by side | [Replay](../cameras.md#replay-the-film-and-the-robots-values-on-one-time-line) |
| **All cameras at once** on one clock, slowly or picture by picture | [All cameras at once](../all-cameras.md) |
| **Clips** to send to somebody | [Clips to share](../clips.md) |
| **Areas and faces blurred** in the recordings | [Blur](../blur.md) |
| **The robot and the balls in 3D**, worked out from the pictures | [The field in 3D](field-3d.md) |

It costs cameras and a computer, and no internet: the films stay on your driver station computer.

## What you need

- The **driver station computer**, with Windows. It gets, shows and records the pictures of all cameras.
- A **USB camera**. It can be plugged into the driver station computer, or into any other computer of the field. What else can be
    a camera is in [Choose and place the cameras](choosing-and-placing.md).
- All these computers on the field's network, with addresses that begin with `10.0.100`. The setup program knows the driver
    station computer by `10.0.100.20` and the field computer by `10.0.100.5`
    ([the field's network](../field-network.md)). For matches in FMS mode read
    [Cameras and FMS mode](choosing-and-placing.md#cameras-and-fms-mode) first.
- `galaxia-cameras-setup.exe` from the [newest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest).

> [!IMPORTANT]
> Tell the people at the field that they are filmed. Every enable of the robot is recorded unless you turn that off.

## The first picture

These steps need a real camera. To look around without one, go to [Try it without a camera](#try-it-without-a-camera).

1. **Driver station computer:** run `galaxia-cameras-setup.exe`. **Driver station computer** is chosen; press **Install**. If people
    sign in to your FMS, give it a token first ([why, and how](../installing.md#the-cameras)).
2. Windows asks whether other computers' cameras may come in. Press **Yes**. The setup program then says **The camera program runs
    and starts with Windows**.
3. **Is the camera plugged into this computer?** Open <http://localhost:8793>, the camera setup page. Tick the camera that looks at
    the field and press **Use this camera**. The box at the top then says **Everything works**.

    ![The camera setup page before the first use: two cameras with their pictures, both ticked, and the button Use these 2 cameras](../images/cameras/setup-choose.jpg)

4. **Is it plugged into another computer?** Run the same setup program there and choose **Field computer** or **Another computer with
    cameras**. It shows a code. On the driver station computer the cameras page asks about it: compare the code and press
    **Let it in**.
5. Open <http://localhost:8791> on the driver station computer, or press **Galaxia Cameras** in the Start menu. The camera is there, with a green dot before its name.

From now on the cameras start when somebody signs in to Windows.

## The first recording

The FMS has to run, and [the robot has to be known there](../robot-data.md). Enable the robot for a few seconds and disable it.

1. On the cameras page the light turns red: **Recording, 1 camera**.
2. Five seconds after the robot is disabled the film ends, and the light says **Saved**.
3. Open **Recordings**, choose it, and press **Play**.

Without an FMS or a robot, press **Record** on the cameras page, and **Stop recording** after a while.

## Try it without a camera

The camera program has simulated ones. In the folder that holds `galaxia-camera.exe`, on a computer on which the camera program does
**not** run already, type this in a terminal and open <http://localhost:8791>:

```
galaxia-camera demo -cameras 3
```

From the source code it is `go run ./cmd/galaxia-camera demo -cameras 3`, and ffmpeg has to be installed. Press **Record** to make a film. Ctrl+C ends it, and
with it go the pictures and the films, unless you give it a folder with `-folder`.

Without an FMS, **Recordings** says in red that the robot is not recorded when it is enabled, because the FMS does not answer. That is
expected here; **Record** works without it.

## If it does not work

[If there is no picture](no-picture.md) has every message and what to do. `check.bat` goes through everything on one computer; it is in
`%LOCALAPPDATA%\Programs\Galaxia cameras`.

## Where to go next

1. [Choose and place the cameras](choosing-and-placing.md), and aim them
2. [The Recordings window](recordings-window.md) in Galaxia Driver Station
3. [The recording light](../recording-light.md), so that you notice when something is wrong, and
    [Enables that left no film](missing-films.md)
4. [Moving between an evening's recordings](../evening-strip.md), and [marks and code in the robot's log](../log-marks.md)

An experiment for mentors: [the robot that follows a person](robot-follow.md).
