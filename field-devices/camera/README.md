# Field cameras

Live video of the field from any number of cameras, collected on one computer, and one picture a second saved in a folder
there. Claude, or anything else that can read files, looks at the field through that folder.

Every computer runs the same program, `galaxia-camera`. It starts with the computer, finds the driver station PC by
itself, uses every camera that is plugged in, and starts again whatever stops.

Which page is for what, the first time in order, and what the warnings mean: [docs/cameras.md](../../docs/cameras.md).

## Set up

All computers have to be on the field's network (`10.0.100.x`).

**The driver station PC**, which gets all pictures: run `start-receiver.bat` once. Windows asks once for permission
to let the cameras in; without it the camera setup page says so and offers it again. The cameras show at
<http://localhost:8791>, on this computer only.

**A Windows computer with cameras** (the field PC): run `start-camera.bat` once. It uses all its cameras and calls them
`field-pc`, `field-pc-2` and so on. On another computer, change `NAME` in the file first, or double-click
`galaxia-camera.exe` instead and choose the cameras in the page.

Both copy the program to `%LOCALAPPDATA%\Galaxia cameras`, so the thumb drive can go, and let it start when somebody
signs in to Windows. Running a newer one once replaces it and keeps the settings.

**A Raspberry Pi with a camera** (3, 4, 5 or Zero 2 W; not the robot's Pi): write *Raspberry Pi OS Lite (64-bit)*, Trixie
or newer, on a card with Raspberry Pi Imager, and put the card in the computer again. Open **Add a Raspberry Pi with a
camera** in the camera setup page, or run `galaxia-camera card -name pi-2`. Then put the card in the Pi, plug in the camera and
the network, and turn it on. The camera is there after about ten minutes. Only that first time needs the internet.
On a Pi that runs already: `scp -r pi pi@its-name.local:galaxia-camera`, then on it
`sudo sh galaxia-camera/install.sh pi`, with the camera's name at the end. The same puts a newer version on, and
`sudo sh galaxia-camera/install.sh --back` brings the one before it back.

## More cameras

- **USB:** plug it in. A computer that is set up uses it within a few seconds, under the next free name.
- **A phone:** on the driver station PC, press "Use a phone as a camera" in the camera setup page (or open
  http://localhost:8791/phone) and scan the code with the phone. The phone warns once about the certificate, which this
  computer made itself. The page has to stay open, so give the phone a charger. No app is needed.
- **Network cameras:** add the `rtsp://` or `http://` address in the camera setup page, on any computer that is set up.
- **The Raspberry Pi's own camera connector:** plug it in and turn the Pi on.

The camera setup page is <http://localhost:8793> on each computer with cameras. There can be 16 cameras; each takes about
4 Mbit/s of the field's network. Only one program can use a USB camera at a time, so OBS has to take a camera's video from
the cameras page. A RealSense works as a colour camera, in a USB 3 port.

## Exposure and focus

A USB camera chooses its exposure, focus and colours by itself, and the whole picture changes when the light does or when
somebody walks by. "Lock exposure and focus" in the camera setup page keeps them as they are at that moment, also after the
camera was unplugged. Press it when the picture looks right, and again after the light in the tent has changed for good: a
locked picture gets too dark in the evening. Nothing is locked by itself.

## How late the pictures are

`late_ms` in `/cameras.json` says how long after it was taken a picture of the live video comes in, without what the camera
itself needs. With `video_zero`, other programs can tell when each picture was taken. The cameras page warns when the video
comes much too late; the quality stays the same, as other programs measure in these pictures.

## When something is wrong

The cameras page and the camera setup page say it in a sentence: not plugged in, used by another program, its computer
is not heard from, too little power for the Pi. `check.bat` (or `galaxia-camera check`) goes through everything on one computer,
from its cameras to the firewall, and says what to do. The log is `log.txt` in `%LOCALAPPDATA%\Galaxia cameras`; on a Pi,
`sudo journalctl -u galaxia-camera`. A Pi that does not answer: turn it on once more, then read `galaxia-started.txt` and
`galaxia-log.txt` on its card in any computer. They tell how it ended the time before.

**A camera's name is what its measured place hangs on.** It stays when the camera is moved to another port, as long as only
one camera of that model is missing. Then, or when the picture shifts for a minute, the cameras page asks for the camera to be
checked: look whether it still sees what it should, and measure again if not. Two cameras of one model that swap their
ports also swap their names, and only the pictures show it, so label the cables.

## Who may look

Only the driver station PC. To let others see the live pictures, for a stream on another computer for example, stop
the cameras in the camera setup page, add `"receive_options": ["-viewers", "10.0.100.5"]` to `settings.json` in
`%LOCALAPPDATA%\Galaxia cameras`, and double-click `galaxia-camera.exe` again.
They cannot change anything, and see no recordings.

## The page

<http://localhost:8791> on the driver station PC has everything in one place. A part shows up by itself when its
program runs.

- **Cameras.** All of them, each as large as fits. Click one, or press its number, to make it large; there the mouse
  wheel zooms and dragging moves around. A camera that is off says since when. *0.3 s late* is the time from the picture being taken
  to the screen, without what the camera itself needs.
  *Settings* on a camera gives it a name and a place in the order, turns it off, starts it again or locks its exposure and focus; *Add a camera* adds one
  from the network. *Has it moved?* on a camera means that its measured place may be wrong now: *Compare* shows what it
  should see and what it sees, in turn. If nothing jumps, press *It looks at the same place*.
- **Map.** The drawn field with the people, the robot and what each camera looks at, when the
  [follow program](../follow/) runs. Click a camera on it to see its picture. Below it are the follow program's messages and buttons, and the
  red *Stop the robot* is at the top in every view. It is no safety device: letting go of L1 is the real stop.
- **Looking back.** *Pause*, or drag the bar at the bottom: every camera shows the same moment of the last two minutes,
  one picture a second, and so does the map if the page was open then. The pictures stay for as long as you look. *Save picture*
  saves what a camera shows.
- **Recordings**, the match with its robots and their batteries, and *Put on air* are there when the receiver records, the FMS is connected, or the stream
  program runs.

*Keys* on the page lists the keys. `http://localhost:8791/view/<name>` is one camera and nothing else, for OBS or a second
screen, and `/view/all` all of them. `?fit=contain` shows the whole picture instead of filling the window, `?label=1` adds the name.

## The folder

`Documents\field-cameras`:

- `camera-<name>.jpg`: the newest picture. It is deleted when the camera has been silent for 6 seconds, so what is
  there is always the field now.
- `history\camera-<name>\`: the last two minutes, each file named by its time.
- `status.json`: every camera there ever was, also those that are off (`live` says which are on), and what is wrong.
- `known-cameras.json` and `right-place`: what the camera program remembers, with a few small grey pictures of what each
  camera should see, by day and by lamplight.

Stopping the camera program deletes the pictures, but not the small grey ones.

## What it is not

- Not a safety device. Nothing stops or starts because of a picture; a person stays at the stops.
- Not private on the field's network: pictures travel unencrypted, and anyone on that network can send pictures too.
  Aim the cameras at the field, and tell the people there.

## The parts by themselves

`galaxia-camera demo -cameras 3` shows simulated cameras on the cameras page, for working on whatever uses them
(`-videos a.mp4` plays files). `receive`, `send` and `list` are the parts without any setup; `-h` behind each shows its options. The
camera program from 2026-12-25 and this one work together, whichever computer gets the new one first.

For other programs: `/cameras.json` has every camera with its state and the paths of its picture and video. Changes are
JSON to `/api/cameras/<name>`: `label`, `order`, `on`, `restart`, `lock`, `checked`; `POST /api/cameras` with a `url` adds a network
camera and `DELETE` removes one.

## Building it

```sh
GOOS=windows GOARCH=amd64 go build -o field-devices/camera/galaxia-camera.exe ./cmd/galaxia-camera
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o field-devices/camera/pi/galaxia-camera-arm64 ./cmd/galaxia-camera
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 go build -o field-devices/camera/pi/galaxia-camera-armhf ./cmd/galaxia-camera
```
