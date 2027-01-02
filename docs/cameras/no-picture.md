---
title: If there is no camera picture
description: Every message of the camera programs when a picture is missing, late, black or frozen, and what to do about it.
---

# If there is no picture

For somebody at the field whose camera shows nothing, or something old. Find the sentence that you see, and do what stands beside it.

**Start here:**

1. On the driver station computer open the cameras page, <http://localhost:8791>. A camera without a picture says why, often with a
    button that helps.
2. On the computer that the camera is plugged into, open the camera setup page, <http://localhost:8793>. The box at its top says
    the one thing to do next, until it says **Everything works**.
3. Still nothing? Run `check.bat` on that computer. It goes through everything and changes nothing. Lines with `PROBLEM` say what to do.

`check.bat` and `start-receiver.bat` are in `%LOCALAPPDATA%\Programs\Galaxia cameras` if you used the setup program, and otherwise in your
`galaxia-cameras` folder. The programs call the driver station computer "the driver station PC".

> [!NOTE]
> The sentences are from the program as it is. That each comes up with the real fault was tried with simulated cameras, not with every
> real one. Is one wrong or missing? [Tell us](https://github.com/Galaxia5987/galaxia-fms/issues).

![The cameras page: two cameras are off since 14:46 and say that their computer is not heard from](../images/cameras/camera-off.jpg)

## The page does not open

| You see | What to do |
|---------|-----------|
| The browser cannot reach `localhost:8791` | These pages open only on the computer itself. Are you at the driver station computer? Then start **Galaxia Camera Setup** from the Start menu, or `start-receiver.bat` |
| **The camera program on this computer has stopped** | It starts again within half a minute. If not, run `start-receiver.bat` |
| **Waiting for the first camera** | No camera was added yet: [the first picture](overview.md#the-first-picture) |
| **The camera program does not answer. It may be starting.** (setup page) | Wait a little. Then start **Galaxia Camera Setup** again |

## The camera itself

| It says | What to do |
|---------|-----------|
| **Not plugged in** | Plug it in; it comes back by itself |
| **Turned off** | Press **Turn it on** |
| **No camera is plugged in. Plug one in and it shows up here.** | Another USB port. Does Windows' own Camera app show it? |
| **Another program is using this camera** | Close OBS, browser pages and video calls on that computer. If there is none, another USB port |
| **This USB port carries too much already** | A port of the computer itself, not a hub that two cameras share |
| **The camera keeps stopping** | Another USB port, no hub, a shorter cable |
| **This computer does not let programs use the camera** | Windows Settings, Privacy & security, Camera: let desktop apps use it |
| **A part of the camera program is missing on this computer** | Run the setup program again. If it happens again, the virus scanner takes ffmpeg away |
| **Its picture stood still, so it is being started again** | Wait half a minute. If it keeps happening, pull its plug and put it back |
| **The phone's page is closed, or the phone is asleep** | Open the page on the phone again, and keep the phone on a charger |
| **The Pi gets too little power now** | Its own power supply and a short cable. Weak power can damage its card |
| **The Pi is too hot and has slowed down** | Give it air |

## A network camera

| It says | What to do |
|---------|-----------|
| **No new one answers** | It has to be on the field's network. Some want ONVIF turned on in their own page first. Or type its address |
| **The camera does not answer** | Its power, its cable, its address |
| **The camera wants a name and password** | Remove it, and add it with `rtsp://name:password@address/...` or from the list of found ones |
| **The camera refuses this name and password** | Look in the camera's own page whether that user may see the video |
| **The camera answers, but not at this address** | The path after the address is wrong: look it up in the camera's manual |
| **The camera's video keeps breaking off** | Its cable or Wi-Fi; turn the camera off and on |

## From one computer to the other

| It says | What to do |
|---------|-----------|
| **Let this computer in**, or **Waits to be let in** | On the driver station computer, on the cameras page: compare the code and press **Let it in** |
| **Connect this computer to the field's network** | It has no address that begins with `10.0.100`: the field's switch or Wi-Fi |
| **Looking for the driver station PC** | Turn that one on. If it runs, look at its camera setup page: it may ask to let the cameras in |
| **The driver station PC does not answer** | Is it on, and on the field's network? It goes on by itself when it answers. In FMS mode that is [expected](choosing-and-placing.md#cameras-and-fms-mode) |
| **Let the other computers' cameras in** (on the driver station computer) | Press **Let them in**, and answer Windows' question with **Yes** |
| **The computer ... is not heard from** | That computer is off, asleep or not on the network. Turn off sleep in Windows' power settings |
| **A camera on another computer is also called ...** | Press **Rename** at one of them, on its computer |
| **The driver station PC has as many cameras as it can take** | 16. Remove one that is not used any more |
| **The driver station PC cannot save the pictures** | Its disk is full |
| **It runs an older camera program than the driver station PC** | Run the same setup program on both |

## There is a picture, and something is wrong with it

| You see | What it means, and what to do |
|---------|------------------------------|
| A dimmed picture, **2.5 s late** | It is not the field now. A cable in place of Wi-Fi, fewer cameras on that computer, other programs closed. From about 3 seconds on it is not shown at all |
| **is black**, **shows nothing** | Something over the lens, or no light. Otherwise pull its plug and put it back |
| **is frozen** | The same picture again and again. Pull its plug and put it back |
| **is far too dark** | Light. If its exposure is locked, unlock it on its setup page |
| **sends no video** | Only single pictures come, and nothing can be recorded. Turn it off and on again on the cameras page |
| **Has it moved?** | [Compare the two pictures](../cameras.md#what-the-warnings-mean) before you trust the map or let the robot follow anybody |

**Never drive by a picture that is late**, and never take a camera for a safety device. Look at the robot.

## There is a picture and no recording

Press the recording light at the top of the cameras page: it says what is missing. Then see
[Enables that left no film](missing-films.md).

## If nothing here helps

Open an [issue](https://github.com/Galaxia5987/galaxia-fms/issues) with what `check.bat` printed and the end of `log.txt` from
`%LOCALAPPDATA%\Galaxia cameras`. Read both first and take out passwords: a network camera's address can hold one. Do not send `settings.json` from that folder, as
it holds your computer's key and the FMS token.
