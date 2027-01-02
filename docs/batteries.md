---
title: The robot's batteries
description: Which battery is in the robot, how tired each one is, which to take next, and when to change it.
---

# The robot's batteries

**Run > Batteries** in Galaxia FMS keeps the robot's batteries: which one is in the robot, how tired each one is, and which to
take next. It goes by what the robot says of its voltage ([the Robot page](robot-data.md)) and by what you enter. It **only
advises**: nothing on it can stop or enable the robot.

> [!NOTE]
> **Tried in simulation only.** This has not run with a real robot and real batteries, and the limits below are from general knowledge, not measured yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

![The Batteries page: a question whether the battery was changed, which to take next, and how tired each one is](images/batteries/batteries.jpg)

## The first time

1. Write a number on each battery. Open **Run > Batteries**, type the numbers with commas between them, and press **Add**.
2. Press **Print labels**, cut them out and tape one on each battery. This is optional. The code on a label is the battery's
   address on the field's network and nothing else.
3. Press **Put in** beside the battery that is in the robot.

Recordings that were made before count too, once somebody says which battery they were with: **Recordings without a battery**
at the end of the page.

## Changing the battery

Any one of these is enough:

- Press **Put it in the robot** under **Take next**, or **Put in** beside another battery.
- Look at the label with a phone's camera, on the field's Wi-Fi, and press **Put it in the robot** there. Opening the label
  changes nothing by itself. A phone that is not signed in is asked to sign in.
- Do nothing. When the voltage is clearly higher after the robot was off, the page asks **Was the battery changed?** with the
  most likely battery first. The answer counts from the moment of the change, so what was driven meanwhile goes to the right
  battery. If you had said so already in the 15 minutes before, it does not ask.

It does not notice a change to a battery with about the same voltage or a lower one. Then say it yourself. If a battery was changed twice
and nobody answered, what was driven between them is listed under **Recordings without a battery**.

## What it tells you

- **Take next**: the battery that was marked as charged or that is out of the robot for at least three hours, a good one before a tired
  one, the longest out first. Galaxia cannot see the charger. Press **It is charged** on a battery's page when you take
  it off the charger, and it counts as full.
- **Change the battery**, soon or now:

    | | Soon | Now |
    |---|---|---|
    | Robot disabled for half a minute | below 12.2 V | below 11.9 V |
    | In the last minute of driving | below 9.5 V for 5 seconds | below 8 V for 2 seconds |
    | In this recording | | below 6.8 V once, near where a robot cuts its motors |

    It stays until the battery is changed, or until you press **Leave it in**.

- **How tired it is**, from the last five recordings that began with a full battery (12.2 V or more) and in which the robot was driven
  for at least 20 seconds. Galaxia compares how far the voltage goes down under load with the best battery this robot had: from 35% more it
  says **Tired**, from 70% more **Test or retire**. Before three such recordings it says **Not known yet**.

The estimate is much better when the robot publishes its total current, as `TotalCurrent` of the power distribution board
does on the dashboard. Then Galaxia works out the resistance of the battery with its cables, and a harder practice does not
make a battery look worse. Without the current it sees only the voltage. **Test a battery with a battery tester before you throw it away.**

On a battery's own page are its recordings, its lowest voltage over the weeks, a note, the month it was bought, and **Set it aside**
and **Retire it**, after which it is not suggested any more.

## Good to know

- In a qualification or playoff match the robots are left alone, so what a battery did there is not counted.
- One robot is read at a time. A battery is compared only with others in the same team's robot.
- Everything is in the file `batteries.json` beside the field's database. It keeps the last 20,000 recordings' numbers (at most
  a few MB) also after a recording itself was deleted to make room.
- The batteries and what each one did are in the field's [backup](backup.md) and move to another computer with it. The recordings
  themselves are not in it, so a link to one from before leads nowhere there. Printed labels lead to the field computer's address: if
  the new computer has the same address they go on working.
- Anything that reaches the robot's network can make the robot seem to have another voltage. So this is news and not proof, and no
  part of the field moves by it.

## Who may do what

Seeing and changing the batteries needs the permission to reach the robot; deleting one needs the permission to put code on it.
A team's account sees only its own batteries, while its own robot is read. The activity log says who changed what.

## Next

- [Check the robot before you drive](robot/check-the-robot.md), the battery too
- [The code journal](code-journal.md): what changed on the robot, and when

## For programs

`/api/v1/batteries` and the routes under it ([openapi.yaml](openapi.yaml)). [Webhooks](webhooks.md) can hear
`robot.battery_advice` and `robot.battery_changed`.
