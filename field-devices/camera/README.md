# Field cameras

Live video of the field from any number of cameras, collected on one computer, and one picture a second saved in a folder
there. Claude, or anything else that can read files, looks at the field through that folder.

Every computer runs the same program, `galaxia-camera`. It starts with the computer, finds the driver station PC by
itself, uses every camera that is plugged in, and starts again whatever stops.

Which page is for what, the first time in order, and what the warnings mean: [docs/cameras.md](../../docs/cameras.md).

## Set up

All computers have to be on the field's network (`10.0.100.x`).

On a Windows computer `galaxia-cameras-setup.exe` from the release does all of this from one file
([how](../../docs/installing.md#the-cameras)). What follows is the same by hand, with the folder.

### The first five minutes

1. Copy the whole folder to the computer: first the driver station PC, then each computer with cameras.
2. Double-click `start-receiver.bat` on the driver station PC. Say yes when Windows asks. A browser page opens and has
   no camera yet.
3. On a computer with cameras, plug them in and double-click `galaxia-camera.exe`. If Windows says that it does not know the
   program: *More info*, *Run anyway*. This page opens:

   ![The camera setup page with two cameras to choose from](images/choose.jpg)

   The box at the top always says the one thing to do next. The cameras show what they see and are ticked already; take the tick
   away from one that should not be used, and press the button under them. On a laptop none is ticked or turned on by
   itself, as one of them looks at who sits there: press a black picture to see what that camera sees.
4. On the driver station PC, the cameras page <http://localhost:8791> now says that this computer wants to send pictures.
   Compare the code with the large one on the camera computer and press **Let it in**. That is needed once for each computer.
5. A few seconds later the camera computer says **Everything works**, and the cameras show on the driver station PC.

   ![Both cameras are sending](images/sending.jpg)

That is all: from now on they start with the computers. On the field PC, `start-camera.bat` does step 3 by itself.
When something does not work, double-click `check.bat` on that computer; it says what.

### Each computer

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
the network, and turn it on. After about ten minutes the cameras page asks whether to let it in, and then the camera is
there. A Pi has no screen to compare the code with, so do it when you have just turned one on. Only that first time needs
the internet.
On a Pi that runs already: `scp -r pi pi@its-name.local:galaxia-camera`, then on it
`sudo sh galaxia-camera/install.sh pi`, with the camera's name at the end. The same puts a newer version on, and
`sudo sh galaxia-camera/install.sh --back` brings the one before it back.

**Pulling the plug of a Pi** can damage its card while something is written on it. "Protect the card" in the form (or
`-protect`) prevents that: once set up, the Pi writes only to its memory. On the card it puts just the cameras' settings when
they change, a network camera's password among them, and a short note at each start. A Pi that runs already:
`sudo galaxia-camera-check protect`. To put a newer version on, `sudo galaxia-camera-check unprotect` first, then install it
with `--protect` in front of the name; each step restarts the Pi. Or make the card again. Of a protected Pi's log only the
moment when the network went away is kept, in `galaxia-log.txt` on the card. It is off unless chosen, as it was tried on an
emulated Pi only.

## More cameras

- **USB:** plug it in. A computer that is set up uses it within a few seconds, under the next free name.
- **A phone:** on the driver station PC, press "Use a phone as a camera" in the camera setup page (or open
  http://localhost:8791/phone) and scan the code with the phone. The phone warns once about the certificate, which this
  computer made itself. The page has to stay open, so give the phone a charger. No app is needed.
- **Network cameras:** in the camera setup page, on any computer that is set up, open **Add a network camera** and press
  **Look for network cameras**. It lists those on the field's network (`10.0.100.x`, no other) that speak ONVIF, as most
  do; some want it turned on in their own page first. Type the camera's name and password and press Add: the program asks
  the camera for its video, about 1280 wide where there is a choice. Or type its `rtsp://` or `http://` address. The
  password stays in `settings.json` on that computer; programs there can also see it in the running ffmpeg's command.
  H.265 works too, and so do long gaps between whole pictures: the video is made new on that computer, which took a third of
  a processor core for a 1920 x 1080 camera in H.264 and half of one in H.265. The first picture can take 20 seconds.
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
While no video comes, `late_ms` is how old the newest single picture is. With more than 3 seconds a camera is not `live` in
`/cameras.json` and `status.json`, but `starting`, until its pictures are of now again.

A video cannot fall behind for long. When a computer has too much to do and its camera's pictures are more than 3 seconds
late for 5 seconds, that camera is started again, which brings it back to now. When the network is too slow, what still waits
is thrown away. While the computer or the network stays overloaded, this repeats, so close what takes the time.

## How many cameras

Each sends about 4.4 Mbit/s to the driver station PC. On a 100 Mbit/s port, as most of a ProCurve 1700-24's are, 20 cameras
still came in time in a test with simulated ones and 22 did not; the robot's connection uses that port too, so stay below
12, or put that PC on a gigabit port. The camera program itself needs little there: 11 % of one processor core for 16
cameras. Making the video takes about a fifth of a core for each camera on the computer it is plugged into.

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

## A key for each camera computer

Each camera computer makes a key of its own and signs with it all that it sends: every picture, every report, and the
start of every video. The driver station PC takes them only from computers that somebody let in on the cameras page, and remembers their
keys. The secret half of a key stays on its computer, so listening on the network does not help anybody, and what was
recorded there cannot be sent again.

- **Cameras from before there were keys go on working.** They count as set up, and need no key until their computer gets one.
  Once the new program is on it, the cameras page asks; its pictures come before and after that press. A computer that
  keeps the old program goes on without a key, and *Settings* on its cameras says so.
- **A computer with the old program that was not there before** is asked about too, without a code. It can be let in, but better
  put the new program on it.
- **A new camera on a computer that was let in**, another address or another name for it: nothing to do.
- **A computer is lost or given away:** *Settings* on one of its cameras, *Take its key back*. Its cameras stop at once.
- **The page warns** when the computer that asks uses the name of one that was let in with another key, or names of cameras that
  come from elsewhere. Anybody can say any name; the code is what only the right computer has.
- **Not now** hides the question until the camera program on the driver station PC starts again.
- The driver station PC's own cameras need no key, and a phone has the one from its QR code.
- The keys are in `known-cameras.json` on the driver station PC (the public halves) and in each computer's own `settings.json`.
  Without `known-cameras.json` every computer has to be let in again. When an older camera program has run on the driver station PC in between, the
  keys are forgotten: the cameras go on, and the page asks again.
- `galaxia-camera send` has a key as well, in `send-key.txt` beside the settings, and prints its code.

## Who may look

Only the driver station PC. To let others see the live pictures, for a stream on another computer for example, tick them in
the field app: [who may look at the cameras](../../docs/computers.md#who-may-look-at-the-cameras). Without `galaxia-guard`
on the driver station PC, do it by hand: stop
the cameras in the camera setup page, add `"receive_options": ["-viewers", "10.0.100.5"]` to `settings.json` in
`%LOCALAPPDATA%\Galaxia cameras`, and double-click `galaxia-camera.exe` again.
They cannot change anything, and see no recordings.

`10.0.100.5` is the field PC. Once it is listed, the FMS there also shows the newest picture of each camera in the
[phone app](../../docs/app.md), to admins and field technicians who are signed in and to nobody else. If the cameras are
received on the FMS's own computer, it needs no listing.

What the programs listen on, and what a stranger could do who is on the field's network (all other addresses, such as the
internet's, are refused):

| Port | Who gets in | The worst a stranger there could do | Tests in `camera/` |
|------|-------------|-------------------------------------|--------------------|
| 8791, sending pictures, video and reports | Computers with a key that was let in, and cameras from before there were keys | Ask to be let in, up to 4 times from one address. For a camera that has no key yet: pretend to be it **while the real one's computer is off**, or keep it out by reporting its name. Its measured place goes by the name, so the follow program would believe those pictures. Someone who can change what passes on the network, and not only listen, could put another video behind a signed start | `TestReceiverRefuses`, `TestSignatures`, `TestSignatureIsForOneReceiver`, `TestStrangersCannotFillTheList`, `TestCamerasFromBeforeGoOnUntilTheyHaveAKey`, `TestACameraStaysItsComputers`, `FuzzVideo` |
| 8791, looking | The driver station PC, who is ticked in the field app, and who is in `-viewers` | Nothing. Someone who takes the address of a listed viewer sees the pictures. If that viewer is the FMS, so does whoever is signed in there as an admin or a field technician | `TestReceiverRefuses`, `TestViewers`, `TestViewersFromTheFieldApp` |
| 8791, changing (`/api/`) and the phone's QR code | The driver station PC | Nothing | `TestReceiverRefuses`, `TestPhonePagesAreOnlyForThisComputer` |
| 8791 UDP, the question who receives | Every computer on a private network | Learn the driver station PC's name. Or answer in its place: a camera computer that never had a driver station PC sends its pictures to the only one that answers on 10.0.100.x. One that knows its PC changes only to an answer with the same ID, which can be copied. Who gets the pictures can also turn that computer's cameras off and on | `TestFind`, `TestChooseReceiver` |
| 8793, the camera setup page | This computer | Nothing | `TestAgentKeepsCamerasGoing` |
| 8795, measuring (only while it runs) | This computer | Nothing | `positions/test_measure.py` |
| 8796, phones | Phones with the key from the QR code | Get the empty page. With a photo of the QR code: send pictures as a new phone, never as another camera | `TestPhone` |

A web page from the internet, open in a browser on the driver station PC, gets nothing either: the programs check which
name the browser asked for and what it sends. Everything goes over the field's network as it is, except from phones, so
who can listen in there can see it, also a network camera's password when it is sent to the computer that has to use it.
So only the field's own devices belong on that network, and **a robot that follows pictures needs a person who holds its button**.

## The page

<http://localhost:8791> on the driver station PC has everything in one place. A part shows up by itself when its
program runs.

- **Cameras.** All of them, each as large as fits. Click one, or press its number, to make it large; there the mouse
  wheel zooms and dragging moves around. A camera that is off says since when, and why. The numbers of a camera show while the mouse is on it. *0.3 s late* is the time from the picture being taken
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
- **Recordings**, the match with its robots and their batteries, and *Put on air* are there when the camera program records, the FMS is connected, or the stream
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

Stopping the camera program deletes the pictures, but not the small grey ones. Recordings stay.

## Recordings, and the FMS

The camera program on the driver station PC follows the match in Galaxia FMS, and records every match from every
camera: from 3 seconds before the countdown until 10 seconds after the end. They go to
`Documents\field-cameras\recordings`, a folder for each match with an ordinary `.mp4` for each camera and
`recording.json`: the teams, the score, and at which second each phase, score and foul came, and a robot was stopped or
lost its connection. Practice runs of the FMS are recorded like matches, with who drove, which part, and the marks of the run. With no
camera at all there is a recording too, with what the robot told; it is deleted again when nobody told anything. A video is saved as the camera sent it, so recording costs the computer very little; a match of
three minutes takes about 90 MB a camera. A start that is called off leaves nothing.

- **Recordings stay after the program is closed**, unlike the pictures. Tell the people at the field that matches are
  recorded. `-record-matches=false` turns it off, and then enables are recorded only when somebody turned that on with *Change*.
- Above 100 GB the oldest are deleted, those of enables before runs and matches; `-keep-gb 200` changes that, and `0` keeps all. With
  less than 10 GB free on the disk, films of enables that are over 12 hours old go too, unless it is `0`. *Change* on the page's *Recordings* does
  the same, wins over the option, and can also set a number of days. Its choices are in `recordings\settings.json`; when that file cannot
  be read nothing is deleted. What is marked **Keep**, what somebody recorded by hand, and clips are never deleted by themselves, and
  neither is the newest recording. An evening of 4 hours with 3 cameras that never stop is about 22 GB. With less than 5 GB free on the disk nothing is recorded,
  and the pages warn from 10 GB.
- After a power cut, a recording that was cut off is finished at the next start.
- Each finished film gets small pictures (`preview*.jpg`, some 200 kB a film), so that a moment is found without playing. They are made
  one recording at a time, the newest first, and only while nothing is recorded and OBS does not stream. They go with the recording.
- While a camera program records, the referee panel has **Mark this moment in the film**. The mark is set 3 seconds
  before the press, as somebody has seen it by then. It changes nothing in the match.
- `started` in `recording.json` is when the film begins, 3 seconds before what it is of, and `seconds`, the marks and a film's
  `starts_at` count from there. In recordings of version 1.3 and before it is when the match or run itself began, and `starts_at` is about -3.
- The marks are about when something happened, also when a camera's video came late over a full network. What a camera
  itself needs for a picture is not known, so a mark can be early by a fraction of a second.

In normal mode, where the FMS runs no matches, the field app's **practice timer** does the same: Start in the timer
starts a recording, with a mark for each phase, and it ends 5 seconds after the last phase, at Reset, or after a pause
of a minute. Without the timer, record by hand.

**Every enable** of the robot is recorded too, unless somebody turned that off with *Change*. The program asks the FMS's Robot page
about twice a second whether the robot is enabled, and records from 3 seconds before until 5 seconds after it.

- The FMS keeps a recording of the robot for each enable, with exact times. So the film begins at the right moment also when the FMS did
  not answer for a while: up to a minute of what the cameras sent is in memory. An enable that came and went in that time gets its film
  afterwards. If it is too long ago, the page says that it has no film, and why.
- **One film can hold several of the FMS's recordings**: those end 3 seconds after the robot is disabled, and a film after 5. The film lists
  them (`robots`).
- One that lasts longer than 20 minutes goes on in a new film, which begins 3 seconds before the end of the one before. `goes_on_in` and
  `follows` in `recording.json` lead from one to the other. The FMS splits its own recordings after 20 minutes too, but not at the same moment.
- **Every enable that the FMS saw is a recording.** Some 10 seconds after each one this program compares its recordings with the FMS's
  events. What has no recording, as one shorter than a second, is saved from the last minute of the cameras (`recovered`; `short` when the
  robot was enabled for less than a second). If that is gone too, as after this program was ended, there is a recording without a film: it
  has what the robot told, and says why there is no film (`no_film`). This goes back 15 minutes; what is older is only in the list of
  enables without a film. `missed.json` beside the recordings keeps what is done with, so that a recording you deleted does not come back.
- While the FMS does not answer, a film goes on for 3 minutes at most. While it answers and does not hear the robot, for 10 seconds.
- During a match or a run only that is recorded. During a recording by hand each enable has its own film as well.
- When the camera program is ended in the middle, the film until then is saved at the next start, and the enable goes on in a new one.
- Settings from a version where this was off unless somebody turned it on stay off, as nobody can tell whether that was wanted. The page asks once.

### The film and what the robots did, together

`http://localhost:8791/recordings/review` on the driver station PC shows a match's films above what the FMS logged of every
robot, on one time line: enabled, disabled, stopped or not connected, battery, trip time and lost packets. **Click on
a graph and all films go to that moment**; drag to go through it. The robot with the most trouble is chosen at first; a click on another
team shows that one. At the side are the moments to look at, such as the lowest battery. K plays, the arrows go a second, with
Shift a tenth. In the FMS, **Run, Cameras** has the button **With robot data** for it on that PC. What else the page does is in
[Replay](../../docs/cameras.md#replay-the-film-and-the-robots-values-on-one-time-line).

- **The robot's own values** come from the FMS's recordings of the robot (Run, Robot) of the same time: the battery, the pinned values,
  limits that were passed and the field's sensors, 36 at most. They are in `robot.json` beside the films. Another value is asked for when
  somebody chooses it, as long as the FMS has that recording, and kept too. An FMS before 1.3.0 has none, and the page then shows
  its logs only.
- A graph has some thousand points at most, so in a long recording a very short spike can be missing. The recording in the FMS has all.
- How exactly the film and the robot's values fit was tried with a pretend robot and simulated cameras only. On the real field, compare a
  move that both show, such as an arm that begins to rise.

- The camera program asks the FMS for the logs some seconds after each match and keeps them as `robots.json` beside the
  films, so they can be looked at without the FMS. Recordings from before are filled in too, while the FMS still has their logs.
  Films do not leave the PC for it.
- The page says so when the clocks of the FMS's computer and this one had not been compared before the recording: the graphs
  can then be off against the film.
- In normal mode the FMS does not see the driver stations, so its logs are empty and only the robot's own values are shown.
- The FMS logs twice a second, so a graph can show something up to half a second after the film does. What a camera itself needs for a
  picture comes on top.

The FMS is looked for at `10.0.100.5:8080`; `-fms <address>` is for another one, and `-fms ""` for none. The field app
is looked for on the same computer (`-field-app <address>` for another). While the FMS wants logins, make an API token
in it (Setup, Accounts) and give it with `-fms-token`: of the **Viewer** role for the matches and runs, or of the **Team** role for the
robot's values and *every enable* too. Team may reach the robot, and besides watching it can only join the queue and stop its own robot.
Whoever has the token can do that, so it belongs only on this PC. These options go after
`receive`. On a computer that was set up, `galaxia-cameras-setup.exe` asks for the token; the other options go into
`receive_options` of `%LOCALAPPDATA%\Galaxia cameras\settings.json`, such as `["-keep-gb", "200"]`, while the program is ended. The live stream program on the same computer gets the match's events through this program then, and never the
token.

The FMS shows the cameras on **Run, Cameras**, on Match Play and in the field app: which are live, and what was
recorded. It is told names and times only. The videos can be seen only on the driver station PC, also when others may
look at the live pictures.

For programs on the driver station PC, at `http://localhost:8791`:

| Address | What |
|---------|------|
| `GET /fms.json` | the match on the field: state, time left, teams, score, robots |
| `GET /recordings.json` | all recordings, the newest first, each with its videos and marks; `?newest=200` only so many, and `total` says how many there are. Also `evenings` (how many fit), `missed` (enables without a film, and why) and `touches` (those under a second today) |
| `GET /recordings/<id>/robots.json` | what the robots did in it, when `robot_log` is true in the list |
| `POST /recordings/start` `{"name": "Drive practice"}`, `POST /recordings/stop` | record by hand, 3 hours at most |
| `POST /recordings/clip` `{"seconds": 30}` | save the last seconds of every camera, 60 at most |
| `POST /recordings/<id>/delete` | delete one |
| `GET /recordings/<id>/robot.json` | what the robot told in it, when `robot_data` is true in the list |
| `GET /recordings/<id>/value?robot=<recording of the FMS>&name=<value>` | one more value of the robot, which is then kept too |
| `POST /recordings/<id>/clip` `{"from": 12, "to": 20, "name": "Arm"}` | cut a clip from it; answers with the clip's `id` |
| `POST /recordings/<id>/keep` `{"kept": true}` | never delete it by itself, or do again |
| `POST /recordings/choices` `{"enables": true, "keep_gb": 50, "keep_days": 0}` | what is recorded and how long it stays; what is left out stays as it is |

A POST needs `Content-Type: application/json`.

## What it is not

- Not a safety device. Nothing stops or starts because of a picture; a person stays at the stops.
- Not private on the field's network: pictures travel unencrypted, so who can listen there can see them. Aim the cameras at the field, and tell the people there.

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
