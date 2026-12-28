# Handbook for a field evening

From two empty computers to the last match of the evening. You do parts 1 and 2 once. For every evening after that, start at
part 3.

The words in **bold** are the words on the screen. The pictures were made with a simulated field and pretend robots.

| Part | When |
|------|------|
| [1. Install the two computers](#1-install-the-two-computers) | Once |
| [2. Set up the field](#2-set-up-the-field) | Once |
| [3. Open the field](#3-open-the-field) | Every evening |
| [4. Run matches](#4-run-matches) | Every evening |
| [5. Practice without matches](#5-practice-without-matches) | When you want it |
| [6. Close the field](#6-close-the-field) | Every evening |
| [When something is wrong](#when-something-is-wrong) | |

## Stopping a robot

Read this before anything else, and show it to everybody who drives.

1. **The space bar on the Driver Station's keyboard** is the stop to rely on. It stops that robot, in every mode.
2. **A wired E-stop button**, if your field has one, is as good as the space bar in **FMS mode**. Try each one at the start of the
   evening.
3. **E-STOP** in Galaxia Driver Station stops the robot of that station. In FMS mode it stays stopped until the match is over.
4. **Abort match** on Match play stops every robot in the match at once.

- **A phone or a tablet is never the only stop.** Wi-Fi can fail. Somebody always sits at the Driver Station's keyboard.
- **A-STOP** stops a robot only for the autonomous part. It drives again in teleop.
- In the mode **FMS mode, driver stations in control**, and in **Normal mode**, Galaxia does not hold the robots. **Abort
  match** and Galaxia's stops do nothing there. The space bar does.
- Nobody goes onto the field before the robots are disabled.

## What is what

| Name | What it is |
|------|------------|
| **Field computer** | The Windows PC that runs the field. Its address is 10.0.100.5. It runs Galaxia Field and Galaxia FMS |
| **Driver station computer** | The Windows PC that a robot is driven from. It runs Galaxia Driver Station beside the usual Driver Station |
| **Galaxia Field** | The program that sets up the radio and the switch |
| **Galaxia FMS** | The program that runs matches. Other computers, tablets and phones open it at `http://10.0.100.5:8080` |
| **FMS mode** | Galaxia runs matches, with up to six robots |
| **Normal mode** | Practice with one robot, driven from its own Driver Station, as at home |

## 1. Install the two computers

You need the two setup programs of the same release: `galaxia-field-setup.exe` and `galaxia-ds-setup.exe`. Put both on a
thumb drive. Do this when no match is running.

**The field computer first:**

1. Close Galaxia, if an older one is open.
2. Run `galaxia-field-setup.exe`. If Windows says "Windows protected your PC", press **More info**, then **Run anyway**. Say yes
   to the administrator question.
3. Under **Settings and data**, choose the folder of the Galaxia you used until now, or **Start new**. An older folder is copied and
   stays as it is.
4. Leave both ticks under **Start with Windows** on, and press **Install**.
5. From now on use the new icons on the desktop. Delete the old shortcuts, so that nobody opens the older copy.

![The setup program on the field computer](images/handbook/install.jpg)

**Then the driver station computer:** disable the robot, close Galaxia Driver Station, run `galaxia-ds-setup.exe` and press
**Install**. The stop panel is gone while it installs: only the space bar stops the robot then.

If Windows asks whether a program may use the network, allow it.

**Later versions:** press **Look for a new version**, then **Update to ...**. On the field computer it is in Galaxia Field, on the
**Setup** tab. On the driver station computer it is at the bottom of Galaxia Driver Station. Update the field computer first, and
never around a match. **Go back to ...** in the same place brings the version before back. More is in
[Installing and updating](installing.md).

## 2. Set up the field

### Plug in the cables

![What goes into which port of the switch](images/handbook/cables.jpg)

These are the ports Galaxia starts with. If yours are plugged in another way, do not move the cables: change the numbers in Galaxia
Field, **Setup**, **Switch ports**. The table there then shows your field.

### Galaxia Field

The first time it opens, it asks seven things. **Setup guide** on the **Setup** tab opens them again.

1. The name of the field, and the network adapter whose cable goes to the switch.
2. Which switch it is, and its address. **Identify the switch** tests it.
3. The cables, to compare with yours.
4. Your robot's team number and its **6 GHz Wi-Fi key**, and the field radio's password if it has one. If you do not have a key
   yet, press **Make one** on the **Radio** tab later. Without a key the field cannot go into Normal mode.
5. The Wi-Fi for phones and field devices. The page shows its name and password.
6. The firewall: press **Open the firewall for the field**.
7. The admin password. You can leave it out here, because the accounts below do the same job better.

Then two things at the field radio and the robot:

- **The radio's firmware.** Put both files from Vivid-Hosting in the `firmware` folder beside the program. The guide says **ready** for
  each mode when it has found them.
- **The robot's radio.** The **Radio** tab gives it the team number and the key, under **Program a robot radio**. Follow the steps
  there. Do it once: the robot then links in every mode.

### Galaxia FMS

In Galaxia Field, hold **FMS mode** once ([part 3](#3-open-the-field) shows how). Galaxia FMS opens. In it, choose **Setup**, **Set
up step by step**, and go through these at the field computer:

1. **Name the field.**
2. **Make the owner's account.** Until there is one, everybody on the network can control the field.
3. **Connect a phone**, with the Galaxia app. Press **Not now** if you do not use it.
4. The other three steps are about field devices. **Not now** leaves them for another day.

Then choose the game: **Setup**, **Settings**, **Game**, and press **Save All Settings**.

### Let the others in

In **Setup**, **Accounts**, choose a role and press **Make an invite**. They scan the code with the Galaxia app and choose their own
password. For somebody without the app, use **Add an account by hand**.

| Role | For |
|------|-----|
| **Field operator** | Whoever runs the matches |
| **Referee** | Fouls and cards |
| **Scorer** | Points |
| **Field technician** | The devices, the lights and the field's mode |
| **Team** | A team that uses the practice queue from the app |

Displays and the practice queue need no login. More is in [Accounts](accounts.md).

### Galaxia Driver Station

![Galaxia Driver Station](images/handbook/driver-station.jpg)

1. It finds the field by itself and shows its mode. If it does not, open **Field app address** and type `10.0.100.5:8770`.
2. Choose the station you drive from. Under it stands which port of the switch this computer's cable goes into.
3. In FMS mode this line says **Stops go through Galaxia FMS**, with your station.
4. These two buttons are on the driver station's screen too.

Below that, click the screen you drive on and press **Arrange now**. The Driver Station goes to the bottom, Elastic above it and the
stops beside it. Tick **Arrange when the app starts** to have it done by itself.

## 3. Open the field

About a quarter of an hour before the first match:

1. Turn on the switch, the field radio and the field Wi-Fi, then the two computers. Galaxia Field and Galaxia Driver Station
   open when you sign in to Windows.
2. On the field computer, look at the **Field** tab of Galaxia Field:

   ![The Field tab of Galaxia Field, in FMS mode](images/handbook/field-modes.jpg)

   - (1), (2) The modes. The one in use says **In use now**. To change to another, **press and hold** its button for a second.
   - (3) **Equipment**: the radio, the switch and this computer should say **OK**.
   - (4) **Connections**: everything the field reaches. Yellow is still trying, and the line says what it waits for.
3. Hold **FMS mode**, if it is not in use. It checks everything first. If it shows a list, put right what it names, then press **Check
   again** or **Switch anyway**.
4. Wait for **FMS mode is ready**. **Do not unplug the radio** while the change runs: it may be loading its firmware, which can take
   some minutes.
5. Look at **Connections** again when a robot is on.
6. **Try the stops.** For each driver station: put its team in a test match (see [below](#a-quick-match-without-the-queue)), start it, and press the
   space bar. The robot must stop. Do the same with **E-STOP** and with every wired button, each in a new test match. After a space bar
   stop, the robot has to be restarted.
7. Open the screens and tablets you use. **Displays**, **On a TV or phone (QR codes)** has a code for each: the
   **Audience display** for a TV, **Queueing** for the pits, and the panels for referees and scorers. They must be on the field's Wi-Fi.

## 4. Run matches

### Once: the teams

**Setup**, **Team list**: type the team numbers, one on each line, and press **Add Teams**. A team that is not in the list cannot be put
in a match.

A visiting robot needs a key of this field in its radio. Do this once for each team, in FMS mode:

1. **Setup**, **Team list**, press **Generate Missing WPA Keys**. Each team without a key gets one. Not **Generate
   All WPA Keys**: it changes every team's key, and then every robot's radio has to be programmed again.
2. The keys are in **Reports**, **WPA keys**.
3. Connect the robot's radio with a cable, as **Program a robot radio** on the **Radio** tab of Galaxia Field says. Open **A visiting team's
   radio** there, type the team number and its key, and press **Program**.

### Fill the match from the queue

Teams put themselves in line at `http://10.0.100.5:8080/queue`, or by scanning the code on the **Queueing** display. You make the
match in **Run**, **Practice queue**:

![The practice queue on the field computer and on a phone](images/handbook/queue.jpg)

1. Choose how many teams play.
2. Tick this if a few teams play again and again. They then go to the back of the line by themselves.
3. Press the button. The first teams in line get stations, red and blue in turn.

If no other match waits, it is on the field at once. Tell the teams which station they have, because each driver station's cable must be
in that station's port.

### Start

Open **Match play**.

![Match play before a match](images/handbook/match-ready.jpg)

1. This line says what the field waits for, with the stations. **Ready to start** is what you want.
2. The number of the station turns green when all is well there. Hold the mouse on a red one to read what is missing.
3. **DS** is the driver station, **Radio** the robot's radio and **Robot** its code, with the battery.
4. Press **Bypass** for each empty station, and for a robot that will not play. It stays disabled.
5. Look at the field: nobody on it, the gates closed, the drivers behind their line. Then press **Start match**. After a short
   countdown the robots are enabled.
6. **Abort match** stops every robot. It does not ask first. Keep a hand near it for the whole match.

### During the match

- **The scorer** opens **Panels** and the side to score.
- **The head referee** opens **Panels**, **Head referee**. Each line referee opens **Line referee** on a phone and presses the side they
  stand at.
- The field operator watches Match play and does nothing else.

![The head referee's tablet, a scorer's tablet and a line referee's phone](images/handbook/panels.jpg)

### After the match

![Match play after a match](images/handbook/match-over.jpg)

1. Wait until the match is over and the robots stand still. Then the field can be reset.
2. Under **Scoring** you see who is not done. Scorers press **Commit**, line referees **Done calling fouls**.
3. Press **Commit and post**. The result shows on the displays, and the next match comes onto the field. It asks
   first if somebody is not done, also when nobody scores or referees tonight.
4. **Edit results**, if a number is wrong.
5. **Discard results**, if the match does not count. It is then played again.

Commit or discard every match before you press **Load** at another one. **Load** throws the result of the finished match away, and it
does not ask.

### A quick match without the queue

1. **Match play**, **Load test match**.
2. Type each team's number at its station and press **Substitute**.
3. Press **Bypass** for the empty stations, then **Start match**.

The score of a test match is not kept. Its robot logs are.

## 5. Practice without matches

- **One robot, as at home:** hold **Normal mode** in Galaxia Field. The robot's own Driver Station enables it. **Timer** at the top of
  Galaxia Field shows a match clock with sounds; it does not enable or stop a robot.
- **Several robots, each enabled by its own driver:** hold **FMS mode, driver stations in control**. Load a match with the teams first,
  because that gives each robot its network.

In both, only the drivers can stop the robots. Somebody has to be at each Driver Station's keyboard.

If a driver station cannot reach its robot in Normal mode, give that computer the fixed address `10.TE.AM.5` with the mask
`255.255.255.0` (team 5987: `10.59.87.5`).

**Choose which computers reach the robot:** in Normal mode, open **Setup**, **Who can reach what**, and look at the robot's own list.
While the list is on, a computer that is not on it cannot drive. Put the driving computers on it before you switch it on.

## 6. Close the field

1. Commit or discard the last match. The robots are disabled and switched off.
2. **Give the teams their logs**, if they want them: **Run**, **Match logs**, choose the team, **Download**. The file opens in any
   browser.

   ![The match logs of a team](images/handbook/match-logs.jpg)
3. **Save the event:** **Setup**, **Settings**, **Save Copy of Database**. Put the file on a thumb drive. It holds the
   teams, matches and results, and the accounts too, so do not give it away.
4. **After a change in the setup** (a new device, account or cable), also make a backup of the field: **Setup**, **Back up and move**. Give
   it a password and write the password down somewhere else.
5. In Galaxia Field, the **Health** tab shows what dropped out this evening. **Download report** saves it. **Start a new event** clears it
   for next time.
6. Close Galaxia FMS, Galaxia Field and Galaxia Driver Station. Each asks first. Then shut down the computers, and only then turn off
   the switch and the radio.

You can leave the field in FMS mode. It comes up in it next time.

## When something is wrong

Look first at **Connections** in Galaxia Field. It names what is missing.

| What you see | What to do |
|--------------|------------|
| **Not ready to start: not all robots are connected or bypassed** | It names the stations. Fix the robot, or press **Bypass** there |
| **DS** stays grey at a station | Is the driver station's cable in that station's port? Does its Driver Station have the right team number? |
| **DS** is green, **Radio** is not | Is the robot on? Does its radio have the key of this field? Give it a minute after switching on |
| **Radio** is green, **Robot** is not | The robot's code does not run. Look in the Driver Station |
| **Team ... is not present at the event** | Add the team in **Setup**, **Team list** |
| **Driver stations are in control** on Match play | The field is in the other FMS mode. Hold **FMS mode** in Galaxia Field |
| Changing to Normal mode stops at **Radio as an access point** | No key is saved for the robot. **Radio** tab, enter or make the 6 GHz key, **Save**, then change again |
| A mode change fails | The line that failed says why. Press **Put it back to ...** to return to the mode before |
| **Stops are not linked** in Galaxia Driver Station | Galaxia FMS does not run, or the cable is out. Until it is linked, use the space bar |
| A robot does not come back after the space bar | It has to be restarted: switch it off and on |
| A tablet shows nothing new | Is it on the field's Wi-Fi? Then load the page again |
| Galaxia FMS was closed by mistake | Open it again from the desktop. Teams, matches and results are still there |

Still stuck? The programs write down what they do: `galaxia-field.log`, `galaxia-fms.log` and `galaxia-ds.log`, in
`C:\ProgramData\Galaxia` on the field computer and `%LOCALAPPDATA%\Galaxia` on the driver station computer.

## What changed on 2026-12-28

These pull requests went into Galaxia on 2026-12-28, after version 1.1.3. Each line below is true once a Galaxia with them is
installed on the field's computers; the parts above do not name them all yet.

| Pull request | What you do differently |
|--------------|-------------------------|
| [#188](https://github.com/DavidMasin/galaxia-fms/pull/188) Closed holes in the accounts | Nothing. **Log out** works only from the menu, no longer from a saved link |
| [#195](https://github.com/DavidMasin/galaxia-fms/pull/195) Faster stops and other faults | Nothing. Stops reach the robots sooner, and every page warns when the disk is nearly full |
| [#198](https://github.com/DavidMasin/galaxia-fms/pull/198) Field devices stop safely | After a stop, or after a device was away, a motor or horn waits until it is asked for again. The start of a match counts as asking, so keep clear of moving parts then |
| [#197](https://github.com/DavidMasin/galaxia-fms/pull/197) Safer installing and updating | Part 1: the setup program opens the firewall by itself. **Go back to ...** asks whether to keep today's data. If Galaxia does not open at all: Start menu, **Galaxia - go back to the version before** |
| [#190](https://github.com/DavidMasin/galaxia-fms/pull/190) Which computers may open which | Part 2: on the **Network** tab, click a computer and choose who may open it. That computer needs `galaxia-guard` first |
| [#196](https://github.com/DavidMasin/galaxia-fms/pull/196) Each driver station let in once | Part 2: a new driver station shows a code. On the field computer, **Access** tab, press **Let it in**. It may then change the field's mode |
| [#191](https://github.com/DavidMasin/galaxia-fms/pull/191) Who can reach what | Part 2: **Setup**, **Who can reach what** has every person and device on one page |
| [#189](https://github.com/DavidMasin/galaxia-fms/pull/189) Fewer presses between matches | Part 4: **Bypass empty stations** does them all at once. After the match, **Commit, same teams again** gets the next one ready. **Load** and **Load test match** ask before they throw a result away, also after an aborted test match |
| [#193](https://github.com/DavidMasin/galaxia-fms/pull/193) What is wrong and how to fix it | Part 3: the **Field** tab begins with what is wrong and what to do first. The driver station has **Ready to drive?** |
| [#192](https://github.com/DavidMasin/galaxia-fms/pull/192) Easier cameras and stream | The camera and stream pages say at the top what to do next |
| [#187](https://github.com/DavidMasin/galaxia-fms/pull/187) The iPhone app the first time | Part 2: the app finds the field by itself, and says why when it cannot |
| [#144](https://github.com/DavidMasin/galaxia-fms/pull/144), [#194](https://github.com/DavidMasin/galaxia-fms/pull/194) The robot's own list | Part 5: choose which computers the robot answers. Somebody can also drive it from home |

None of them changes what stops a robot: the space bar and the wired buttons stay the stops to rely on.

## More to read

These open on GitHub, so they need internet.

[Field modes and the two programs](field-modes.md) ·
[The practice queue](practice-queue.md) ·
[Devices](devices.md) ·
[Lights and parts that work by themselves](automation.md) ·
[Cameras](cameras.md) ·
[Live stream](live-stream.md) ·
[Signing in on the field's Wi-Fi](access.md) ·
[Backups](backup.md) ·
[The iPhone app](app.md)
