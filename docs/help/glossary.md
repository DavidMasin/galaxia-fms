---
title: Glossary
description: The words on this site and on Galaxia's screens, each in one or two simple sentences, from A-stop to WPA key.
---

# Glossary

For everybody who meets a word they do not know. Each word has one meaning on this site; where it has two, both are here.

**Five to know first:** [FMS](#fms), [FMS mode](#fms-mode), [Normal mode](#normal-mode), [field computer](#field-computer) and
[driver station computer](#driver-station-computer).

## A

### Abort match

A button on **Match play** that stops every robot on the field at once, in FMS mode. It never asks first. In [Normal mode](#normal-mode), and while the driver stations are in control, it stops none: press the space bar at the Driver Station.

### Access point

The device that makes a Wi-Fi network. A field has two: the [field radio](#field-radio) for the robots, and an ordinary Wi-Fi router for phones, tablets and field devices.

### AdvantageScope

A free program that shows a robot's values and log files as graphs and in 3D. Galaxia's recordings can be downloaded for it.

### Alliance

The teams that play together in a match, red or blue.

### API token

A long password for a program, not for a person. It lets that program use Galaxia. It is made on **Setup → Accounts**. Keep it secret.

### Arena

In the source code: the part of Galaxia FMS that holds the match, the clock and the robots. On the field itself people say "the field".

### A-stop

A button that stops one robot for the autonomous part only. It drives again when autonomous ends. In Normal mode, and while the driver stations are in control, there is no A-stop. Compare [E-stop](#e-stop).

### Automation

A rule that makes the field do something by itself, such as light a lamp when a goal is full. It can never start a match or enable a robot. See [What the field does by itself](../automation.md).

## B

### Binding

The rule that joins a device to the match: "when this beam is broken, count one for red". **Setup → Field electronics** makes them in simple words and calls them [jobs](#job).

### Bitrate

How much data a film or a stream uses each second. A higher one looks better and needs a faster internet connection.

### Blur

Covering a part of a camera's picture, or faces, before a film leaves the computer. See [Blur](../blur.md).

### Break-beam

A sensor of two parts that face each other. It notices when something passes between them. Used to count game pieces.

### Breakdown

The rows on the final score screen that say where the points came from.

### Brownout

The robot's voltage falls so low that its controller holds the motors off for a moment. Mostly a tired battery or a loose cable.

### Bucket

A place for files at a cloud storage company. The films for [DogLog](#doglog) go into one, if you set that up.

### Bypass

Leave one station out of the match. Its robot stays disabled, and the match starts without waiting for it.

## C

### Camera program

`galaxia-camera`. It runs on each computer with cameras, sends their pictures to the driver station computer, and records there.

### Camera setup page

The page of the camera program on each computer with cameras (`http://localhost:8793`), where you choose that computer's cameras.

### Cameras page

The page with all cameras, live and recorded (`http://localhost:8791` on the driver station computer).

### CANivore

A box by CTR Electronics that gives a robot one more CAN bus over USB.

### Certificate

What a computer shows to prove who it is, before anything secret is sent to it. Each field makes its own.

### Channel

One input or output of a field device: one button, one beam, one light.

### Check code

Sixteen characters that stand for the field's [certificate](#certificate). If they are the same on the phone and on the field computer's own screen, the phone talks to the right computer.

### Clip

One short film of a moment, saved to send to somebody. See [Clips to share](../clips.md).

### Commit (code)

To save a state of the robot's code in Git, so that you can come back to it.

### Commit (result)

To confirm the score of a match so that it counts. **Commit and post** also shows it on the displays and brings the next match.

### Counter

A device input that counts by itself and sends the total, so that nothing is lost when the Wi-Fi drops for a moment. Also an [element](#element) of a game that counts.

### Cue

A moment in a match that plays a sound or starts something, such as "20 seconds left".

## D

### Data folder

The folder with Galaxia's settings, matches and logs, apart from the programs. An update does not change it.

### Demo field

A made-up field inside the phone app, to look around without a real one. Its stop stops nothing.

### Deploy

To put robot code on the robot.

### Derived value

In a game file: a value that Galaxia works out from others, such as a bonus.

### DevKit

A small board with an ESP32 chip and a USB socket, ready to plug in.

### DHCP

The way a network gives each computer its address by itself. In FMS mode a station's port does this. An address typed in by hand gets in its way.

### Display

A screen that only shows: for the audience, for the pits, on a team's station. Compare [panel](#panel).

### DogLog

Software that logs a robot's values, and a company's service for looking at those logs. Galaxia can send its recordings there. See [DogLog](../doglog.md).

### DogLog Studio

DogLog's page for looking at runs, with graphs and films beside each other.

### Drill

A driver practice exercise with a goal, such as ten cycles as fast as you can. See [Drills](../practice.md#drills).

### Driver Station

The program by FIRST that drives a robot: the FIRST Driver Station, or the older FRC Driver Station. Not the same as [Galaxia Driver Station](#galaxia-driver-station).

### Driver station computer

The Windows computer that a robot is driven from. It runs the Driver Station, and Galaxia Driver Station beside it. On screens and in older guides: driver station PC, or DS PC.

### Dry run

Playing through something without hardware. For automations it is **Try without hardware**. Compare [rehearsal](#rehearsal).

## E

### Element

One thing that can be scored in a game file: a count of balls, a climb, a switch.

### Enable

To let a robot move. In FMS mode Galaxia does it when a match starts. In Normal mode the driver does it on the Driver Station.

### ESP32

The small computer chip with Wi-Fi in most of Galaxia's field devices. Only the original ESP32 works with the ready-made ones.

### E-stop

Emergency stop. A button that disables one robot until the match is over. Which one works depends on the mode: see [Stopping a robot](../handbook.md#stopping-a-robot).

### Event

One thing that happened on the field, such as "the match started", as programs hear of it. In ordinary words also a day with matches.

### Event journal

A file for each day with every event in it, beside the database.

## F

### Fault (latched)

A stop that stays after the device behind it was lost or cut, until a person [clears it](devices.md#a-stop-is-held).

### Field clock

The clock of Galaxia FMS, which all devices follow so that lights and countdowns run together.

### Field computer

The Windows computer that runs the field. It has the address `10.0.100.5` and runs Galaxia Field and Galaxia FMS. Also called the field PC or the FMS computer.

### Field device

Something with a small computer in it that the field uses: a sensor, a button, a light, a clock. Short: device.

### Field profile

The devices' jobs, lights and automations for one place, such as a tent or a gym. Changing the place changes them all at once.

### Field radio

The radio at the field that the robots' radios connect to. A VH-109 or a VH-113. Compare [robot radio](#robot-radio).

### Film

What one camera recorded during one recording.

### Firmware

The program inside a device, such as a radio or a sensor board.

### FIRST Driver Station

See [Driver Station](#driver-station).

### Fixture

On the **Lighting** page: one light or LED strip, or a group of them.

### FMS

Field management system: the program that runs matches, enables the robots and keeps the score. Here it is Galaxia FMS.

### FMS mode

The field is set up for matches. Galaxia enables the robots, up to six, and each team has a network of its own. Compare [Normal mode](#normal-mode).

### FMS mode, driver stations in control

Everything is set up as in FMS mode, but each Driver Station enables its own robot. Galaxia's stops do nothing then.

### FTA

The technical person of a FIRST event. In Galaxia's words, the field technician.

## G

### Galaxia Driver Station

Our program on the driver station computer. It checks the way to the robot, arranges the windows and has the stop buttons. It does not drive the robot: the [Driver Station](#driver-station) does.

### Galaxia Field

Our program on the field computer that sets the field's mode, the radio and the switch, and says what is wrong.

### Galaxia Guard

A small program that lets you choose which computers may open the one it is on. See [Which computers can open which](../computers.md).

### Galaxia Join

A small program that brings a programmer's laptop to the robot after one yes. See [A new computer to the robot](../joining.md).

### Game definition

The file that describes a game: its parts, its points and its clock. Also called a game file. See [Game definition](../game-definition.md).

### Game parameter

A number of a game that an event can change on the settings page without touching the file.

### Gateway

The device on a network that leads to other networks.

## H

### Heartbeat

A short "I am here" that a stop device sends five times a second. If it is missing for a second, Galaxia stops.

## I

### Interlock

A rule in a device's own program that lets something move only while a condition holds.

### Invitation

A code to scan or a link that lets somebody make their own account. It works for 24 hours.

## J

### Job

What one part of a device does in the match: count, stop, light up.

## K

### Kickoff

The day in January when FIRST shows the new game.

## L

### Latch

Something that stays set until it is taken back. In a game file: remembering how things stood at one moment.

### Layer 2 / Layer 3 switch

A Layer 2 switch only keeps networks apart. A Layer 3 switch can also lead traffic between them. Galaxia works with both. See [The field network](../field-network.md).

### Level shifter

A small part that turns a 3.3 V signal into 5 V, which some LED strips need.

### Live stream

The camera pictures on the internet while it happens.

## M

### MAC address

The number that a network adapter has from its maker. Galaxia knows devices by it. It can be copied, so it is no proof.

### Managed switch

A network switch with settings, such as VLANs. Galaxia needs one for a field with several teams.

### Manifest

The list that a device sends about itself: its name and what inputs and outputs it has.

### Mark

A moment somebody marked during a recording, to find it again.

### Measured places

Where each camera hangs, worked out once, so that Galaxia can show what it sees on the map.

### Milestone

A step in the plan by which Galaxia was built. Only for developers.

### Moment

On the **Lighting** page: a situation such as "countdown" or "red has won" that gets its own look.

### Moving part

Anything on the field that can catch a hand: a gate, a motor. It has stricter rules. See [Moving parts](../automation.md#moving-parts).

## N

### NC and NO contact

Two kinds of switch contact. NC (normally closed) opens when you press. NO (normally open) closes. A stop uses NC, so a cut wire also stops.

### NetworkTables

The way robot code shares values with dashboards. Galaxia reads the robot's values from it.

### Normal mode

Practice with one robot, as at home. The Driver Station enables it, and Galaxia cannot stop it. Compare [FMS mode](#fms-mode).

## O

### OBS

OBS Studio, a free program that records and streams pictures.

### Overlay

The score and clock drawn over a camera's picture.

## P

### Panel

A page where somebody presses things: a scorer, a referee. Compare [display](#display).

### Pending

A device that has connected and waits until somebody lets it in. The opposite is approved.

### Permission

One thing an account may do, such as stop a robot.

### Phase

A part of a match, such as autonomous or teleop.

### Plugin device

The plan's word for a device that joins without changes to Galaxia. Ordinary pages say [field device](#field-device).

### PoE

Power over Ethernet: power and network in one cable.

### PoE splitter

A part that takes the power out of a PoE cable for a device that does not take PoE itself.

### Practice match

A match between teams that does not count for the ranking.

### Pull-up

A resistor that keeps an input at a known value while nobody presses the button.

## R

### Ranking point

Points for the standings of a tournament, apart from the points of the match.

### Ready-made device (kit)

A device with a finished program, wiring and parts list that you build yourself.

### Recording

What Galaxia keeps of one time the robot was enabled: its values, its films, or both.

### Recording light

The line that says whether the cameras are recording now. See [The recording light](../recording-light.md).

### Rehearsal

A whole match without robots, to try the lights, sounds and devices.

### Robot key

A key for one laptop that reaches the robot from the field's Wi-Fi by the robot's own address. Not the robot's Wi-Fi key, which is the [WPA key](#wpa-key).

### Robot radio

The radio on the robot. It joins the [field radio](#field-radio).

### Robot Signal Light (RSL)

The orange light that every FRC robot has. It shows whether the robot is on and whether it is enabled.

### Role

What an account is for: admin, mentor, programmer, driver, field operator, field technician, scorer, referee, team or viewer. See [Roles](../accounts.md#roles).

### Run

One go. In driver practice, from **Start** to the end. In DogLog, one recording with its log. In the menu of Galaxia FMS, **Run** is the list of pages for running the field.

## S

### Safety channel

An input for a stop that notices a cut wire.

### Scene

On the **Lighting** page: which light shows what at which [moment](#moment).

### Setup code

A code on the field computer's own screen that is needed to make the first account.

### Setup program

The file that installs Galaxia on a Windows computer.

### Side screen

The phone beside a laptop, showing the robot's values.

### Signed release

A version of Galaxia that its maker confirmed with a secret key. The Update button takes no other.

### Simulation

Trying Galaxia without a real field, robot or device.

### SNMP

The way programs ask a network switch how it is. It has to be on in the switch for Galaxia Field to see its ports.

### SSID

The name of a Wi-Fi network. A robot's network is named after its team number.

### Station

A place to drive from: Red 1 to 3 and Blue 1 to 3.

### Stream key

The secret that lets a program stream to your channel. Show it to nobody.

### SystemCore

The robot controller of FRC from 2027.

## T

### Team number in addresses

`10.TE.AM.x` stands for the team number cut in two: team 1234 is `10.12.34.x`.

### Test match

A match to try things. Its score is not kept.

### Token

A long password for a device or a program.

### Trigger

In a game file: something that is set once at a moment of the match, such as a coin flip.

### Trunk

A cable or switch port that carries several [VLANs](#vlan) at once.

## U

### Untagged and tagged

How a switch port sends a [VLAN](#vlan). Untagged is for an ordinary computer, tagged for a device that understands several.

## V

### VH-109

A radio by Vivid-Hosting for FRC robots. With other firmware it is also a field radio.

### VH-113

An access point by Vivid-Hosting for FRC fields.

### Virtual device

A pretend device inside Galaxia FMS, to try things without hardware.

### VLAN

One of several networks that share the same switch but cannot see each other. In FMS mode each station has its own.

## W

### Webhook

A message that Galaxia sends to a program of yours when something happens.

### Worked example

In a game's folder: a match written down with its right score, so that the game file can be tested.

### WPA key

The password of a team's Wi-Fi network. The robot radio and the field have to have the same one.

### .wpilog

The file that holds a robot's log.

### WT32-ETH01

A board with an ESP32 and a network socket. Used where a device must not depend on Wi-Fi.

## A word is missing?

[Tell us](report-a-fault.md). [Something does not work](index.md) is the page for faults.
