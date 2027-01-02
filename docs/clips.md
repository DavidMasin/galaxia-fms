---
title: Clips to share
description: Save a moment of a recording as one MP4 file to send to somebody, with the cameras and robot values you choose.
---

# Clips to share

A clip is one MP4 of a moment, to send to somebody: "look at this", or the good run.

> [!NOTE]
> **Tried in simulation only.** The clips were made from films of simulated cameras, and not yet played on a real phone. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

On the driver station computer, open a
recording (**Replay**) and press **Save to share...**

![The window Save a clip: the first and the last picture, the cameras, and the robot's values](images/cameras/share.jpg)

1. **Starts at, ends at.** What was marked with "Clip starts here" and "Clip ends here", or 5 seconds around the
    moment on the screen. The two pictures show the first and the last moment. 1 second to 10 minutes.
2. **Cameras.** One or more, all of one size or one of them large. Their names are written in the picture only when you tick that.
3. **The robot's values.** Up to four, drawn under the picture with a line that moves along.
4. **Title.** It becomes the file's name. Without one the file is called after its date and time, never after the
    recording, whose name can have a person's name in it. It is written in the picture only when you tick that. While
    something is being recorded no title can be typed: the space bar is the Driver Station's emergency stop then.
5. **Folder.** Also on a thumb drive. The next clip goes to the same one. A file that is there already is never replaced.

Press **Save clip**. **Show in folder** then opens the folder with the file chosen. Nothing is uploaded and there is no link: you move the file
yourself. The clip is also kept among the recordings, and there it is deleted only by you.

## How long it takes

- **One camera with nothing drawn on it** is copied out of the film and there at once, also during a livestream. It can
    begin up to a second earlier, as a film can only be cut at a whole picture.
- **Everything else is put together**, about as long as the clip lasts. That gives way to everything: it waits while something
    is recorded, a film is finished or a stream is live, stops within a second when one of those begins, and starts
    again afterwards. The window says what it waits for. It may be closed meanwhile; what waits is still there after a
    restart of the computer.
- A camera that is blurred is only saved blurred. While its blurred film is not ready, the clip waits for it.

The film is H.264 in at most 1920 x 1080, which phones and the apps to send films with take as it is.

## If it does not work

- **It waits and waits:** the window says what for. Most often something is being recorded, or a stream is live.
- **It could not be saved:** the sentence says why, such as a full disk or a film that was deleted meanwhile.
- **Somebody must not be seen in it:** [blur](blur.md) the recording first, then save the clip again.

Next: [blur areas and faces](blur.md) before you send something, or [the Recordings window](cameras/recordings-window.md).

## For programs

On this computer only: `POST /recordings/{id}/share`, `GET /recordings/shares.json`,
`POST /recordings/shares/{number}/end|show|save`, `POST /recordings/folders`. `camera/share.go` says what is in them. A page
opens the window with `openShare` of `/recordings/share.js`.
