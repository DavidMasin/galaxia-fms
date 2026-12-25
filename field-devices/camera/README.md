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

## The page

<http://localhost:8791> on the collecting computer has everything in one place. A part shows up by itself when its
program runs.

- **Cameras.** All of them, each as large as fits. Click one, or press its number, to make it large; there the mouse
  wheel zooms and dragging moves around. A camera that is off says since when.
  *Settings* on a camera gives it a name and a place in the order, turns it off or starts it again; *Add a camera* adds one
  from the network.
- **Map.** The drawn field with the people, the robot and what each camera looks at, when the
  [follow program](../follow/) runs. Click a camera on it to see its picture. Below it are the follow program's messages and buttons, and the
  red *Stop the robot* is at the top in every view. It is no safety device: letting go of L1 is the real stop.
- **Looking back.** *Pause*, or drag the bar at the bottom: every camera shows the same moment of the last two minutes,
  one picture a second, and so does the map if the page was open then. The pictures stay for as long as you look. *Save picture*
  saves what a camera shows.
- **Recordings**, the match and *Put on air* are there when the receiver records, the FMS is connected, or the stream
  program runs.

*Keys* on the page lists the keys. `http://localhost:8791/view/<name>` is one camera and nothing else, for OBS or a second
screen, and `/view/all` all of them. `?fit=contain` shows the whole picture instead of filling the window, `?label=1` adds the name.

## The folder

`Documents\field-cameras`:

- `camera-<name>.jpg`: the newest picture. It is deleted when the camera has been silent for 15 seconds, so what is
  there is always the field now.
- `history\camera-<name>\`: the last two minutes, each file named by its time.
- `status.json`: each camera, and when its last picture came.

Closing the receiver deletes the pictures.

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
