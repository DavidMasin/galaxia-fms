# Backing up a field and moving it to another computer

Setup → Access → **Back up and move** puts the whole field in one file and restores it, on the same computer or another.

![The page after looking at a backup](images/backup.jpg)

## Moving to another computer

1. On the old computer open **Back up and move**, give the file a password and download it. Write the password down
   somewhere else than with the file: nobody can recover it.
2. Unpack Galaxia on the new computer and start the field app and the FMS, as on the old one.
3. Close Galaxia on the old computer. Two field computers on one network confuse the devices and the radios.
4. On the new computer open the same page, choose the file and press **Look at the backup**. It shows what is in the file,
   what would go away here and what is left to do by hand. Nothing has changed yet.
5. Untick what you do not want, and press **Replace what is here**.
6. Do what the list says. It always has: choose the network adapter in the field app and choose the mode once, so that the
   computer gets the field's address and the switch and radio are set; let the phones join again; try every sensor and
   stop once.

A new field without accounts is restored at the computer itself. Afterwards an admin can restore from any computer. A
restore is refused while a match runs, and parts that move are locked after it.

## What travels

| | File with a password | File without |
|---|---|---|
| Accounts, their roles, and who may open which pages | Yes | Yes, but they need a new password |
| Accounts' passwords and the admin password | Yes, locked | No |
| Devices, with their names and places on the map | Yes | Yes, but each is let in again |
| Field profiles, bindings, lights, automations, moving parts, practice drills | Yes | Yes |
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
  Setup → Settings → Save database.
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

## How the file is protected

The file is JSON that you can read, apart from what is locked. The lock is AES-256-GCM with a key made from the password by
PBKDF2-SHA256 with 600,000 rounds. The readable part is signed with it, so a file with a password that somebody changed is
refused. A file without a password can be changed by anybody who has it: restore only your own.

Somebody who has the file can guess passwords as fast as their computer goes, so use a long one.

## When the database is damaged

A power cut can damage `event.db`. Galaxia FMS then does not start; its log (`galaxia-fms.log` beside the database) says so
and names the newest copy in `db/backups`, where one is made after every match. Rename the damaged file, copy that one to
its name and start again.
