---
title: HP ProCurve with a command line
description: Let Galaxia Field set the VLANs of an HP ProCurve or Aruba switch over Telnet or SSH, and see what it sends.
---

# HP ProCurve with a command line

For HP ProCurve switches, and Aruba switches that kept the same "ProVision" command line. Galaxia Field logs in and sets the VLANs for
each mode.

> [!NOTE]
> **Never tried on a real switch.** It is written from HP's documentation and tested against a pretend one. Press **What
> changes?** first, and compare. Tell us how it went: [issues](https://github.com/Galaxia5987/galaxia-fms/issues).

## Steps

1. On the switch's console, give it an address in VLAN 1, where every port is from the factory:

    ```text
    configure
    vlan 1
    ip address 10.0.100.3 255.255.255.0
    exit
    write memory
    ```

2. Set a manager password. Telnet is usually on. For SSH, which is safer: `crypto key generate ssh` and `ip ssh`, in `configure`.
3. Plug the field computer into its port (8 unless you change it). That port stays in VLAN 1 in every mode, so Galaxia Field does not cut
   itself off.
4. In **Galaxia Field → Setup**, under **Switch**, choose **HP ProCurve with a command line (Telnet or SSH)**, the protocol, the address and the
   password. Leave **Username** empty if the switch has none. Press **Save**.
5. Press **Identify the switch**. It reads the model and changes nothing.
6. On the **Field** tab press **What changes?** on a mode, and compare it with your switch.
7. [Switch the mode](modes.md#switch-the-mode).

## What is sent

With the usual ports, for FMS mode:

```text
configure
vlan 1
name "FIELD"
untagged 7-9
exit
vlan 10
name "RED1"
untagged 1
tagged 7
exit
...
write memory
end
```

For normal mode: `vlan 1` with `untagged 1-9`, and `no tagged 7` in VLANs 10 to 60. A port is untagged in one VLAN only, so a new one takes it
out of the old one.

To have the field in another VLAN, such as 100, close Galaxia Field and change every `untagged: 1` to `untagged: 100` in `galaxia-field.yaml`. The switch's address and the
field computer's port have to be in that VLAN first.

To send something more, add lines under `extra_commands` of a mode's `switch` in `galaxia-field.yaml`. They are sent after the VLANs.

## If it does not work

| The step says | Do |
|---|---|
| **could not reach the switch** | The address, and Telnet or SSH on the switch. Try it from a terminal on the field computer |
| **the switch refused the password** | The manager password. Is there a user name? |
| **no command prompt from the switch** | It may not be a ProVision switch. Choose **Another switch, by hand** |
| **the switch refused** and a command | The switch does not know that command. Set the rest by hand, and tell us its model |

Switches without a command line (1700, 1800, 1810) do not work with this driver: [Which switch](switches.md).
