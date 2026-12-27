# Accounts

Each field has its own accounts. They are kept in the database of the field's own computer, so they work without
internet, and an account of one field means nothing on another. The app signs in with them, and so do the FMS's pages.

## The first account

Until there is one, every page is open to everybody on the field's network, and the home page says so.

1. On the field's own computer, open http://localhost:8080/setup/users (Setup → Accounts).
1. Make the account there, or scan the code beside the form with the app. The setup code in it is only shown on that
   computer and changes when the FMS starts again: being on the field's Wi-Fi is not enough to take the field.
1. Choose whether control needs a login. It does unless you turn that off: Match Play, the panels and Setup then ask for
   an account, while displays, overlays, cameras and results stay open. The app asks who you are either way.

![The first account, on the field's computer](images/accounts-first.png)

The field app on the same computer keeps working: the FMS leaves it an API token in this user's own folder
(`%LOCALAPPDATA%\Galaxia\private` on Windows), where no shared folder reaches. If the FMS's database is not
beside its program, put a token in the field app's Setup instead.

## Letting people in

- **Invite** (Setup → Accounts): choose a role and get a QR code. They scan it with the app, or type the address and the
  code, and choose their own username and password. An invite makes as many accounts as you say, for as long as you say.
- **They ask**: in the app somebody can ask for an account. It can do nothing until an admin lets it in.
- **By hand**: with a username and a first password.

![An invite](images/accounts-invite.png)

## Roles

| Role | Can |
|------|-----|
| Admin | Everything, including accounts and settings |
| Field operator | Run matches, the practice queue and the displays; stop robots |
| Field technician | Devices, lights and the field's mode; stop robots |
| Scorer | Score matches and correct results; stop robots |
| Referee | Fouls and cards; stop robots |
| Team | Join the practice queue; stop and reach its own robot |
| Viewer | Watch |

An admin can add single permissions to one account. `model/permission.go` is the list that decides.

A phone on Wi-Fi is never the only emergency stop: keep a wired button or the driver stations' own stop at hand.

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

## What it does not protect against

Passwords and tokens travel over plain HTTP inside the field's network. The Wi-Fi's own password is what keeps others
from reading them, so do not use a password here that you use elsewhere.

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
