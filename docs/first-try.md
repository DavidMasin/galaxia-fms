---
title: First evening on the real field
description: The page First evening leads through the first try with a real field, robot, laptop and phone, in an order in which every stop is tried first.
---

# First evening on the real field

Your field is set up, and no robot has driven on it yet. **Setup → First evening** in Galaxia FMS leads you through the first try with the
real field, robot, laptops and phone: 28 steps in a safe order, each with what you should see.

> [!NOTE]
> **Tried in simulation only.** These steps are how a real field is tried for the first time, and we have no report of a field that went through all of them
> yet. Yours helps: <https://github.com/Galaxia5987/galaxia-fms/issues>

**The page only tells you what to do.** It switches, starts and stops nothing.

> [!WARNING]
> [Know the stops](run/stops.md) before the robot is on. The robot's main breaker stays within reach in both modes.
>
> - **[Normal mode](help/glossary.md#normal-mode):** the space bar of the Driver Station is the stop. The field's stops do nothing to
>   the robot. The same holds for FMS mode with the driver stations in control.
> - **A match in [FMS mode](help/glossary.md#fms-mode):** do not count on the space bar or Enter.
>   [WPILib](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html)
>   says the Driver Station ignores them, and that is untried with Galaxia. The stops are
>   [**Abort match**](help/glossary.md#abort-match), [**E-STOP**](help/glossary.md#e-stop) in Galaxia Driver Station, and pulling the driver station computer's network cable.

## What you need

- The field [set up](setup/index.md), and a login that may change the settings or set up devices.
- The robot, with blocks to put it on so that its wheels are in the air, and code without an autonomous that moves.
- For the first evening, one person at the Driver Station's keyboard whenever the robot is on. For FMS mode, two more people: one at the
  field computer and one beside the robot.
- Time. The steps add up to about 80 minutes before and in normal mode, 80 for what the field does for you, and an hour for FMS mode.

![A step of the page, with what the field sees and the three answers](images/first-evening.jpg)

## How it goes

1. Open **Setup → First evening**, or `http://10.0.100.5:8080/first-try`. It works on a computer or a phone, and everybody who has it open sees the same
   answers.
2. Press **Next step**. Each step says at which computer to stand, and whether the robot is off, on blocks or on the floor.
3. Do what it says, and compare with **You should see**. If it looks different, open **It does not look like that**.
4. **The field sees** is what Galaxia notices by itself, such as the mode or the last recording. It is news beside the question. Only
   you see whether a wheel stands still.
5. Answer **Worked**, **Did not** or **Skipped**, and write a few words. The same press again takes an answer back.
6. At the end press **Save the report**.

| Part | Robot | About |
|---|---|---|
| Before anybody drives | Off | 30 minutes. You can do it the day before |
| The robot in normal mode | On blocks | 50 minutes |
| What the field does for you | On blocks or off | 80 minutes, in any order, and any of them can be skipped |
| Another evening, FMS mode and the stops | On blocks, and on the floor only in the last match | 60 minutes |

The first two steps are about installing. If you did that already, answer **Worked** and go on.

## When something did not work

- The steps that need it say **Do not do it**, and why.
- If a **stop** did not work, that holds for every step with a robot that is on. It ends only when that stop has worked. Skipping it or
  taking the answer back does not end it. A stop of FMS mode that was skipped holds the match on the floor too.
- The page cannot hold you back. It only says so.

## The report

**Read it before you send it.** It has names and addresses in it, and the
[issues page](https://github.com/Galaxia5987/galaxia-fms/issues) is public: take out there what strangers should not see.

One text file, saved on the device you press it on. Galaxia sends it nowhere. It has the answers and notes with who gave them, the
names and addresses of the field's equipment and computers, what Galaxia Field says is wrong, a line for each recording and practice run,
and the activity log since the first answer, if your account may read that. It has no passwords or keys, and none of the robot's values.

The answers are kept in `first-try.json` beside the field's database. They stay over a restart and an update, and are not in the
[backup](backup.md). **Start over** renames the file and begins with none.

The page needs an account that may change the settings or set up devices.

## On paper

**On paper** gives one A4 page with a line for each step. **With every step in full** adds all of them, on about eight pages.

## If it does not work

| What you see | What to do |
|---|---|
| The page asks for a login, or says that you may not open it | Sign in with an account that may change the settings or set up devices ([Accounts](accounts.md)) |
| A step that this page or a friend speaks of is not there | The page shows only steps for what your version of Galaxia has. [Update](setup/updating.md) |
| "the answers cannot be read" | Press **Start over**. The old file is renamed, not deleted |
| A step fails | Open **It does not look like that** in the step, then [Something is wrong](help/index.md) |

Next: [The handbook](handbook.md), for the evenings after this one.

## For developers

The steps are in `web/first_try_steps.yaml`, whose first lines say what each field is. A step with `page` is shown only by a Galaxia that has
that route. What the field sees is in `web/first_try_facts.go`, by the name in `fact`. The tests check that the wheels never turn
before the space bar was tried, and that no robot drives on the floor in FMS mode before the stops were.
