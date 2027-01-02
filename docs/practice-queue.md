---
title: Practice schedule and queue
description: "Fill the field with practice matches for several teams: a fixed schedule, or a line that teams join with their phones."
---

# Practice schedule and queue

Two ways to fill the field with practice matches when several teams are there: a schedule, or a line that teams join with their phones. This
page is for the field operator. For your own drivers use **Practice**, which needs neither ([Driver practice](practice.md)).

> [!NOTE]
> **Tried in simulation only. No real evening with teams in line was played yet.** Tell us how it went: <https://github.com/Galaxia5987/galaxia-fms/issues>.

 Both make ordinary practice matches, so Match play,
the queueing display, match logs and reports treat them the same.

## A fixed practice schedule

**Tournament → Match schedule**, tab **Practice**, generates a schedule from the team list, as upstream Cheesy Arena does.
Use it when you know who is coming and want everyone to get the same number of matches.

## The self-serve queue

For an open practice field, where teams turn up when they are ready:

1. Teams join from a phone at `http://<field computer>:8080/queue` (no login), or by scanning the QR code on the
   queueing display. They type their team number and, if they like, a note such as who is driving. A team can be in
   the line once. The page then says at the top which place they have, or which match and station, and shows the line and
   the practice matches still to play. **Leave the line** takes the team out again, on the phone it joined with.
2. The operator opens **Tournament → Practice queue**. It lists who is waiting, lets the operator add a team by hand, move
   teams up or down, or take them out, and has one button: **Make the next match from the front of the line**.
3. That button takes the first teams in line (as many as the game has stations, or fewer if chosen) and makes the
   next practice match, alternating between the alliances: the first team to the first station of the first alliance,
   the second to the first station of the second, and so on. The match is added after any practice schedule. If only
   the test match is on the field it is loaded at once; otherwise Match play reaches it when the matches before it are
   done.
4. With **Send them to the back of the line afterwards** ticked, the teams are moved to the back of the line instead of
   taken out, so a small group can keep rotating without rejoining.

### Loading the next match by itself

**Load the next match by itself** on **Tournament → Practice queue** (off until somebody turns it on) saves that button. When a
match is committed or discarded and no practice match is left to play, the front of the line comes on the field with as
many teams as chosen, or fewer if fewer wait. On an empty field a match is loaded when the team that completes it joins.
A test match with teams in it is never replaced, and matches of the practice schedule come first. With **Send them to
the back of the line afterwards** a group rotates all evening without touching the queue.

Anyone on the field's network can join the line, so with this on, a phone that is not signed in can cause a match to be
loaded on an empty field, and team numbers that are not in the team list are loaded too. Loading sets up the access point
and the switch for those teams, as any load does. Turn it off if the line is open to people you do not know.

If a match is loaded while somebody types teams into Match play, a note there repeats the numbers that were not set.

It only loads. The robots have to connect and the match is started on Match play, by a person. The three choices are
stored with the event, so they are the same on every computer.

The line is stored in the event database, so it survives a restart. **Clear Practice Data** on the Settings page
empties it along with the practice matches. At most 60 teams can wait at once.

## The pit screen

The **queueing display** (`/displays/queueing`) is the "next up" screen. With a practice match or only the test
match on the field it shows:

- the practice matches still to play, labelled On Field, On Deck, Up In 2 and so on, and
- a **Waiting to play** panel with the first ten teams in line (a rule marks where each match made from the line
  would end) and the QR code that opens the join page.

The QR code points at the address the display itself was opened with, so open the display on the pit screen using
the address phones will use too. On a field with the usual addresses that is
`http://10.0.100.5:8080/displays/queueing`, and phones on the field's Wi-Fi then join at `http://10.0.100.5:8080/queue` (see
[Wi-Fi for devices, phones and screens](network/wifi.md#screens-the-audience-display-on-a-tv)). A phone on mobile data or
another network cannot reach the field computer, so it cannot join.

![The queueing screen: the match on the field, and beside it the team waiting to play with a code to scan](images/run/queueing.jpg)

## If it does not work

- **The code does not open on a phone.** The phone has to be on the field's Wi-Fi, and the screen opened with the field computer's address, not
  with `localhost`.
- **A team cannot leave the line.** That works only on the phone it joined with. Take it out on **Practice queue**, with the red cross.
- **The next match does not come by itself.** The last result has to be committed or discarded, and no other practice match may be waiting.

## Next

[Run the match](handbook.md#start), and [every screen and its address](run/displays.md).
