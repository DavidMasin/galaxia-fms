---
title: Accounts
description: Make the first account of a field, invite people with a QR code, choose roles, sign in encrypted, and what to do when a password is lost.
---

# Accounts

This guide is for whoever decides who may use the field. Each field has its own accounts. They are kept in the database of the field's own
computer, so they work without internet, and an account of one field means nothing on another. The app signs in with them, and so do the
FMS's pages. In a hurry: [People and access](people/index.md) is the short version.

> [!NOTE]
> **Tried in simulation only.** Accounts have not been used on a real field yet, as far as we know. Tell us how it went:
> <https://github.com/Galaxia5987/galaxia-fms/issues>.

## The first account

Until there is one, every page is open to everybody on the field's network, and the home page says so.

1. On the field's own computer, open `http://localhost:8080/setup/users` (**Setup → Accounts**).
1. Make the account there, or scan the code beside the form with the app. The setup code in it is only shown on that
   computer and changes when the FMS starts again: being on the field's Wi-Fi is not enough to take the field.
1. Choose whether control needs a login. It does unless you turn that off: Match play, the panels and Setup then ask for
   an account, while displays, overlays, cameras and results stay open. The app asks who you are either way.
   What stays open is listed under [What is open without a login](people/security.md#what-is-open-without-a-login).

![The page for the first account: the form on the left, and on the right the setup code to scan with a phone](images/people/first-account.png)

The field app on the same computer keeps working: the FMS leaves it an API token in this user's own folder
(`%LOCALAPPDATA%\Galaxia\private` on Windows), where no shared folder reaches. If the FMS's database is not
beside its program, put a token in the field app's Setup instead.

## Letting people in

- **Invite** (Setup → Accounts): choose a role and get a QR code. They scan it with the app, or type the address and the
  code, and choose their own username and password. An invite makes as many accounts as you say, for as long as you say.
  **For an evening**, one of the buttons above the form fills it in for volunteers, a team or visitors: their accounts
  then stop by themselves at 5:00, and nobody has to remember to remove them.
- **A whole team at once**: write the names, one on each line, and press **Make the sheet**. Each person gets a card with a QR
  code of their own, to print or to scan from the screen. The codes are shown only this once; one that got lost is withdrawn
  under Open invites and made again. Admins and mentors are invited alone, since a sheet goes round.
- **They ask**: in the app somebody can ask for an account. It can do nothing until an admin lets it in.
- **By hand**: with a username and a first password.

![An invite: the QR code, and beside it the address, the code to type and the field's check code](images/people/invite.png)

## Roles

| Role | Can |
|------|-----|
| Admin | Everything, including accounts and settings |
| Mentor | Run an evening of the team: practice and matches, devices, lights, displays and the field's mode; the robot and its code; let computers in to it; stop robots |
| Programmer | Work on the robot's code: the robot, its code, the field's sensors; run driver practice; stop robots |
| Driver | Run driver practice; watch the robot; stop robots |
| Field operator | Run matches, driver practice, the practice queue and the displays; stop robots |
| Field technician | Devices, lights and the field's mode; reach the robot; stop robots |
| Scorer | Score matches and correct results; stop robots |
| Referee | Fouls and cards; stop robots |
| Team | Join the practice queue; stop and reach its own robot |
| Viewer | Watch |

The first three below an admin are for the people of one's own team. A button above the forms on Setup → Accounts fills each in.
A programmer uses the lamps and sensors on the Programming page, and cannot move a part of the field. A mentor cannot make
accounts or change settings, since whoever makes accounts could make themselves an admin.

An admin can add single permissions to one account, or take single ones of its role away, on Setup → Who can reach what
([access.md](access.md)). [`model/permission.go`](https://github.com/Galaxia5987/galaxia-fms/blob/main/model/permission.go) is the list that decides. The internet, the shared folder and the field's
computers are decided for each device instead.

**Let computers in to the robot** is an admin's and a mentor's, until you tick it for somebody else. A team's account cannot
have it. See [A new computer to the robot](joining.md). How long a programmer's own laptop is remembered is chosen under
Setup → Accounts, This field: every evening asks again, unless you choose longer.

## When an account ends

A quarter of an hour before, a line on top of Galaxia's pages says so, to that person and to whoever manages the accounts, who
gives one more hour with one press. An account that ends stays in the list. A laptop that was let in as that person's own
then has a quarter of an hour left, with [a warning of its own](access.md#when-a-computers-time-ends).

> [!WARNING]
> A phone on Wi-Fi is never the only emergency stop. Keep a wired button and the robot's main breaker within reach. The Driver Station's
> own stop (Enter disables, the space bar E-stops) is the first one in normal mode and in **FMS mode, driver stations in control**, where
> Galaxia's stops do nothing to a robot. In a match connected to the FMS, WPILib's guide says, the Driver Station ignores those keys; that
> was not tried with Galaxia.

## Finding the field

The FMS answers to `galaxiafms.local` on every network it is on, and is announced as `_galaxia-fms._tcp`, which the app
looks for. Both use multicast DNS (Bonjour), which some access points do not pass on between devices; the address
`10.0.100.5:8080` and the QR codes work regardless.

## When something is lost

- **A password**: an admin sets a new one, which signs the account out everywhere.
- **The only admin's password**: close the FMS and start it once with `galaxia-fms -forget-accounts` on the field's
  computer. It deletes every account and the admin password, and nothing of the event; then make the first one again.
  There is no way to do it over the network, on purpose.
- **A phone**: Change → Sign out everywhere on its account. What it had open closes at once.

Restoring a database backup brings back the event and keeps the field's accounts, sign-ins, name and admin password as
they are. A field without any takes those in the backup. To take the accounts to another computer, use
[Back up and move](backup.md).

## Encrypted sign-in

Galaxia answers HTTPS on the same address and port as plain HTTP (`https://10.0.100.5:8080`). No authority on the internet
can vouch for a computer on a field's own network, so the field makes a certificate of its own, once, and vouches for
itself:

- **The app** gets the certificate's hash with the QR code on Setup → Accounts, and from then on talks to nobody else:
  passwords, tokens, stops and everything it shows go encrypted, and a computer that only claims to be this field gets
  nothing. If the address is typed instead, the app believes the first computer that answers there and shows its **check
  code**: compare it with the one beside the QR code.
- **A browser** cannot be told in advance, so it warns before it opens the HTTPS address, once on each computer. The
  login page offers that address when it is opened over plain HTTP from another computer. Accepting the warning believes
  whoever answered, so first compare the certificate the browser shows with the check code on Setup → Accounts: its
  SHA-256 fingerprint starts with the same 16 characters. Displays, field devices and scripts go on with plain HTTP.

The certificate and its private key are in one file, `https-<the field's id>.key`, and in no backup. It is in the folder of
the user who runs Galaxia, not in Galaxia's own, which may be shared on the network: `%LOCALAPPDATA%\Galaxia\private` on
Windows, `~/.config/galaxia/private` on Linux and `~/Library/Application Support/galaxia/private` on a Mac. A service on
Linux without a home folder keeps it as `field-certificate.pem` beside the database.

Galaxia may move to another folder without it, but take the file along to another computer or user. Without it the field
makes a new one, and every phone has to scan the code again and sign in; delete it on purpose if somebody may have copied
it.

## What an address and another site's page may not do

A computer that is let in by its address, from the field app's network map, never manages accounts, invites, API tokens,
the sign-in settings or backups, whatever its role. An address is easily taken, and an account made from it would stay.

Changes that a page of another site asks for are refused, unless they bring a token. The exceptions are a stop and what a
field device sends, so that a stop button made as a web page works from anywhere.

Galaxia answers to an address, to a computer's name alone, and to names of private networks (`.local`, `.internal`,
`.lan`, Tailscale's). A name that somebody on the internet can own is refused, since such a website could otherwise
pass itself off as Galaxia's own page. A proxy with a public name in front of Galaxia has to send the address as `Host`.

## What it does not protect against

Somebody who logs in with a browser over plain HTTP sends the password readable to others on the same Wi-Fi, and so does
the sign-in page of the field's Wi-Fi, if it is used. Use the app or the HTTPS address, and no password here that you use
elsewhere.

The database holds the accounts. If its folder is shared on the network, whoever can open the share can copy them, so
the Accounts page warns about it: share another folder than the one Galaxia runs from. The backups beside the database hold
the accounts too.

A program on the field's own computer that passes requests on from elsewhere, such as a tunnel, must add
`X-Forwarded-For` to them. One that hides it and asks for `localhost:8080` looks like somebody sitting at the field.

While watching is open, a camera program may also report its cameras without a login, so that recordings keep working:
somebody on the network could make the cameras page list a camera that is not there.

## For programs

[openapi.yaml](openapi.yaml) describes the routes under `/api/v1/auth`, `/api/v1/accounts`, `/api/v1/invites`,
`/api/v1/audit` and `/api/v1/field`. `/api/v1/field-app/…` passes a written list of the field app's routes on to it
(`web/field_app_proxy.go`). A program that is not a person uses an API token.

## Where to go next

- [Who can reach what](access.md): rules for computers and phones, and the sign-in page on the Wi-Fi.
- [What Galaxia protects and what it does not](people/security.md)
- [What leaves the field](people/privacy.md)
