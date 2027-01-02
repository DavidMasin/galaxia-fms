---
title: What leaves the field
description: Everything Galaxia can send to the internet, who switches it on and what exactly goes, and how to treat films and names of people.
---

# What leaves the field

This page is for whoever answers for the people at the field, such as a mentor or a school. It lists everything that Galaxia can send to
the internet, who switches it on and what goes.

**The short answer:** Galaxia works without internet. It has no account with us, sends no statistics and reports no crashes. Accounts, scores,
recordings and the robot's data stay on your computers. **One thing is on from the start:** the numbers of the teams you add are
looked up at The Blue Alliance. Everything else waits until somebody switches it on or presses a button.

This was read from the programs of release 1.6.1. It is about Galaxia's own programs, not about Windows, OBS, the FIRST Driver Station or the robot
code you run beside them.

## The list

| To | On at first? | Who switches it | What goes |
|---|---|---|---|
| [The Blue Alliance, looking teams up](#the-blue-alliance) | **Yes** | An admin | Team numbers |
| [The Blue Alliance, publishing](#the-blue-alliance) | No | An admin | Teams, schedule, results, rankings, alliances, awards |
| [Nexus](#nexus) | No | An admin | The event code, and which match runs or ended |
| [GitHub](#the-update-button) | Only on a press | Whoever presses **Look for a new version** | The question for the newest release |
| [Apple, for a locked phone](#the-phone-app) | No | Somebody at the field computer | One fixed line, without names |
| [DogLog and your cloud storage](#doglog-and-your-cloud-storage) | No | Somebody at the driver station computer | Films and logs |
| [YouTube or another streaming service](#the-livestream) | Only on **Go live** | Whoever runs the stream | Live pictures and sound |
| [Your webhooks](#webhooks) | None at first | An admin | The events you choose |
| [Pages shown on a display](#displays-with-a-page-from-the-internet) | No | Whoever sets up the display | What any browser sends to that site |
| [The test of the internet](#the-fields-internet) | While its guide is open | Somebody at the field computer | A request without data |
| [Driving from home](#driving-from-home) | No | Somebody at the robot | The robot's traffic, through Tailscale |

Whoever gets a request also sees the internet address it comes from, as with every website.

## The Blue Alliance

**Looking teams up.** When you add a team, Galaxia asks [The Blue Alliance](https://www.thebluealliance.com) for its name, place, school, robot name,
awards and picture. The team's number goes out, and no names of people. Without internet it tries again until it works.

To switch it off: **Setup → Settings**, untick **Enable Team Info Download (From The Blue Alliance)** and save. Do it before you add teams.

**Publishing** is for official events and off. It needs an event code and keys from The Blue Alliance. With **Enable The Blue Alliance publishing** on,
the matches and their results go out after each committed match, and the rest at the press of a button or when the alliances are final. Each time, the
makers of Cheesy Arena, on which Galaxia is built, also get a short message at `cheesyarena.com` with the event code and the kind of data, to count how
much it is used.

## Nexus

[Nexus](https://frc.nexus) organises the queue at events. Both switches are in **Setup → Settings**, and off.

- **Enable Nexus lineups** asks Nexus which teams play in a match. The event code and the match go out.
- **Enable Nexus AutoQueue** tells Nexus that a match started or that its score is in, with the match's name and who won, and when a break
  starts and ends.

## The Update button

Galaxia never looks for a new version by itself. **Look for a new version** asks GitHub for the newest release, and **Update** downloads it from
there. Nothing about your field, its teams or its people goes along. See [Installing](../installing.md).

## The phone app

The app talks to your field's computer, encrypted, and to nobody else of its own accord. Apple and Google know that you installed it, as with every app.

An iPhone that is locked can be told that the field needs somebody. There are two ways, both off, and the app in release 1.6.1 is built without
either:

- **Over the field's Wi-Fi:** nothing leaves the field.
- **Through Apple:** Apple gets the phone's push token, the app's id, a signature, and the line "Something at the field needs you". Not which
  field, which person or what happened.

More in [Notices](../notices.md#being-told-on-a-locked-phone).

## DogLog and your cloud storage

Off until somebody sets it up on the driver station computer and turns it on. Then, for each recording:

- **To your own storage**, such as a bucket at Cloudflare: the robot's log and the cameras' films. **The films show whoever was in the picture.**
- **To DogLog's Cloud:** file names and sizes, the cameras' names, the time and length, the match, the event and the team number. No films and no logs.
- **Not sent:** the driver's name, the name somebody gave a recording, and notes typed at a mark, unless you tick **Send the notes typed at marks to
  DogLog**.

The robot's log holds what your robot code writes into it. Turning it off ends the sending, and what was sent stays there until you delete it.
More in [DogLog](../doglog.md#what-leaves-the-computer-and-who-can-see-it).

## The livestream

Nothing is streamed until a person presses **Go live**. Then the pictures of the cameras on air, the sound, the score and the robot's
values that are on the picture go to the service you chose, such as YouTube. Start with a **Private** broadcast.

**Test the internet** in the stream program sends random data to a public test server of Cloudflare to measure your line. Nothing of the field is in it.

More in [Livestreaming the field cameras](../live-stream.md).

## Webhooks

A webhook sends events to an address that an admin types in. That can be a program on the field or a website. It gets the events chosen for
it, such as a match with its teams and result. Events about the field's work can hold more than that, so choose only what the program needs, and use
an `https://` address for anything on the internet. More in [Webhooks](../webhooks.md).

## Displays with a page from the internet

The Twitch, YouTube and web page displays load that site in the browser of the display. The site then sees that browser, as when you open
it yourself.

## The field's internet

Galaxia Field can bring the school's internet to the field computer and the phones on the Wi-Fi. It is off until you set it up. While its guide is open and
the internet is on, it asks test pages of Microsoft (`www.msftconnecttest.com`) and Google (`www.gstatic.com`), and looks at the way to `1.1.1.1`, to
see whether the internet works. Nothing of the field goes along.

The phones then ask the field computer for the addresses of websites, and it passes the questions on to the Wi-Fi router.

## Driving from home

The robot can be reached from home through [Tailscale](https://tailscale.com), a private network over the internet. It is set up by hand and
switched on at the robot each time. See
[the guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md).

## Setting up, by hand

A few setup tools download what they install, when you run them: the SystemCore setup from GitHub and from the makers of the CANivore, and the robot follow
program its models for seeing people and understanding speech. The films and the voice are then worked on at the field, not on the internet.

## Films and names of people

Cameras film people, and at a school many of them are minors. Galaxia cannot know who agreed. A person has to ask.

1. **Tell everybody** that the field records, before the first evening. Ask the school which consent it needs.
2. **Blur what nobody needs to see.** For each camera you can blur an area, and the faces in its recordings ([how](../blur.md)). What is sent to DogLog
   and cut into clips then has the blur.
3. **Do not count on blurred faces.** Faces that are turned away, covered, dark or far off are missed, and a shirt or a voice gives a person away too. Where
   nobody may be recognised, blur the whole area or turn the camera.
4. **Faces are not blurred live.** A camera with faces blurred is kept off the stream unless a person lets it on.
5. **The film without blur stays on the computer** until you tick **Delete the film without blur**.

**Names:** a person's name belongs in their account and nowhere else. Do not name a camera, a device, a recording or an event after a person: some of these
names are sent on, and everybody on the field's network can read others. The driver's name on the Practice page is one
that everybody can read: write "Driver 1" there when guests are on the network.

**Backups** hold the accounts, and the names in the robot's journal. Keep them where only you can read them
([what is in one](../backup.md)).

## To be sure that nothing leaves

Unplug the cable that brings the internet to the field, and see that no computer, phone or robot of the field has another way out: a second
Wi-Fi, mobile data, or a robot set up for driving from home. Galaxia cannot check that for you. Everything at the field goes on working.

## Where to go next

- [What Galaxia protects and what it does not](security.md)
- [Blur in the recordings](../blur.md)
