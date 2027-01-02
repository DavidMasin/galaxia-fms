---
title: The robot that follows a person
description: An experiment that drives a real robot by the field cameras. What it is, what stops it, and what was and was not tried.
---

# The robot that follows a person

A program on the driver station computer finds a person and the robot in the field cameras' pictures. The robot then follows that person, or
goes where they point. This page is for a mentor who decides whether to try it. It is an experiment, and no part of running a
field.

> [!CAUTION]
> **This moves a real robot near people, and it is not a safety device.** It can be wrong, and it sees only what the cameras see.
> Never use it without one person who holds the controller, watches the robot all the time and does nothing else.

> [!NOTE]
> **Hardly tried on a real robot.** An earlier version drove one once, in December 2026, at 0.3 m/s: it followed, went where somebody pointed,
> and stopped. It turned jerkily, and in the end it believed the robot 34 cm from where it was. What was changed since has run in
> simulation only. Tell us how it went: [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

## What stops it

From the surest to the least sure:

1. **The robot's main breaker.** Somebody stands where they can reach it.
2. **The FIRST Driver Station.** Enter disables, and the space bar is the emergency stop. The program drives only while the robot is
    enabled in teleop.
3. **Letting go of L1** on the driver's controller. The robot moves only while L1 is held, and pressing it again does not go on with the
    drive. **This is the stop to use**, and the one to practise first.
4. **Moving a stick** of the controller takes over.
5. **Stop the robot** on the cameras page, a raised hand, or saying "Stop". They go through cameras, programs and the network, and any
    of them can fail. Never count on them. If the page says **Stop did not arrive**, let go of L1.

The program itself stops the robot when it loses the person, the robot, a camera or the connection. It keeps the robot inside the area that you mark and slows
down near people. Take these as a help, not as a promise.

## What it does

| You | The robot, while L1 is held |
|-----|-----------|
| Hold one hand up for a second while it stands | Follows you, about 2 m away |
| Point at the floor for a second while it follows | Goes there and waits |
| Raise any hand while it drives | Stops |

It drives at up to 0.8 m/s. It can also listen to a few words, such as "Robot, follow me".

## What it needs

- Cameras whose [places are measured](choosing-and-placing.md#measure-their-places). When one was moved, do not drive before they are measured again.
- Python 3.12 or newer on the driver station computer, and about 400 MB from the internet, once.
- A robot that can drive sideways, such as one with swerve, with a program for WPILib 2027 in Kotlin. One file goes into it. It was written for
    one team's drive code, so a programmer has to fit it to yours.

## Look first, without driving

`start-looking.bat` shows people and the robot on a map at <http://localhost:8794> and **sends nothing to the robot**. Many teams will want no more than
this. Walk around: your dot has to be where you are.

## Before the first drive

Follow the steps of the [follow guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/follow/README.md#set-up), and hold to these:

1. Set `robot_reach` to the furthest that anything can stick out of the robot, such as a raised arm.
2. Set `speed` low in `follow.json`, such as `0.3`.
3. Leave the arm or elevator out of it.
4. First with the robot **on blocks**, wheels off the floor: does letting go of L1 stop the wheels at once? Do not go on until it does, every time.
5. Then on an empty floor, with one person in front of it, one at the controller and nobody else inside.
6. Before each pointing, look at the ring on the page: it shows where the program believes you pointed. In simulation a fifth of them were too far off.

## If it does not do what you want

Let go of L1. Disable the robot. Then look at the page for what it says. `start-looking.bat` is the way to find out why, without a
robot that moves.

## Where to go next

- [The field in 3D](field-3d.md), which only looks
- [The follow guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/follow/README.md): all steps, settings and known limits
