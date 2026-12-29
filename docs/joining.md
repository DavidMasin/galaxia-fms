# A new computer to the robot

For a programmer's laptop that comes to the field: from arriving to putting code on the robot. Once for each computer, in
**normal mode**. It needs one yes from somebody who may give it.

## The laptop, once

1. Join the field's Wi-Fi, or plug a cable into the switch. Open **`http://10.0.100.5:8770/join`** and press **Download Galaxia Join**.
   While Galaxia runs, `http://10.0.100.5:8080/join` leads there too.
2. Open the file. It is not signed, so Windows may say "Windows protected your PC": **More info**, then **Run anyway**. Then **Yes**
   when Windows asks. A page opens with a code.
3. Read the code to whoever runs the field. They press **Let it in** ([below](#letting-it-in)).
4. Press **Yes, the same code**. The page says **You can put code on the robot**, or the one thing that is missing.

![The laptop's page](images/join-laptop.png)

That is all. On every later day the laptop reaches the robot by itself, by Wi-Fi or by cable. In the robot project, Elastic and
AdvantageScope only the team number has to be set. **Galaxia Join** in the Start menu shows the page again. To take the
program off, answer No there, No again, and Yes. That works without the field's network.

**A computer with Galaxia Driver Station** does not need the download. Press **Reach the robot too** in that app. If it was not let in yet, the
one **Let it in** covers switching the field's mode, the address and the robot's list together.

**Mac and Linux:** the same page says what to set by hand. There is no program for them yet.

## Letting it in

| Where | Who |
|---|---|
| Galaxia Field, on the field computer: a card on the **Field** and **Access** tabs | whoever sits there |
| Galaxia, Setup → **Who can reach what**, from any computer or phone | an account that may **let computers in** |

Compare the code with the laptop's own screen. Any computer can ask under any name, and only the code tells them apart. Then choose for
how long: tonight, a week, or, as an admin, until you take it off. "Tonight" and "a week" end at 5:00 in the morning. On Who can reach what you can
also say **whose own laptop** it is: then it is remembered as long as the admin chose for everybody's (Setup → Accounts).

Admins and mentors may let computers in. To allow it to one more person, tick **Let computers in to the robot** for them on Who can reach
what. They also need what they give: reaching the robot and putting code on it, and for a driver station changing the field's mode. A team's account
never can. While Galaxia has no accounts, it is done on the field computer only.

![Computers that work on the robot, in Galaxia Field](images/join-field.png)

**Take it off** ends it within seconds, also while that computer drives, so the app asks once more. After **No** the laptop can ask again, by a press
there, after ten minutes.

## What being let in gives

- **It can put code on the robot, open its pages, and drive it.** On the robot's network one cannot be had without the other.
- An address on the robot's network, `10.TE.AM.220` to `10.TE.AM.249`, beside the one it has. The field gives each computer its own.
- A line on [the robot's own list](field-modes.md#who-can-reach-the-robot), if the robot has the program for it. The line is added in normal mode, outside
  a match, and goes when the computer is taken off or its time ends. The list itself is only switched on or off by you.
- **Nothing in Galaxia, and not the field's mode.** In FMS mode it has no address on a team's network.

**What it does not do:** while the robot's list is off, somebody can still give a computer an address by hand and reach the robot. Switch the list on
to stop that.

## Good to know

- A quarter of an hour before a laptop's time ends, its page and the field say so, and one press at the field gives one more hour. If somebody
  drives from it then, it keeps the robot until the robot is disabled, and an hour at most
  ([when a computer's time ends](access.md#when-a-computers-time-ends)). A computer with Galaxia Driver Station that an admin let in has no end.
- If Galaxia Field is closed, a laptop keeps its address for up to 30 minutes, so that an update of Galaxia Field stops nobody's work.
- The laptop follows only the field whose code was confirmed on it. At home, at school or on another field it changes nothing.
- An address on the robot's network that was set by hand is used and left alone. By hand, take a number below 200: the field gives out
  220 to 249. If two computers take one address in the same moment, a laptop with Galaxia Join notices and gets another one.
- The program comes to the laptop over plain HTTP. The join page shows its SHA-256, and Galaxia Field shows the same on the
  **Access** tab, under **By hand, and checking the program**. Compare them if you do not trust the network.

## When something is wrong

| The laptop's page says | Do |
|---|---|
| Join the field's network | Join the Wi-Fi or plug in. In FMS mode, switch to normal mode |
| The field does not answer | Start Galaxia Field on the field computer |
| Compare the code | Press **Yes, the same code** there, if it was |
| This is not the field that let this computer in | The field computer was replaced, or another one answers in its place. If it was replaced: Galaxia Join in the Start menu, No, then Yes |
| The robot cannot be reached now | Switch the robot on, and look at its radio. If it is on, wait a minute: the field may still be putting this computer on the robot's list, which it does outside a match |
| The robot takes no code now | The robot's program answers, but not its port for code. Restart the robot |

The page cannot be downloaded: `galaxia-join.exe` has to lie beside `galaxia-field.exe`. The setup program puts it there.

## For developers

- `join/`: what laptop and field say to each other, and the laptop's side. `cmd/galaxia-join/`: the Windows service, and its page on
  `127.0.0.1:8775`. `fieldctl/joining.go`: the field's side. `cmd/galaxia-field/joining.go`: `/join` and the field app's own API.
  `web/api_computers.go`: `GET` and `POST /api/v1/computers`, in [openapi.yaml](openapi.yaml). `cmd/galaxia-ds/reach.go`: the driver station app's card.
- Every question carries a new number and is signed with the laptop's key, and every answer is signed with the field's and bound to
  the question. The code is made of both keys, so it differs if somebody stands between them.
- The address is added with Windows' own calls and not with `netsh`, which would switch DHCP off. Windows does not keep it over a restart.
- `galaxia-field -simulate` has a laptop that asks by itself. `TestJoinOnANetwork` (Linux, root) plays a field network with the real
  programs, and `cmd/galaxia-join/service_windows_test.go` installs the real service on Windows.
