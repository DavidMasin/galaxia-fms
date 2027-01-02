---
title: Choose and place the cameras
description: Which cameras work with Galaxia, USB, Raspberry Pi, phone or network, how many, where to hang them and how to aim them.
---

# Choose and place the cameras

Which camera to buy or to take from a drawer, where to hang it, and which way to turn it. For whoever hangs the cameras, before they
get on the ladder.

> [!NOTE]
> Three USB cameras were used on a real field in December 2026, one of them on a Raspberry Pi 4. Phones, network cameras, the Pi's
> own camera connector, *Aim the cameras* and everything else here were tried in simulation only. Tell us how it went:
> [issues of the repository](https://github.com/Galaxia5987/galaxia-fms/issues).

## Which camera

| Camera | What it needs | Good for |
|--------|---------------|----------|
| **USB camera** | A Windows computer near it, or a Raspberry Pi. Nothing to install | The first choice |
| **Raspberry Pi with a USB camera, or a camera on its own connector** | A Pi 3, 4, 5 or Zero 2 W, its own power supply, an SD card. The internet once, for about ten minutes | A corner without a computer |
| **Phone** | The field's Wi-Fi, a charger, and its page left open. No app | Another view for one evening |
| **Network camera** | Its video in H.264 or H.265 over `rtsp://` or `http://`. Best one that speaks ONVIF, so that it is found by itself | A camera that hangs there already |

What the program asks of a USB camera is little: that Windows or the Pi knows it without a program of its maker. The live video is at most
1280 pixels wide, so a 4K camera gives you nothing more. More useful are:

- **A wide view.** With a narrow one you see half of the field or hang it very far away.
- **Exposure and focus that can be locked**, as most USB cameras allow: *Lock exposure and focus* in the camera setup page.
- **A thread for a tripod or clamp.** A camera that slips has to be measured again.

Only one program can use a USB camera at a time. Close OBS and the browser's pages that use it; OBS can take the video from the
cameras page instead ([streaming](../live-stream.md)).

> [!TIP]
> On a laptop none of its cameras is turned on by itself, as one of them looks at whoever sits there.

## How many, and on which computer

- **One** is enough to see what the robot did. **Two** that see the same floor from different sides are needed for
  [the field in 3D](field-3d.md) and for the map.
- **Up to 12 are advised; the program takes 16.** Each sends about 4.4 Mbit/s to the driver station computer.
- Each takes about a fifth of a processor core on the computer it is plugged into.
- Give each its own USB port of the computer itself. Two on one hub are often too much for it.
- Not on the robot's Raspberry Pi, if your robot controller is one.

## Cameras and FMS mode

**In FMS mode, with a switch that separates the teams, the cameras of other computers do not reach the driver station computer.** Its cable
then leads to its team's network only, and the other computers look for it on the field's network. Cameras that are plugged into the
driver station computer itself go on, and so do their films. In normal mode all of them arrive.

For films from every camera in matches with the FMS, let a computer that drives no robot collect them: give it the address `10.0.100.20` and a switch port of
the field's network, and choose **Driver station computer** there in the setup program. The cameras page and the films are then on that computer, not in the
Recordings window of the one that drives. The steps, and how one computer has both addresses in normal mode, are in
[The field and its network](../network/index.md#if-that-computer-also-collects-the-cameras).

> [!NOTE]
> **Not tried.** This is how the programs and the switch settings are written. Nobody has run cameras of several computers through
> a match in FMS mode on a real field yet. Try it before the event, and [tell us](https://github.com/Galaxia5987/galaxia-fms/issues).

## Where to hang them

1. **High**, so that a robot does not hide what is behind it. On the real field they hung at about 2.5 and 3.5 metres.
2. **Looking down at the floor**, from outside the field. Sky, lamps and windows in the picture make the floor dark.
3. **Opposite each other, or at two corners**, with a part of the floor that both see.
4. **Where nobody touches them**, and with the cable tied so that it does not pull at them.
5. **With a label on the camera and on its cable.** The camera's place goes by its name. Two cameras of one model that swap their
   ports swap their names too.

> [!WARNING]
> Fasten a camera that hangs above people twice: with its clamp, and with a cord or a cable tie that holds it when the clamp slips.
> Hang it while nobody is underneath and the robot is disabled.

Aim at the field, not at the spectators, and say at the entrance that it is filmed. Where that is not enough, use [Blur](../blur.md).

## Add one

- **USB:** plug it into a computer that is set up. It shows up by itself within seconds, under the next free name.
- **A phone:** on the cameras page, **Add a camera**, then **Use a phone as a camera**. Scan the code. The phone warns about the
  certificate, which your computer made itself; the page says how to go on. Press **Start**, and put the phone on its side.
- **A network camera:** on the camera setup page (<http://localhost:8793>), **Add a network camera**, then **Look for network
  cameras**. Give the name and password that are set in the camera. If none is found, type its address. Its password is kept on that
  computer.
- **A Raspberry Pi:**
    1. Write **Raspberry Pi OS Lite (64-bit)** on an SD card with Raspberry Pi Imager, and put the card in the computer again.
    2. On the camera setup page of a Windows computer, open **Add a Raspberry Pi with a camera**, choose a name, and press **Make the card**.
       Leave the Wi-Fi empty if the Pi gets a cable.
    3. Put the card in the Pi, plug in the camera and the network, and turn it on. After about ten minutes the cameras page asks
       whether to let it in. A Pi has no screen to compare the code with, so do this when you have just turned one on.

    Tick **Protect the card** if somebody will pull the Pi's plug without turning it off first. More is in the
    [Raspberry Pi part of the cameras guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/README.md#each-computer).

## Measure their places

The map, the 3D field and *Aim the cameras* have to know where each camera hangs. Skip this if you only want films.

1. Measure with a tape how high each lens is, and how far the lenses are from each other.
2. On the driver station computer run `measure.bat`. It is in `%LOCALAPPDATA%\Programs\Galaxia cameras\positions`, and needs Python.
   Its page opens at <http://localhost:8795>.
3. Do what the page says: one person walks around and stands still in some places. It says aloud when it has noted one.
4. It shows how sure each place is, and saves them for the other pages.

**Do it again whenever a camera was moved.** On the real field the doubt was about 35 cm.
How it works, and a more exact way with printed tags: [measuring the places](https://github.com/Galaxia5987/galaxia-fms/blob/main/field-devices/camera/positions/README.md).

## Aim the cameras

![Aim the cameras: both pretend cameras say Tilt down 12°, and how much of the field they see now and could see](../images/cameras/aim.jpg)

1. Open the cameras page on a laptop or a screen that you can see from the ladder, and press **Aim the cameras**.
2. It wants the measured places and the drawing of the field. If it asks for them, press **Measured places** and choose
   `positions.json` and `field-map.json`, before anybody turns a camera.
3. On each picture it says which way to tilt and by how much. Move the camera a little and wait a second.
4. Stop at **Good, leave it like this**. Fasten it, and measure the places again.

[More about it](../cameras.md#tilt-the-cameras-to-see-the-most-of-the-field): saying it aloud, and why whole people need another angle than the
most floor.

## If it does not work

[If there is no picture](no-picture.md). If the cameras page asks **Has it moved?**, press **Compare**
([what to do then](../cameras.md#what-the-warnings-mean)).

## Where to go next

- [Which page is for what](../cameras.md)
- [The recording light](../recording-light.md)
