# Mock SystemCore kit

Turns a Raspberry Pi 5 that runs the FIRST SystemCore image into a robot controller the Galaxia field treats like a
real one: it answers at the team's address (10.TE.AM.2) behind the robot radio, its CAN HAT and CANivore are the
buses robot code expects, and it reports a battery voltage to the Driver Station and so to the FMS.

The kit adds four small services and one command to the image. It does not replace anything the image has: the
robot program (`robot.service`), the Driver Station link (`mrccomm.service`) and the image's own network setup stay
as they are.

| Piece | What it does |
|-------|--------------|
| `can-bringup.service` | Names the CAN HAT's two buses `can_s0` and `can_s1`, makes the missing SystemCore buses as virtual ones, then loads the `robot_heartbeat` module so enabling reaches the motor controllers |
| `galaxia-sc-net.service` | Keeps 10.TE.AM.2 on the wired port, beside whatever address the image gives it |
| `galaxia-sc-internet.service` | In normal mode, gives the robot the internet through the field's router (see [Internet on the robot](#internet-on-the-robot)) |
| `galaxia-sc-voltage.service` | Publishes the battery voltage where the image's Driver Station link reads it |
| `galaxia-sc-rsl.service` | Runs a Robot Signal Light on one of the Pi's pins: solid while the robot is disabled, blinking while it is enabled |
| `galaxia-sc` | `galaxia-sc check` goes through everything and says what is wrong |

**What has been tried.** The scripts were tried on a Linux computer with made-up hardware, the voltage program
against real NetworkTables servers, and the setup program on made-up card images that a standard checker
(`fsck.fat`) then found sound, and on the real SystemCore image (2027.0.0-beta15): its files were read out and the
first start was run against them on another computer. As of 2026-12-09 none of it has run on a real Pi.
The steps below say where that matters, and `galaxia-sc check` is there to find what differs on yours.

## What you need

- Raspberry Pi 5, a microSD card (16 GB or more), power for the Pi from the robot (5 V, 5 A).
- A dual MCP2515 CAN HAT on the Pi's header (SPI0, interrupts on GPIO 25 and GPIO 23). Optional: with `--no-hat`
  the robot uses the CANivore alone.
- A CANivore on one of the Pi's USB ports.
- A robot radio (VH-109) and an Ethernet cable from the Pi to it.
- For the voltage: a PDP or PDH on any of the CAN buses, or one line in the robot program (see
  [Battery voltage](#battery-voltage)).
- A Windows computer with the Driver Station, which is also where you run the setup from.

## The short way

`galaxia-sc-setup.exe` (on the repository's Releases page, and in the kit's zip) does the whole card. Nobody logs
in to the Pi, and nothing else needs installing on the computer.

1. Put the SD card (16 GB or more) in the computer and double-click `galaxia-sc-setup.exe`. Windows asks to let it
   make changes: it needs that to write the card. Choose 1, "Everything".
2. Give the team number and the CAN HAT's crystal (see [step 2](#2-put-the-hardware-together)), and pick the card.
   Everything on the card is erased.
3. It downloads SystemCore OS 2027.1.1 (875 MB, once: later cards reuse it) and CTRE's CANivore driver
   for it, sets the image up, writes it to the card and reads it back to check it. About ten minutes.
4. Put the card in the Pi and power it. It installs the kit and the CANivore driver, restarts once by itself and
   is ready after about two minutes: team address, CAN HAT buses, CANivore and voltage. Windows may offer to
   format parts of the card when it is written: press Cancel.

**Which OS build.** CTRE's CANivore driver is built for one kernel, so the program knows the builds that have one:
2027.1.1 (kernel 6.12.121, choice 1) and 2027.0.0-beta17 (kernel 6.12.112, choice 2, `-os 2027.0.0-beta17`). Robot code
has to be built for the OS: CTRE's page pairs 2027.1 with WPILib 2027.1-1, Phoenix 6 27.0.0-beta-1 and device firmware
27.0.X. Code made with an older WPILib may not start on it. As of 2026-12-29 the 2027.1.1 image has been prepared and
its files checked on another computer, and has not run on a real Pi. Downloads are kept in
`%LOCALAPPDATA%\Galaxia\sc-setup`.

**Your own image.** Choose 3 and give the image file (`.img`, `.img.xz`, `.img.gz` or `.zip`), or drop it on the
program. The CANivore driver is put on too, but the Pi installs it only when its kernel is the one the driver is
built for (see [The CANivore's driver](#the-canivores-driver)); `setup.log` says which.

**Only the image file**, to write with Raspberry Pi Imager or balenaEtcher yourself:
`galaxia-sc-setup -team 5987 -no-flash`. It writes `....team5987.img` beside the downloaded image (or beside
your own with `-image`). If Imager offers to apply OS customisation settings, answer No. The prepared image is
good for any number of cards; for another team change `TEAM=` in `galaxia/setup.txt` on a freshly written card
before its first start.

**A card that is already written.** Choose 4. It finds the card's boot drive (the one with `cmdline.txt`), asks
the same questions and prepares the card in place.

**Seeing how it went, without logging in.** Put the card back in the computer. Its boot drive has a `galaxia`
folder with `setup.log` (what the first start did) and, about a minute after the second start, `check.txt` (the
kit's check of the CAN buses, the address and the voltage, the same as `galaxia-sc check`).

**How it works.** The program adds a `galaxia` folder to the card's boot partition, with the kit and a script, and
adds words to `cmdline.txt` that make the Pi's system run that script once in place of its normal start
(`systemd.run=`, the way Raspberry Pi Imager applies its own settings). The script installs the kit as in
[step 4](#4-install-it-on-the-pi), takes the words out again and the Pi restarts.

**If the Pi starts as if nothing was done** (no `setup.log` on the card), its image ignored those words. The files
are still on the card: log in (`ssh systemcore@robot.local` or `systemcore.local`, password `systemcore`) and run
`sudo mount /dev/mmcblk0p2 /mnt && sudo bash /mnt/galaxia/setup.sh`, then `sudo reboot`.

**After a SystemCore system update** (an `.llupdate`) the Pi runs a fresh copy of the system without the kit.
Set the card up again, or log in and run the line above.

From the command line (as administrator on Windows): `galaxia-sc-setup -team 5987 -disk 2` writes disk 2 (run
it without `-disk` to see the list), `-image file` uses your own image, `-no-flash` or `-out file` only makes
the image, `-card E:` sets up a card already written. `-no-hat` is for a Pi without the HAT, `-no-canivore`
leaves the CANivore driver off and `-canivore file.ipk` puts another build's driver on.

The rest of this page is the same setup step by step, for doing it by hand and for understanding what the card
does.

## 1. Flash the card

The image is on the SystemCore releases page as `limelightsystemcore...cm5-limelightosr-<version>.zip`: the `cm5`
zip without `usb` in its name. It is a whole card image and carries the Raspberry Pi 5's board file beside the
Compute Module's. The `.llupdate` files are updates for a running system, the `-usb` zip starts from a USB drive,
and the toolchain and linux archives are for developers.

Unpack it and write the `.img` to the card with Raspberry Pi Imager or balenaEtcher. Use it unchanged: the kit
needs the image's own kernel (it has the `robot_heartbeat` module) and its `systemcore` user (password
`systemcore`).

## 2. Put the hardware together

1. Seat the CAN HAT on the Pi with the power off.
2. Read the crystal beside each MCP2515 chip on the HAT: a small silver can stamped `16.000`, `12.000` or `8.000`.
   That is megahertz, and the kit must be told it (step 4). A wrong value looks like a bus that never hears
   anything, or goes bus-off as soon as a device is powered.
3. Wire the HAT's CAN_0 to the first CAN chain and CAN_1 to the second one. Each chain needs 120 ohm at both ends
   (60 ohm between CANH and CANL with the power off). Switch the HAT's terminating resistor on only where the HAT
   is an end of the chain.
4. Plug the CANivore into a USB port, with its own CAN chain terminated the same way.
5. Plug the Pi's Ethernet into your computer for now. Power it and wait about a minute.

## 3. Get the kit

Download `galaxia-mock-systemcore.<version>.zip` from the repository's Releases page and unpack it. It holds this
folder with the voltage program ready-built in `bin/`.

From a clone of the repository instead, build that program first (Go, any computer):

    cd galaxia-fms
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o mock-systemcore/bin/galaxia-sc-agent ./cmd/galaxia-sc-agent

On Windows PowerShell, set them one by one first: `$env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"`.

## 4. Install it on the Pi

**From Windows, one step.** In PowerShell, in the unpacked folder:

    powershell -ExecutionPolicy Bypass -File .\provision.ps1 -Team 5987

Add `-HatOscillator 8000000` (or `12000000`) when the crystal is not 16 MHz, and `-NoHat` for a Pi without the HAT.
It finds the Pi (at `systemcore.local`, or the 169.254 address a Pi wired straight to the computer has), copies the
kit over and installs it. It asks for the password `systemcore` two or three times. If it cannot find the Pi, give
the address: `-Pi 169.254.x.x`.

**By hand.** Copy the folder and run the installer on the Pi:

    scp -r . systemcore@systemcore.local:galaxia-mock-systemcore
    ssh systemcore@systemcore.local
    cd galaxia-mock-systemcore
    sudo bash install.sh --team 5987 --hat-oscillator 16000000

Then restart the Pi (`sudo reboot`): the CAN HAT lines in the boot configuration only work from the next start.

What the installer changes:

- It adds the four services and the `galaxia-sc` command under `/usr/local/sbin`, and writes
  `/etc/galaxia-systemcore.conf`.
- When the boot configuration has no CAN HAT lines yet, it adds these to `config.txt` (the old file is kept beside
  it as `config.txt.before-galaxia`):

      dtparam=spi=on
      dtoverlay=mcp2515-can0,oscillator=16000000,interrupt=23
      dtoverlay=mcp2515-can1,oscillator=16000000,interrupt=25

  Those are the Waveshare 2-CH CAN HAT's pins. With the two numbers the other way round, which kits before
  2026-12-17 wrote, neither bus moves a frame; running the installer again puts lines it wrote right.

- In the same file it switches off the SystemCore image's own CAN lines (`dtparam=spi=off`, the `spi1`, `spi2`
  and `spi3` overlays, the `sc-mcp2518` controllers and `i2c1,pins_10_11`) by putting `#galaxia#` in front. They
  are for the five controllers on a real SystemCore's board and use pins the HAT needs: its two chip selects, its
  data lines and one of its interrupts. With `--no-hat` they are left alone.
- It switches off the image's `limelight_canbusprocess`, `limelight_canbuswatchdog` and `limelight_canbusconfig` services. The first one
  sets up the five on-board controllers, fails on the virtual buses a Pi has in their place and tries again every
  five seconds, taking the HAT's buses down each time. `can-bringup.service` does its work.
- It clears the wait (5 to 15 seconds) at the start of the image's `robot.service`, which waits for all five buses to
  report "UP", something a virtual bus never does.

The SystemCore image keeps `config.txt` on a boot partition it does not mount (the second partition of the card,
or the third after a system update). The installer finds and mounts it for the time it runs.

A Pi that already has HAT lines keeps them untouched. Running the installer again is safe, and it keeps your settings.
`sudo bash install.sh --uninstall` takes the services off again and switches the image's own back on.

## 5. Check it

After the restart, on the Pi (it now also answers at 10.TE.AM.2, for team 5987 that is `ssh systemcore@10.59.87.2`
once your computer has an address in 10.59.87.x; the image's own name keeps working, `robot.local` on the
Limelight image and `systemcore.local` on the older FIRST alpha one):

    galaxia-sc check

It prints a line for each thing the robot needs: the image, the five buses, the HAT and the CANivore, the team
address, the Driver Station link and the voltage. Every failure says what to do. With no device powered on a bus,
"has heard nothing yet" is expected. `galaxia-sc status` is the short version. `sudo galaxia-sc report` is the
long one: the check, then the interfaces, kernel messages and logs behind it, to send to whoever is helping. A
prepared card's `check.txt` holds that report.

## 6. Robot code

- The HAT's buses are `CANBus.systemcore(0)` (CAN_0, `can_s0`) and `CANBus.systemcore(1)` (CAN_1, `can_s1`). The
  CANivore is `new CANBus("*")`, which means whichever CANivore is plugged in, so the code does not depend on
  its name. `new CANBus("<name>")` with the name Phoenix Tuner X shows (and can change) works too, as does its
  serial number. `galaxia-sc check` prints what the plugged-in CANivore tells the Pi about itself.
- Deploy as before. Once the Pi is behind the radio, the deploy finds it at 10.TE.AM.2.
- The kit leaves the Pi's hostname alone, because the image reads its own team number from it.
- **Phoenix Tuner X shows no devices until a robot program runs on this card.** Tuner X does not read the CAN
  buses itself: it asks the Phoenix diagnostics server, which is part of a robot program that uses Phoenix
  (port 1250). The image has none of its own, so a freshly made card shows an empty list however good the wiring
  is. Deploy the robot code to the new card first; a card that already worked has it from before. The program
  must be built with the WPILib and Phoenix versions that go with the image on the card: one built for an older
  image can stop at start (`journalctl -u robot -n 60`). The check's "Robot program and Phoenix Tuner X" part
  says which of these it is.
- To see whether devices are on a bus without any robot program: `candump can_s0` (or `can_s1`) prints their
  frames, and the check counts the frames each bus has received.

## The CANivore's driver

The SystemCore image has no CANivore driver. CTRE ships it as a package (`canivore-usb`, an `.ipk` file) that is
installed on top, once per card, and it is built for one kernel, so it has to match the OS build on the card.
The links are on CTRE's SystemCore page: https://github.com/wpilibsuite/SystemcoreTesting/blob/main/CTR-Phoenix.md

- `galaxia-sc-setup` puts the driver for the chosen OS build on the card and the first start installs it, when the card's kernel
  matches. By hand:
- Install it from the SystemCore's own web page (its package upload), or copy the file to the Pi and run
  `sudo opkg install <file>.ipk`. No restart is needed; `galaxia-sc check` then shows the CANivore with a CAN
  interface.
- CTRE has packages for OS builds alpha 14, beta 14 and 15 (kernel 6.12.77), 17 (kernel 6.12.112) and 2027.1
  (kernel 6.12.121). `uname -r` on the Pi prints the kernel. An OS build with no package for its kernel cannot
  use a CANivore: use a build that has one.
- Without the driver the CANivore still shows on USB, but as a serial port only, and Phoenix Tuner X lists
  nothing that hangs on it.

## 7. Behind the robot radio

Move the Pi's Ethernet cable from your computer to the robot radio. Set the radio up for your team as for any robot:
team number and WPA key, the same key as the team has in Galaxia under Setup → Teams. The radio is 10.TE.AM.1 and
the Pi is 10.TE.AM.2.

- **Normal mode** (the field radio is an ordinary access point): the driver station computer joins through the
  field radio, the Driver Station is set to your team number, and it finds the robot at 10.TE.AM.2.
- **FMS mode** (the field radio runs the practice access point firmware): the driver station computer is plugged
  into its station's switch port and gets a 10.TE.AM.x address from the field. In Galaxia the station shows the
  Driver Station, the radio and the robot linked, and the battery voltage next to them. Match logs record the
  voltage.

Nothing else changes on the FMS, the field app or the driver station app for a mock SystemCore: they see a robot.

## Internet on the robot

With the field in normal mode, its internet router connected and the field app's Internet tile on, the robot is
online by itself. Log in to it and download with:

    galaxia-sc download https://example.com/file.zip

The file lands in the current folder; a name or a folder after the address puts it elsewhere. The SystemCore image
has no `curl`, and its `wget` and `git` cannot open https addresses, which is why the kit brings its own command
and Mozilla's list of certificate authorities (`ca-certificates.crt`, from https://curl.se/docs/caextract.html). A
Python program of your own can use that list too: run it with
`SSL_CERT_FILE=/usr/local/share/galaxia-ca-certificates.crt`.

`galaxia-sc internet` says whether the robot is online and, if not, what is missing. `sudo galaxia-sc internet off`
switches it off until `on`; do that before taking the robot to an event.

**How it works.** The router only shares the internet with 10.0.100.x addresses, and in normal mode the robot's
network and the field's are one. The service gives the Pi a second address, 10.0.100.80 to .98 by team number
(`INTERNET_ADDRESS` sets another), and asks the router every few seconds whether it is there. While it answers, the
Pi's default route goes through it and names are looked up at the field PC, 10.0.100.5. In FMS mode each team is on
a network of its own, the router does not answer, and both come off again within about fifteen seconds. The
robot's own address, 10.TE.AM.2, is never touched.

## Driving the robot from home

Someone at home can drive the robot with their own Driver Station, over a private connection made by
[Tailscale](https://tailscale.com). Their computer reaches the robot at 10.TE.AM.2 as if it were in the room: the
Driver Station, dashboards and code deploy. It works with the field in **normal mode** and the
[robot's internet](#internet-on-the-robot) on.

**Somebody must be beside the robot the whole time**, with a hand near its main breaker. The person at home cannot
see everything around the robot, and the stop panel of the driver station app at the field does not reach a Driver
Station at home. The connection is off until somebody beside the robot switches it on, it goes off by itself (after
two hours, or at a restart of the robot), and while it is off nobody can get in. Ask whoever runs the network the
robot's internet comes from before the first time: this is a way in from outside, though only to the robot.

**Once, beside the robot:**

1. Make a free account at https://tailscale.com.
2. On a computer on the robot's network, double-click `drive-from-home.cmd` in this folder and choose **1**.
3. Choose **2**. It shows a link: open it and sign in with that account.
4. On https://login.tailscale.com/admin/machines open the robot, choose **Edit route settings** and tick
   10.TE.AM.2/32. In the same menu choose **Disable key expiry**.
5. For another person, use **Invite external users** on the Users page. Whoever is in the account can reach the robot
   while it is on, so take people out again there. (Tailscale's "share" of one machine leaves the route out.)

**Once, at home:** install Tailscale from https://tailscale.com/download, sign in, and install the same Driver Station
version as at the field.

**Each time:**

1. Beside the robot: close the Driver Station there, start a video call that shows the robot, double-click
   `drive-from-home.cmd` and choose **2**.
2. At home: check that Tailscale says Connected, open the Driver Station and set the team number. If it does not
   find the robot, try `ping 10.TE.AM.2` first, then give the Driver Station that address in place of the team number.
3. Try it with the robot on blocks first, and drive slowly: the video is behind the robot by up to a second.
4. To stop: disable at home, or choose **3** beside the robot. When in doubt, the main breaker.

Do not run Tailscale on the driver station computer at the field: it would send the robot's packets out over the
internet and back.

**If the connection drops,** no Driver Station packets arrive, and the image's Driver Station link has its own timeout
that disables the robot. Check it on blocks the first time: enable, switch the home computer's Wi-Fi off, and see
the motors stop.

**If the robot cannot reach Tailscale,** the network behind the field's router may block it, as wired school networks
can. Open https://controlplane.tailscale.com/key?v=100 on a computer behind that router: a line of text means it is
let through, a page that never loads means it is blocked. Whoever runs the network can allow it
([what it needs](https://tailscale.com/kb/1082/firewall-ports)), which gives the least delay. If the field computer is
also on a Wi-Fi that does let Tailscale through, **and the people who run that Wi-Fi agree**, start `galaxia-relay.exe`
on the field computer (on an installed Galaxia: `C:\Program Files\Galaxia\versions`, the folder of the newest version),
wait for READY, and switch the robot on as usual: it finds the relay by itself. Only the robot
can use the relay, only for Tailscale's servers. Everything then goes by way of those servers, so the robot reacts
later. Closing the relay's window cuts the driver off too.

On the robot itself the commands are `sudo galaxia-sc remote on [minutes]`, `off` and `status`. The Tailscale program
runs on the robot, not on a computer beside it, because the robot answers a Driver Station at the address its
packets come from, and a relay would replace that address with its own.

## Who can reach the robot

| From | Without the list | With the list on |
|---|---|---|
| A device on the field network or its Wi-Fi, normal mode | Yes, with a 10.TE.AM.x address | Only if it is on the list |
| The team's driver station in FMS mode | Yes | Only if it is on the list |
| Another team's station, or the field devices, in FMS mode | No: another VLAN | No |
| Somebody at home | Only while `galaxia-sc remote` is on, with your Tailscale account | The same: the list does not cover it |
| A USB cable to the robot | Yes | Yes: the way back in after a mistake |
| Galaxia FMS (10.0.100.5) | Yes | Only the battery voltage and ping |

"Reach" means everything on the robot: driving, code deploy, SSH, dashboards and web pages. The devices are known by
their MAC address. One can be faked by somebody who knows it, so keep the field Wi-Fi's password to your team too.

**In the field app:** Network tab, **Who can reach the robot** (see
[field-modes.md](../docs/field-modes.md#who-can-reach-the-robot)). It sets the robot up too.

**Without the field app:** double-click `robot-access.cmd` on a computer on the robot's network. Its menu shows the list and the
devices nearby, adds and removes one, and switches the list on and off. Add the computer you are on first, and every
driver station you use, with the adapter it uses for the field: a laptop's Wi-Fi and its Ethernet have a MAC address each.

**On the robot:** `galaxia-sc access` shows the list, and `sudo galaxia-sc access nearby`, `add NAME DEVICE`,
`remove NAME`, `on` and `off` change it. A removed device is cut off at once: do not remove the one that is driving.
Switching it on is a trial until you type KEEP: if you locked yourself out, it goes off again after a minute.

A phone or tablet may use another MAC address on each Wi-Fi ("Private Wi-Fi Address"). Set it to Fixed for the
field's Wi-Fi.

## Battery voltage

The FMS takes each robot's voltage from its Driver Station, and the Driver Station takes it from the controller. A
real SystemCore measures its own supply. A Pi cannot, so `galaxia-sc-voltage.service` supplies the number, writing
it to the image's system server (NetworkTables on port 6810, topic `/sys/battery`), from the first of these it
finds:

1. **A PDP or PDH on CAN.** It listens on every CAN bus, the HAT's and the CANivore's, for the status frame a
   CTRE PDP or a REV PDH sends by itself. Nothing to configure.
2. **The robot program.** It reads a number from the robot's NetworkTables. Publish the voltage of any motor
   controller under `/Galaxia/BatteryVoltage`, each loop:

       private final DoublePublisher battery =
           NetworkTableInstance.getDefault().getDoubleTopic("/Galaxia/BatteryVoltage").publish();
       ...
       battery.set(kraken.getSupplyVoltage().getValueAsDouble());

   An AdvantageKit output works as it is: the default list already has
   `/AdvantageKit/RealOutputs/Kraken/SupplyVoltage`. Other topics go in `VOLTAGE_TOPICS`.
3. **A fixed value**, for a bench supply: `VOLTAGE_SOURCE=fixed` and `VOLTAGE_FIXED=12.0`.

With no source it writes 0, so a robot that reports nothing shows 0 V and not a made-up healthy number.
`galaxia-sc voltage` shows what it finds right now.

**From the Pi to the Driver Station.** The kit publishes the number; the image's own Driver Station link
(`mrccomm`) is what reads `/sys/battery` and sends it to the Driver Station, as the WPILib alpha-6 source has it.
That step is not confirmed on a Pi yet. `galaxia-sc check` (and `check.txt` on the card) settles it: it prints who
reads the topic, and warns when nothing does.

**If the Driver Station shows no voltage anyway,** the field still has it. When a station's robot is linked and
its Driver Station reports 0 V, Galaxia FMS reads `/sys/battery` from the robot itself (10.TE.AM.2, port 6810)
and shows and logs that. The Driver Station's own display stays empty in that case.

## Robot Signal Light

A real SystemCore has a port for the RSL. A Pi does not, so `galaxia-sc-rsl.service` runs the light from GPIO 16,
which is **pin 36** of the header. Neither the CAN HAT nor the image's own hardware lines use it.

| The light | The robot |
|-----------|-----------|
| Solid | On and disabled |
| Blinking, twice a second | Enabled, in any mode |
| Off | The Pi is off or still starting, or its `robot_heartbeat` module is not loaded |

It follows the state that enables the motor controllers (`/dev/mrccan/enabledro`), the one a real SystemCore's own
light follows, so an E-stop, a lost Driver Station or a disable from the field makes it solid too.

**Never wire the light to the pin itself.** The light runs on 12 V, and more than 3.3 V on a pin destroys the Pi. The
pin works a switch. Either:

- **A MOSFET** that switches fully on at 3.3 V, or a ready-made MOSFET board that accepts a 3.3 V signal. For a
  bare N-channel one: pin 36 through 220 ohm to the gate, 10 kohm from gate to source, the source to ground, and the
  light's N terminal to the drain.
- **A relay board** that accepts a 3.3 V signal, with the light's 12 V through its contact. Many of these switch on
  when the input is low: set `RSL_INVERT=1` for one of those. It clicks along with the blinking and wears out, so
  the MOSFET is the better one.

The rest of the wiring, with the robot off:

1. 12 V from a breaker or fuse of the power distribution board to the light's **Lb** terminal, and a short jumper from
   **Lb** to **La** (as on any FRC robot; without it the light does not work as it should).
2. The light's **N** (the middle one) to the MOSFET, or straight to ground with a relay in the 12 V wire.
3. The Pi's ground, **pin 34**, to the ground of the MOSFET and the power distribution board.

Then `sudo galaxia-sc rsl-test` shows solid, blinking and off, whatever the robot does. The robot stays disabled.

Another pin is `RSL_GPIO=<GPIO number>`, no light is `RSL_GPIO=off`. With the CAN HAT, GPIO 7 to 11, 23 and 25 are
taken; without it, the image's own lines take most of the others. As of 2026-12-22 the light has been tried with a
pretend pin and not on a real Pi.

## Settings

`/etc/galaxia-systemcore.conf` on the Pi holds everything, with a comment on each line. After a change run
`sudo galaxia-sc apply` (CAN settings need a restart of the Pi).

| Want | Do |
|------|-----|
| Another team number | `sudo galaxia-sc team 1234` |
| HAT buses swapped | exchange the values of `CAN_S0` and `CAN_S1` |
| CANivore only, HAT fitted | `CAN_FORCE_VIRTUAL=1` |
| Robot program stops with `ioctl(SIOCGIFINDEX) for CAN can_d0 failed` | `CAN_D_BUSES=20` |
| The signal light on another pin, or none | `RSL_GPIO=12`, or `RSL_GPIO=off` |
| The signal light is on when it should be off | `RSL_INVERT=1` |
| Another crystal | `sudo mount /dev/mmcblk0p2 /mnt`, edit `oscillator=` on both `dtoverlay=mcp2515` lines in `/mnt/config.txt`, restart |
| Another wired port to the radio | `ROBOT_IFACE=eth1` |

**A second Pi.** Repeat steps 1 to 5 with its team number. A card copied from a working Pi also works: start it and
run `sudo galaxia-sc team <number>`.

## When something is wrong

Run `galaxia-sc check` first, and `galaxia-sc logs` for what the services wrote.

| What you see | Likely cause |
|--------------|--------------|
| Robot program restarts with a CAN `ioctl` error | A SystemCore bus is missing: `systemctl status can-bringup` |
| Motors never enable, Driver Station shows enabled | `robot_heartbeat` is not loaded or `/dev/mrccan` is missing: the check says which |
| The Driver Station went to E-stop and stays there | Space or Enter was pressed. `sudo systemctl restart robot` clears it |
| Phoenix Tuner X lists no devices | No robot program on the card, or it is not running: Tuner X gets its list from the robot program (port 1250). See "Robot code" above. If the check shows the bus receiving frames, the wiring and the kit are fine |
| A CANivore is on USB but the check says it has no CAN interface | The CANivore driver is not installed: see "The CANivore's driver" above |
| A HAT bus counts a handful of frames and then stays silent, the Pi runs hot | The HAT's two interrupt pins are the wrong way round in `config.txt` (`grep mcp /proc/interrupts` shows one count racing). Run the installer again, or swap the two `interrupt=` numbers by hand, and restart |
| A HAT bus is bus-off or hears nothing | Wrong crystal value, missing termination, or CANH and CANL swapped |
| No Driver Station link behind the radio | The check's Network section: the team address, the cable, whether the radio answers at 10.TE.AM.1 |
| 0 V on the Driver Station and the FMS | No voltage source: `galaxia-sc voltage` |
| The signal light never lights | `sudo galaxia-sc rsl-test`. If it stays dark, the wiring: 12 V at Lb, ground at pin 34, the MOSFET's legs. If it lights, the check's Robot Signal Light section says why the robot's state is unknown |
| The voltage jumps between two values | Something else also publishes `/sys/battery` (the check names it). If it is the image's `limelight_iodaemon`: `sudo systemctl disable --now limelight_iodaemon` |

`/etc/diy-can-virtual-only`, the switch of the earlier hand-made setup, still works: while that file exists all
five buses are virtual.

## Files

    galaxia-sc-setup.exe        downloads the image, prepares it and writes the card (in the release zip; source in cmd/galaxia-sc-setup)
    firstboot.sh                what a prepared card runs at its first start (galaxia/setup.sh on the card)
    install.sh                  the installer (run on the Pi)
    robot-access.cmd, .ps1      chooses which devices can reach the robot, from Windows
    drive-from-home.cmd, .ps1   lets someone drive the robot from home, from Windows
    provision.ps1               finds the Pi and runs the installer from Windows
    galaxia-systemcore.conf     the settings, copied to /etc
    sbin/galaxia-sc             check, status, team, apply, voltage, rsl-test, logs
    sbin/galaxia-sc-can         CAN bring-up, run once at start
    sbin/galaxia-sc-net         the team address keeper
    systemd/                    the four services
    bin/galaxia-sc-agent        the voltage and signal light program (in the release zip; source in cmd/galaxia-sc-agent)
