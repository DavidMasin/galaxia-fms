---
title: Signing in from an app
description: How an app lets people sign in to a Galaxia field with their own account, and what an app must take care of.
---

# Signing in from an app

This page is for somebody who writes an app in which **people** sign in with their own account of the field. A program that
is no person, such as a scoreboard, needs none of this: it uses an [API token](index.md#signing-in).

> [!NOTE]
> **Tried in simulation only.** The steps here were run against the FMS on one computer, not on a real field.
> Tell us how it went: [open an issue](https://github.com/Galaxia5987/galaxia-fms/issues).

## Sign in

1. Ask which field this is. It needs no login:

    ```bash
    curl http://10.0.100.5:8080/api/v1/field
    ```

    The `id` stays the same for as long as the field exists. Keep each sign-in beside the `id` of its field, and never send a
    token to a field with another one: an account of one field means nothing on another.

2. Send the username and the password, with a name for the device, which people see in the list of their sign-ins:

    ```bash
    curl -X POST -H "Content-Type: application/json" http://10.0.100.5:8080/api/v1/auth/login \
      -d '{"username": "<username>", "password": "<password>", "device": "Pit tablet"}'
    ```

    The answer has the `token`, the `account` with its `permissions`, and the `field`. The token is given this once. Keep it
    where the system keeps passwords, and do not keep the password.

3. Send the token with every request, as `Authorization: Bearer <your token>`. The WebSockets take the same header. A browser
   cannot set it on a WebSocket, so this is for an app and not for a web page.

4. Show only what the account may do. `permissions` lists it, and `/api/v1/roles` has a name for each permission. The FMS
   checks every request itself, so hiding a button is for the person and not for safety.

5. Sign out with `POST /api/v1/auth/logout`. It answers `204`, and the token stops working at once.

A sign-in ends by itself after 90 days without use. It also ends when the person signs the device out, when an admin gives
the account a new password or turns it off, and when the account was made for an evening that is over. The answer is then
`401`: ask the person to sign in again.

## Other ways in

| The person has | Route |
|---|---|
| An invite, as a code or a QR code | `POST /api/v1/auth/invite` says what it is for, `POST /api/v1/auth/join` makes the account and signs in |
| Nothing yet | `POST /api/v1/auth/request` asks for an account, if the field allows it. It can do nothing until an admin lets it in |
| A new field without accounts | `POST /api/v1/auth/setup` makes the first account. Away from the field's own computer it needs the setup code shown there |

What to send is in the [reference](reference/sign-in.md).

## If it does not work

- **`401` with "Invalid login credentials."**: the username or the password is wrong.
- **`429`**: too many wrong passwords. Wait a minute. Do not try again by yourself in the meantime.
- **`403` on a request**: the account may not do this. The sentence in the answer names the roles that may.
- **`421`**: the app asked by a name that is not the field's. Use its address.

## What to take care of

- On a field's Wi-Fi, plain HTTP sends passwords readable to others. The FMS answers HTTPS on the same port with a
  certificate of its own, which no system trusts by itself. Compare its hash with the one in the QR code of **Setup →
  Accounts** and accept no other, as [Encrypted sign-in](../accounts.md#encrypted-sign-in) explains.
- A stop button in an app is an extra stop. It needs the network and the FMS. Say so beside it.

Next: [the routes for signing in and accounts](reference/sign-in.md), or [what each role may do](../accounts.md#roles).
