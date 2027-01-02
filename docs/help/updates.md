---
title: Installing and updating
description: What every message of the Update button means, what to do about Windows' warning, and how to go back to the version before.
---

# Installing and updating

For whoever installs Galaxia on the field's Windows computers. Update never around a match, and the field computer first.

## "Windows protected your PC"

The setup programs are not signed for Windows, so it says this for every one. First see that you took the file from
[the project's own releases](https://github.com/Galaxia5987/galaxia-fms/releases/latest). Then press **More info** and **Run anyway**.

## What the Update button says

| It says | Do this |
|---|---|
| **This is the newest version** | Nothing |
| **It is not signed yet, so it cannot be installed from here** | The release is out, but its maker has not signed it. Wait, or run the setup program of that release by hand |
| **This release has no package for the Update button** | Run its setup program by hand |
| **GitHub cannot be reached from this computer; is it on the internet?** | Get the computer onto the internet, or bring the setup program on a thumb drive |
| **What answered is not GitHub: this network may want a login in the browser first** | Open any page in a browser and log in to that network |
| **GitHub takes no more questions from this internet connection for now** | Try again in an hour |
| **The download has stopped**, **The internet connection was lost during the download** | Try again. Nothing was changed |
| **The download is damaged (its checksum is wrong)** | Try again. If it stays so, [tell us](report-a-fault.md) |
| **This release is not signed with Galaxia's own key** | Do not install it by hand either. [Tell us](report-a-fault.md) |
| **This program runs from a folder it was copied to, so it cannot update itself** | Run Galaxia's setup program once. It takes your settings along |
| **Nothing was changed: ... did not close** | Close that program's window yourself and try again |
| **Version ... does not work here, so version ... is back** | Nothing is lost: the old version runs, with its data. [Tell us](report-a-fault.md), with the text |
| **Different versions of Galaxia** | Old and new work together. Give all computers the same one before an event |

### It is refused

- **A match is running**, or its result is not committed: finish it first.
- **The practice timer is running**: stop it.
- **The field's mode or the switch is being changed**: wait.
- **The field app has stopped answering, so nobody can say whether a match is running**: start Galaxia Field on the field computer, then try again.

## The new version is worse

Press **Go back to ...** in the same place. It asks which settings and matches to go on with: take **Today's**, unless they are what is wrong.

If Galaxia does not open at all, choose **Galaxia - go back to the version before** in the Start menu.

## Something is broken after installing

- **My matches or settings are gone:** an older copy may run from another folder. Close it, delete its shortcut, and open the installed one. The setup
  program copies the old settings and leaves the old folder as it was.
- **A file is missing or damaged:** close Galaxia and run the setup program of the same version again. It checks and repairs.
- **The cameras did not change:** the Update button does not update them. Run the newer `galaxia-cameras-setup.exe`.

## Still wrong?

- [Updating and going back](../setup/updating.md) · [Installing](../installing.md) · [Tell us](report-a-fault.md)
