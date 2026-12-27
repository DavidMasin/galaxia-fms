# Installing and updating on Windows

Two setup programs come with each release. Each installs what one computer needs.

| Setup program | For | Installs | Programs go to | Settings and data go to |
|---|---|---|---|---|
| `galaxia-field-setup.exe` | the field computer | Galaxia Field, Galaxia FMS and Galaxia Device Setup | `C:\Program Files\Galaxia` | `C:\ProgramData\Galaxia` |
| `galaxia-ds-setup.exe` | the driver station computer | Galaxia Driver Station | `%LOCALAPPDATA%\Programs\Galaxia` | `%LOCALAPPDATA%\Galaxia` |

Neither folder is shared on the network. Do not run Galaxia from a shared folder: another computer could change the
program, and on the field computer it runs as administrator.

The camera, livestream and robot follow programs have their own installation (see [cameras.md](cameras.md) and
[live-stream.md](live-stream.md)). The setup programs leave them alone.

## Installing

1. Close Galaxia on that computer.
2. Run the setup program. It is not signed, so Windows may show "Windows protected your PC": press **More info**, then
   **Run anyway**. The field computer's also asks for an administrator.
3. Choose where your settings and data come from. It lists the older copies it finds; another folder can be added.
   They are **copied**: the older folder stays as it is and still works.
4. Press **Install**.

After that, use the new shortcuts on the desktop and in the Start menu (Galaxia Device Setup, for field electronics, is only
in the Start menu). What you do in the older folder no longer shows
in the installed one, so do not go on with both.

Windows may ask once whether each program may use the network. Allow it: an unanswered question blocks the program.

### What starts with Windows

- **Field computer:** Galaxia Field starts when you sign in, without the administrator question. Galaxia FMS starts too
  once the field is found in FMS mode. Both can be left out in the setup program.
- **Driver station computer:** Galaxia Driver Station starts when you sign in.

To change this later, run the same setup program again.

## Updating

Press **Look for a new version**, then **Update to ...**, under **Version and updates**: on the Setup tab of Galaxia
Field, and at the bottom of Galaxia Driver Station. Nothing is looked for or installed without a press. Update the field
computer first, as the driver station asks it whether a match is running.

1. The release is downloaded from GitHub and its checksum compared. A damaged one is thrown away.
2. It is unpacked beside the version in use, and each file is checked.
3. The programs close, the data is copied to `before updates` in the data folder (the last 5 copies are kept), and the
   new version starts.
4. If the new version does not start or does not answer, the version before comes back by itself and the page says why.

The programs are away for about half a minute. On the driver station, disable the robot first: the stop panel closes too.

**It is refused** while a match is running or not committed, while the field changes its mode, or while the practice timer
runs. A match that starts during the download stops the download. Galaxia Driver Station also refuses when it lost
the field in the last 10 minutes, since nobody can then say whether a match is running.

**Going back:** press **Go back to ...** in the same place. The version before the last update is kept. Settings and data
stay as they are now. If they are the problem, the copy from before the update is in `before updates`.

**Without the internet:** take the newer setup program there on a thumb drive and run it. The same rules hold.

## Removing

Close the programs, then use Windows' **Installed apps**. Settings and data stay in their folder.

## When something is wrong

- `switch.log` in the programs folder tells what happened in each change of version.
- `galaxia-field.log`, `galaxia-fms.log` and `galaxia-ds.log` are in the data folder.
- Running the setup program of the installed version again checks every file and repairs shortcuts and the start with
  Windows.

## What the checksum does and does not do

It finds a damaged or incomplete download. It is not a signature, as it comes from the same GitHub release as the
programs. **Whoever can publish a release in the repository gets administrator rights on every field computer where Update
is pressed**, so keep the GitHub accounts that can do so well protected. A signing key kept away from GitHub would close
that gap; there is none yet.

## For developers

- `tools/installer/build.sh 1.2.0 out` builds the setup programs and the packages for the button. The release workflow
  does the same and adds `SHA256SUMS.txt`; the button finds the files by name.
- `node tools/installer/test_update.mjs` tries installing, updating, going back and removing with real programs and a
  stand-in for GitHub. CI runs it on Windows. On your own Windows computer it refuses to run, as it installs for real.
- The code is in `update/` (versions, download, change, way back) and `cmd/galaxia-setup/` (the setup program).
