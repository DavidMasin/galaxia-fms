---
title: Record and stream matches with OBS
description: Let the FMS drive OBS Studio, with a file for each match, scenes that follow the match, the score over the camera, and a stream to YouTube.
---

# Recording and streaming matches with OBS

Galaxia FMS drives [OBS Studio](https://obsproject.com) (version 28 or newer) through its built-in WebSocket server.
Once it is set up it does the work below. This guide is for a field with one or more cameras that you put into OBS
yourself.

> [!NOTE]
> **Tried in simulation only.** On 2 January 2027 the FMS drove a real OBS 32.2.0 on the same computer: it connected, went to
> the match scene and recorded a test match to its own file. A real event, a second computer and YouTube were not tried. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

Once it is set up:

- each match is recorded to its own file, named after the event and the match, from the countdown until a few
    seconds after the match ends;
- OBS switches scenes as the match goes: one when a match is loaded, one for the countdown and the match, one when
    the final score is shown;
- the score bar, timer and countdown come from Galaxia's audience display, added to OBS as a browser source with a
    transparent background, so they sit on top of the camera;
- **Go live** and **End stream** on Galaxia's OBS page start and stop the stream to YouTube (or anywhere else OBS
    streams to).

Everything here is on **Setup → OBS and Streaming** in Galaxia. The button **Setup guide** at the top of that page opens
the same guide in the FMS, without internet.

![The page OBS and Streaming after a test match: connected to OBS, the scene on air, the last file, and the addresses for OBS's browser sources](images/stream-doglog/obs-page.png)

<!-- The guide in the FMS is templates/setup_obs_guide.html. Change both together. -->

With the field cameras there is a shorter way: `galaxia-stream` makes OBS's scenes by itself, chooses cameras, and shows
the robot's values too. See [live-stream.md](live-stream.md). Use one of the two for the same OBS, not both: leave
**Drive OBS from the FMS** off when `galaxia-stream` runs.

## 1. Set up OBS

OBS can run on the FMS computer or on a separate streaming laptop. A separate laptop is kinder to the FMS: encoding
video is hard work, and the FMS should never stutter in a match. Either way, OBS needs to reach Galaxia on port 8080,
and for a live stream it needs the internet.

1. Install OBS Studio.
2. In OBS, **Tools → WebSocket Server Settings**: tick **Enable WebSocket server**. Keep the port (4455) and the
    authentication, and click **Show Connect Info** to see the server IP and password.
3. If OBS runs on another computer, let port 4455 through that computer's firewall (Windows asks the first time OBS
    listens; allow it on private networks).
4. **Settings → Output → Recording**: choose the recording path, and the format **MKV** or **Hybrid MP4** (or
    **Fragmented MP4** on older versions). These survive a crash or a power cut; a plain MP4 that is not closed
    properly cannot be played. OBS can remux MKV to MP4 later (File → Remux Recordings).

## 2. Scenes and sources

Make three scenes, for example:

| Scene | What is in it |
|-------|---------------|
| `Pre-match` | Camera, and the match overlay (it shows the intro screen when Match play's audience display buttons are set to it) |
| `Match` | Camera, and the match overlay on top |
| `Results` | The match overlay on its own: the final score screen fills it |

Add more if you like (`Rankings`, `Bracket`, a break screen); the FMS only switches between the three it is given,
and the operator can switch to any scene in OBS at any time.

**The camera**: in each scene, **+ → Video Capture Device**, and choose the webcam or capture card.

**The match overlay**: **+ → Browser**, and paste the address from Galaxia's OBS page under **Browser sources for
OBS → Match overlay**. Set width 1920 and height 1080. Tick **Control audio via OBS** to put the match sounds (the
countdown, the buzzers) into the stream and the recordings. Add the same source to the other scenes with **Add
Existing**, so there is one copy that stays connected.

The OBS page lists the address as the FMS computer's own browser sees it. If OBS runs on another computer, change
**The FMS's address as the OBS computer reaches it** to the FMS's address on that network first, for example
`http://10.0.100.5:8080` on the field network. The other sources (rankings, upcoming matches, playoff bracket) are for
scenes between matches.

Each source has a fixed display id (`obs-audience` and so on), so OBS reloading it does not add new displays to
Setup → Displays.

## 3. Connect Galaxia to OBS

On **Setup → OBS and Streaming**:

1. Tick **Drive OBS from the FMS**.
2. **OBS WebSocket address**: `localhost:4455` when OBS runs on the FMS computer; otherwise the address from OBS's
    Show Connect Info, for example `10.0.100.40:4455`.
3. **Server password**: the one from Show Connect Info. The page never shows it again; leave the box empty to keep
    it.
4. Under **During a match**, choose whether to record each match, how long to keep recording after the match ends
    (15 seconds to start with), and the three scene names. Once OBS is connected, the scene boxes offer the scenes OBS
    has.
5. **Save**. The badge at the top turns green, and **Now** shows the OBS version and the scene on air.

If it stays red, the line under **Now → OBS** and the log at the bottom say why: OBS not running, the WebSocket
server off, a firewall, or a wrong password. Galaxia tries again by itself every few seconds (up to every 30
seconds); **Connect now** tries at once.

## 4. What happens in a match

| On the field | What Galaxia asks OBS to do |
|--------------|-----------------------------|
| A match is loaded | Switch to the pre-match scene |
| Start is pressed (the countdown) | Switch to the match scene; start recording, named `<event> <match> <date> <time>` |
| The match ends or is aborted | Keep recording for the seconds set, then stop |
| The next match starts before that | Stop the last recording there, and start a new one for this match |
| The start is called off | Stop the recording, and go back to the pre-match scene |
| Match play shows the final score | Switch to the results scene |

File names use the match's short name (`Q12`, `P3`, `F1`), and `Test match` for the test match; for example
`Galaxia Scrimmage Q12 2026-12-02 18-30-05.mkv`. The date and time come from OBS, so a replayed match never
overwrites the first one. The file name format in OBS's own settings is put back once OBS is recording, so
a recording started by hand in OBS keeps its usual name.

If OBS is already recording something started by hand (or with **Record until stopped**), Galaxia leaves it alone and
matches stay in that recording. **Record until stopped** is for a whole practice session in one file.

The log at the bottom of the page lists each recording with the file it was saved to.

## 5. Streaming to YouTube

The stream key and the encoder settings live in OBS; Galaxia only starts and stops it.

**Once, on YouTube:**

1. Sign in to [YouTube Studio](https://studio.youtube.com) with the channel's account, and click **Create → Go live**.
    The first time, YouTube asks you to verify the channel, and turning live streaming on can take up to 24 hours. Do this
    well before the event.

    - **Whoever owns the channel must be at least 16 years old**, and the channel must have had no live streaming
        restriction in the past 90 days ([YouTube's rules](https://support.google.com/youtube/answer/2474026), read on
        2 January 2027). A mentor or the team's own channel is the simplest.

**Once, in OBS:**

1. **Settings → Stream**: Service **YouTube - RTMPS**, then **Connect Account (recommended)** and sign in. OBS then
    creates and manages the broadcast for you, with a **Manage Broadcast** button in OBS's controls for the title,
    description, privacy (Public, Unlisted or Private) and the "stream starts and ends" options.

    - Alternatively, **Use Stream Key**: copy the stream key from YouTube Studio → Go live → Stream, and paste it
        here. Keep the key secret; anyone with it can stream to the channel.

2. **Settings → Output → Streaming** (with Output Mode **Advanced** to see everything): video encoder **NVIDIA
    NVENC** or **AMD/Intel hardware** if the computer has it (it leaves the processor free), otherwise **x264**; rate
    control **CBR**; bitrate **6000 Kbps** for 1080p at 30 frames per second, or **4500 Kbps** for 720p; keyframe
    interval **2 s**. Lower the bitrate if the upload is slow: it should be at most about two thirds of the measured
    upload speed. These are above the least that YouTube names (5 and 3 Mbit/s). It recommends 14 and 8 Mbit/s
    ([YouTube's list](https://support.google.com/youtube/answer/2853702), read on 2 January 2027): go higher if your
    upload carries it.
3. **Settings → Video**: output resolution 1920×1080 (or 1280×720), 30 frames per second.
4. **Settings → Audio**: if there is a microphone for an announcer, add it here.

**At the event:**

1. Open YouTube Studio's live control room if you want to watch the stream health.
2. On Galaxia's OBS page press **Go live**. **Now → Stream** shows **LIVE** once OBS is streaming, and the log says
    when the connection drops and OBS reconnects.
3. At the end, **End stream**. With "Connect Account", YouTube ends the broadcast and keeps the recording of it on the
    channel.

Recording and streaming are independent: each match is still recorded to its own file on the OBS computer while the
whole session streams.

**Internet on a field without it.** If your field's network has no internet, the streaming computer needs a second way
out: its Wi-Fi on the venue's network or a phone's hotspot, with the field on its Ethernet. Windows sends internet
traffic over the connection that has a gateway, and the field network's traffic over the Ethernet, so both work at
once. Check the upload speed there before the event.

## 6. Other ways to record

- **A capture without OBS.** Any recorder that can show a web page can show the match overlay address over a camera.
- **Your own program.** The event stream (`/api/v1/events/stream`) and webhooks ([webhooks.md](webhooks.md)) carry
    `match.countdown`, `match.started`, `match.ended` and the rest, for a recorder or overlay of your own.
