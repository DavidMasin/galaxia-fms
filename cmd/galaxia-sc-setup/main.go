// galaxia-sc-setup makes an SD card that turns a Raspberry Pi 5 into a mock SystemCore by itself. Given only the
// team number it downloads the SystemCore image and CTRE's CANivore driver for it, puts the kit from
// mock-systemcore/ on the image's boot partition, makes the Pi install it at its first start and writes the image
// to the SD card, so nobody has to log in to the Pi. It also takes an image file, or a card that an image was
// written to. See mock-systemcore/README.md.
package main

import (
	"bufio"
	"embed"
	"errors"
	"flag"
	"fmt"
	mocksystemcore "github.com/DavidMasin/galaxia-fms/mock-systemcore"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// The release build puts the voltage program for the Pi in agent/ first (see agent/README.md).
//
//go:embed agent
var embedded embed.FS

const agentName = "galaxia-sc-agent"

var input = bufio.NewReader(os.Stdin)

type options struct {
	team       int
	image      string
	os         string
	out        string
	card       string
	disk       string
	noFlash    bool
	oscillator int
	noHat      bool
	voltage    string
	agentPath  string
	canivore   string
	noCanivore bool
	given      string
	asked      bool
}

func main() {
	var o options
	flag.IntVar(&o.team, "team", 0, "the team number")
	flag.StringVar(&o.image, "image", "", "a SystemCore image file (.img, or packed as .xz, .gz or .zip) to use "+
		"instead of downloading one")
	flag.StringVar(&o.os, "os", "", "the SystemCore OS build: "+osBuilds[0].version+" (the usual one) or "+
		osBuilds[1].version)
	flag.StringVar(&o.out, "out", "", "only write the prepared image to this file, and do not write a card")
	flag.BoolVar(&o.noFlash, "no-flash", false, "only make the prepared image (beside the image), and do not "+
		"write a card")
	flag.StringVar(&o.disk, "disk", "", "the SD card to write: its disk number on Windows (as the program lists "+
		"them), its device elsewhere, such as /dev/sdb")
	flag.StringVar(&o.card, "card", "", "only set up a card the image is already written to: its boot drive, "+
		"such as E:")
	flag.IntVar(&o.oscillator, "hat-oscillator", 0, "the crystal on the CAN HAT in hertz (default 16000000)")
	flag.BoolVar(&o.noHat, "no-hat", false, "there is no CAN HAT")
	flag.StringVar(&o.voltage, "voltage", "auto", "where the battery voltage comes from: auto, can, nt, fixed or off")
	flag.StringVar(&o.agentPath, "agent", "", "the voltage program built for the Pi, when this program does not "+
		"carry it")
	flag.StringVar(&o.canivore, "canivore", "", "CTRE's canivore-usb .ipk to put on the card, instead of "+
		"downloading the one for the OS build")
	flag.BoolVar(&o.noCanivore, "no-canivore", false, "leave the CANivore driver off the card")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "galaxia-sc-setup [options] [image file or card drive]")
		fmt.Fprintln(os.Stderr, "With nothing given it asks, downloads "+osBuilds[0].String()+
			", writes it to the SD card and sets it up. Options:")
		flag.PrintDefaults()
	}
	flag.Parse()
	o.given = flag.Arg(0)
	// Started by a double click or by dropping a file on it, there is nobody to read the result unless it waits.
	o.asked = flag.NFlag() == 0

	// Writing a card takes an administrator on Windows. Ask Windows for one now, before any question, so that
	// the questions are not asked twice; the new window does the work.
	if o.card == "" && o.out == "" && !o.noFlash && !canFlash() && relaunchElevated() {
		return
	}

	err := run(o)
	if err != nil {
		fmt.Println()
		fmt.Println("It did not work:", err)
	}
	if o.asked {
		fmt.Print("\nPress Enter to close.")
		input.ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}

func run(o options) error {
	fmt.Println("Galaxia mock SystemCore setup")
	fmt.Println()
	switch o.voltage {
	case "auto", "can", "nt", "fixed", "off":
	default:
		return errors.New("-voltage is auto, can, nt, fixed or off")
	}
	agent, err := findAgent(o.agentPath)
	if err != nil {
		return err
	}

	// A bare argument is an image file or a card, whichever it turns out to be.
	if o.given != "" && o.image == "" && o.card == "" {
		if info, err := os.Stat(o.given); err == nil && info.IsDir() {
			o.card = o.given
		} else {
			o.image = o.given
		}
	}
	if o.asked && o.image == "" && o.card == "" {
		if o.image, o.card, o.os, err = askSource(); err != nil {
			return err
		}
	}
	build, err := chooseBuild(o.os, o.image)
	if err != nil {
		return err
	}
	flash := o.card == "" && o.out == "" && !o.noFlash

	if o.team == 0 {
		answer := ask("Team number: ")
		if o.team, err = strconv.Atoi(answer); err != nil {
			return errors.New("a team number is digits only")
		}
	}
	if o.team < 1 || o.team > 25599 {
		return errors.New("a team number is between 1 and 25599")
	}
	a := answers{team: o.team, hat: !o.noHat, oscillator: o.oscillator, voltage: o.voltage}
	if a.hat && a.oscillator == 0 {
		a.oscillator = 16000000
		if o.asked {
			fmt.Println("The CAN HAT has a small metal can beside each chip, stamped 16.000, 12.000 or 8.000.")
			switch answer := strings.ToLower(ask("Which one (16, 12 or 8; Enter for 16; n for no HAT)? ")); answer {
			case "", "16", "16.000":
			case "12", "12.000":
				a.oscillator = 12000000
			case "8", "8.000":
				a.oscillator = 8000000
			case "n", "no":
				a.hat = false
			default:
				return errors.New("that is not 16, 12, 8 or n")
			}
		}
	}
	switch a.oscillator {
	case 0, 8000000, 12000000, 16000000, 20000000, 40000000:
	default:
		return errors.New("-hat-oscillator is the crystal in hertz, such as 16000000")
	}

	// Every question comes before the long work, so that nobody has to wait by the computer.
	var card sdCard
	if flash {
		if card, err = chooseDisk(o.disk, o.asked); err != nil {
			return err
		}
	}

	var remarks []string
	if o.card == "" && o.image == "" {
		if o.image, err = fetch(build.image, build.String()); err != nil {
			return err
		}
	}
	var canivore []byte
	if !o.noCanivore {
		canivore, a.canivoreKernel, err = loadCanivore(o.canivore, build)
		if err != nil {
			remarks = append(remarks, fmt.Sprint("The CANivore driver is not on the card (", err, "). The rest "+
				"works without it; see the kit's README to install it later."))
			canivore, a.canivoreKernel = nil, ""
		}
	}

	kit, err := mocksystemcore.Archive(agent)
	if err != nil {
		return err
	}
	var v volume
	var target string
	if o.card != "" {
		// "E:" alone means the drive's current folder on Windows, not its root.
		if runtime.GOOS == "windows" && len(o.card) == 2 && o.card[1] == ':' {
			o.card += `\`
		}
		v, target = folderVolume{root: o.card}, o.card
	} else {
		target = o.out
		if target == "" {
			target = defaultOutput(o.image, o.team)
			if flash {
				// Only on the way to the card: kept beside the downloads, and gone once the card is written.
				folder, err := cacheFolder()
				if err != nil {
					return err
				}
				target = filepath.Join(folder, filepath.Base(target))
			}
		}
		if same, _ := sameFile(o.image, target); same {
			return errors.New("the prepared image must be another file than the image")
		}
		fmt.Printf("Unpacking %s to %s ...\n", o.image, target)
		if err := copyImage(o.image, target); err != nil {
			return err
		}
		opened, err := openImage(target)
		if err != nil {
			os.Remove(target)
			return err
		}
		v = opened
	}
	more, err := prepare(v, a, kit, mocksystemcore.FirstBoot(), canivore)
	remarks = append(remarks, more...)
	if closeErr := v.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		if o.card == "" {
			os.Remove(target)
		}
		return err
	}

	if flash {
		info, err := os.Stat(target)
		if err != nil {
			return err
		}
		if info.Size() > card.size {
			os.Remove(target)
			return fmt.Errorf("the image (%.1f GB) does not fit on %s", float64(info.Size())/1e9, card)
		}
		err = flashDisk(card, target)
		os.Remove(target)
		if err != nil {
			return err
		}
	}

	for _, remark := range remarks {
		fmt.Println("Note:", remark)
	}
	fmt.Println()
	fmt.Printf("Ready: team %d, robot address 10.%d.%d.2", o.team, o.team/100, o.team%100)
	if a.hat {
		fmt.Printf(", CAN HAT with a %d MHz crystal", a.oscillator/1000000)
	} else {
		fmt.Print(", no CAN HAT")
	}
	if canivore != nil {
		fmt.Print(", CANivore driver")
	}
	fmt.Println(".")
	fmt.Println()
	switch {
	case flash:
		fmt.Println("1. Take the card out (Windows may offer to format some of its parts: press Cancel), put it")
		fmt.Println("   in the Pi and power it.")
	case o.card == "":
		fmt.Println("1. Write", target, "to the SD card with Raspberry Pi Imager (Choose OS > Use custom) or")
		fmt.Println("   balenaEtcher. If Imager offers to apply OS customisation settings, answer No.")
		fmt.Println("2. Put the card in the Pi and power it.")
	default:
		fmt.Println("1. Eject the card safely, put it in the Pi and power it.")
	}
	fmt.Println("   The Pi sets itself up and restarts once by itself. Give it two minutes.")
	fmt.Println("   Afterwards the card's boot drive holds", cardLog, "(what the setup did) and", cardCheck)
	fmt.Println("   (the check of the CAN buses, the address and the voltage).")
	return nil
}

// loadCanivore reads CTRE's CANivore driver package, from the file given or from CTRE, and returns its files and
// the kernel it is built for.
func loadCanivore(given string, build osBuild) ([]byte, string, error) {
	path := given
	if path == "" {
		var err error
		if path, err = fetch(build.canivore, "the CANivore driver for "+build.String()); err != nil {
			return nil, "", err
		}
	}
	ipk, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	return canivoreDriver(ipk)
}

// chooseDisk finds the SD card to write: the one given, or the one the person picks.
func chooseDisk(given string, asked bool) (sdCard, error) {
	if given != "" && runtime.GOOS != "windows" {
		return sdCard{id: given, model: given, size: 1 << 62}, nil
	}
	for {
		disks, err := listDisks()
		if err != nil {
			return sdCard{}, err
		}
		if given != "" {
			for _, d := range disks {
				if d.id == given {
					return d, nil
				}
			}
			return sdCard{}, fmt.Errorf("disk %s is not an SD card or USB drive this program will write", given)
		}
		switch {
		case len(disks) == 0 && !asked:
			return sdCard{}, errors.New("no SD card is in this computer")
		case len(disks) == 0:
			if answer := ask("No SD card found. Put it in, then press Enter (or q to stop) "); answer == "q" {
				return sdCard{}, errors.New("no SD card was given")
			}
			continue
		case !asked:
			return sdCard{}, errors.New("give the card to write with -disk (one of: " + diskList(disks) + ")")
		}
		fmt.Println()
		fmt.Println("SD cards and USB drives in this computer:")
		for i, d := range disks {
			fmt.Printf("  %d. %s\n", i+1, d)
		}
		choice := 0
		if len(disks) == 1 {
			choice = 1
		} else if choice, err = strconv.Atoi(ask("Which one is the Pi's card (its number)? ")); err != nil ||
			choice < 1 || choice > len(disks) {
			return sdCard{}, errors.New("that is not one of the numbers")
		}
		d := disks[choice-1]
		if d.size < 4e9 {
			return sdCard{}, fmt.Errorf("%s is too small: the card needs 4 GB or more (16 GB is good)", d)
		}
		answer := strings.ToLower(ask(fmt.Sprintf("Everything on %s is erased. Write it (y or n)? ", d)))
		if answer != "y" && answer != "yes" {
			return sdCard{}, errors.New("nothing was written")
		}
		return d, nil
	}
}

func diskList(disks []sdCard) string {
	var names []string
	for _, d := range disks {
		names = append(names, d.id+" = "+d.String())
	}
	return strings.Join(names, "; ")
}

func ask(question string) string {
	fmt.Print(question)
	answer, _ := input.ReadString('\n')
	// A path dropped on the window comes with quotes around it.
	return strings.Trim(strings.TrimSpace(answer), `"'`)
}

// askSource asks what to start from: nothing (download the image), an image file, or a card already written.
func askSource() (image string, card string, version string, err error) {
	for _, found := range findCards() {
		fmt.Printf("A Raspberry Pi card is at %s.\n", found)
	}
	fmt.Println("What should it do?")
	fmt.Printf("  1. Everything: download %s, write it to the SD card and set it up\n", osBuilds[0])
	fmt.Printf("  2. The same with the older %s\n", osBuilds[1])
	fmt.Println("  3. The same with a SystemCore image file I have")
	fmt.Println("  4. Only set up a card that the image is already written to")
	fmt.Println("The robot code has to be built with the WPILib version that goes with the OS.")
	switch ask("1, 2, 3 or 4 (Enter for 1)? ") {
	case "", "1":
		return "", "", osBuilds[0].version, nil
	case "2":
		return "", "", osBuilds[1].version, nil
	case "3":
		fmt.Println("Give the image file: type its path, or drag the file onto this window, then Enter.")
		answer := ask("> ")
		if _, err := os.Stat(answer); err != nil {
			return "", "", "", err
		}
		return answer, "", "", nil
	case "4":
		for _, found := range findCards() {
			answer := strings.ToLower(ask(fmt.Sprintf("Set up the card at %s (y or n)? ", found)))
			if answer == "" || answer == "y" || answer == "yes" {
				card = found
				break
			}
		}
		if card == "" {
			if card = ask("The card's boot drive, such as E: "); card == "" {
				return "", "", "", errors.New("nothing was given")
			}
		}
		if strings.ToLower(ask(fmt.Sprintf("Is %s on it (y or n)? ", osBuilds[0]))) == "n" {
			version = osBuilds[1].version
		}
		return "", card, version, nil
	}
	return "", "", "", errors.New("that is not 1, 2, 3 or 4")
}

// findCards lists the mounted volumes that look like a Raspberry Pi's boot partition.
func findCards() []string {
	var places []string
	switch runtime.GOOS {
	case "windows":
		for letter := 'D'; letter <= 'Z'; letter++ {
			places = append(places, string(letter)+`:\`)
		}
	case "darwin":
		places, _ = filepath.Glob("/Volumes/*")
	default:
		for _, pattern := range []string{"/media/*/*", "/run/media/*/*", "/media/*", "/mnt/*"} {
			found, _ := filepath.Glob(pattern)
			places = append(places, found...)
		}
	}
	var cards []string
	for _, place := range places {
		if isBootPartition(place) {
			cards = append(cards, place)
		}
	}
	return cards
}

func isBootPartition(folder string) bool {
	for _, name := range []string{cmdlineFile, bootConfig} {
		if info, err := os.Stat(filepath.Join(folder, name)); err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

// defaultOutput names the prepared image after the original: systemcore.img.xz becomes systemcore.team5987.img.
func defaultOutput(image string, team int) string {
	name := filepath.Base(image)
	for _, suffix := range []string{".xz", ".gz", ".zip", ".img", ".wic"} {
		if strings.HasSuffix(strings.ToLower(name), suffix) {
			name = name[:len(name)-len(suffix)]
		}
	}
	return filepath.Join(filepath.Dir(image), fmt.Sprintf("%s.team%d.img", name, team))
}

func sameFile(a string, b string) (bool, error) {
	first, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	second, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(first, second), nil
}

// findAgent returns the voltage program for the Pi: the one given, the one built in, or one beside this program.
func findAgent(given string) ([]byte, error) {
	var agent []byte
	var err error
	if given != "" {
		if agent, err = os.ReadFile(given); err != nil {
			return nil, err
		}
	} else if agent, err = embedded.ReadFile("agent/" + agentName); err != nil {
		self, _ := os.Executable()
		for _, place := range []string{filepath.Join("bin", agentName), agentName} {
			if agent, err = os.ReadFile(filepath.Join(filepath.Dir(self), place)); err == nil {
				break
			}
		}
		if err != nil {
			return nil, errors.New("this copy of galaxia-sc-setup does not carry the voltage program for the Pi. " +
				"Use the one from a Galaxia FMS release, or build galaxia-sc-agent for linux/arm64 and give it " +
				"with -agent")
		}
	}
	// An ELF file for 64-bit ARM, which is what the Pi runs.
	if len(agent) < 20 || string(agent[:4]) != "\x7fELF" || le.Uint16(agent[18:]) != 183 {
		return nil, errors.New("the voltage program is not built for the Raspberry Pi (linux/arm64)")
	}
	return agent, nil
}
