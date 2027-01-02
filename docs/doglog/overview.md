---
title: Galaxia and DogLog
description: What DogLog Studio is, what Galaxia adds to it, what your team needs, and the way from nothing to a first run with its films.
---

# Galaxia and DogLog

[DogLog](https://doglog.dev) keeps what a robot's program said and shows it as graphs. Galaxia can put every recording of your
robot into it, with the films of the field cameras beside the graphs. This page is for the programmers and mentors of a team
who want that, and says what you need before you begin.

> [!NOTE]
> **Tried with stand-ins only.** Sending to DogLog ran against a pretended DogLog Cloud and a pretended bucket. Opening a log in
> Studio was tried with the real Studio 2026.8.0 on Linux. Nothing has run against the real DogLog Cloud, a real bucket or a
> signed-in Studio yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

## What is DogLog's, and what is ours

DogLog is made by other people than Galaxia, and has its own [documentation](https://doglog.dev). Galaxia only uses its public
interface.

| | Made by | What it does |
|---|---|---|
| DogLog, the library | DogLog | Your robot's program logs values with it |
| [DogLog Studio](https://doglog.studio) | DogLog | Shows logs and films, in a browser or as a program |
| DogLog Cloud | DogLog | Keeps your team's list: which log and which films are one run |
| Field cameras and recordings | Galaxia | Film every enable, practice run and match |
| The **DogLog** page, and sending | Galaxia | Put log and films into your storage, and the run into DogLog's list |

A **run** is DogLog's word for one log with the films that belong to it. One recording of Galaxia becomes one run.

Questions about Studio, its sign-in or your DogLog team go to DogLog. Questions about sending and films go to
[us](https://github.com/Galaxia5987/galaxia-fms/issues).

## How it goes

```mermaid
flowchart TB
  R[Robot] -->|values| F[Galaxia FMS]
  C[Field cameras] -->|video| P[Driver station computer]
  F -->|log| P
  P -->|logs and films| B[(Your bucket)]
  P -->|a list, no films| D[DogLog Cloud]
  D --> S[DogLog Studio]
  B --> S
```

DogLog Cloud keeps no logs and no films. They lie in a **bucket**: storage in the cloud that your team rents, for example
Cloudflare R2. Studio plays them from there.

## What you need

- **The field cameras**, set up and recording: [the field cameras](../cameras.md).
- **The robot known to the FMS**: [the Robot page](../robot-data.md). Without it there are films and no log.
- **A DogLog Cloud team.** You make it in Studio, and whoever makes it is its admin. Connecting the storage needs an admin.
- **A bucket**, such as Cloudflare R2. It has 10 GB free; what comes after that is in
    [Room in the cloud](../doglog-room.md#what-it-costs). Turning R2 on may ask for a way to pay.
- **Internet on the driver station computer.**
- **A yes from the people at the field.** The films show whoever is in the picture, to everybody in your DogLog team.
    Read [what leaves the computer](../doglog.md#what-leaves-the-computer-and-who-can-see-it) first.

Your robot's program does not have to use the DogLog library: Galaxia makes the log from what the robot publishes. With the
library there is more in it: [Logging with DogLog](../programming.md#logging-with-doglog).

## From nothing to the first run

1. Enable the robot for some seconds and look at the film on the driver station computer. Get this right first, as it needs no
    cloud at all.
2. Choose what is to be [blurred](../blur.md), before the first film leaves the computer.
3. Open `http://localhost:8791/doglog` on the driver station computer and follow its seven steps. [Set up DogLog](../doglog.md)
    explains each of them. It takes about ten minutes.
4. Press **Check everything**. Each of the seven lines should say **Works**.
5. Press **Send recordings to DogLog**.
6. Enable the robot again for some seconds, and wait. The recording says **Waits to go to DogLog**, then **On its way to
    DogLog**, then **In DogLog**.
7. Press **Open in DogLog Studio** there. You should see one run with its log and a film for each camera.

![The recordings on the driver station computer. Under seven of eight stands "In DogLog"; the oldest is from before sending was turned on](../images/stream-doglog/recordings-in-doglog.png)

The coloured stripes are simulated cameras. For the first evening with a real robot there is a longer list in an order that finds
large mistakes first: [Try films and DogLog for real](../try-for-real.md).

## Where to go next

- [Set up DogLog](../doglog.md): the seven steps, and who can see what.
- [Room in the cloud](../doglog-room.md): which films go, how large they are, and what it costs.
- [What is sent, and how to mend it](sending.md): when a run is missing, comes late or should go away.
- [Open in DogLog Studio](studio.md): from a film to the graphs at the same second, and back.
- [Open a log file with its films](../log-files.md): the same without any cloud.
