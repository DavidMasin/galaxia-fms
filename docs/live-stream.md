---
title: Livestream the field cameras
description: Set up OBS with galaxia-stream, put the field cameras on air, and show the match and the robot's values on the stream.
---

# Livestreaming the field cameras

`galaxia-stream` makes a live programme out of the field cameras (see `field-devices/camera`) with OBS Studio: it sets
OBS up, puts cameras on air by hand or by itself, draws the match and values from the robot over them, plays the last
seconds again, and starts and stops the stream. It works without the FMS and without the robot; what is not there is
not shown.

> [!NOTE]
> **Tried with simulated cameras and a simulated robot only.** OBS itself was the real one. No stream has gone to YouTube
> yet. [What was tried](#what-was-tried-and-what-was-not) says more. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

If the FMS should only switch scenes and record matches in an OBS that you set up yourself, you want
[the other guide](obs-and-streaming.md). [Which of the two](streaming/index.md) says more.

It runs on the computer that receives the cameras, beside OBS. Its page is `http://localhost:8792`, on that computer
only.

![The live stream page: OBS's picture with one camera large and two small, buttons for the layouts, and at the side a list of what is still missing](images/stream-doglog/live-stream-page.png)

The coloured stripes are simulated cameras.

## The first time

The page says at every point what is missing and gives the button for it. In full:

1. Install [OBS Studio](https://obsproject.com) 28 or newer and start it once, so that it has made its settings.
2. Open `http://localhost:8792`. `galaxia-cameras-setup.exe` ([how](installing.md#the-cameras)) puts `galaxia-stream.exe` beside
    the camera program, which starts it with Windows and keeps it running. If the page does not open, double-click
    `galaxia-stream.exe`. Without the setup program, put it beside `galaxia-camera.exe` before you install the camera
    program. Do not add it to Windows' autostart yourself. Starting this program never puts anything on air and does not
    open OBS.
3. **Open OBS**. This turns on OBS's WebSocket server, which is off after an installation, and opens OBS. The password
    is read from OBS's own settings on this computer, so there is nothing to copy; if there is none yet, one is made. The
    settings as they were stay beside them, in `config.json.before-galaxia`. If OBS was already open with the
    server off, close it first, or turn the server on in OBS under Tools → WebSocket Server Settings.
4. **Set up OBS**. This makes a scene collection and a profile called `Galaxia`. Your own scenes and settings stay as
    they are, under Scene Collection and Profile in OBS's menus. It can be pressed again at any time: it adds what is
    missing.
5. **Where to stream**: choose YouTube and paste the stream key (YouTube Studio → **Create** → **Go live** → **Stream**). It is
    handed to OBS and kept only there. Anyone who has the key can stream to your channel. YouTube wants a verified channel,
    has a lowest age, and can take a day to turn live streaming on:
    [what YouTube asks for](obs-and-streaming.md#5-streaming-to-youtube). To begin with, set the broadcast to
    **Unlisted** or **Private** there.
6. **Robot data**: type the team number, then a part of a value's name under **Add a value**.

The computer's sound and its microphone start muted, so that nobody in the room is on the internet by accident. The
boxes "Viewers hear ..." under **Picture, sound and timing** turn each one on. The FMS's match sounds have their own
switch, under **Match**.

## Each time

**Test the internet** sends test data for ten seconds and says which quality the connection can carry. The data goes to
Cloudflare's public speed test and not to the channel, so nobody sees anything. Do it at the field, on the network that
the stream will use, before the first stream of the day.

**Check everything** tries each part without going live: that every camera moves in OBS and is not black, the overlay,
the space on the disk, a short recording with a replay (removed again), whether this computer manages a stream and the
recordings at once, and the internet. It takes about a minute
and says in words what to do about what it finds. Do it before each event.

The first line at the side says it in a few words: **Not ready: 1 thing missing**, **Ready to go live**, or while streaming **Live, all is
well**. The list under it goes through OBS, the cameras, the FMS, the robot's values and the internet, each with one
sentence, what is missing first, and a button where one can help. **Go live** asks once more, then OBS starts sending; the first picture is on YouTube some 10 to 30 seconds
later. While live, the same place shows the bitrate, lost pictures and what to do about them.

After three matches the same place has a list of **chapters**, one per match. Copy it into the video's description on
YouTube after the stream, and people can jump to a match. The list stays until the next stream starts.

| Key | What it does |
|-----|--------------|
| 1 to 9 | Put that camera on air |
| F, S, G | One camera; one with the others small at the side; all of them |
| T | The title card, with a countdown if minutes are given |
| R | Replay the last seconds slowly, then go back (only while streaming or recording) |
| A | Choose cameras by itself |

**Choose cameras by itself** puts the camera with the most movement on air. It stays at least 6 seconds on one, needs
clearly more movement elsewhere to switch, and looks at another camera after 25 seconds if something moves there. A
camera that goes off is left at once. Choosing a camera by hand turns it off.

**Keep off the stream**, under each camera, hides one from viewers in every layout and from the choice by itself. If it
is on air, another camera takes its place at once. A camera that nobody has seen before and that joins during a stream,
such as somebody's phone, starts out kept off, until a person lets it on. The recordings and short films of the match
still have every camera.

**Areas to blur**, chosen per camera on the cameras' side, are covered on the stream as well, in every layout, in replays
and in what OBS records, and a change shows within a second or two. A camera shows no picture until it is known what to
cover. **Faces** are not blurred live: finding them in every picture in time is more than this computer can do beside
the rest. A camera whose films have faces blurred is therefore kept off the stream, until a person lets it on. With a
camera program that cannot blur, the page says that nothing is blurred.

While the follow program (`field-devices/follow`) runs on the same computer and knows where the robot is, movement
counts up to twice for the cameras near it. People who walk past another camera then do not take the picture from the
robot. This only reads the follow program's status, and never sends it anything.

**Set up OBS** refuses while OBS streams or records, so it cannot interrupt a stream of your own.

## What is on the picture

![One camera, one with small ones, all cameras, and the title card](images/live-stream-layouts.jpg)

- **The match**: the FMS's own audience display, or a small score strip, or nothing. In the field's normal mode, where
    the FMS runs no matches, the strip shows the field app's practice timer, and a practice run is recorded like a match.
    When the FMS wants a sign-in also for watching, its display cannot be shown, and the strip stands in for it. The camera
    program needs an API token then ([how](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md#recordings-and-the-fms)).
- **The robot**: up to 8 values as a number, a bar, a graph, a word or a yes/no. They come from the robot's
    NetworkTables, which this program only reads; it never writes to the robot. Any published value works. With DogLog
    the names begin with `/Telemetry/` (`/Robot/` up to 2026), and a unit given in the robot's code is taken over. A value that has not arrived, or a
    robot that is off, leaves no empty box.
    With all cameras shown, the values have a column of their own at the left, and the cameras stand beside it.

    **DogLog up to 2026 stops publishing while an FMS is connected**, unless the robot's code says otherwise, so the values would
    go as soon as a match is run from the FMS. The last ones would stay on NetworkTables and look alive, so they are taken
    off the picture, and the page says why. In the robot's code:
    `DogLog.setOptions(new DogLogOptions().withNtPublish(true))` (added to the options that are there already). With DogLog
    2027 the values go on in a match, and there is nothing to set.

- **Everything drawn over the cameras is shown 0.4 s late**, because the cameras' pictures are too; otherwise the score
    would change before the shot. Under **Picture, sound and timing** it can be 0 to 500 ms. To set it: start a match with
    a camera on the field's timer, or on a screen that shows it, and change it until both change together.
- **Replays** come from OBS's replay buffer, up to 30 seconds back. They show what was on air, not another camera.

## A short film of each match

With **Make a short film of each match** (under **Match**, off at first) every match leaves a film of up to 90 seconds
in `Videos\Galaxia films`. It shows the seconds around each score, foul, stop and marked moment, taken from the cameras'
own recordings, each from the camera with the most movement at that moment. A practice run without a score shows its
liveliest moments. The camera program has to record the matches for this, which its page shows. There is no sound, and
nothing is uploaded: the films stay on that computer until somebody moves them.

Making one takes the computer some work, so it happens at the lowest priority, and stops for a match, a stream, a
recording or a replay to be made again afterwards. It also waits while the follow program can drive a robot. Matches of
the last 24 hours are taken when it is turned on. It needs the `ffmpeg.exe` that the camera program brings, in the same
folder.

## What else runs on this computer meanwhile

The computer that streams also receives the cameras, records every match and enable, and may make films smaller and
upload them. In this order:

1. **Recording** always goes on, and never waits for the stream. It costs the computer little: the video is written to
    the disk as it comes. If the computer cannot do both, **Check everything** says so before anybody watches, and the
    list on the page keeps saying it.
2. **The stream** comes next.
3. **Everything else** asks first. The camera program looks once a second at how the stream does:

| | Films made smaller | Uploads |
|---|---|---|
| Nothing goes on | yes | 60 % of what **Test the internet** measured, or 16 Mbit/s when nobody tested it |
| A film is recorded or finished | after it | the same; a quarter of it while a robot is enabled, as somebody may drive from home |
| Live, all is well | after the stream | nothing in the first minute, then 0.5 Mbit/s and slowly up to 2, and never more than half of what the stream leaves |
| Live, a first sign of trouble | after the stream | stop within two seconds, for a minute or longer; then half as fast, and never again as fast as when the trouble came |
| **Test the internet** or **Check everything** runs | after it | wait |
| OBS is open, but this program does not run or has no connection to it | after OBS is closed | 0.24 Mbit/s, as nobody can say whether viewers watch |

The first sign of trouble is OBS's own buffer: it fills for a while before the first picture is lost. Too slow a
computer counts too, also when only OBS's encoder does not keep up.

After an evening with a stream, leave the computer on for a while: what waited goes up then. Press **Test the internet**
once on a new connection, also when you never stream: until then uploads can take all of a line slower than 16 Mbit/s. What may run now, and why
not more, is at `http://localhost:8791/load.json`; programs ask the package `load/`.

What it costs was measured with `tools/load-trial`; see [below](#what-was-tried-and-what-was-not).

## Who drives OBS

Only one program changes OBS's scenes and records matches. The FMS can do it too
([obs-and-streaming.md](obs-and-streaming.md)). With the field cameras, use `galaxia-stream` and leave **Drive OBS from
the FMS** off. If it is on for the same OBS, `galaxia-stream` leaves the match recordings to the FMS when the receiver
reports that, and the page says so.

With **Record each match to its own file** (under **Match**, off at first) `galaxia-stream` also records the finished
programme of each match, with everything drawn on it, in OBS's recording folder. The camera program records every camera
of every match anyway, without the drawings, so turn this on only when you want both.

These recordings and the replays may take 20 GB, which can be changed under **Match**. Beyond that, or when less than
5 GB are free on the disk, the oldest are deleted. Only files that this program had OBS make for a match or a replay are
ever deleted: not what **Record** or a person in OBS records, not a file that somebody has changed, and nothing else in
the folder. To keep one for good, move it to another folder. Below 20 GB of free space the page and **Check everything**
say so.

## How it fits together

| Part | Where |
|------|-------|
| Cameras | One browser source each, showing the receiver's bare page (`view` in `http://localhost:8791/cameras.json`) |
| Cameras kept ready | A scene with every camera, beside the canvas in the other scenes. It keeps OBS from putting a camera's page to sleep, which made each change begin with a second of black |
| Overlay | `http://localhost:8792/overlay`, a transparent browser source |
| OBS | Its WebSocket server, port 4455, through `obs/` |
| Match | `http://localhost:8791/fms.json` and the FMS's event stream. When the FMS wants a sign-in also for watching, the camera program passes the events on (`/fms/events`), as it has the token |
| Robot | NetworkTables 4, port 5810, through `nt4/` |
| Settings | `Galaxia stream\stream.json` in `%APPDATA%`; the stream key is not in it |

The camera page can put cameras on air through `GET /state.json` and `POST /command`
(`{"command": "camera", "camera": "pi"}`). Only pages of this computer may do that. Going live needs `"confirm": true`.

## The first time on the real setup

None of this has been tried with the real cameras yet. In this order, as each step needs the one before:

1. Cameras: `http://localhost:8791` shows all of them, live.
2. The page of this program: every line of the list at the side is green, or says something you know about.
3. **Check everything**. Each camera should be good; look at each scene once by hand too.
4. Wave at a camera and look at the preview: the overlay's clock and a stopwatch in the picture should agree. If not,
    change **Overlay later by**.
5. A practice match with the FMS and a robot, with **Record each match to its own file**: the score, the clock and the
    robot's values are right on the recording (turn that on for this test). If the robot's values stop when the match starts and its DogLog
    is from 2026 or older, it needs `withNtPublish(true)`.
6. A minute of driving with **Choose cameras by itself**: it follows the robot and is not nervous.
7. The driver station while OBS records: nothing about driving feels slower. If it does, stream from another computer.
8. YouTube with a **Private** broadcast for ten minutes, watched on a phone that uses mobile data.

## When something is wrong

- **This program or the camera program stops during a stream**: OBS goes on streaming what it shows. Start it again; it
    finds the stream, and the list of chapters is still there.
- **A recording made while streaming begins up to two seconds late**: it shares the stream's encoder, which gives a
    whole picture every two seconds. A match's recording begins at its countdown, so nothing of the match is missing. With
    Intel's hardware encoder it can be eight seconds, because OBS gives that one no such setting: keep x264 as long as the
    processor manages it.
- **OBS closes or crashes during a stream**: the page says so. Open it, then press **Go live** again; it does not go
    live by itself. YouTube keeps the broadcast open for a while, so viewers come back to the same address.
- **OBS opens with other scenes**, as it can after a crash when it is opened from its own icon: press **Set up OBS**.
- **OBS asks about Safe Mode** after a crash: choose Normal Mode. In Safe Mode it has neither browser sources nor the
    WebSocket server.
- **The internet drops**: OBS connects again by itself, and the page says that it is trying.
- **OBS not connected**: it is closed, or its WebSocket server is off. **Open OBS** does both, when OBS is closed.
    When OBS is open and does not answer, it may be asking something in its window, such as whether to start in safe mode.
- **A camera is black in OBS**: if the page says that the receiver has no pages for OBS, the camera program is an older
    version. Otherwise look at it on `http://localhost:8791`. If it is fine there, press **Load the pages in
    OBS again**.
- **Pictures are lost**: the internet is too slow for the quality. Choose a lower one before the next stream; it cannot
    change while OBS is sending. The upload should be about one and a half times the bitrate. The lowest choice, 720p with
    2.5 Mbit/s, is below the 3 Mbit/s that [YouTube names as the least](https://support.google.com/youtube/answer/2853702)
    for 720p (read on 2 January 2027): use it only when nothing else goes through.
- **Pictures come too late**: the computer is too busy. Choose 720p, or in OBS a hardware encoder (Settings →
    Output), with the drawback above.

## What was tried and what was not

Only with stand-ins: simulated cameras, a simulated robot, and a stream to a server on the same computer.

- **On Linux**, with OBS 32.2.0 and a real FMS running test matches: everything in this guide, and a stream of 26
    minutes with five matches.
- **On Windows**, with OBS 32.2.2 and 33.0.3 on a laptop (i7-1185G7, no separate graphics card): setting up, all
    layouts, 30 changes of camera, recordings, replays, **Check everything**, and being started and ended by the camera
    program's keeper. OBS and three cameras took about a tenth of the processor while recording. No robot, no FMS there.

**What else runs beside a stream**: with OBS 32.2.0 on Linux, a line of 8 Mbit/s that the stream shares with the
uploads, three simulated cameras, recordings of ten seconds one after the other, four uploads at once, and films made
smaller. OBS drew a small picture, as there was no graphics card. `tools/load-trial` does this again; GitHub does it on
Windows when something here changes; these are its numbers of 2026-12-29 too, with OBS 33.0.3.

| | Stream | Lost by the stream | Uploads | Missing from the films | Processor |
|---|---|---|---|---|---|
| Linux: stream alone | 4.1 Mbit/s | nothing | | | 65 % |
| With recordings | 4.2 Mbit/s | nothing | | 1.0 of 60 s | 64 % |
| With uploads and smaller films that ask first | 4.2 Mbit/s | nothing | 0.3 Mbit/s | 1.1 of 60 s | 66 % |
| The same without asking | 3.3 Mbit/s, then none | its connection to the server, and 124 pictures before | 6.7 Mbit/s | 1.0 of 60 s | 90 % |
| Windows: stream alone | 3.9 Mbit/s | nothing | | | 49 % |
| With recordings | 4.0 Mbit/s | nothing | | 1.2 of 60 s | 50 % |
| With uploads and smaller films that ask first | 4.0 Mbit/s | nothing | 0.3 Mbit/s | 1.2 of 60 s | 50 % |
| The same without asking | 1.5 Mbit/s | 471 of 608 pictures | 4.4 Mbit/s | 1.4 of 62 s | 100 % |

The second that is missing is the same with and without a stream: the last 0.2 s of each film, which are still on their way when
a recording ends. Films that are watched on the same computer during a stream were not measured: they take the graphics card,
so rather watch them afterwards.

Not tried: the real cameras, the real robot and its DogLog, the follow program with real cameras beside it, YouTube, the
internet connection of a field, and a computer at a field.

**With each new OBS**: GitHub runs the newest release of OBS on Windows every day, with simulated cameras, and presses
**Check everything** and every layout (`.github/workflows/obs.yml`, `stream/test_obs.ps1`). When it fails, the run says
whether the last OBS that is known to work still does; stay with that one then, and do not let OBS update itself. It
never goes live, has no stream key, and leaves the internet test out. A release is tried only once it is out: a
beta can be tried by hand under Actions, Livestream with OBS, Run workflow.

One thing learned on the way: OBS 32.2.0 can hang when `SetVideoSettings` comes over the WebSocket. The picture size is
therefore written into the profile, which is then loaded again.

## Not built, to be chosen

- **Sound of a commentator or of a camera.** The computer's own microphone can be turned on, but nothing delays it to
    fit the picture, and the cameras send no sound.
- **Uploading recordings or films by itself.** It would need a sign-in to the channel, and somebody to say who may be
    seen.
- **Going live or ending the stream by itself**, for example with the first match. A person does both.
- **Replays from another camera** than the one that was on air.
- **Streaming to two places at once.** OBS does one.

## Where to go next

- [Streaming](streaming/index.md): what to have ready before the first stream, and what it costs the recordings.
- [Blur in the recordings](blur.md): cover a part of a camera's picture, also on the stream.
- [Clips to share](clips.md): send a piece of a recording instead of a whole stream.
