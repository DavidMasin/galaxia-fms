---
title: What is sent, and how to mend it
description: When recordings go to DogLog, what each state means, how to delete, and how to compare, repair and catch up when a run is missing.
---

# What is sent, and how to mend it

This page is for whoever looks after the recordings when DogLog is [set up](../doglog.md). It says when a recording goes up, and
what to do when a run is missing, wrong or should go away.

> [!NOTE]
> **Tried in simulation only**, with a pretended DogLog Cloud and a pretended bucket. On 2 January 2027 an evening with a power
> cut, no internet, a changed key and a livestream lost nothing there. It has not run against the real services yet.
> [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

Everything here is on the driver station computer: the **DogLog** page is `http://localhost:8791/doglog`, and the recordings are at
`http://localhost:8791/recordings/library`.

## When a recording goes

Recordings go up by themselves, one after the other, the newest first. Nobody has to press anything.

1. The recording ends.
2. Galaxia finds out which log belongs to it. The films wait up to 10 minutes for that.
3. Where something is to be [blurred](../blur.md), the blurred film is made. The film without blur never goes.
4. A smaller copy of each film is made, unless you chose **As recorded**.
5. Log and films go into your bucket, and then the run goes into DogLog's list.

Steps 3 and 4 wait while something is recorded or streamed. After a busy evening, leave the computer on until the DogLog page
says **Everything is in DogLog**.

If the computer is turned off in the middle, it goes on where it was the next time.

| The recording says | It means |
|---|---|
| **Waits to go to DogLog** | It goes by itself. A recording, a stream or the internet comes first |
| **On its way to DogLog** | It is being copied now |
| **In DogLog** | The run is there, with its log and films |
| **Not in DogLog**, with a reason | Something went wrong. Galaxia tries again by itself; **Try again** does it at once |
| Nothing | It does not go: it is from before sending was turned on, or you chose not to send this kind |

Without internet nothing is lost. Galaxia tries again after 15 seconds, then less often, at least every 5 minutes.

A log that the robot wrote itself can come later than the films, for example when the robot was switched off right after
driving. Galaxia looks for it for three days and adds it to the run.

## Deleting

| You do this | On the driver station computer | In the bucket and in DogLog |
|---|---|---|
| Delete a recording in Galaxia | Gone | Gone too |
| Delete a run in Studio | Stays | Stays deleted, until you tick it under **In step?** and mend it |
| The disk limit of the computer deletes old films | Gone | Stays |
| The bucket is full | Stays | The oldest films without **Keep** go, their logs stay |
| **Turn off** on the DogLog page | Stays | Stays |

What went to an earlier bucket is not deleted when you connect another one. Delete it there yourself.

## Older recordings

Recordings from before you turned sending on go only when you ask. On the DogLog page, under **Older recordings**, type how many
days back, or 0 for all, and press **Send older recordings**. You can close the window. The newest go first, it waits while you
stream or record, and it never pushes a newer film out of the bucket. **Stop sending older ones** ends it.

## A run is missing or wrong: compare and mend

1. On the DogLog page, under **In step?**, press **Compare now**. It compares three things: the recordings here, the files in
    the bucket, and DogLog's list.
2. Read what it found. **Everything that was sent is in step** means that nothing has to be done. **All ... recordings** opens a
    table that says for each recording what is where.
3. Look at the ticks. What Galaxia can mend safely is ticked. What somebody seems to have done on purpose in Studio, such as a
    run that was removed, has no tick: tick it only when that was a mistake.
4. Press **Mend ... chosen**.

Mending deletes no file, neither here nor in the bucket. It leaves alone everything that Galaxia did not put there.

![Under "In step?": everything that was sent is in step, and the button to send older recordings](../images/stream-doglog/compare-and-older.png)

The same works from a terminal. On Windows open PowerShell and go to the camera program's folder first:

```
cd "$env:LOCALAPPDATA\Galaxia cameras\program"
.\galaxia-camera.exe doglog check              # compare, and change nothing
.\galaxia-camera.exe doglog repair             # compare, show what can be mended, and ask first
.\galaxia-camera.exe doglog push -days 7       # send the recordings of the last 7 days that were never sent
.\galaxia-camera.exe doglog push -stop         # stop that
```

It asks the camera program that is running, so that one has to run.

## Films with an old blur

When you choose more blur for a camera, films that were sent before keep what they show. The DogLog page says how many there are,
under **Room in the cloud**, with the button **Send them again with the blur**. Your DogLog team sees the old films until the
new ones are there.

## If it still does not work

- **Nothing arrives** stands at the top of the DogLog page: press **Check everything**. The table in
    [When something does not work](../doglog.md#when-something-does-not-work) says what each answer mostly means.
- **The camera program does not answer**: it is closed. See [the field cameras](../cameras.md#what-the-warnings-mean).
- **The film does not fit the graph**: [check that a film fits the robot's log](../cameras.md#check-that-a-film-fits-the-robots-log).
    A corrected film is told to DogLog by itself.
