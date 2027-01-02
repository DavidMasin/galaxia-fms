---
title: Phones, tablets and signing in
description: The Galaxia app does not find the field, a page asks for a login, or a password is lost. What each message means and what to do.
---

# Phones, tablets and signing in

For anybody with a phone or a tablet at the field. The Galaxia app and the pages in a browser both need the field's own Wi-Fi.

> [!WARNING]
> A phone is never the only stop. Without Wi-Fi its stop button does nothing. When the app says **NOT STOPPED**, use the stop at the field.
> The field's stops reach a robot only in FMS mode with the FMS in control. In Normal mode, and while the driver stations are in control, use the
> Driver Station's space bar or the robot's main breaker.

## The app does not find the field

The app says why, as far as the phone can tell, and keeps trying.

| The app says | Do this |
|---|---|
| **The phone is on no Wi-Fi** | Join the field's Wi-Fi, then come back to the app |
| **Galaxia may not use the local network** | Press **Open Settings** and turn on **Local Network**. The iPhone asks only once |
| **A VPN is on on this phone** | Turn the VPN off and try again |
| **This phone may be on another Wi-Fi than the field's** | Join the field's. Phones like to go back to one with internet |
| **Is Galaxia running on the field's computer, ...?** | Open Galaxia FMS on the field computer. If it runs, press **Open the firewall** in Galaxia Field if it offers that |
| **The Galaxia on the field's computer is too old for this app** | [Update](updates.md) the field computer |
| **Something answers at this address, but it is not a Galaxia field** | Check the address. Usually it is `10.0.100.5:8080` |

**Not in the list?** Some routers do not pass on what the app looks for. Scan the code on **Setup → Accounts** of the FMS, or type `10.0.100.5:8080`.

**An Android phone** may leave a Wi-Fi without internet. When it asks whether to stay connected, say yes.

## The app does not trust the field

| The app says | Do this |
|---|---|
| **This is not the field you joined, or it has a new certificate** | The field computer was replaced, or somebody else answers. Scan the code on the field computer's own screen, **Setup → Accounts**. Do not scan one from a chat |
| **Another field answers at this address** | You are at another field, or on its Wi-Fi. Choose the right field in the app |
| **Compare the check code** | Compare it with the one on **Setup → Accounts**. If it differs, do not sign in |

A browser also warns before it opens the `https` address. That is expected: see [Encrypted sign-in](../accounts.md#encrypted-sign-in).

## I cannot sign in

| You see | Do this |
|---|---|
| **Invalid login credentials** | Check the user name and the password |
| **Too many tries. Wait a minute** | Wait. Nobody is locked out for good |
| **The field signed you out** | Sign in again. Your time may have ended, or the password was changed |
| **Your account may not do this** | Ask an admin. They choose your [role](../accounts.md#roles) |
| A sign-in page where there was none | Somebody made the first account. Ask them for yours |

**A lost password:** an admin sets a new one in **Setup → Accounts**.

**The only admin lost the password:** it works only at the field computer, on purpose. See
[When something is lost](../accounts.md#when-something-is-lost). It deletes every account, and nothing of the matches.

**A lost phone:** in **Setup → Accounts**, at its account, press **Sign out everywhere**.

## A page does not open in the browser

1. Is the phone on the field's Wi-Fi? Switch mobile data off for a moment to be sure.
2. Type the whole address, with `http://` and the port: `http://10.0.100.5:8080`.
3. `join.local` and `galaxiafms.local` do not work on every phone and router. The address with numbers does.
4. Does the page open on the field computer itself, at `http://localhost:8080`? If not, [Galaxia FMS does not run](network.md#galaxia-fms-does-not-start).

## Still wrong?

- [The phone app](../app.md) · [Accounts](../accounts.md) · [Tell us](report-a-fault.md)
