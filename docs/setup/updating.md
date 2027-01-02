---
title: Updating and going back
description: The Update button of Galaxia Field and Galaxia Driver Station, what it checks, how to go back to the version before, and every message it can show.
---

# Updating and going back

This page is for whoever looks after the field's computers. It brings a newer Galaxia to a computer that was
[installed with a setup program](../installing.md), and brings the version before back if you do not like the new one.

You need the internet on that computer, or a thumb drive ([without the internet](#without-the-internet)). Nothing is looked for or
installed before you press a button.

> [!NOTE]
> Updating and going back are tested on Windows by programs that press the buttons, for each change of the code. Tell us how it went on your
> field: <https://github.com/Galaxia5987/galaxia-fms/issues>

## Update a computer

Update the field computer first, then the driver station computer. Each is updated at that computer. Not during an event, and never
around a match.

1. Open **Version and updates**: in Galaxia Field it is on the **Setup** tab, in Galaxia Driver Station at the bottom of the page.
2. Press **Look for a new version**. It says which one is out. **What is new** shows what changed.

    ![The card Version and updates, with a newer version found](../images/setup/update-card.png)

3. On the driver station computer, disable the robot.

    > [!WARNING]
    > The stop panel closes too, for about half a minute. Until it is back, only the Driver Station's own keys stop the robot. In a match in
    > [FMS mode](../help/glossary.md#fms-mode) do not count on the space bar:
    > [WPILib](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html)
    > says the Driver Station ignores it, and that is untried with Galaxia. So never update during one.

4. Press **Update to ...** and say yes to the question.

    The programs close, and come back by themselves in about half a minute. Tablets, displays and driver stations connect again.

5. Look at the same card: "Version ... is in use."

The cameras' programs are not in it. They are updated by running the newer
[`galaxia-cameras-setup.exe`](../installing.md#the-cameras).

### What happens while it updates

1. The release is downloaded from GitHub, and its signature and checksum are checked. One that is damaged, or not
   [signed](#what-signed-means), is thrown away.
2. It is unpacked beside the version in use, and each file is checked.
3. The programs close, the settings and the event are copied to `before updates` in the
   [data folder](../installing.md#where-everything-is), and the new version starts. The last five copies are kept.
4. If the new version does not start or does not answer, the version before comes back by itself, with the data from
   before, and the page says why.

If the power goes in the middle, the computer has one whole version afterwards: the one before or the new one.

### Do all computers have the same version?

**Computers of the field**, on the same card in Galaxia Field, lists each driver station computer that has found the field, and its version. Those
that are off now are listed too, for 30 days or until you press **Forget**. When a computer that runs has another version, a line on the
first page of both programs says so.

Old and new work together, but give them the same version before an event. The camera computers have their own list, on the cameras page of the
driver station computer.

## What "signed" means

A release is made on GitHub. Somebody who got into that account could put a program of their own there. So the Update button takes only a release
that the people who make Galaxia have also signed, with a key that is not on GitHub.

For you this means:

- You do nothing. The button checks the signature by itself.
- A release can be out for a while before it is signed. Until then the card says "It is not signed yet, so it cannot be installed from
  here." Wait, or run its setup program.
- A setup program that you download and run by hand is not checked this way. Take it only from
  [the releases page](https://github.com/Galaxia5987/galaxia-fms/releases), and [check it](../installing.md#is-my-download-the-real-one) if
  you are unsure.

How a release is signed is for [whoever publishes Galaxia](../installing.md#signing-a-release).

## Going back

1. On the same card press **Go back to ...**. The version before the last update is kept.
2. Choose the settings and data:

    | Choice | What you keep | What you lose |
    |---|---|---|
    | **Today's** | Everything, also the matches since the update | Settings that only the newer version knows can be lost |
    | **Those from before the update, ...** | What there was before the update | Every match, result, team and setting since then |

    A copy of today's is made in `before updates` either way.

3. Say yes to the question. The programs close, and come back in about half a minute.

![Going back: which settings and data the version before should have](../images/setup/go-back.png)

Check two things afterwards, when you go back to a much older version. People may have to make their [robot key](../access.md) again, and
driver stations may have to be let in again: an older version can know fewer of both, or none.

**If Galaxia does not open at all,** close what is left of it and choose **Galaxia - go back to the version before** in the Start menu. It keeps
today's data.

## Without the internet

Take the newer setup program to the computer on a thumb drive and run it. It says which version is installed, and its button says
**Update to ...**. Settings and data stay, and the same rules hold as for the button.

## If it does not work

What the card or the setup program says, and what to do:

| Message | What to do |
|---|---|
| "GitHub cannot be reached from this computer; is it on the internet?" | Connect it to the internet, or update [without it](#without-the-internet) |
| "What answered is not GitHub: this network may want a login in the browser first" | Open any page in a browser and sign in to that Wi-Fi |
| "GitHub takes no more questions from this internet connection for now" | Try again in an hour. Somebody else on the same internet connection asked often |
| "It is not signed yet, so it cannot be installed from here." | Wait, or run its setup program ([why](#what-signed-means)) |
| "This release has no package for the Update button." | Run the setup program of the newest release once. Versions up to 1.5.1 say this, because Galaxia's address on GitHub changed after them |
| "This release is not signed with Galaxia's own key" | Do not install it in another way. [Tell us](https://github.com/Galaxia5987/galaxia-fms/issues) |
| "This program runs from a folder it was copied to, so it cannot update itself." | Run the [setup program](../installing.md) once. It takes your settings along |
| "Updates are made on the computer itself." | You opened the page from another computer. Go to the one you want to update |
| A match is running or not committed | Commit or discard the match first. A match that starts during the download stops the download, and nothing was changed |
| "The practice timer is running: stop it first" | Stop it on the **Timer** tab |
| "This is the simulated field" | Close Galaxia Field and start it from the desktop icon |
| "The field app has stopped answering, so nobody can say whether a match is running" | Connect the driver station computer to the field again, or wait 10 minutes |
| "The programs' folder cannot be written to" | Close Galaxia Field and start it again as administrator |
| "Galaxia FMS runs without Galaxia Field" (from the setup program) | Open Galaxia Field, or close Galaxia FMS, and try again |
| "Nothing was changed: ... did not close." | Close that program by hand and press the button again |
| "Version ... does not work here, so version ... is back" | You have the version before, with its data. [Tell us](https://github.com/Galaxia5987/galaxia-fms/issues) what the message says |

Each change of version is written in `switch.log` in the [folder for the programs](../installing.md#where-everything-is).

Next: [Back up a field and move it](../backup.md).
