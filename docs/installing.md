# Installing and updating on Windows

Two setup programs come with each release. Each installs what one computer needs. A third one,
`galaxia-cameras-setup.exe`, is for the [field cameras](#the-cameras) and runs on both.

| Setup program | For | Installs | Programs go to | Settings and data go to |
|---|---|---|---|---|
| `galaxia-field-setup.exe` | the field computer | Galaxia Field, Galaxia FMS, Galaxia Device Setup and Galaxia Guard | `C:\Program Files\Galaxia` | `C:\ProgramData\Galaxia` |
| `galaxia-ds-setup.exe` | the driver station computer | Galaxia Driver Station and Galaxia Guard | `%LOCALAPPDATA%\Programs\Galaxia` | `%LOCALAPPDATA%\Galaxia` |

Neither folder is shared on the network. Do not run Galaxia from a shared folder: another computer could change the
program, and on the field computer it runs as administrator.

These two leave the camera, livestream and robot follow programs alone (see [cameras.md](cameras.md) and
[live-stream.md](live-stream.md)).

## Installing

Do the field computer first, then the driver station computer, and not while a match is running.

1. Close Galaxia on that computer. On the driver station, disable the robot first: the stop panel closes too.
2. Run the setup program. It is not signed, so Windows may show "Windows protected your PC": press **More info**, then
   **Run anyway**. The field computer's also asks for an administrator.
3. Choose where your settings and data come from. It lists the older copies it finds, the one used last on top; another
   folder can be added. They are **copied**: the older folder stays as it is and still works.
4. Press **Install**.

After that, use the new shortcuts on the desktop and in the Start menu (Galaxia Device Setup, for field electronics, and
Galaxia Guard, for [who can open this computer](computers.md), are only in the Start menu). What you do in the older folder no longer shows
in the installed one, so do not go on with both: delete the old shortcuts. If an older copy still runs when you start an
installed program, the installed one says so and offers to close it. For Galaxia FMS you close the older window yourself.

An older Galaxia on one computer and a new one on the other work together, so the two need not change on the same day.

The setup program of the field computer allows its programs in Windows' firewall (the rule "Galaxia (installed programs)")
and removes that when it is uninstalled. If Windows still asks, allow it: an unanswered question blocks the program.

**Back to the older folder:** close the installed programs and start the old ones where they were. They have the settings
and matches of the day you installed. If accounts were made since, and you want to take `event.db` along to the older
version, run the installed `galaxia-fms.exe -forget-accounts` first.

### What starts with Windows

- **Field computer:** Galaxia Field starts when you sign in, without the administrator question. Galaxia FMS starts too
  once the field is found in FMS mode. Both can be left out in the setup program.
- **Driver station computer:** Galaxia Driver Station starts when you sign in.

To change this later, run the same setup program again.

## The cameras

`galaxia-cameras-setup.exe` puts the camera and livestream programs on a Windows computer. It holds the same programs as
`galaxia-cameras.<version>.zip`, which is still there for the Raspberry Pi and for doing it by hand.

1. Close the window of an older camera program. The older `galaxia-cameras` folder stays as it is, for the way back.
2. **Driver station computer first:** run it, look that **Driver station computer** is chosen, and press **Install**. If
   people sign in to your FMS, put in an API token of the role Team first (in the FMS: Setup, Accounts). Windows then asks for
   permission to let the cameras in: press **Yes**.
3. **Field computer:** run it, look that **Field computer** is chosen, and press **Install**. It shows a code. Compare
   it on the cameras page of the driver station computer and press **Let it in**.

It knows the two computers by their addresses, 10.0.100.20 and 10.0.100.5. It asks for no administrator except for that
permission, and changes nothing else of Galaxia.

- **A newer version:** run the newer setup program on each computer. Settings, recordings and the token stay. The
  Update button does not update the cameras.
- **Where things are:** what it unpacked is in `%LOCALAPPDATA%\Programs\Galaxia cameras` (`check.bat`, the guides, the Raspberry
  Pi's files). What runs, and its settings, is in `%LOCALAPPDATA%\Galaxia cameras`.
- **Removing:** on the camera setup page (Start menu, **Galaxia Camera Setup**) turn off starting with Windows and
  stop the program, then delete those two folders and the shortcuts. Recordings are in `Documents\field-cameras`.

## Updating

Press **Look for a new version**, then **Update to ...**, under **Version and updates**: on the Setup tab of Galaxia
Field, and at the bottom of Galaxia Driver Station. Nothing is looked for or installed without a press. Update the field
computer first, as the driver station asks it whether a match is running.

1. The release is downloaded from GitHub, and its signature and checksum are checked. One that is damaged, or not signed
   with Galaxia's own key, is thrown away.
2. It is unpacked beside the version in use, and each file is checked.
3. The programs close, the data is copied to `before updates` in the data folder (the last 5 copies are kept), and the
   new version starts.
4. If the new version does not start or does not answer, the version before comes back by itself, with the data from
   before, and the page says why.

If the power goes in the middle, the computer has one whole version afterwards: the one before or the new one.

The programs are away for about half a minute. On the driver station, disable the robot first: the stop panel closes too.
Until it is back, the space bar stops the robot. Do not install during a match: there the Driver Station may ignore the
space bar.

**Every computer of the field and its version** is listed in the same place in Galaxia Field: Galaxia FMS and each driver
station that has found the field, also those that are off now (kept for 30 days, or until you press **Forget**). When a
computer that runs has another version, a line on the first page of both programs says so. Old and new work together, but
give them the same version before an event. Each computer is updated at that computer: only the person there can see that the
robot is disabled. The camera computers have their own list, on the cameras page of the driver station computer.

**It is refused** while a match is running or not committed, while the field changes its mode, or while the practice timer
runs. A match that starts during the download stops the download. Galaxia Driver Station also refuses when it lost
the field in the last 10 minutes, since nobody can then say whether a match is running.

**Going back:** press **Go back to ...** in the same place. The version before the last update is kept. You choose the
settings and data: today's, which keeps the matches since the update, or those from before the update, which loses them. In
both cases a copy of today's is made in `before updates` first. A version that keeps the robot keys beside the settings
goes on with those it had; keys made since the update are not in it, and if the folder was shared on the network, none
are. People then make their key again. A field app from before the driver stations' keys forgets which driver stations
were let in when it saves, so let them in again after going back.

**If Galaxia does not open at all,** close what is left of it and choose **Galaxia - go back to the version before** in the
Start menu. It keeps today's data.

**Without the internet:** take the newer setup program there on a thumb drive and run it. The same rules hold.

## Removing

Close the programs, then use Windows' **Installed apps**. Settings and data stay in their folder.

A guard that was put on this computer stays on, with an update too, as it runs from a folder of its own. Take it off first, with
**Galaxia Guard** in the Start menu. To put a newer one on, open it there after an update and answer **Yes**.

Galaxia Join, which brings this computer to the robot ([joining.md](joining.md)), stays too, for the same reason. Take it off with
**Galaxia Join** in the Start menu.

## When something is wrong

- `switch.log` in the programs folder tells what happened in each change of version.
- `galaxia-field.log`, `galaxia-fms.log` and `galaxia-ds.log` are in the data folder.
- If the event's file is damaged, Galaxia FMS says so when you open it, and names the folders with earlier copies.
- Running the setup program of the installed version again, with Galaxia closed, checks every file, puts damaged ones back
  and repairs shortcuts, the firewall rule and the start with Windows.

## Signing a release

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
