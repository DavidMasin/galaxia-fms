package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type answers struct {
	team       int
	hat        bool
	oscillator int
	voltage    string
	// The kernel the CANivore driver on the card is built for, when there is one.
	canivoreKernel string
}

// Where the files go on the boot partition. The names are short and lower-case so that they need no long file
// name (see fat.go).
const (
	cardFolder   = "galaxia"
	cardScript   = cardFolder + "/setup.sh"
	cardKit      = cardFolder + "/kit.tgz"
	cardAnswers  = cardFolder + "/setup.txt"
	cardReadme   = cardFolder + "/readme.txt"
	cardLog      = cardFolder + "/setup.log"
	cardCheck    = cardFolder + "/check.txt"
	cardCanivore = cardFolder + "/canivore.tgz"
	cmdlineFile  = "cmdline.txt"
	bootConfig   = "config.txt"
	firstRunUnit = "systemd.unit=kernel-command-line.target"
)

// firstRunWords returns what makes the Pi run the script at its next start and nothing else: systemd reads these
// words from the kernel command line, runs the command in place of the normal start and restarts the Pi when it
// ends.
//
// The script is on the boot partition, which a Raspberry Pi OS mounts at /boot/firmware (older ones at /boot) and
// the SystemCore image does not mount at all. So the command tries those two places and then mounts the
// partition itself: the one whose number is known, or else the first few of the card that the root file system
// (root=/dev/mmcblk0p5) is on. Each step either runs the script, which never returns, or fails and lets the
// next one try. The command has no "$" or ";" in it, which systemd would read its own way.
func firstRunWords(cmdline string, number int) string {
	const script = cardScript
	command := ". /boot/firmware/" + script + " || . /boot/" + script
	if card := cardDevice(cmdline); card != "" {
		numbers := []int{number}
		if number == 0 {
			numbers = []int{1, 2, 3}
		}
		for _, n := range numbers {
			command += fmt.Sprintf(" || mount %s%d /mnt && . /mnt/%s", card, n, script)
		}
	}
	return `systemd.run="/bin/bash -c '` + command + `'" systemd.run_success_action=reboot ` +
		"systemd.run_failure_action=reboot " + firstRunUnit
}

var rootPattern = regexp.MustCompile(`(?:^| )root=(/dev/(?:mmcblk\d+p|nvme\d+n\d+p|sd[a-z]))\d+(?: |$)`)

// cardDevice returns what the card's partitions are called on the Pi without their number, such as
// "/dev/mmcblk0p", from the root= word of the kernel command line. Empty when that names no such device.
func cardDevice(cmdline string) string {
	if match := rootPattern.FindStringSubmatch(cmdline); match != nil {
		return match[1]
	}
	return ""
}

var firstRunPattern = regexp.MustCompile(
	` *systemd\.run="[^"]*"| *systemd\.run_(success|failure)_action=\S*| *systemd\.unit=kernel-command-line\.target`)

func (a answers) text() string {
	hat := "yes"
	if !a.hat {
		hat = "no"
	}
	return fmt.Sprintf("# What the Pi is set up with at its first start. Change a value before that start to "+
		"change the result.\n"+
		"TEAM=%d\n"+
		"# Is the CAN HAT fitted (yes or no), and the crystal beside its chips in hertz.\n"+
		"HAT=%s\nHAT_OSCILLATOR=%d\n"+
		"# Where the battery voltage comes from: auto, can, nt, fixed or off.\n"+
		"VOLTAGE=%s\n"+
		"# The kernel the CANivore driver in canivore.tgz is built for: it is installed only on that kernel.\n"+
		"CANIVORE_KERNEL=%s\n", a.team, hat, a.oscillator, a.voltage, a.canivoreKernel)
}

const readmeText = `Galaxia mock SystemCore

This folder makes the Raspberry Pi set itself up the first time it starts from this card.

  setup.txt     the team number and the CAN HAT's crystal: change them before the first start if needed
  canivore.tgz  CTRE's CANivore driver, when it was added: installed at the first start
  setup.log     appears after the first start: what the setup did
  check.txt     appears about a minute after the second start: the kit's check of CAN, address and voltage,
                then the interfaces, kernel messages and logs behind it

Put the card in the Pi and power it. It restarts by itself once (about a minute), then it is ready.
Then deploy the robot code to it: Phoenix Tuner X lists CAN devices only while a robot program runs on the card.
If setup.log never appears, see "If the Pi starts as if nothing was done" in the kit's README.
`

// prepare puts the kit and its first-start script on a boot partition and makes the Pi run it. It returns
// remarks for the person doing it.
// canivore is CTRE's CANivore driver as canivoreDriver returns it, or nil for none.
func prepare(v volume, a answers, kit []byte, script []byte, canivore []byte) ([]string, error) {
	var remarks []string
	raw, err := v.ReadFile(cmdlineFile)
	if err != nil {
		return nil, fmt.Errorf("this is not a Raspberry Pi boot partition: %w", err)
	}
	cmdline := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(string(raw), "\r", ""), "\n", " "))
	if cmdline == "" {
		return nil, errors.New("cmdline.txt is empty, so this card would not start")
	}
	if _, err := v.ReadFile(bootConfig); err != nil {
		remarks = append(remarks, "There is no config.txt beside cmdline.txt, which is unusual for a Raspberry Pi.")
	}
	// A card prepared before is prepared again, not twice.
	cmdline = strings.TrimSpace(firstRunPattern.ReplaceAllString(cmdline, ""))
	if strings.Contains(cmdline, "systemd.unit=") || strings.Contains(cmdline, "systemd.run=") {
		return nil, errors.New("cmdline.txt already tells the system what to start (systemd.unit or systemd.run), " +
			"so the setup cannot be added: install by hand, see the README")
	}

	files := []struct {
		name    string
		content []byte
	}{
		{cardKit, kit},
		{cardScript, script},
		{cardAnswers, []byte(a.text())},
		{cardReadme, []byte(readmeText)},
	}
	if canivore != nil {
		files = append(files, struct {
			name    string
			content []byte
		}{cardCanivore, canivore})
	}
	for _, file := range files {
		if err := v.WriteFile(file.name, file.content); err != nil {
			return nil, fmt.Errorf("writing %s: %w", file.name, err)
		}
	}
	// Last, so that a card that could not take the files still starts as before.
	words := firstRunWords(cmdline, v.Number())
	if err := v.WriteFile(cmdlineFile, []byte(cmdline+" "+words+"\n")); err != nil {
		return nil, fmt.Errorf("writing %s: %w", cmdlineFile, err)
	}
	return remarks, nil
}
