---
title: Installing on Windows
description: Which Galaxia setup program goes on which computer, what Windows asks and what to answer, the cameras, removing, and what to do when it fails.
---

# Installing on Windows

This page puts Galaxia on the computers of a field: which file goes on which computer, what Windows asks, and what you
should see. It is for whoever sets the field up. To try Galaxia on one computer without a field, see
[Try it on one computer](start/try-it.md).

> [!NOTE]
> Installing, updating and going back are tested on Windows by programs that press the buttons, for each change of the
> code. Windows' own questions (SmartScreen and the administrator) are described from Windows, and were not part of those
> tests. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>

## What you need

- Two computers with 64-bit Windows: the **field computer**, which runs the field and the matches, and the **driver station
  computer**, which a robot is driven from.
- The password of an administrator on the field computer.
- The setup programs of **one** release, on a thumb drive or downloaded on each computer.

## Which file for which computer

Open [the newest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest). The files are at the bottom, under **Assets**. You need only
these:

| File | For | What it installs |
|---|---|---|
| `galaxia-field-setup.exe` | The field computer | Galaxia Field, Galaxia FMS, Galaxia Device Setup and Galaxia Guard |
| `galaxia-ds-setup.exe` | The driver station computer | Galaxia Driver Station and Galaxia Guard |
| `galaxia-cameras-setup.exe` | Both, only if you have [field cameras](#the-cameras) | The camera and livestream programs |

The other files are for special cases:

| File | For |
|---|---|
| `galaxia-field-pc....zip`, `galaxia-ds-pc....zip`, `SHA256SUMS.txt.sig` | The Update button takes these by itself |
| `galaxia-fms....windows.x64.zip` with `start-simulation.bat` | Trying Galaxia on one computer, without a field |
| `galaxia-fms....linux.x64.zip`, `...macos....zip` | [Linux or a Mac](setup/linux-and-mac.md) |
| `galaxia-cameras....zip` | A Raspberry Pi with a camera |
| `galaxia-sc-setup.exe`, `galaxia-mock-systemcore....zip` | A Raspberry Pi 5 as a [robot controller](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md) |
| `SHA256SUMS.txt` | [Checking a download](#is-my-download-the-real-one) |

## Installing

Do the field computer first, then the driver station computer. Do not install while a match is running.

1. **Close Galaxia** on that computer, if an older one is open.

    > [!WARNING]
    > On the driver station computer, disable the robot first. The stop panel of Galaxia Driver Station closes too.

2. **Run the setup program.** It carries no certificate that Windows knows, so Windows may say "Windows protected your PC":
   press **More info**, then **Run anyway**. The field computer's then asks whether it may make changes to this computer:
   press **Yes**. The one for the driver station computer needs no administrator.

    You should see a window with the version and the computer it is for, such as "Galaxia 1.6.1 for the field computer".

3. **Settings and data.** On a new field, leave **Start new**. If you used Galaxia before, it lists the folders it finds, the one
   used last on top. A folder that is not in the list: type it under **Another folder with Galaxia in it** and press **Add**.

    The settings are copied. The older folder stays as it is.

4. **Start with Windows.** Leave the ticks on, unless you want to open the programs yourself ([what they do](#what-starts-with-windows)).
5. Press **Install**. After some seconds it says "Galaxia ... is installed." Press **Close**. The program opens by itself: Galaxia Field
   on the field computer, Galaxia Driver Station on the other.

![The setup program on the field computer, with an older Galaxia found and both ticks on](images/setup/install-field.png)

From now on use the icons on the desktop. Galaxia Device Setup (for field electronics) and Galaxia Guard (for
[who can open this computer](computers.md)) are only in the Start menu.

**If you had an older copy,** delete its shortcuts. What you do in the older folder no longer shows in the installed Galaxia, so do
not go on with both. If the older one still runs, the installed one says so.

An older Galaxia on one computer and a new one on the other work together, so both need not change on the same day.

Next: [the order of setting up a field](setup/index.md#3-set-up-galaxia-field).

### What starts with Windows

- **Field computer:** Galaxia Field starts when you sign in to Windows, without the administrator question. Galaxia FMS starts too
  once the field is found in [FMS mode](help/glossary.md#fms-mode).
- **Driver station computer:** Galaxia Driver Station starts when you sign in. It is installed for one Windows user: another user of
  that computer runs the setup program once more.

To change this later, run the same setup program again and change the ticks. Its button then says **Check and repair**.

### Windows' firewall

The setup program of the field computer lets Galaxia FMS and Galaxia Field through, as the rule "Galaxia (installed programs)", and
removes that when Galaxia is removed. If Windows still asks, allow it: an unanswered question blocks the program, and
then no driver station, tablet or phone finds the field.

### Is my download the real one?

Take the files only from [the releases page](https://github.com/Galaxia5987/galaxia-fms/releases). To check one, open PowerShell in the folder it is in:

```
Get-FileHash galaxia-field-setup.exe
```

The long number must be the one beside that file in the release's `SHA256SUMS.txt`, whether the letters are large or small.

## Where everything is

| | Programs | Settings and data |
|---|---|---|
| Field computer | `C:\Program Files\Galaxia` | `C:\ProgramData\Galaxia` |
| Driver station computer | `%LOCALAPPDATA%\Programs\Galaxia` | `%LOCALAPPDATA%\Galaxia` |
| Cameras | `%LOCALAPPDATA%\Programs\Galaxia cameras` | `%LOCALAPPDATA%\Galaxia cameras`, recordings in `Documents\field-cameras` |

To open such a folder, type its name into the address line of the File Explorer.

None of them is shared on the network. Do not run Galaxia from a shared folder: another computer could change the
program, and on the field computer it runs as administrator.

## Back to the older folder

This is for a Galaxia that you copied by hand before there were setup programs.

1. Close the installed programs.
2. Start the old ones where they were. They have the settings and matches of the day you installed.

If accounts were made since, and you want to take the newer `event.db` along to an older version, take the accounts out first.
Close Galaxia FMS, open a Command Prompt and run this, with your version in the place of `1.6.1`:

```
"C:\Program Files\Galaxia\versions\1.6.1\galaxia-fms.exe" -forget-accounts
```

It deletes every account and then starts Galaxia FMS. Close it before you copy the file.

## The cameras

`galaxia-cameras-setup.exe` puts the camera and livestream programs on a Windows computer. It holds the same programs as
`galaxia-cameras.<version>.zip`, which is still there for the Raspberry Pi and for doing it by hand. The other two setup programs
do not touch the cameras.

1. Close the window of an older camera program. The older `galaxia-cameras` folder stays as it is, for the way back.
2. **Driver station computer first:** run it, look that **Driver station computer** is chosen, and press **Install**. Windows
   asks for permission to let the cameras in: press **Yes**. If you do not see the question, look for a flashing shield in the taskbar.

    If people sign in to your FMS, fill in **FMS token** before you press **Install**: in the FMS, make an API token with the role
    Team ([Accounts](accounts.md)). Without it, nothing is filmed when the robot is enabled.

3. **Field computer:** run it, look that **Field computer** is chosen, and press **Install**. It shows a code. Compare
   it on the cameras page of the driver station computer and press **Let it in**.

Another computer with cameras takes **Another computer with cameras**; you then choose its cameras on the page that opens.

It knows the two computers by their addresses, 10.0.100.20 and 10.0.100.5, and says so when your choice does not fit. It asks for
no administrator except for that permission, and changes nothing else of Galaxia. What to do with the cameras is in
[Cameras](cameras.md).

- **A newer version:** run the newer setup program on each computer. Settings, recordings and the token stay. The
  Update button does not update the cameras.
- **Removing:** on the camera setup page (Start menu, **Galaxia Camera Setup**) turn off starting with Windows and
  stop the program. Then delete the two folders in [the table above](#where-everything-is) and the shortcuts. The recordings stay
  in `Documents\field-cameras`.

## Updating

Later versions come with a button in Galaxia Field and Galaxia Driver Station. How that goes, and how to go back, is in
[Updating and going back](setup/updating.md).

## Removing

Close the programs, then use Windows' **Installed apps**: **Galaxia (field computer)** or **Galaxia (driver station computer)**.
Settings and data stay in their folder.

Two things stay on, since they run from folders of their own. Take them off first if you do not want them:

- **Galaxia Guard**, if you put it on this computer: open **Galaxia Guard** in the Start menu. It also stays as it is when Galaxia is
  updated. To put a newer one on, open it there after the update and answer **Yes**.
- **Galaxia Join**, which brings this computer to the robot ([A new laptop to the robot](joining.md)): open **Galaxia Join** in the
  Start menu.

## If it does not work

| What you see | What to do |
|---|---|
| "Close Galaxia FMS first", and **Install** is grey | Close the program it names. It goes on by itself |
| "Nothing was installed: Windows' question has to be answered with Yes" | Run it again and press **Yes**. Without an administrator it cannot be installed on the field computer |
| "This folder holds none of event.db, galaxia-field.yaml" | It is not the folder that Galaxia ran from. Look for the one with those files. On the driver station computer the file is `galaxia-ds.yaml` |
| "Your settings and data could not be copied, so nothing was installed: ... it is in use" | The older Galaxia FMS still runs from that folder. Close it and press **Install** again |
| "Version ... is installed, which is newer than this one" | You have an older setup program. To go back, use [the button for it](setup/updating.md#going-back) |
| "... holds the programs of the driver station computer" | Each folder takes one kind. Use the setup program for this computer |
| "A Galaxia FMS that was copied by hand runs from ..." | An old shortcut started the older copy. When no match is running, close its window and start Galaxia FMS from the desktop |
| "Galaxia does not start", or a file is missing | Close Galaxia and run the setup program of the same version again. **Check and repair** checks every file, puts damaged ones back, and repairs shortcuts, the firewall rule and the start with Windows |
| "An older camera program runs from ...: close its window first" | Close that window and press **Try again** |
| "Galaxia FMS cannot start", and the event's file is named | See [When the database is damaged](backup.md#when-the-database-is-damaged) |
| It opens, but other computers do not find it | In Galaxia Field, on the **Field** tab, press **Open the firewall** if it is there. It is also the sixth question of the **Setup guide** on the **Setup** tab |

What happened is written in `galaxia-field.log`, `galaxia-fms.log` and `galaxia-ds.log` in the folder for settings and data, and in
`switch.log` in the folder for the programs. More help: [Something is wrong](help/index.md).

## Signing a release

For whoever publishes Galaxia. To install it, you need nothing of this.

GitHub builds the releases, so somebody who got into the GitHub account could put their own program there, and on the
field computer it would run as administrator. That is why the Update button takes only a release that was signed with a
key that is not on GitHub. Without the signature it says "not signed yet" and installs nothing.

`galaxia-sign.exe` does this on the computer of the person who releases. It is not part of a release, and
must not come from one: a changed copy could take the key and the password. Keep your copy, or build it from code you
know.

**Once, to make the key:**

1. Run `galaxia-sign.exe` and choose a password.
2. Copy `Galaxia signing\galaxia-signing-key.json` from your user folder to a thumb drive, and keep the password safe.
3. Add the public line it shows to `update/signing_keys.txt`. That line is not a secret. The file and the password are:
   they never go to GitHub, into a chat or to anybody else.

With `galaxia-sign.exe -keep-password` there is nothing to type: the program makes up the password and Windows keeps it, for
whoever is signed in to Windows as you. Signing then asks only for the version. Everything that runs as you on that computer can
read the password, so it guards against somebody in the GitHub account, not against somebody at your computer. A copy of the
key file is of no use without the password: look it up in Windows' **Credential Manager**, under **Windows Credentials**, "Galaxia
signing key", and write it down apart from the copy.

Until a key is in that file, the release workflow stops before it makes anything.

**For each release:**

1. Change `VERSION` on main and wait until the release is on GitHub.
2. Run `galaxia-sign.exe`. It shows the release and the last change it was made from. If both are yours, type the version
   and your password. This is the moment to look: the signature says that you want this release, and nothing checks after.
3. It opens the release's page. Drag `SHA256SUMS.txt.sig` there from your Downloads folder and press **Update release**.

It refuses a release in which a file was put by hand, or in which a file does not match the list of checksums.

**If the key or the password is lost,** no release can be signed for the programs that are installed. Make a new key, put
it in `update/signing_keys.txt` in place of the old one, make a release, and run its setup program once on each computer.
**If somebody else may have the key,** do the same soon: until then the installed programs still trust them.

**What it does not cover:** the setup program itself, which you download and run by hand, and a change somebody put into
the code before you made and signed the release. Look at what changed before signing. Run setup programs only from a
release you signed.

## For developers

- `tools/installer/build.sh 1.2.0 out` builds the setup programs and the packages for the button. The release workflow
  does the same and adds `SHA256SUMS.txt`; the button finds the files by name.
- `node tools/installer/test_update.mjs` tries installing, updating, going back and removing with real programs and a
  stand-in for GitHub. CI runs it on Windows. On your own Windows computer it refuses to run, as it installs for real.
- `node tools/installer/test_move.mjs` tries the first move from a copied Galaxia: it clicks through the setup programs'
  windows, runs old and new programs together, and goes back to the older folder. CI runs it on Windows with version 1.1.3
  and with the programs of 2026-12-26.
- `sudo node tools/installer/test_mix.mjs v1.1.3` runs older and newer programs together on Linux in every mix, on the same
  settings and database, and checks that the driver station's E-stop still stops the robot. It needs the `ip` tool (iproute2). CI runs it too.
- `go build -o galaxia-sign.exe ./cmd/galaxia-sign` (with `GOOS=windows`) builds the signing program.
- The code is in `update/` (versions, download, change, way back) and `cmd/galaxia-setup/` (the setup program).
