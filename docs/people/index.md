---
title: People and access
description: Who may do what on a Galaxia field - logins are off until you want them, the ten roles in one table, and how people join with a QR code.
---

# People and access

This page is for whoever looks after the field. It shows in a few minutes how logins work, which role to give to whom, and how
somebody gets an account.

> [!NOTE]
> **Tried in simulation only.** Accounts and access have not been used on a real field yet, as far as we know. Tell us how it
> went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

## Logins are off until you want them

A new field has no accounts. Until you make the first one, **every page is open to everybody on the field's network**: they can start a
match, change a score and change the settings. That is fine for an evening where you know everybody on the network. It is not
for a school or an event.

To switch logins on:

1. On the field computer, open `http://localhost:8080/setup/users` (**Setup → Accounts**).
2. Under **Make the first account**, type a name, a username and a password of at least 8 characters. This account is an admin.
3. Leave **Ask for a login to control the field** on and press **Make the account**.

From then on Match play, the panels and Setup ask for an account. Displays, results and the cameras' page stay open, so the TV in the
hall needs no login.

![The page for the first account, with the form on the left and the code for a phone on the right](../images/people/first-account.png)

## Which role for whom

Everybody gets one role. It decides what the account may do, on every computer and phone.

| What | Who may |
|---|---|
| Watch matches, scores and teams | Everybody |
| Run matches | Admin, Mentor, Field operator |
| Run driver practice | Admin, Mentor, Programmer, Driver, Field operator |
| Stop robots | Everybody but Viewer; Team only its own robot |
| Score matches | Admin, Scorer |
| Call fouls and cards | Admin, Referee |
| Correct results | Admin, Scorer |
| Run the practice queue | Admin, Mentor, Field operator |
| Control the displays | Admin, Mentor, Field operator |
| Add and test field devices | Admin, Mentor, Field technician |
| Control the field lights | Admin, Mentor, Field technician |
| Switch the field's mode | Admin, Mentor, Field technician |
| Reach the robot | Admin, Mentor, Programmer, Driver, Field technician, Team (only its own robot) |
| Put code on the robot | Admin, Mentor, Programmer |
| Let computers in to the robot | Admin, Mentor |
| Change the field's settings | Admin |
| Manage accounts | Admin |

- **For your own team:** Mentor, Programmer and Driver. **For guests:** the others.
- An admin can add single things to one person, or take them away, on **Setup → Who can reach what**.
- Keep admins few. An admin can do everything, and make more admins.

## Let somebody in with a QR code

They need the Galaxia app on their phone ([the phone app](../app.md)) and the field's Wi-Fi.

1. Open **Setup → Accounts**. Under **Invite someone**, press the button that fits, such as **Programmer** or
   **Volunteers who score**. It fills in the form.
2. Press **Invite**. A QR code and a code of eight letters and digits appear. They are shown only this once.
3. The other person scans the QR code with the app, or types the address and the code.
4. They choose their own username and password, and are in.

![An invite: the QR code, the address and the code to type](../images/people/invite.png)

The buttons for guests make accounts that stop by themselves at 5:00 in the morning. For a whole team at once, open
**Invite a whole team at once**: it makes one sheet with a code for each name.

**Somebody without the app:** add the account yourself, under **Add an account by hand**. They log in with a browser.

## If it does not work

| What you see | What to do |
|---|---|
| The page says that only the field's own computer can do this | Make the first account on the field computer, at `http://localhost:8080/setup/users` and not at `10.0.100.5` |
| The app says that the code is not valid | It was used up or is too old. Withdraw it under **Open invites** and make a new one |
| "Too many failed logins from this address" | Wait a minute, then try again |
| **Not allowed** | The role cannot open that page. An admin can change the role |
| The only admin forgot the password | [When something is lost](../accounts.md#when-something-is-lost) |

## Where to go next

- [Accounts](../accounts.md): everything about accounts, invites and the encrypted sign-in.
- [Who can reach what](../access.md): rules for computers and phones, and the sign-in page on the Wi-Fi.
- [What Galaxia protects and what it does not](security.md)
- [What leaves the field](privacy.md)
