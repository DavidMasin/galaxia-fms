---
title: Moving between an evening's recordings
description: "The strip above the films: go from one recording of the evening to the next, and see where the trouble was."
---

# Moving between an evening's recordings

Above the films on the driver station computer (`http://localhost:8791/recordings/review`) is the whole evening: a block for each
recording, the one that is open lit. A click opens another one. It is for going through
an evening run by run, and for finding the ones where something went wrong.

![An evening of 41 recordings](images/evening-strip.png)

> [!NOTE]
> **Tried in simulation only.** It has run with recordings of a pretend robot and simulated cameras. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

- **Next and Previous**, or the keys `N` and `P` (also Page Down and Page Up). They go on into the evening before or after.
- **through** chooses what they stop at: every recording, those with the same autonomous, those with a brownout or an alert,
    or those marked Keep. **Newest** goes to the last recording.
- **Play on**: at the end of one recording the next one starts after three seconds, and it says how much later that was.
    *Stay here* keeps the one that is open. It stops at the end of the evening, and while two recordings are compared.
- **On the strip**: ▲ a brownout, an alert, or a battery that fell too low; ★ kept; ◆ other code on the robot from here on
    (a click tells which, with its note in the [code journal](code-journal.md)); small lines in a block are marks (white),
    warnings (yellow) and errors (red). Clips are the thin bars below. Breaks are drawn shorter than they were, and one of
    more than five minutes has its length on it.
- **The evening** is chosen at the right. It begins at 5 in the morning, so what is after midnight belongs to it.
- **In a window under 800 pixels high** the strip is one line, without the times and *Newest*; beside a page's title only with Previous and Next. The mouse on a block tells the rest.
- **Opening the page again** comes back to the same recording and second.

The keys leave out the space bar and Enter: the Driver Station hears both from any window.

## Where it comes from

Brownouts, alerts, marks and the code come from the robot's data beside the films, so they are there without the FMS.
Which autonomous ran is asked from the FMS, when somebody opens an evening, no match runs and nothing is being recorded.
The robot has to say it: with WPILib 2027 by its op mode, before that by a chooser with "auto" in its name on the dashboard
or a text called for example `AutoName`. Otherwise "same autonomous" says that nobody knows.

What was found is kept in `timeline-facts.json` in the recordings' folder, and the last place in `timeline-place.json`.
Both can be deleted; the first is made again. For other pages, `camera/timeline.js` says at its top how to show the strip.

## If it does not work

- **No strip:** no recording is open, or the camera program does not run ([If there is no picture](cameras/no-picture.md)).
- **An evening is missing:** the oldest recordings are deleted when their room is full. **Keep** the ones you want
    ([how long they stay](cameras.md#matches-and-practice-are-recorded)).

Next: [all cameras at once](all-cameras.md), or [a clip to share](clips.md).
