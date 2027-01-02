---
title: Room in the cloud
description: Choose which films go to your DogLog storage, how large they are, and what happens when the bucket is full.
---

# Room in the cloud: which films go to DogLog, and how large

Films are large: three cameras make about 5.5 GB an hour. The storage in the cloud is small, or costs money, and the
field's internet line also carries the live stream. This page says what Galaxia does about it. You choose all of it on the
DogLog page of the driver station PC (`http://localhost:8791/doglog`), under **Room in the cloud**.

> [!NOTE]
> **Tried in simulation only**, with a pretended bucket. It has not run against a real bucket yet, and the sizes were not
> measured with real field cameras. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

**The film on the driver station PC always stays as it was recorded.** Only copies go to the cloud, and only copies
leave it.

## What goes

| Recording | At first | Why |
|---|---|---|
| Matches, practice runs, every enable | goes | Each log is to be with a video |
| Recordings by hand | go when a robot was in them | Without a robot there is no log |
| Clips | stay | The recording they were cut from is there already |

A short enable goes too. Its film is about 9 seconds, some 2 MB for a camera, so leaving short ones out would save
next to nothing. "Only what I marked Keep" sends nothing else.

## How large

| Choice | Picture | At most, for a camera | Three cameras, an hour of film |
|---|---|---|---|
| **Smaller** (at first) | 720p | 1.5 Mbit/s | up to 2 GB |
| Smallest | 540p | 0.7 Mbit/s | up to 1 GB |
| As recorded | as it is, up to 720p today | about 4 Mbit/s | about 5.5 GB |

A camera that stands still and sees little move takes less than the most: 0.6 Mbit/s with Smaller, in our test with
one still picture and a camera's noise. This was measured on 28 seconds of a real FRC match filmed by a person (a film
that anybody may use), 7 seconds of a whole arena, and that still picture, each first sent through what
the camera program does to a camera's video. With Smaller, an arm's joints, its wheels and the pieces near it look the
same as in the film. With Smallest the robot is plain to see, but thin parts and small pieces far away blur. **It was
not tried with the field's own cameras.**

The copy has the same pictures at the same times as the film, which the program checks picture by picture, so it lines
up with the log just as the film does. If no copy can be made, the film itself goes, and the program says so.

Copies are made on the driver station PC while nothing is recorded or streamed, at the lowest priority there is, one
at a time. A minute of one camera took about 14 seconds or less on a machine with four processors. One that is
interrupted begins again later.

## Blur

When something is to be blurred in a camera's pictures, its film never goes to the cloud without that. Until
its blurred copy is ready, the film waits on the PC. Films that were sent before you chose a blur keep
what they show until they are sent again: the page says how many there are and has a button for it.

## When it is full

You choose the most room to use, 9 GB at first, as Cloudflare R2 gives 10 GB for nothing. Before a new recording goes
up:

1. The oldest films that nobody marked Keep leave the cloud and DogLog. Their logs stay, so the graphs of every enable
    stay in DogLog.
2. Films marked Keep never leave by themselves, and neither does anything that Galaxia did not put there. Both count
    as used.
3. If that is not enough, nothing leaves, the new film stays on the PC, and the page says why and what to do.

Sending old recordings later never pushes out newer ones, unless the old one is marked Keep. If you choose less room,
the page first says how many films would leave, and how many of those the PC does not have any more.

## What it costs

Cloudflare R2's standard storage, read on 2 January 2027 at [its price page](https://developers.cloudflare.com/r2/pricing/): 10 GB are
free, then $0.0185 for each GB and month from 1 January 2027 ($0.015 before that, and until 15 March 2027 for who
subscribed before). Watching and downloading are free. Requests are too, up to a million a month; an evening makes
some hundreds.

| Most room | A month | Hours of film with three cameras, Smaller, at the least |
|---|---|---|
| 9 GB | nothing | 4 |
| 50 GB | $0.74 | 24 |
| 100 GB | $1.67 | 49 |
