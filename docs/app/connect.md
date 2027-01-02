---
title: Connect to a field
description: Connect the Galaxia app to your field with a QR code or an address, compare the check code, look around in the demo field, and what to do when nothing answers.
---

# Connect to a field

This page is for everybody who has the app on a phone and wants to use it at a field. It takes about a minute, once for each
phone and field.

**You need** the app ([Get the app](get.md)), the field computer with Galaxia running, and the phone on the field's Wi-Fi.
No internet is needed. If the phone asks whether to stay on a Wi-Fi without internet, say yes.

## With a code

This is the safe way: the code also tells the phone how to recognise your field.

1. Get a code in front of you.

     - **The first person:** on the field computer, open `http://localhost:8080/setup/users`. That is **Setup → Accounts**.
        The code is under **Or use your phone**. The first account is the field's admin.
     - **Everybody else:** an admin makes an invitation, on **Setup → Accounts** under **Invite someone**, or in the app under **More → Invite
        people**.

1. In the app, press **Scan the field's code**. The phone asks for the camera: allow it.
    You can also point the phone's own camera at the code, and it offers to open Galaxia.
1. The phone may ask whether Galaxia may find devices on the local network. **Allow it**, or the app cannot reach the field.
1. The app shows the name of the field and its address. With an invitation it also says your role.

     - First person: press **Add this field**. Choose a name for the field, a user name and a password, then press **Create the admin
        account**.
     - Invited: choose a user name and a password, then press **Create my account**.

1. The app opens on the screen for your role. The red **Stop** bar is now at the bottom, if your account may stop robots.

> [!IMPORTANT]
> Whoever has the code of the first account can take the field, so do not show it around. It changes each time Galaxia starts.

## With the address

![Two phone screens. Fields: the button Scan the field's code, a box for the address and the button Connect. Sign in: the field is found, nobody owns it yet, and the button Set up this field](../images/app/connect.jpg)

1. On the first screen, wait a few seconds. A field on the same Wi-Fi often shows up by itself under **Add a field**: press it. Otherwise
    type the address of the field computer, usually `10.0.100.5:8080`, and press **Connect**.
1. The app shows a **check code**, 16 letters and digits. Compare it with the **Check code** on the field's own **Setup → Accounts** page. If it is
    another one, stop: another computer is answering in your field's place.
1. Then choose:

     - You have an account: type your user name and password, and press **Sign in**.
     - You have an invitation: press **I have an invitation code** and type it. It has 8 letters and digits.
     - You have neither: press **Ask for an account**. An admin has to approve it before you can sign in.
     - Nobody owns the field yet: press **Set up this field**. The setup code is on the field computer, at the address in step 1 above.

## Why there is a check code

Between the phone and the field everything is encrypted. A field has no internet, so no authority can confirm its certificate, the
file with which a computer proves who it is. Your field makes its own. The QR code carries the fingerprint of that certificate. From then on
the app talks to that computer and to no other, also if another one takes its address.

If you typed the address, the app believes the first computer that answered. The check code is how you check that it was yours.
[More about it](../accounts.md#encrypted-sign-in).

When a field gets a new certificate, for example on a new computer without its old files, the app says **This is not the field you
joined, or it has a new certificate**. Scan the code on **Setup → Accounts** again, on the field's own screen.

## Where the app opens

| Your role | First screen |
|---|---|
| Programmer | **Programming** |
| Driver | **Practice**, or **Field** when the field is used for an event |
| Scorer, referee | **Score** when the field is used for an event |
| Everybody else | By what the field is used for: **Programming**, **Practice** or **Field** |

What the field is used for is chosen on a computer, at the bottom of [Galaxia's first page](../practice.md#what-the-field-is-used-for). With the tabs it is the same: for programming and practice they are
**Field**, **Practice**, **Programming**, **Score** and **More**; for an event **Field**, **Match**, **Score**, **Event** and **More**.

## More than one field

**More → Change field** lists the fields this phone knows. Each has its own accounts. With more than one, the name and colour of the field you are
on stand above the **Stop** bar. A field is known by its id and its certificate, not by its address: if another field answers, the app says so and sends it
nothing.

## Look around without a field

On the first screen, scroll down and press **Look around without a field**. You get a field with made-up matches and a robot that drives by itself, and
every tab works. Nothing is sent anywhere, and the stop there stops nothing. **Leave**, above the stop bar, ends it. The button is
there while the app is connected to no field.

**Practice stopwatch**, below it, is for real practice without a field: [Coaching from the phone](../app-practice.md#the-stopwatch-with-no-field).

## If it does not work

When nothing answers, the app says why as far as the phone can tell, and keeps trying. You do not have to press again once it is put right.

| The app says | What to do |
|---|---|
| **The phone is on no Wi-Fi** | Join the field's Wi-Fi |
| **Galaxia may not use the local network** | Press **Open Settings** and turn on **Local Network**. iOS asks only once |
| **A VPN is on on this phone** | Turn it off, or let it leave the field's network alone |
| **This phone may be on another Wi-Fi than the field's** | Join the field's Wi-Fi. At the field, the phone's own address begins like the field's |
| **The Galaxia on the field's computer is too old for this app** | [Update Galaxia](../setup/updating.md) on the field computer |
| **Is Galaxia running on the field's computer, ...?** | Look there: Galaxia has to be open, and Windows must let it answer on private networks |
| **This is not an address** | Write it as four numbers and a port, such as `10.0.100.5:8080` |
| **Too many tries. Wait a minute.** | Wait, then type the password slowly. An admin can set a new one |

The field is not listed by itself, but typing its address works? Some access points do not pass on what computers announce. Nothing is
wrong; the app remembers the field from now on.

## Where next

- [What the app can do](everything.md)
- [Accounts](../accounts.md): roles, invitations for a whole team, a lost phone
