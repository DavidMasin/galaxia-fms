---
title: Back up a field and move it
description: Put a whole field into one file, restore it on the same or another computer, go back, and what to do when the database is damaged.
---

# Back up a field and move it to another computer

**Setup → Back up and move** puts the whole field into one file, and restores it on the same computer or another: accounts, devices, lights,
automations, settings, and the set-up of Galaxia Field. It is for whoever looks after the field. Teams, matches and results are
[not in it](#what-travels).

> [!NOTE]
> **Tried in simulation only.** No real switch, radio or phone has been through a move yet. Tell us how it went:
> <https://github.com/Galaxia5987/galaxia-fms/issues>

## What you need

- An account with the admin role. A field without accounts is backed up and restored at the field computer itself.
- Galaxia Field open on the same computer, as its set-up is part of the file.
- No match that is running or not committed. For a restore, also discard the result of a
  [match without robots](new-field.md).

## Make a backup

1. On the field computer, open **Setup → Back up and move**.
2. Type a password for the file, at least 10 characters, and the same once more. Write it down somewhere else than with the file: nobody can recover
   it.
3. Press **Download the backup**. You should see "Saved as ...", and a file whose name ends in `.galaxia-field.json`.

**Leave the passwords out** makes a file without a password. After restoring it, you give every account a password and let
every device in again.

![The page after looking at a backup](images/backup.jpg)

## Moving to another computer

1. On the old computer, [make a backup](#make-a-backup) with a password. For the teams, matches and results too, press **Save Copy of Database** in
   **Setup → Settings**.
2. [Install Galaxia](installing.md) on the new computer, and open Galaxia Field and Galaxia FMS.
3. Close Galaxia on the old computer. Two field computers on one network confuse the devices and the radios.
4. On the new computer open the same page, choose the file, type its password, and press **Look at the backup**. It shows what is in the file,
   what would go away here and what is left to do by hand. Nothing has changed yet.
5. Untick what you do not want, and press **Replace what is here**.
6. Do what **Left to do by hand** says. It always has: choose the network adapter in Galaxia Field and choose the mode once, so that the
   computer gets the field's address and the switch and radio are set; let the phones join again; try every sensor and
   stop once.

Everybody signs in again. Until you have tried them, do not rely on the field's stop buttons.

A new field without accounts is restored at the computer itself. Afterwards an admin can restore from any computer. Parts that move are
locked after a restore.

## What travels

| | File with a password | File without |
|---|---|---|
| Accounts, their roles, and who may open which pages | Yes | Yes, but they need a new password |
| Accounts' passwords and the admin password | Yes, locked | No |
| Devices, with their names and places on the map | Yes | Yes, but each is let in again |
| [Field profiles](help/glossary.md#field-profile), [bindings](help/glossary.md#binding), lights, automations, moving parts, practice drills | Yes | Yes |
| Settings, the field's name and what its setup guide remembers | Yes | Yes |
| Passwords and keys in the settings (access point, switch, OBS, The Blue Alliance, Nexus) | Yes, locked | No |
| Webhooks: an address can be a secret by itself | Yes, locked | Their names only |
| Games you added or changed | Yes | Yes |
| The robot's [batteries](batteries.md), and what each one did | Yes | Yes |
| The [journal of the robot's code](code-journal.md), with its notes and the names in it | Yes | Yes |
| Field app: switch, radio, modes, devices' Wi-Fi, laptops that may reach the robot | Yes, its passwords and Wi-Fi keys locked | Yes, without those |

Never in the file, whatever it is protected with:

- **Tokens, sign-ins, invites and keys.** API tokens, the field app's token, phones that are signed in, robot keys and the
  key of the field's certificate each belong to one computer, and the new one makes its own. **So phones join again with
  the QR code** on Setup → Accounts, and programs need a new API token.
- **The camera computers' keys.** The FMS does not have them. The secret half is on each camera computer and the list of
  those let in is on the computer that collects the pictures. Moving the FMS does not touch the cameras. When the computer
  that collects the pictures is replaced, press *Let it in* once for each camera computer on its cameras page.
- **What belongs to the computer**: its network adapter, serial ports, the paths to programs, the shared folder, and whether
  the sign-in page and robot access are on. A device's tests do not count on the new computer either.
- **The event and what was measured.** Teams, matches, results, practice runs with each driver's progress, and measurements are in
  **Setup → Settings**, **Save Copy of Database**.
- **Files.** Radio firmware, match logs, recordings and the programs, and beside the database the notices (`notices.json`) and
  the answers of the first evening (`first-try.json`). Copy these with Galaxia closed.

Commands that somebody added for the switch or the SCC are written in the open. Do not put a password in them.

## What a restore does to what is here

It replaces, part by part; it does not mix. An account or device that is here and not in the file goes away, and the page
says which before you agree.

- Whoever restores keeps their own account and stays signed in. Everybody else signs in again.
- A restore after which nobody could sign in as an admin is refused.
- Without the file's password, an account that has the same name here keeps the password it has here.
- With playoff alliances already made, the playoff type stays as it is.
- Teams, matches and results are not touched.

If anything fails, nothing changes in the FMS.

The page lists who would get another role or more rights, which admins the file brings, and whether it opens pages to
everybody. Read that list when the file came from somebody else. API tokens made on this computer go on working after a
restore, and the page names them.

## Going back

Before each restore Galaxia copies all that it replaces, with the passwords, to `db/backups/…_before_restore.galaxia-field.json`
beside the event's database, and the field app keeps its old profile beside the new one. **Go back** on the page restores a
copy. The newest five are kept and older ones deleted. A game that came with a backup stays after going back.

These copies stay on the computer and are **not** locked, like the database beside them. The page for uploading does not
take them. Do not send them to anybody; to give the field to somebody, make
a backup with a password. Delete the copies before you give the computer away.

## If it does not work

| What it says | What to do |
|---|---|
| "The field app is not running on this computer" | Open Galaxia Field and try again, or tick **Make it without the field app's setup** |
| "A match is in progress or not committed yet" | On **Match play**, commit the match or press **Discard results** |
| "That is not the file's password, or the file was changed after it was made" | Type the password again. A file that somebody changed cannot be used |
| "This backup was made by a newer Galaxia" | [Update](setup/updating.md) this computer first |
| "This is not a field backup made by Galaxia" | Choose the file that ends in `.galaxia-field.json`. A saved database (`.db`) goes back under **Setup → Settings** |
| "This is a copy Galaxia kept before a restore" | Use **Go back** on the computer that made it, or make a backup there |
| "Nobody could sign in as an admin afterwards" | Give the file's password. If it has none, [make your own admin account](accounts.md) here first, and restore while signed in with it |
| "The field app's setup cannot be restored" | Nothing was changed. Do what it says, or untick that part |

## How the file is protected

The file is JSON that you can read, apart from what is locked. The lock is AES-256-GCM with a key made from the password by
PBKDF2-SHA256 with 600,000 rounds. The readable part is signed with it, so a file with a password that somebody changed is
refused. A file without a password can be changed by anybody who has it: restore only your own.

Somebody who has the file can guess passwords as fast as their computer goes, so use a long one.

## When the database is damaged

A power cut can damage `event.db`, the file with the event. Galaxia FMS then does not start. It says "Galaxia FMS cannot start", and names the file and the
folders with earlier copies. A copy is made in `db\backups` after every match that is committed, and in `before updates` at each update.

1. Close the message.
2. Open the folder it names. For an installed Galaxia that is `C:\ProgramData\Galaxia`.
3. Rename `event.db`, for example to `event-damaged.db`. Do not delete it.
4. Copy the newest file from `db\backups` into that folder, and rename the copy to `event.db`.
5. Start Galaxia FMS. You should see your teams, and the matches up to the last one in that copy.

If there is no copy, Galaxia FMS starts with an empty event after step 3. The same text is in `galaxia-fms.log` in that folder.

Next: [Updating and going back](setup/updating.md), or [Something is wrong](help/index.md).
