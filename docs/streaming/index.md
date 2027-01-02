---
title: Streaming
description: Two ways to livestream a field with OBS and Galaxia, which one is for you, and what a stream costs the camera recordings.
---

# Streaming

Galaxia can put your field on YouTube, or anywhere else, through [OBS Studio](https://obsproject.com), a free program for
recording and streaming. This page is for whoever runs the stream. It says which of the two ways fits your field.

> [!NOTE]
> **Tried in simulation only.** The OBS in our tests was the real one. The cameras and the robot were simulated, and no stream
> has gone to YouTube yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

## Which way is for you

| You want | Use |
|---|---|
| To stream the [field cameras](../cameras.md), with cameras that change by themselves, values from the robot and replays | **galaxia-stream**: [Livestream the field cameras](../live-stream.md) |
| To stream or record matches with your own camera and your own scenes in OBS | **The FMS drives OBS**: [Record and stream matches with OBS](../obs-and-streaming.md) |
| Only films of each match or each enable, and no stream | Neither. The [field cameras](../cameras.md) record by themselves |

| | galaxia-stream | The FMS drives OBS |
|---|---|---|
| Who makes the scenes in OBS | The program. Yours stay as they are | You |
| Where OBS runs | On the computer that receives the cameras | On the FMS computer, or on another one |
| Works without the FMS | Yes | No |
| Values from the robot | Yes, it reads them from NetworkTables | No |
| Replays and choosing cameras | Yes | No |
| A file for each match | Yes, when you turn it on | Yes |
| Its page | `http://localhost:8792` | **Setup → OBS and Streaming** in the FMS |

> [!IMPORTANT]
> **Only one of them may drive the same OBS.** When you use `galaxia-stream`, leave **Drive OBS from the FMS** off.

In both ways a person presses **Go live** and **End stream**. Nothing goes on air by itself.

## Before the first stream

1. **A channel that may stream.** YouTube asks for a verified channel and a lowest age, and turning live streaming on can take
    up to 24 hours: [what YouTube asks for](../obs-and-streaming.md#5-streaming-to-youtube).
2. **Enough upload.** It should be about one and a half times the stream's bitrate: 6 Mbit/s for 720p at 4 Mbit/s, 9 Mbit/s for
    1080p at 6 Mbit/s. Measure it at the field, on the network that the stream will use.
3. **The people at the field know.** Tell them that they are filmed and where it is shown. With
    `galaxia-stream`, areas can be [blurred](../blur.md) live. Faces cannot.
4. **A stream that nobody finds.** Make the first one **Private** or **Unlisted** on YouTube, and watch it on a phone.

## What a stream costs the recordings

The computer that streams the field cameras also records them, and may send films to [DogLog](../doglog/overview.md). When it
cannot do everything at once, this is the order:

1. **Recording** never waits.
2. **The stream** comes next.
3. **Making films smaller** waits until the stream is over. **Uploads** do nothing in the first minute of a stream, then go at
    0.5 to 2 Mbit/s, and stop within two seconds when the stream gets into trouble.

In our test with simulated cameras and a line of 8 Mbit/s the stream lost no picture beside uploads that keep to this, and the
films missed as little as without a stream. The numbers are in
[What was tried and what was not](../live-stream.md#what-was-tried-and-what-was-not).

After an evening with a stream, leave the computer on for a while: what waited goes up then.

## If it does not work

- The computer is too slow, the internet drops, or a camera is black:
    [When something is wrong](../live-stream.md#when-something-is-wrong).
- The FMS does not reach OBS: [Connect Galaxia to OBS](../obs-and-streaming.md#3-connect-galaxia-to-obs).
