# Field cameras

Live video of the field from any number of cameras, collected on one computer, and one picture a second saved in a folder
there. Claude, or anything else that can read files, looks at the field through that folder.

Every computer runs the same program, `galaxia-camera`. It starts with the computer, finds the driver station PC by
itself, uses every camera that is plugged in, and starts again whatever stops.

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

## The folder

`Documents\field-cameras`:

- `camera-<name>.jpg`: the newest picture. It is deleted when the camera has been silent for 6 seconds, so what is
  there is always the field now.
- `history\camera-<name>\`: the last two minutes, each file named by its time.
- `status.json`: every camera there ever was, also those that are off (`live` says which are on), and what is wrong.
- `known-cameras.json` and `right-place`: what the camera program remembers, with a few small grey pictures of what each
  camera should see, by day and by lamplight.

Stopping the camera program deletes the pictures, but not the small grey ones. Recordings stay.

## Recordings, and the FMS

The camera program on the driver station PC follows the match in Galaxia FMS, and records every match from every
camera: from 3 seconds before the countdown until 10 seconds after the end. They go to
`Documents\field-cameras\recordings`, a folder for each match with an ordinary `.mp4` for each camera and
`recording.json`: the teams, the score, and at which second each phase, score and foul came, and a robot was stopped or
lost its connection. A video is saved as the camera sent it, so recording costs the computer very little; a match of
three minutes takes about 90 MB a camera. A start that is called off leaves nothing.

- **Recordings stay after the program is closed**, unlike the pictures. Tell the people at the field that matches are
  recorded. `-record-matches=false` turns it off.
- Above 50 GB the oldest matches are deleted; `-keep-gb 200` changes that, and `0` keeps all. What somebody recorded by
  hand, and clips, are never deleted by themselves. With less than 5 GB free on the disk nothing is recorded,
  and the pages warn from 10 GB.
- After a power cut, a recording that was cut off is finished at the next start.
- The marks are about when something happened, also when a camera's video came late over a full network. What a camera
  itself needs for a picture is not known, so a mark can be early by a fraction of a second.

In normal mode, where the FMS runs no matches, the field app's **practice timer** does the same: Start in the timer
starts a recording, with a mark for each phase, and it ends 5 seconds after the last phase, at Reset, or after a pause
of a minute. Without the timer, record by hand.

The FMS is looked for at `10.0.100.5:8080`; `-fms <address>` is for another one, and `-fms ""` for none. The field app
is looked for on the same computer (`-field-app <address>` for another). While the FMS wants logins, make an API token
of the read-only role in it (Setup, Users and API Tokens) and give it with `-fms-token`. These options go after
`receive`.

The FMS shows the cameras on **Run, Cameras**, on Match Play and in the field app: which are live, and what was
recorded. It is told names and times only. The videos can be seen only on the driver station PC, also when others may
look at the live pictures.

For programs on the driver station PC, at `http://localhost:8791`:

| Address | What |
|---------|------|
| `GET /fms.json` | the match on the field: state, time left, teams, score, robots |
| `GET /recordings.json` | all recordings, the newest first, each with its videos and marks |
| `POST /recordings/start` `{"name": "Drive practice"}`, `POST /recordings/stop` | record by hand, 3 hours at most |
| `POST /recordings/clip` `{"seconds": 30}` | save the last seconds of every camera, 60 at most |
| `POST /recordings/<id>/delete` | delete one |

A POST needs `Content-Type: application/json`.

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
