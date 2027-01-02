---
title: The recording light
description: One small line that says whether the field cameras are recording, what it checks, and what each colour means.
---

# The recording light

Films are made by themselves, so one small line says whether they are. Look at it before something that you must not miss. It is on the cameras page
(`http://localhost:8791` on the driver station computer), on the strip of Galaxia Driver Station and on the [workshop screen](workshop-screen.md). Other programs on that
computer get it from `http://localhost:8791/rec-light.json`.

![The cameras page with a black and a frozen camera, simulated](images/recording-light/wrong.jpg)

> [!NOTE]
> **Tried in simulation only.** The faults below were made with simulated cameras, not with real ones and not with a really full disk. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

| Light | Means |
|---|---|
| Red, **Recording, 3 cameras** | A film of each grows on the disk now |
| Grey, **Ready, 3 cameras** | Nothing is recorded, and the next enable or match will be |
| Grey, **Saved: 14 s, 3 cameras** | For 4 seconds after a film. When something is missing it is amber, says what, and stays for 12 |
| Amber | Something is wrong. The words say what, and a press on them says what to do |

It speaks of the cameras only. **It never says whether a robot is enabled or safe.** It makes no sound and takes no key.

## What it looks for

| What | How soon |
|---|---|
| A film's file that does not grow, whatever the recorder believes | 3 to 5 seconds |
| A disk that does not answer | 3 to 5 seconds |
| A disk that fills: amber under 10 GB free, and recording ends under 5 GB | 10 seconds |
| A robot that is enabled for 4 seconds while nothing is recorded | 5 to 6 seconds |
| A camera that sends the same picture again and again | 5 to 6 seconds; a network camera 15 |
| A black picture, or one with a single colour | 5 seconds during a film, else up to 13 |
| A picture that is far too dark: nine tenths of it under 42 of 255 | 10 seconds more |
| A camera that sends nothing | 6 to 7 seconds, and its film is missed after 4; a minute after the program's start |
| The FMS does not answer, or wants an API token that the camera program does not have, so nothing starts by itself | 10 seconds |
| DogLog not reached for an hour while recordings wait | Told, and the light stays as it is: the films are safe |

A frozen picture is known by being the same to the last byte. A camera that freezes and still changes a little is not noticed.
A camera that is not used any more has to be turned off or removed on the cameras page, or the light stays amber.

## Notices

The FMS tells the same in its [notices](notices.md), only while the field is in use: from an enable or a film until 10 minutes after.
It also tells when the camera program itself is gone, which nothing on that computer could say.

## If it is amber

Press it and do what it says. More: [If there is no picture](cameras/no-picture.md), and
[Enables that left no film](cameras/missing-films.md).

Next: [the Recordings window](cameras/recordings-window.md), where the films are.
