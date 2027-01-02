---
title: Setting up a field, in order
description: The order in which to set up a practice field with Galaxia, from two computers to the first match without robots, as a checklist with links.
---

# Setting up a field, in order

This is the way from nothing to a field that is ready, for a mentor or student who sets it up for the first time. Each step says what
you should have before you go on, and links to the page with the details.

> [!TIP]
> **Nothing bought yet?** Try Galaxia first, on one computer and without a field: [Try it on one computer](../start/try-it.md).

> [!NOTE]
> Most of Galaxia has been tried with simulated fields, robots and devices, and only parts of it on a real field. So go in this order, and
> do step 7 before anybody drives. Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>

## 1. Get the equipment

- [ ] Two Windows computers. The **field computer** runs the field and the matches. The **driver station computer** is the one a robot
  is driven from.
- [ ] A [managed switch](../help/glossary.md#managed-switch), a [field radio](../help/glossary.md#field-radio) from Vivid-Hosting, and a Wi-Fi [access point](../help/glossary.md#access-point) for phones and field
  devices. Which ones, and which cable goes where: [The field's network](../network/index.md).
- [ ] The robot, with its radio.

Without a managed switch and field radio, Galaxia still runs matches on [one ordinary network](../field-network.md). Steps 3 and 4 are then
other ones: follow that page.

## 2. Install the programs

- [ ] `galaxia-field-setup.exe` on the field computer, then `galaxia-ds-setup.exe` on the driver station computer: [Installing on
  Windows](../installing.md).

**You should have:** Galaxia Field open on the one computer, and Galaxia Driver Station on the other.

## 3. Set up Galaxia Field

- [ ] The cables are in the switch.
- [ ] The questions are answered. Galaxia Field asks them the first time it opens, seven short pages. **Setup guide** on the **Setup** tab opens them
  again:

| | It asks for | Good to know |
|---|---|---|
| 1 | The field's name, and the network adapter whose cable goes to the switch | The computer gets the address 10.0.100.5 on it |
| 2 | Which switch, and its address | **Identify the switch** tries it |
| 3 | Nothing: it shows which cable goes into which port | Other ports? Change them in **Setup**, **Switch ports**, not the cables |
| 4 | Your team number, the robot's 6 GHz Wi-Fi key and the field radio's password | It says **ready** for each mode whose radio firmware it has found |
| 5 | Nothing: it shows the Wi-Fi for field devices and phones | See the warning below |
| 6 | The firewall | The setup program did it already. Pressing it again does no harm |
| 7 | An admin password for the FMS | You can leave it: the accounts of step 5 below do the same job better |

> [!WARNING]
> The Wi-Fi name and password on page 5 are the same in every Galaxia, and anybody can read them here. Choose your own password for that
> Wi-Fi, and put the same one into each field device.

The radio's firmware comes from Vivid-Hosting, not with Galaxia. Put its files (`.img.enc`) into the folder `firmware` in
`C:\ProgramData\Galaxia`, or choose them on the **Radio** tab. The modes, the radio and the switch are explained in
[FMS mode and normal mode](../network/modes.md).

**You should have:** on the **Field** tab, no problem left in the list at the top, apart from those that only go away in step 4.

## 4. Open FMS mode

- [ ] No robot is enabled.
- [ ] In **Setup**, **Switch ports**, each number is the port its cable is really in. A mode change sets the ports from that list, and a
  wrong number can cut off a driver station.
- [ ] On the **Field** tab, **What changes?** under [**FMS mode**](../help/glossary.md#fms-mode) shows what you expect. It only shows, and changes nothing.
- [ ] Hold the button of **FMS mode** for a second, and wait. The radio may get new [firmware](../help/glossary.md#firmware), which can take some minutes. Do not unplug
  anything.

**You should have:** the words "FMS mode is ready", and Galaxia FMS open. Every other computer, tablet and phone of the field opens it
at `http://10.0.100.5:8080`.

## 5. Name, accounts and the first device

- [ ] In Galaxia FMS on the field computer: **Setup → Set up step by step**. It leads through the name, the owner's account, a phone, a first
  device and a first automation: [Setting up a new field](../new-field.md).
- [ ] The game is chosen, in **Setup → Settings**.
- [ ] The others have accounts: [Accounts](../accounts.md).

Until there is an account, everybody on the field's network can control the field.

**You should have:** five of the six steps with **Done** or **Left out**.

## 6. Play a match without robots

- [ ] Everybody is off the field.
- [ ] The last step of the same page: **Play it now**. The field plays a whole match, with every robot bypassed.
- [ ] Afterwards, **Discard results** on **Match play**.

**You should have:** all six steps done. The field runs matches.

## 7. The first evening with a robot

- [ ] **Setup → First evening** leads through the first try with the robot, in an order in which every stop is tried before somebody
  drives: [First evening on the real field](../first-try.md).

> [!WARNING]
> Galaxia's stops go through the network, so they are an extra stop. Keep the robot's main breaker within reach. In normal mode the
> Driver Station's space bar stops the robot, and the field's stops do nothing to it: they reach a robot only in FMS mode with the FMS in
> control ([Stopping a robot](../run/stops.md)). In a match in FMS mode do not count on it:
> [WPILib](https://docs.wpilib.org/en/latest/docs/software/firstdriverstation/first-driver-station-introduction.html)
> says the Driver Station ignores it, and that is untried with Galaxia.

## Then

- [ ] A copy of the whole field, in one file: [Back up a field and move it](../backup.md).
- [ ] [Updating and going back](updating.md), when a newer version is out.
- [ ] [The handbook](../handbook.md), for an evening at the field.
- [ ] [Build your field's electronics](../electronics/index.md), and [the cameras](../cameras.md), when you want them.

## If you are stuck

| Where | Look here |
|---|---|
| A setup program does not go on | [Installing: if it does not work](../installing.md#if-it-does-not-work) |
| Galaxia Field names a problem | Press the button beside it, or read [When a change fails](../network/modes.md#when-a-change-fails) |
| The FMS says the computer does not have the address 10.0.100.5 | The cable to the switch is out, the switch is off, or Galaxia Field has not switched to a mode yet. It gives the computer that address |
| A step of the guide does not get done | [Setting up a new field](../new-field.md#if-it-does-not-work) |
| A computer has Linux or is a Mac | [What runs there](linux-and-mac.md) |
| Anything else | [Something is wrong](../help/index.md) |
