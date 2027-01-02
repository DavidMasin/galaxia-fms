---
title: Try it in ten minutes on one computer
description: Start Galaxia FMS on your own computer, choose a game, play a match, press for points and see the screens. No field and no robot.
---

# Try it in ten minutes on one computer

For anybody who wants to see Galaxia FMS before building anything. You start it on your own computer, play one match without robots,
press for points and see the result on the audience's screen.

**You need** a computer with Windows, Linux or macOS, and a browser. No field, no robot, no account. Nothing is installed: everything stays
in one folder, and deleting that folder removes it. Do not do this on a computer that runs a real field.

> [!NOTE]
> These steps were done with the downloaded 1.6.1 on Linux, and with one built from source. On Windows and macOS the commands are the
> ones for those systems, but this page has not been followed there from start to end. Tell us how it went:
> [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## 1. Get it and start it

Download the file for your computer from the
[latest release](https://github.com/Galaxia5987/galaxia-fms/releases/latest), under **Assets**. `<version>` stands for its number:

| Computer | File |
|---|---|
| Windows | `galaxia-fms.<version>.windows.x64.zip` |
| Linux | `galaxia-fms.<version>.linux.x64.zip` |
| Mac with an M chip | `galaxia-fms.<version>.macos.arm64.zip` |
| Mac with an Intel chip | `galaxia-fms.<version>.macos.x64.zip` |

Unpack it. Open a terminal **in the folder `galaxia-fms`** that comes out. On Windows, open the folder, click the address line at the
top, type `powershell` and press Enter.

Then start it. On Windows:

```powershell
.\galaxia-fms.exe -dev
```

On Linux and macOS:

```bash
./galaxia-fms -dev
```

Or build it yourself, with [Go](https://go.dev/dl/) 1.26.7 or later and Git. On Windows the last line is the one above:

```bash
git clone https://github.com/Galaxia5987/galaxia-fms
cd galaxia-fms
go build
./galaxia-fms -dev
```

`-dev` means "without the field's network". The terminal should end with this line:

```
Serving HTTP and HTTPS requests on port 8080
```

Leave the terminal open. In a browser, open **<http://localhost:8080>**. You see Galaxia's first page. On Windows, Galaxia also opens a window of its
own. Use the browser here, because you will want several tabs.

## 2. Choose a game

1. In the menu choose **Setup → Settings**, then the tab **Game**.
2. Under **Game** choose **Ball Count**. It is the smallest of the games that come with Galaxia: a ball is 2 points in autonomous and 1 point in teleop.
3. Press **Save All Settings**, at the bottom.

## 3. Put two teams on the field

1. Choose **Tournament → Match play**.
2. Type `1234` at Red 1, the lowest row on the red side, and `9999` at Blue 1, the top row on the blue side. Press Enter.
3. A yellow note says that the teams are not in the team list. Press **Add them and set teams**.

    ![Match play with 1234 at Red 1 and 9999 at Blue 1, and the yellow note with the button Add them and set teams](../images/start/try-teams.png)

4. Press **Bypass empty stations**. That leaves out the four stations without a team.
5. Press **Bypass** beside 1234 and beside 9999 as well, since neither has a robot here.

The line under the buttons now says **Ready to start.**

![Match play: every station is bypassed, the line says Ready to start, and Start match is lit](../images/start/try-ready.png)

## 4. Open two more screens

Open each in a tab of its own:

- **The audience's screen:** <http://localhost:8080/displays/audience?background=%23000>
- **The scorer's tablet for red:** <http://localhost:8080/panels/scoring/red>

Press once anywhere on the audience's screen. Browsers play no sound in a page that nobody has touched.

## 5. Play

1. On **Match play**, press **Start match**. A short countdown runs on the audience's screen, then the 15 seconds of autonomous.
2. On the scorer's page, press **+** three times during autonomous. Red has **6** points, on every screen at once.
3. Wait until the top of the scorer's page says **Teleop**, and press **+** once more. That ball is worth 1, so red has **7**. In the short
    **Pause** before it, a ball gives no points.

![The scorer's page for red: three balls counted, each with an Undo button](../images/start/try-score.png)

The match is 2 minutes and 17 seconds long. To end it sooner, press **Abort match**. On a real field, that button stops every robot.

## 6. Post the result

1. When the match is over, press **Commit** on the scorer's page.
2. On **Match play**, press **Commit and post**.
3. Look at the audience's screen: it shows the winner.

![The audience's screen after a match: red wins 7 to 0, with the points for autonomous, teleop and fouls](../images/start/try-result.png)

That was a whole match. To stop Galaxia, go to its terminal and press <kbd>Ctrl</kbd> + <kbd>C</kbd>.

## If it does not work

| What you see | What to do |
|---|---|
| `This computer does not have the address 10.0.100.5 at the moment` | It was started without `-dev`. Start it again with it |
| `address already in use` | Galaxia, or Cheesy Arena, already runs on this computer. Close that one first |
| The browser finds nothing at `localhost:8080` | Look at the terminal: the program has to be running still |
| **Start match** is grey | Read the line under it. It names the team or the station it waits for |
| No yellow note after Enter | The teams are in the list already, and on the field. Go on with step 3.4 |
| Green around the score on the audience's screen | The address was opened without `?background=%23000`. Green is for laying the score over a video |
| Windows says "Windows protected your PC" | The program is not signed. Press **More info**, then **Run anyway**, if you downloaded it from the release page above |
| The Windows firewall asks | For this try you may press **Cancel**. Phones then cannot open the pages |
| macOS does not open the program | It is not signed by Apple either. Build it from source instead |

More is under [Help](../help/index.md).

## What to try next

- **A phone as the scorer's tablet.** On the same Wi-Fi, open `http://<your computer's address>:8080/panels/scoring/red`.
- **A real game.** Choose **Reefscape** or **Rebuilt-style** in step 2, or [change a rule yourself](../game-definition.md).
- **A field device without hardware.** See [the first sensor](../tutorial-first-sensor.md).
- **The program that switches the field's radio and switch**, on a pretend field:
  [Trying it without the field](../field-modes.md#trying-it-without-the-field).
- **A real field.** Read [What you need](what-you-need.md).
