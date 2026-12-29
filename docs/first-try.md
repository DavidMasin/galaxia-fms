# First evening on the real field

**Setup → First evening** (`/first-try`) leads through the first try with the real field, robot, laptops and phone. It opens on a
computer or a phone, and everybody who has it open sees the same answers.

**The page only tells you what to do.** It switches, starts and stops nothing.

- **Normal mode:** the space bar of the Driver Station is the stop. Galaxia stops nothing in it.
- **A match in FMS mode:** the Driver Station ignores its space bar and Enter
  ([WPILib](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html)). The stops are
  **Abort match**, **E-STOP** in Galaxia Driver Station, and pulling the driver station computer's network cable.

![A step of the page, with what the field sees and the three answers](images/first-evening.jpg)

## How it goes

1. Before you update, print the steps from a Galaxia that has the page, or read [Installing and updating](installing.md): the page
   comes with the update.
2. Press **Next step**. Do what it says, and compare with **You should see**.
3. **The field sees** is what Galaxia notices by itself, such as the mode or the last recording. It is news beside the question. Only
   you see whether a wheel stands still.
4. Answer **Worked**, **Did not** or **Skipped**, and write a few words. The same press again takes an answer back.
5. At the end press **Save the report** and send us that file.

The first three parts are one evening in normal mode. FMS mode and its stops are another evening, with two more people.

## When something did not work

- The steps that need it say **Do not do it**, and why.
- If a **stop** did not work, that holds for every step with a robot that is on. It ends only when that stop has worked. Skipping it or
  taking the answer back does not end it. A stop of FMS mode that was skipped holds the match on the floor too.
- The page cannot hold you back. It only says so.

## The report

One text file, saved on the device you press it on. Galaxia sends it nowhere. It has the answers and notes with who gave them, the
names and addresses of the field's equipment and computers, what Galaxia Field says is wrong, a line for each recording and practice run,
and the activity log since the first answer, if your account may read that. It has no passwords or keys, and none of the robot's values.

The answers are kept in `first-try.json` beside the field's database. They stay over a restart and an update, and are not in the
[backup](backup.md). **Start over** renames the file and begins with none.

The page needs an account that may change the settings or set up devices.

## On paper

**On paper** gives one A4 page with a line for each step. **With every step in full** adds all of them, on about eight pages.

## For developers

The steps are in `web/first_try_steps.yaml`, whose first lines say what each field is. A step with `page` is shown only by a Galaxia that has
that route. What the field sees is in `web/first_try_facts.go`, by the name in `fact`. The tests check that the wheels never turn
before the space bar was tried, and that no robot drives on the floor in FMS mode before the stops were.
