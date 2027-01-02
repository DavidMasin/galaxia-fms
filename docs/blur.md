---
title: Blur in the recordings
description: Blur areas of a camera's picture and people's faces in the recordings, and what the blur does not do.
---

# Blur in the recordings

For each camera you can blur areas of its picture, and people's faces, in what it records. This is for whoever answers for the films, before one of them is shown or sent to somebody. Open the cameras page on the driver
station computer ([localhost:8791](http://localhost:8791)) and press **Blur**.

![The Blur page: a camera's picture with one blurred area, and the switch for faces](images/blur-page.jpg)

> [!NOTE]
> **Tried in simulation only.** It has run with simulated cameras and public photos. Look at a film of your own before you rely on it. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

- **An area:** choose the camera and drag over its picture. Drag the area to move it, and its white corner to change its size.
    An area belongs to the picture, not to the thing in it: when the camera is moved, draw it again.
- **Faces:** the switch **Blur people's faces**, for each camera.
- Everything is saved at once. The picture on the page shows what a film would show.

## What happens to a film

The camera records as always. When the recording is over, the computer makes a second film with the blur, in the same length
and with every picture at the same moment. It does that at the lowest priority, only while nothing is recorded and no livestream is on,
the newest recording first.

- **Until the blurred film is there, the recording is not to leave the computer**: it says *Not blurred yet* and waits.
- Afterwards every page shows the blurred film. The film as it was recorded stays beside it, for this computer only: its address with
    `?whole=1`. Tick **Delete the film without blur** to have it deleted each time. That cannot be undone.
- A change is for recordings that end after it. For an older one, open it under *Recordings* and press **Blur as chosen now**.
    With nothing chosen that takes its blur off again, if the film without blur is still there.
- Two films take more room: up to twice as much. The limit for recordings counts both.

## What it does not do

- **It misses faces.** It finds faces that look more or less towards the camera. Those that are turned away, covered, in the dark or
    very far off can stay as they are. Where nobody may be recognised, draw an area. A person can also be known by a shirt, a number or a voice.
- **Faces are not blurred live.** With faces switched on, the camera is kept off the livestream, unless you tick on the
    Blur page that it may be shown with faces that are not blurred. This part belongs to the livestream program; an older one does not know of it.
- **For other computers it is a cover, not a lock.** A computer that you let look at the cameras gets the whole live video. Its page
    covers the areas, never the faces, and shows no picture of such a camera when it cannot. Somebody who knows how can get at the video
    without the cover, so let only people look who may see everything.
- **Blur belongs to a camera's name.** A camera that comes back under another name has none until you choose it again.
- Live pictures on the driver station computer, the pictures of the last two minutes and what the follow program sees stay as they are.
- What was sent somewhere before stays there as it was.

## If it does not work

- **It stays at "Not blurred yet":** it waits while something is recorded or a stream is live. Leave the computer on for a while afterwards.
- **"Could not be blurred":** point at it to see why. Until it is solved the film does not leave the computer.
- **Somebody can still be recognised:** draw an area there, open the recording, and press **Blur as chosen now**.

Next: [save a clip to share](clips.md).

## In numbers

Measured on 29 December 2026 with simulated cameras and public photos, on a computer with four slow processor cores.

| | |
|---|---|
| Faces found in one photo, looking towards the camera, 24 pixels wide | 78 of 80 |
| 14 pixels wide | 78 of 80 |
| 9 pixels wide | 68 of 80 |
| 7 pixels wide | 43 of 80 |
| Time for a film of 17 seconds, with faces | 12 seconds |
| The same with areas only | 3 seconds |

A film is searched about eight times a second, so a face that is missed once is mostly found in the next picture, and the time between is
blurred too. With cameras such as those we measured, a face 8 metres away is about 28 pixels wide, and one 15 metres away about 15.

## For programmers

`blur/` has the settings, the face finder and the making of a film; `camera/blur.go` when it is done and what is told.
`Recorder.ShareFile` gives the file that may leave the computer, or an error while there is none. **Whatever sends, cuts or streams a film
asks it.** Over HTTP, `/recordings.json` has `blur` for each film: take a film only when `blur` is missing or its `state` is `ready`.
`/blur.json` has the areas of each camera, as parts of the picture. When it cannot be read, nothing may be shown to others.
