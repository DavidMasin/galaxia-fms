# Field cameras

Pictures of the field from USB cameras, collected on one computer: live video at 30 pictures a second, and one picture
a second saved in a folder. Claude, or anything else that can read files there, looks at the field through that folder.

| Computer | Runs | Needs |
|----------|------|-------|
| The one that collects (the driver station PC, `10.0.100.20`) | `start-receiver.bat` | `galaxia-camera.exe` |
| A Windows PC with a USB camera (the field PC) | `start-camera.bat` | `galaxia-camera.exe` and `ffmpeg.exe` in the same folder |
| A Raspberry Pi with a USB camera | `pi/install.sh` | the `pi` folder, and the internet once for ffmpeg |

All of them have to be on the field's network (`10.0.100.x`). Start the collecting one first.

**The collecting computer.** Run `start-receiver.bat`. Windows asks once about the network: allow it on private and
public networks, as Windows often takes the field's network for a public one. The cameras show at
<http://localhost:8791>, on this computer only.

**The Windows PC with a camera.** Run `start-camera.bat`. With several cameras it asks for the one that looks at the
field; answer `a` for all of them, and the second one is called `field-pc-2`. A RealSense works as a colour camera on Windows, in a USB 3
port; its depth is not used. Only one program can use a USB camera at a time, so not this and OBS together.

**The Raspberry Pi** (3, 4, 5 or Zero 2 W, with Raspberry Pi OS). Do not use the robot's Pi. Copy the `pi` folder to it
from the collecting computer and install, with the Pi's own user name and host name:

```sh
scp -r pi pi@raspberrypi.local:galaxia-camera
ssh -t pi@raspberrypi.local "sudo sh galaxia-camera/install.sh"
```

It starts by itself from then on. `sudo journalctl -u galaxia-camera -f` shows what it is doing.

Several computers can receive at once: put their addresses with commas between, such as `10.0.100.20,10.0.100.109`.
Another address or name: change `TO` and `NAME` in `start-camera.bat`, or give them to the Pi's installer
(`sudo sh install.sh 10.0.100.20 pi`). Two cameras cannot have the same name. Each camera's video takes about
4 Mbit/s of the field's network; `-rate 15` after the name halves the pictures a second for a slow computer. If the camera stays black or is not
found, run `galaxia-camera list`.

## The folder

`Documents\field-cameras`:

- `camera-<name>.jpg`: the newest picture. It is deleted when the camera has been silent for 15 seconds, so what is
  there is always the field now.
- `history\camera-<name>\`: the last two minutes, each file named by its time.
- `status.json`: each camera, and when its last picture came.

Closing the receiver deletes these pictures. Recordings stay.

## Recordings, and the FMS

The collecting computer follows the match in Galaxia FMS, and records every match from every camera: from 3 seconds
before the countdown until 10 seconds after the end. They go to `Documents\field-cameras\recordings`, a folder for
each match with an ordinary `.mp4` for each camera and `recording.json`: the teams, the score, and at which second
each phase, score and foul came, and a robot was stopped or lost its connection. A video is saved as the camera sent
it, so recording costs the computer very little; a match of three minutes takes about 90 MB a camera. A start that is
called off leaves nothing.

- **Recordings stay after the program is closed**, unlike the pictures. Tell the people at the field that matches are
  recorded. `-record-matches=false` turns it off.
- Above 50 GB the oldest matches are deleted; `-keep-gb 200` changes that, and `0` keeps all. What somebody recorded by
  hand, and clips, are never deleted by themselves. With less than 5 GB free on the disk nothing is recorded,
  and the pages warn from 10 GB.
- After a power cut, a recording that was cut off is finished at the next start.

In normal mode, where the FMS runs no matches, the field app's **practice timer** does the same: Start in the timer
starts a recording, with a mark for each phase, and it ends 5 seconds after the last phase, at Reset, or after a pause
of a minute. Without the timer, record by hand.

The FMS is looked for at `10.0.100.5:8080`; `-fms <address>` is for another one, and `-fms ""` for none. The field app
is looked for on the same computer (`-field-app <address>` for another). While the FMS
wants logins, make an API token of the read-only role in it (Setup, Users and API Tokens) and give it with
`-fms-token`. These options go after `receive`.

The FMS shows the cameras on **Run, Cameras**, on Match Play and in the field app: which are live, and what was
recorded. It is told names and times only. The videos can be seen only on the
collecting computer, also when others may look at the live pictures.

For programs on the collecting computer, at `http://localhost:8791`:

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

## Building it

```sh
GOOS=windows GOARCH=amd64 go build -o field-devices/camera/galaxia-camera.exe ./cmd/galaxia-camera
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o field-devices/camera/pi/galaxia-camera-arm64 ./cmd/galaxia-camera
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 go build -o field-devices/camera/pi/galaxia-camera-armhf ./cmd/galaxia-camera
```
