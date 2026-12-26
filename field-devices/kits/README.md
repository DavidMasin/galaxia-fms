# Ready-made field devices

Build a device for the field without programming: pick it, buy the parts, wire it from a drawing, and let
`galaxia-device-setup` load the board over USB. [All devices, with wiring and parts lists](devices/README.md).

![The setup program with a stop button box](images/setup.png)

## Make one

1. Start `galaxia-device-setup.exe`. Its page opens in the browser. (From the source: `go run ./cmd/galaxia-device-setup`.)
2. Pick a device. Untick the parts you do not want, or add some. The parts list, the pins and the drawing follow.
3. Wire it with all power off.
4. Choose the place, the name and the network. It starts with the Wi-Fi `galaxia-devices` and the FMS at `10.0.100.5`, as the
   field app sets the field up. Type the name your router really has: capital letters count. The program says when a board
   does not hear it. A router in router mode works too, as long as its own network is the field's `10.0.100.x`.
5. Plug the board in and press **Load this board**. It takes about a minute. The page then shows every button and lets you
   test every light.
6. Approve the device on the FMS's Devices page and give its parts their jobs there.

**Without hardware:** choose **Without hardware** in step 5. The program then acts as the device, against a real FMS. You
can press its buttons, see its lights and clocks, pull its network cable, cut its power and freeze it.

**To change a board later**, plug it in and press **Only send the settings**. Or hold its BOOT button for three seconds: it
opens the Wi-Fi `galaxia-setup-...` (password `galaxia-field`) with a small page at `http://192.168.4.1`. A device that runs
on the field cannot be changed over the network. The FMS can update its firmware when a person asks for it.

## Which board

| | ESP32 DevKit | WT32-ETH01 |
|---|---|---|
| Reaches the FMS by | Wi-Fi, or its USB cable into the FMS computer | Network cable, or Wi-Fi |
| Loading | Its USB socket | A USB to serial adapter, 3.3 V, and a wire from IO0 to GND |
| Good for | Everything but stops | Stops, and anything that must not depend on Wi-Fi |

Only the original ESP32 works. The program says so if it finds another chip. The board's pins take 3.3 V: never 5 V.

## Safety

- **These boxes are not safety devices.** They add a stop button to the ones the field and the robots already have and never
  replace one. A stop over Wi-Fi is never the only stop.
- A stop button has two contacts. The board reads "safe" only while the closed one is closed and the open one is open, so a
  broken wire, a short and a stuck contact all stop. The FMS stops too when it has not heard the box for one second.
- Everything a board switches on goes off when the FMS is gone: a moving part at once when the connection is lost, the rest
  after about a second, and after two and a half seconds if the FMS is connected but silent. A servo stays where it is,
  because going back would be a move nobody asked for.
- A motor, a solenoid and a horn have a longest time on that the board keeps by itself, also when its program hangs.
- After a restart nothing moves until the FMS asks for it.
- Software does not guard fingers. Put a cover on what moves, and pull its fuse before you reach in.

## What can go wrong, and what happens

| | |
|---|---|
| The FMS is closed, or its computer sleeps | Outputs go off as above. Counters go on counting. It reconnects by itself |
| The Wi-Fi restarts | The same. A stop button reads as pressed until it is back |
| The board restarts | Nothing moves. Counters start at 0, which the FMS knows how to handle |
| Two boards with the same id | Cannot happen by itself: the id ends with the board's own number. If you give two the same id, the FMS refuses the second |
| A wire breaks | A stop reads as pressed, an end switch as reached, a gate switch as open. Another button or sensor goes silent |

## What was tried

**No real board has run this yet.** What was tried, and how:

- The firmware itself ran on a simulated ESP32 (Espressif's QEMU) against a real FMS: settings, stop buttons with crushed
  cables and lost power, moving parts with end switches, frozen and closed FMS, a hanging board, and the settings of every
  device here. See [firmware/README.md](firmware/README.md).
- The loading went through the simulated chip's own boot loader, at a slow speed and without the helper program that real
  boards get.
- The page and the devices without hardware were tried in a browser against a real FMS.

Not tried: Wi-Fi, the network cable, the board's own Wi-Fi page, updates over the network, LED strips, displays, sensors, the
servo, any relay or motor, the wiring on a table, and the printed cases. Start with **First try** on a breadboard. Then build
one stop box and test it hard before you trust it.

## For whoever changes this

| | |
|---|---|
| `catalog/*.yaml` | One file for each device: parts, pins, notes. `kits.go` reads them |
| `parts.go` | The kinds of part: pins, wiring, what to buy |
| `wiring.go` | The drawing |
| `firmware/` | The one program that runs on every board. After a change: `python firmware/build.py` |
| `pretend/` | The device without hardware |
| `setup/`, `../../cmd/galaxia-device-setup` | The page and its program |
| `cases/` | Printable cases |
| `devices/` | Generated: `UPDATE=1 go test ./field-devices/kits -run Pages` |
