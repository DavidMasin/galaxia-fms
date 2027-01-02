# Handbook for a field evening

From two empty computers to the last run of the evening. You do parts 1 and 2 once. For every evening after that, start at
part 3.

The words in **bold** are the words on the screen. The pictures were made with a simulated field and pretend robots.

| Part | When |
|------|------|
| [1. Install the two computers](#1-install-the-two-computers) | Once |
| [2. Set up the field](#2-set-up-the-field) | Once |
| [3. Open the field](#3-open-the-field) | Every evening |
| [4. Practise driving](#4-practise-driving) | Every evening |
| [5. Run matches](#5-run-matches) | With several teams, or a tournament |
| [6. Practice and programming in the other modes](#6-practice-and-programming-in-the-other-modes) | When you want it |
| [7. Close the field](#7-close-the-field) | Every evening |
| [When something is wrong](#when-something-is-wrong) | |

## Stopping a robot

Read this before anything else, and show it to everybody who drives.

1. **The space bar on the Driver Station's keyboard** stops that robot whenever the Driver Station itself enables it: in **Normal
   mode**, and in FMS mode while the driver stations are in control. **In a match in FMS mode do not rely on it.** A Driver Station
   that is connected to an FMS ignores its own keys for enabling, disabling and the E-stop, WPILib's guide says, and Galaxia is that
   FMS. Whether it does so with Galaxia has not been tried: try it once in a test match ([Open the field](#3-open-the-field), step 6).
2. **In a match in FMS mode** rely on **a wired E-stop button**, if your field has one, and on **Abort match**. Try each one at the
   start of the evening.
3. **E-STOP** in Galaxia Driver Station stops the robot of that station. In FMS mode it stays stopped until the match is over.
4. **Stop** on the Practice page, and **Abort match** on Match play, stop every robot on the field at once.
5. **The robot's main breaker** works always, without any network or program.

Keep in mind:

- **A phone or a tablet is never the only stop.** Wi-Fi can fail. Somebody always sits at the Driver Station.
- **A-STOP** stops a robot only for the autonomous part. It drives again in teleop.
- Everything about the stops, which works in which mode, and the screen with stop buttons for each team is in
  [Stopping a robot](run/stops.md).
- In the mode **FMS mode, driver stations in control**, and in **Normal mode**, Galaxia does not hold the robots. **Stop**, **Abort
  match** and Galaxia's other stops do nothing there. The space bar does: there the Driver Station is not connected to an FMS.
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

The first time on real equipment, let **Setup**, **First evening** lead you: it has the steps in a safe order, keeps your answers and makes
one report. See [First evening](first-try.md).

## 1. Install the two computers

You need the two setup programs of the same release: `galaxia-field-setup.exe` and `galaxia-ds-setup.exe`. Put both on a
thumb drive. Do this when no match is running.

**The field computer first:**

1. Close Galaxia, if an older one is open.
2. Run `galaxia-field-setup.exe`. If Windows says "Windows protected your PC", press **More info**, then **Run anyway**. Say yes
   to the administrator question.
3. Under **Settings and data**, the folder you used last is on top. Choose it, or **Start new**. It is copied, and the older folder
   stays as it is.
4. Leave both ticks under **Start with Windows** on, and press **Install**.
5. From now on use the new icons on the desktop. Delete the old shortcuts, so that nobody opens the older copy. If an older one
   still runs, the new one says so and offers to close it.

![The setup program on the field computer](images/handbook/install.jpg)

**Then the driver station computer:** disable the robot, close Galaxia Driver Station, run `galaxia-ds-setup.exe` and press
**Install**. Never install during a match. The stop panel is gone while it installs: only the space bar stops the robot then.

The setup program of the field computer opens Windows' firewall for Galaxia. If Windows still asks whether a program may use the
network, allow it.

**Later versions:** press **Look for a new version**, then **Update to ...**. On the field computer it is in Galaxia Field, on the
**Setup** tab. On the driver station computer it is at the bottom of Galaxia Driver Station. Update the field computer first, and
never around a match. Galaxia Field lists every computer and its version there: give them all the same one before an event.

**Going back:** **Go back to ...** in the same place brings the version before back. It asks which matches and settings to go on with:
choose today's, unless they are what is wrong. If Galaxia does not open at all, use **Galaxia - go back to the version before** in the
Start menu. More is in [Updating and going back](setup/updating.md).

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
6. The firewall: press **Open the firewall for the field**. It does no harm if the setup program did it already.
7. The admin password. You can leave it out here, because the accounts below do the same job better.

Then two things at the field radio and the robot:

- **The radio's firmware.** Put both files from Vivid-Hosting in the folder `C:\ProgramData\Galaxia\firmware` of the field
  computer. The guide says **ready** for each mode when it has found them.
- **The robot's radio.** The **Radio** tab gives it the team number and the key, under **Program a robot radio**. Follow the steps
  there. Do it once: the robot then links in every mode.

### Galaxia FMS

In Galaxia Field, hold **FMS mode** once ([part 3](#3-open-the-field) shows how). Galaxia FMS opens. In it, choose **Setup**, **Set
up step by step**, and go through these at the field computer:

1. **Name the field.**
2. **Make the owner's account.** Until there is one, everybody on the network can control the field.
3. **Connect a phone**, with the Galaxia app. The phone has to be on the field's Wi-Fi. The app then finds the field by itself, and
   says why when it cannot. Press **Not now** if you do not use it.
4. The other three steps are about field devices. **Not now** leaves them for another day.

Then choose the game: **Setup**, **Settings**, **Game**, and press **Save All Settings**.

### Let the others in

In **Setup**, **Accounts**, choose a role and press **Invite**. They scan the code with the Galaxia app and choose their own
password. For somebody without the app, use **Add an account by hand**.

| Role | For |
|------|-----|
| **Mentor** | Runs an evening of your own team, and lets laptops in to the robot |
| **Programmer** | Works on the robot's code, with the field's sensors and practice |
| **Driver** | Runs practice and sees the robot's data |
| **Field operator** | Whoever runs the matches |
| **Referee** | Fouls and cards |
| **Scorer** | Points |
| **Field technician** | The devices, the lights and the field's mode |
| **Team** | A team that uses the practice queue from the app |

For your own team, press **Invite a whole team at once**: write the names, choose the role, and press **Make the sheet**. Each person
scans a card of their own.

For helpers of one evening, press **Volunteers who score**, **A team that practises** or **Visitors** above the form first. Their accounts
then stop by themselves at 5:00 in the morning.

Displays and the practice queue need no login. More is in [Accounts](accounts.md).

**The bell** at the top right of every page lists what needs somebody: a laptop that waits, a low battery, a sensor that is quiet. Press a
line to open the page that shows it. The bell stops nothing. See [Notices](notices.md).

**Setup**, **Who can reach what** shows every person, computer and phone, and what each can reach. Press a line to change it. A device
has four quick choices: **As everybody**, **Trusted computer**, **Internet only** and **Keep out**, for tonight, for a week or for good.

![Who can reach what, with the choices for one computer](images/handbook/reach.jpg)

To choose which computers may open another computer, that one needs a small program of its own, Galaxia Guard.
[Which computers can open which](computers.md) says where it is and has the steps. More about the page is in [Who can reach what](access.md).

### Galaxia Driver Station

![Galaxia Driver Station](images/handbook/driver-station.jpg)

It finds the field by itself. If it does not, open **Field app address** and type `10.0.100.5:8770`.

1. **Ready to drive** is what you want. Otherwise the list says what is missing, what to do next, and has a button where the app can do
   it. In FMS mode, a match with your team has to be loaded first.
2. A new driver station shows a code here. On the field computer, open the **Access** tab of Galaxia Field, compare the code and press
   **Let it in**. That is once for each computer. It may then change the field's mode. The stops work without it.
3. Choose the station you drive from. Under it stands which port of the switch this computer's cable goes into.
4. In FMS mode this line says **Stops go through Galaxia FMS**, with your station.
5. These two buttons are on the driver station's screen too.

Below that, choose what to arrange for (**Programming**, **Driver practice** or **Match**, or by what the field is used for), click the
screen you drive on, and press **Arrange now**. The Driver Station goes to the bottom, Elastic above it and the
stops beside it. Tick **Arrange when the app starts** to have it done by itself.

## 3. Open the field

About a quarter of an hour before the first match:

1. Turn on the switch, the field radio and the field Wi-Fi, then the two computers. Galaxia Field and Galaxia Driver Station
   open when you sign in to Windows.
2. On the field computer, look at the **Field** tab of Galaxia Field:

    ![The Field tab of Galaxia Field, in FMS mode](images/handbook/field-modes.jpg)

    - (1) What is wrong, what to do about it, and a button where the app can do it. Start with the first line. The number on the
      **Field** tab counts them. What the field only waits for, such as a robot that is still off, stands apart.
    - (2), (3) The modes. The one in use says **In use now**. To change to another, **press and hold** its button for a second.
    - (4) **Equipment**: the radio, the switch and this computer should say **OK**.
    - (5) **Connections**: everything the field reaches. Yellow is still trying, and the line says what it waits for.

3. Hold **FMS mode**, if it is not in use. It checks everything first. If it shows a list, put right what it names, then press **Check
   again** or **Switch anyway**.
4. Wait for **FMS mode is ready**. **Do not unplug the radio** while the change runs: it may be loading its firmware, which can take
   some minutes.
5. Look at **Connections** again when a robot is on.
6. **Try the stops, with the robot on blocks** so that its wheels turn in the air. For each driver station: put its team in a test match (see [below](#a-quick-match-without-the-queue)), start it, and press
   **E-STOP** in Galaxia Driver Station. The robot must stop. Do the same with every wired button and with **Abort match**, each in a
   new test match. Then press the space bar in one more: if the robot does not stop, the Driver Station ignores it in a match, as
   WPILib's guide says, and nobody may count on it there. After a space bar stop, the robot has to be restarted.
7. Open the screens and tablets you use. **Displays**, **On a TV or phone (QR codes)** has a code for each: the
   **Audience display** for a TV, **Queueing** for the pits, and the panels for referees and scorers. They must be on the field's Wi-Fi.
8. **Keep clear of moving parts of the field.** After a stop they wait until somebody asks for them again. The start of a match
   counts as asking.

## 4. Practise driving

For your own drivers, without a schedule, in **FMS mode**. Everything is on **Practice**, the first word in the menu.

![The Practice page during a run](images/handbook/practice.jpg)

1. Type your **Team** and choose its **Station**. Under **Drill or part of the match** choose a whole match, driving only,
   autonomous only, one phase, a drill, or free driving, which ends by itself after the minutes you choose. Type the **Driver** if you want to compare drivers later.
2. Connect the Driver Station and the robot. The page says what is missing, and then **Ready**. If it says **Not on the
   field**, because a match is loaded, press **Get ready**.
3. Check that nobody is on the field and that somebody sits at the Driver Station, beside its E-stop. Press **Start**.
4. **Stop** ends the run and stops the robot. So does the end of the time. **Start again** is the next run, with the same setup.

**Mark this moment** during a run keeps its time, to find it again in a recording. Under **Runs** is every run with its driver, time,
score and the robot's lowest battery. **Edit** corrects the driver, adds a note, or deletes the run.

**Drills** are exercises besides the parts of a match: cycles in two minutes, ten cycles as fast as you can, targets called at random, or
six minutes without a break. Somebody presses for each cycle, or a sensor counts. After each run the page says whether it was the driver's
best. **Progress** shows the weeks, and **Big clock** is for a screen that the driver sees from the field. More is in
[Drills and each driver's progress](run/drills.md).

**The coach's phone** can do the same: on **Practice** in the app hold **Start**, and press the big button each time the robot scores. With
no field, **Stopwatch on this phone** counts too.

**Watch a run again:** press **Recordings** at the top of Galaxia Driver Station. See [Films of what the robot did](#films-of-what-the-robot-did).

If the page says **This is only a clock**, the field is in another mode, and only the Driver Station enables and stops the robot. More
is in [Driver practice](practice.md).

At the bottom of the first page is **What is this field used for most of the time?** Choose **Programming**, **Driver practice** or
**Event**. That is what opens first. The rest stays in the menu, with everything of a tournament under **Tournament**.

## 5. Run matches

**Match play** is in the menu under **Tournament**. While the field is used for an **Event**, it has its own place beside **Practice**.

### Once: the teams

**Setup**, **Team list**: type the team numbers, one on each line, and press **Add Teams**. If you forget one, type it at its station on
Match play and press Enter: a note offers **Add it and set teams** (**Add them**, for several). That works until there is a qualification schedule.

A visiting robot needs a key of this field in its radio. Do this once for each team, in FMS mode:

1. **Setup**, **Team list**, press **Generate Missing WPA Keys**. Each team without a key gets one. Not **Generate
   All WPA Keys**: it changes every team's key, and then every robot's radio has to be programmed again.
2. The keys are in **Reports**, **WPA keys**.
3. Connect the robot's radio with a cable, as **Program a robot radio** on the **Radio** tab of Galaxia Field says. Open **A visiting team's
   radio** there, type the team number and its key, and press **Program**.

### Fill the match from the queue

Teams put themselves in line at `http://10.0.100.5:8080/queue`, or by scanning the code on the **Queueing** display. You make the
match in **Tournament**, **Practice queue**:

![The practice queue on the field computer and on a phone](images/handbook/queue.jpg)

1. Choose how many teams play.
2. Tick this if a few teams play again and again. They then go to the back of the line by themselves.
3. Switch this on if the next match should come onto the field without a press, each time you post or discard one. You still start it
   yourself. Leave it off if people you do not know can join the line.
4. Press the button. The first teams in line get stations, red and blue in turn.

If no other match waits, it is on the field at once. Tell the teams which station they have, because each driver station's cable must be
in that station's port.

### Start

Open **Match play**.

![Match play before a match](images/handbook/match-ready.jpg)

1. This line says what the start waits for, with the team and what it lacks. **Ready to start** is what you want.
2. **Bypass empty stations** leaves out every station without a team, all at once.
3. The number of the station turns green when all is well there, and red when something is missing.
4. **DS** is the driver station, **Radio** the robot's radio and **Robot** its code, with the battery.
5. Press **Bypass** for a robot that is there but will not play. It stays disabled.
6. Look at the field: nobody on it, the gates closed, the drivers behind their line, everybody clear of moving parts. Then press **Start
   match**. After a short countdown the robots are enabled. **Abort match** or an
   E-stop during the countdown calls the start off.
7. **Abort match** stops every robot. It does not ask first. Keep a hand near it for the whole match.

### During the match

- **The scorer** opens **Panels** and the side to score.
- **The head referee** opens **Panels**, **Head referee**. Each line referee opens **Line referee** on a phone and presses the side they
  stand at.
- The field operator watches Match play and does nothing else.
- **A tablet that loses the Wi-Fi** says so at the top. It keeps the points and fouls for up to 30 seconds and sends them when it is back.
  What came too late is listed, to be entered again.
- **A red bar on Match play** after **Abort match** means that the stop has not arrived. Use the wired buttons and **E-STOP** in Galaxia
  Driver Station, and the space bars too if they worked when you tried them in a match. If a robot still moves, pull the network cable out
  of its driver station's computer: a robot that hears nothing stops by itself.

![The head referee's tablet, a scorer's tablet and a line referee's phone](images/handbook/panels.jpg)

### After the match

![Match play after a match](images/handbook/match-over.jpg)

1. Wait until the match is over and the robots stand still. Then the field can be reset.
   Line (1) names who has not finished with the score.
2. Under **Scoring** you see the same. Scorers press **Commit**, line referees **Done calling fouls**. A scorer who was too early presses
   **Not done yet: change the score**.
3. Press **Commit and post**. The result shows on the displays, and the next match comes onto the field. If somebody is not done, it
   names them and asks first. In practice and test matches only tablets that are open count.
4. Or press **Commit, same teams again**. It posts the result and puts the same teams back, with the empty stations bypassed. The next
   press is **Start match**, once every team is connected. A team that you bypassed by hand is not bypassed again: it has to be there, or
   press its **Bypass**.
5. **Edit results**, if a number is wrong. After posting, press **Correct** beside the shown match result.
6. **Discard results**, if the match does not count. It is then played again.

**Load** at another match asks first while a result is not committed. **Discard the result and load** throws it away for good. Press
**Cancel** and commit first, if you want to keep it.

### A quick match without the queue

1. **Match play**, **Load test match**.
2. Type each team's number at its station and press Enter, or **Set teams**.
3. Press **Bypass empty stations**, then **Start match**.
4. After it, **Commit, same teams again** gets the next one ready. **Same teams again** brings the last teams back onto an empty field.

The score of a test match is not kept. Its robot logs are.

## 6. Practice and programming in the other modes

- **One robot, as at home:** hold **Normal mode** in Galaxia Field. The robot's own Driver Station enables it. **Timer** at the top of
  Galaxia Field shows a match clock with sounds; it does not enable or stop a robot. With Galaxia FMS open, its **Practice** page
  is that clock too, and keeps the list of runs.
- **Several robots, each enabled by its own driver:** hold **FMS mode, driver stations in control**. Load a match with the teams first,
  because that gives each robot its network.

In both, only the drivers can stop the robots. Somebody has to be at each Driver Station's keyboard.

If a driver station cannot reach its robot, look at **Ready to drive** in Galaxia Driver Station. It says what is missing, and can give
the computer the address it needs with one press. Disable the robot before you press it.

### Work on the robot's code

**The robot page says "Not connected" in Normal mode?** On the field computer, in Galaxia Field, tab **Field**, press **Reach the robot**. It
gives that computer an address on the robot's network until the mode changes or Galaxia Field closes.

**Before you drive:** **Run**, **Robot**, **Check the robot**. It says what is wrong and what to do about it. If the robot lags, press **Why
does my robot lag?** there.

Keep that page open while you try new code. It shows the robot's battery, code version, warnings and any value as a
graph, and it records every time the robot is enabled. Afterwards two recordings can be laid over each other, to see what a change did.
The page only reads, so the robot is stopped at its Driver Station as always. More is in [The robot page](robot-data.md).

- **Which code did that?** **Run**, **Code on the robot** lists each start of the robot's program with its recordings. Write what you
  changed in the line under it. **The whole evening** puts the evening on one page.
- **Which battery next?** **Run**, **Batteries** says how tired each one is and which to take. After a change press **Put in**, or scan the
  battery's label with a phone. See [The robot's batteries](batteries.md).
- **Is it faster now?** On **Run**, **Programming**, **Add a measurement** times the robot with the field's sensors. Measure five times, write what
  you change, and measure five times again.
- **A screen for the room:** open **Displays**, **Workshop** on the TV. It shows the robot, its battery and code, the practice clock and the
  code that a new laptop scans. It stops nothing. See [The workshop screen](workshop-screen.md).
- **The phone beside the laptop:** in the app, **Programming**, **Side screen** shows the robot and the values you chose.

### Films of what the robot did

The field's cameras film the robot every time it is enabled, on the driver station computer. Tell the people at the field that they are
filmed. All of this is on that computer. The pages are for looking only: stop a robot at its Driver Station, as always.

1. **Before you start**, look at the recording light on the cameras page, `http://localhost:8791`. Grey, **Ready, 3 cameras**, is what you want.
   While the robot is enabled it is red. Amber means that something is wrong: press the words, they say what to do. The light says
   nothing about the robot.
2. **Something odd while it drives?** Press **Mark this moment** on the strip of Galaxia Driver Station or in the phone app, or X on the
   cameras page. The mark stands 3 seconds before your press.
3. **To look at it**, press **Recordings** at the top of Galaxia Driver Station. Choose a recording. N is the next one, P the one before, K
   plays and stops. **All cameras** shows every film at once on one clock, and **Graphs** the films above the robot's values.
4. **Keep** what should stay. When the room for films is full, the oldest go first.

More that you can do with the recordings:

- **A log file from the robot's USB drive:** **Open a log file**, and drop the `.wpilog` on the page. It opens beside the films of that time.
- **It worked before and now it does not:** **Compare** shows the same autonomous with the older and the newer code side by side.
- **To send somebody a moment:** in the replay, **Save to share...**, choose the cameras and a folder, then **Save clip**.
- **Somebody should not be seen:** **Blur** on the cameras page covers a part of a camera's picture, or faces. The blurred film is made after
  the recording, and only that one can leave the computer. Faces are sometimes missed. Draw the parts again when a camera was moved.
- **No film?** The recording says why. No enable is left out of the list.
- **From another computer:** **Run**, **Robot** in Galaxia FMS lists the recordings. The phone app has them under **More**, **Films**. The
  films themselves stay on the driver station computer.

**In DogLog Studio too.** Once somebody has set it up at `http://localhost:8791/doglog`, each recording also goes to your DogLog team, with its
log and its films. Nothing is sent before that. **Open in DogLog Studio** shows the same moment there.

- Uploads are slow during a livestream, and films are made smaller only after it. Leave the driver station computer on for a while
  after the evening.
- **Delete** on a recording takes it out of DogLog and the cloud as well. What the disk's limit removes here stays there.
- Leave **Upload logs automatically** in DogLog Studio off, or each log is there twice.
- The robot's own logs come along if you want: **Run**, **Robot**, **Settings**, **The robot's own logs**. They are fetched only while the
  robot is disabled.

More is in [Cameras](cameras.md), [All cameras at once](all-cameras.md), [Log files](log-files.md), [Blur](blur.md) and [DogLog](doglog.md).

### Choose which computers reach the robot

Without this, every computer on the field's network can drive your robot in Normal mode. A list on the robot itself can limit that. It
is for a robot with a SystemCore. In Normal mode, with the robot on and disabled, at the field computer:

![The Network tab with the robot's own list, switched on](images/handbook/robot-list.jpg)

1. Galaxia Field, **Network** tab, **Who can reach the robot**. The first time, press **Set the robot up**.
2. The computers on the list. The field computer is always on it.
3. Press **Allow** for every computer you drive from. Its cable and its Wi-Fi count as two devices: allow the one it drives with.
4. Then press **Switch the list on**, at the bottom.

From then on a computer that is not on the list cannot drive the robot, open its pages or put code on it. That holds in FMS mode too, and
after a restart. **Remove** cuts a computer off at once, also while it drives. A USB cable to the robot always works.

The same list is in **Setup**, **Who can reach what**. More is in [Who can reach the robot](network/reach-the-robot.md#who-can-reach-the-robot).

### A programmer's laptop

- **To put code on the robot from a new laptop** (Windows, Mac or Linux): on the field's network, open `http://join.local` or
  `http://10.0.100.5:8770/join` on that laptop, follow the page, and read its code out. A mentor or an admin presses **Let it in** under the
  same code, and can say whose own laptop it is. Galaxia Field has a sign for the wall: **Access** tab, **A sign for the wall**. More is in
  [A new computer to the robot](joining.md).
- **It says that it loses the robot soon:** press **One more hour**, in Galaxia Field or on any page of Galaxia.
- **Done with a laptop:** **Take it off this computer** on its own page, or **Take it off** on the field computer.
- **To see what the robot does while you try code:** **Run**, **Robot** in Galaxia FMS. More is in
  [The robot page and its recordings](robot-data.md).
- **To use the field's sensors and lights without a match:** **Run**, **Programming** in Galaxia FMS. More is in
  [The field for the programmers](programming.md). At home, a small program stands in for the field beside the robot simulator; the same
  guide has it.
- **On the driver station computer:** in Galaxia Driver Station choose **Programming** and press **Arrange now**. A line at the top shows the
  robot, its battery, its code and the field's sensors.

None of these stops a robot. That is done at its Driver Station.

### Let somebody drive from home

Somebody at home can drive the robot with their own Driver Station, over a private connection. It works in Normal mode, for a robot with a
SystemCore that has internet. Setting it up is once, beside the robot and at home:
[Driving the robot from home](https://github.com/Galaxia5987/galaxia-fms/blob/main/mock-systemcore/README.md#driving-the-robot-from-home) has the steps.

- **Somebody stands beside the robot the whole time**, with a hand near its main breaker. The space bar, the wired buttons and Galaxia's stops at
  the field do not reach a Driver Station at home.
- Start with the robot on blocks. Switch off the Wi-Fi at home once, and see the motors stop.
- The connection is off until somebody beside the robot switches it on. It goes off by itself after two hours.
- The list above does not cover it: whoever is in your Tailscale account gets in while it is on.

## 7. Close the field

1. Commit or discard the last match. The robots are disabled and switched off.
2. **Give the teams their logs**, if they want them: **Run**, **Match logs**, choose the team, **Download**. The file opens in any
   browser.

    ![The match logs of a team](images/handbook/match-logs.jpg)

    What the file holds and how to read it is in [Match logs](run/match-logs.md).

3. **Save the event:** **Setup**, **Settings**, **Save Copy of Database**. Put the file on a thumb drive. It holds the
   teams, matches and results, and the accounts too, so do not give it away.
4. **After a change in the setup** (a new device, account or cable), also make a backup of the field: **Setup**, **Back up and move**. Give
   it a password and write the password down somewhere else.
5. If recordings go to DogLog, leave the driver station computer on until the DogLog page says that nothing waits. If you shut it down, they
   go the next time.
6. In Galaxia Field, the **Health** tab shows what dropped out this evening. **Download report** saves it. **Start a new event** clears it
   for next time.
7. Close Galaxia FMS, Galaxia Field and Galaxia Driver Station. Each asks first. Then shut down the computers, and only then turn off
   the switch and the radio.

You can leave the field in FMS mode. It comes up in it next time.

## When something is wrong

Look first at the top of the **Field** tab in Galaxia Field, and at **Ready to drive** in Galaxia Driver Station. They say what is wrong,
what to do first, and have a button where they can do it themselves.

| What you see | What to do |
|--------------|------------|
| **Not ready to start** on Match play | The line names the team and what it lacks. Fix that, or press **Bypass** there |
| **DS** stays grey at a station | Is the driver station's cable in that station's port? Does its Driver Station have the right team number? |
| **DS** is green, **Radio** is not | Is the robot on? Does its radio have the key of this field? Give it a minute after switching on |
| **Radio** is green, **Robot** is not | The robot's code does not run. Look in the Driver Station |
| A team is not in the team list | Press **Add it and set teams** on the note, or add it in **Setup**, **Team list** |
| **Driver stations are in control** on Match play | The field is in the other FMS mode. Hold **FMS mode** in Galaxia Field |
| Changing to Normal mode stops at **Radio as an access point** | No key is saved for the robot. **Radio** tab, enter or make the 6 GHz key, **Save**, then change again |
| A mode change fails | The line that failed says why. Press **Put it back to ...** to return to the mode before |
| Everything is green, but one computer does not reach the robot | Is the robot's own list on? **Network** tab, **Who can reach the robot**, press **Allow** for it (see [part 6](#choose-which-computers-reach-the-robot)) |
| **Stops are not linked** in Galaxia Driver Station | Galaxia FMS does not run, or the cable is out. Start no match until it is linked. Until then use the space bar; in a match in FMS mode, a wired button or **Abort match** |
| A robot does not come back after the space bar | It has to be restarted: switch it off and on |
| A tablet shows nothing new | Is it on the field's Wi-Fi? Then load the page again |
| The robot page says **Not connected** in Normal mode | Galaxia Field, tab **Field**, **Reach the robot** |
| The recording light on the cameras page is amber | Press the words beside it. They say what is wrong and what to do |
| DogLog does not get the recordings | On the driver station computer, `http://localhost:8791/doglog`, **Check everything**. The first line that is not **Works** says what to do |
| One recording is missing in DogLog | The recording says why. **Send again** puts back what is not there. For many at once: **Compare now** on the DogLog page, then **Mend** |
| Galaxia FMS was closed by mistake | Open it again from the desktop. Teams, matches and results are still there |

Still stuck? The programs write down what they do: `galaxia-field.log`, `galaxia-fms.log` and `galaxia-ds.log`, in
`C:\ProgramData\Galaxia` on the field computer and `%LOCALAPPDATA%\Galaxia` on the driver station computer.

## More to read

In Galaxia FMS these links open Galaxia's website, so they need internet.

[The first evening on the real field](first-try.md) ·
[FMS mode and normal mode](network/modes.md) ·
[Driver practice](practice.md) ·
[Running matches](running-matches.md) ·
[The practice queue](practice-queue.md) ·
[A new computer to the robot](joining.md) ·
[The robot page and its recordings](robot-data.md) ·
[Which code ran](code-journal.md) ·
[The robot's batteries](batteries.md) ·
[The field for the programmers](programming.md) ·
[Notices](notices.md) ·
[The workshop screen](workshop-screen.md) ·
[Stopping a robot](run/stops.md) ·
[Before the start](run/before-the-start.md) ·
[Every screen and its address](run/displays.md) ·
[Drills](run/drills.md) ·
[Match logs](run/match-logs.md) ·
[Cheat sheet to print](run/cheat-sheet.md) ·
[Devices](devices.md) ·
[Lights and parts that work by themselves](automation.md) ·
[Cameras](cameras.md) ·
[All cameras at once](all-cameras.md) ·
[Blur](blur.md) ·
[Clips to share](clips.md) ·
[Log files](log-files.md) ·
[Recordings in DogLog](doglog.md) ·
[Live stream](live-stream.md) ·
[Who can reach what](access.md) ·
[Which computers can open which](computers.md) ·
[Backups](backup.md) ·
[The iPhone app](app.md)
