---
title: Setting up a new field step by step
description: The six steps in Galaxia FMS for a new field, from its name and the first account to a device and a match without robots.
---

# Setting up a new field

This page is for whoever sets up Galaxia FMS for the first time. The FMS leads through everything a new field needs, in order: its name, the
first account, a phone, a device, something that happens by itself, and a match without robots.

> [!NOTE]
> **Tried in simulation only.** The steps were done with a simulated device, and not yet with a real phone and a real board on a real
> field. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>

## What you need

- Galaxia [installed on the field computer](installing.md), and Galaxia FMS open on it. To try the steps at home, start the FMS [without a
  field](start/try-it.md).
- Half an hour. A phone with [the Galaxia app](app.md) and a board for the first device if you have them: both steps can be left out, or
  done with a simulated device.

## The steps

1. **At the field computer**, open **Setup → Set up step by step**, or `http://localhost:8080/setup/guide`. The home page offers it too, until every
   step is done or left out.

    You should see "Set up this field" and six steps, with **Next** at the first.

2. Do the step that says **Next**. When it is done it says **Done**, and the next one opens.

![The six steps: four are done, one is left out, and the match without robots is next](images/setup-guide.jpg)

| Step | What you do | It is done when | More |
|------|-------------|-----------------|------|
| 1. Name the field | Type a name, or keep the one that is there, and press **Save the name** | You saved a name | [Accounts](accounts.md) |
| 2. Make the owner's account | Your name, a username, a password of at least 8 characters, **Make the account** | There is an account with the admin role | [Accounts](accounts.md) |
| 3. Connect a phone | Join the field's Wi-Fi, scan the code with the Galaxia app and sign in | Somebody is signed in with the app | [The phone app](app.md) |
| 4. Add the first device | Choose a ready-made device and build it, or press **Use a simulated one** and choose one. Then **Set it up**, **Let it in and make it blink**, and **Next** | A device was let in | [Devices](devices.md#field-electronics) |
| 5. Let something happen by itself | Press **Set this up** on one of those that fit your device. The Automation page opens: press **Add** there | The chosen game has an [automation](help/glossary.md#automation) that is on | [Automation](automation.md) |
| 6. Play a match without robots | Clear the field, press **Play it now**, and say yes | The match ran to its end. One that was aborted does not count | [Automation](automation.md) |

> [!WARNING]
> The match of step 6 is a real one for the field: lights, sounds and moving parts work. Only the robots are left out. Everybody has to be off the field
> until it has ended. The stop for moving parts is on **Field control**, and **Abort match** is on **Match play**.

**After the match,** open **Match play** and press **Discard results**. Until then the field cannot load the next match.

You should see "... is set up." at the top of the page.

## Good to know

- You can stop at any time. What is done is read from the field itself, so the page goes on where the field is, also if you did a step
  without it.
- **Not now** leaves a step out, and **Put it back** takes that back. The name cannot be left out.
- The pages a step leads to have a line on top, with **Back to the steps**. It is only in the browser tab that you came from.
- After step 2 the FMS asks for a login. Displays, results and cameras stay open to everybody on the network.
- If you typed the field's address in the app, compare the check code with the one in step 3. If the app shows another one, somebody else answers
  in this field's name: do not sign in.
- The page opens for admins, mentors and technicians. Steps 1 to 3 take an admin. All three can do steps 4 and 5. Step 6 takes an admin or a
  mentor. The page says "An admin or operator" there, but an operator cannot open it.

## If it does not work

| What you see | What to do |
|---|---|
| "Until the field has an owner, only its own computer can do this." | You opened it from another device. Go to the field computer, or make the owner's account here with the setup code that the field computer shows on **Setup → Accounts** |
| The phone does not find the field | It has to be on the field's Wi-Fi, without a VPN. More in [the phone app](app.md) |
| Step 4 says that a device is connected and waiting | Press **Let it in**. It counts only after that |
| Step 5 offers nothing | No device that is let in fits a ready-made automation. Press **See all of them**, or add a stack light as a simulated device |
| Step 5 was done, and is open again | Automations belong to one game, and the field now plays another one |
| Step 6 is not done after the match | It was aborted. Discard the result on **Match play**, and press **Play it now** again |

## Next

- [Invite the others](accounts.md) and give each a role.
- [First evening on the real field](first-try.md), before a robot drives.
- [The order of setting up a field](setup/index.md), for what comes before and after this page.
