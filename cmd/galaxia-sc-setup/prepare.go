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
	cmdlineFile  = "cmdline.txt"
	bootConfig   = "config.txt"
	firstRunUnit = "systemd.unit=kernel-command-line.target"
)

// What makes the Pi run the script at its next start and nothing else: systemd reads these words from the kernel
// command line, runs the command in place of the normal start and restarts the Pi when it ends. The image mounts
// the boot partition at /boot/firmware; /boot is where older ones do.
const firstRunWords = `systemd.run="/bin/bash -c '. /boot/firmware/` + cardScript + ` || . /boot/` + cardScript +
	`'" systemd.run_success_action=reboot systemd.run_failure_action=reboot ` + firstRunUnit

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
		"VOLTAGE=%s\n", a.team, hat, a.oscillator, a.voltage)
}

const readmeText = `Galaxia mock SystemCore

This folder makes the Raspberry Pi set itself up the first time it starts from this card.

  setup.txt   the team number and the CAN HAT's crystal: change them before the first start if needed
  setup.log   appears after the first start: what the setup did
  check.txt   appears about a minute after the second start: the kit's check of CAN, address and voltage

Put the card in the Pi and power it. It restarts by itself once (about a minute), then it is ready.
If setup.log never appears, log in to the Pi and run:  sudo bash /boot/firmware/galaxia/setup.sh
`

// prepare puts the kit and its first-start script on a boot partition and makes the Pi run it. It returns
// remarks for the person doing it.
func prepare(v volume, a answers, kit []byte, script []byte) ([]string, error) {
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
	for _, file := range files {
		if err := v.WriteFile(file.name, file.content); err != nil {
			return nil, fmt.Errorf("writing %s: %w", file.name, err)
		}
	}
	// Last, so that a card that could not take the files still starts as before.
	if err := v.WriteFile(cmdlineFile, []byte(cmdline+" "+firstRunWords+"\n")); err != nil {
		return nil, fmt.Errorf("writing %s: %w", cmdlineFile, err)
	}
	return remarks, nil
}
