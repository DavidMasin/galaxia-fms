// galaxia-sc-setup makes an SD card that turns a Raspberry Pi 5 into a mock SystemCore by itself: give it the
// FIRST SystemCore image, or a card that image was just written to, and the team number. It puts the kit from
// mock-systemcore/ on the card's boot partition and makes the Pi install it at its first start, so nobody has to
// log in to the Pi. See mock-systemcore/README.md.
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

func main() {
	team := flag.Int("team", 0, "the team number")
	image := flag.String("image", "", "the SystemCore image file (.img, or packed as .xz, .gz or .zip)")
	out := flag.String("out", "", "where to write the prepared image (default: beside the image, with the team in "+
		"its name)")
	card := flag.String("card", "", "the boot drive of a card the image was written to, such as E:")
	oscillator := flag.Int("hat-oscillator", 0, "the crystal on the CAN HAT in hertz (default 16000000)")
	noHat := flag.Bool("no-hat", false, "there is no CAN HAT")
	voltage := flag.String("voltage", "auto", "where the battery voltage comes from: auto, can, nt, fixed or off")
	agentPath := flag.String("agent", "", "the voltage program built for the Pi, when this program does not carry it")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "galaxia-sc-setup [options] [image file or card drive]")
		fmt.Fprintln(os.Stderr, "With nothing given it asks. Options:")
		flag.PrintDefaults()
	}
	flag.Parse()
	// Started by a double click or by dropping a file on it, there is nobody to read the result unless it waits.
	asked := flag.NFlag() == 0
	err := run(*team, *image, *out, *card, *oscillator, *noHat, *voltage, *agentPath, flag.Arg(0), asked)
	if err != nil {
		fmt.Println()
		fmt.Println("It did not work:", err)
	}
	if asked {
		fmt.Print("\nPress Enter to close.")
		input.ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}

func run(team int, image, out, card string, oscillator int, noHat bool, voltage, agentPath, given string,
	asked bool) error {
	fmt.Println("Galaxia mock SystemCore setup")
	fmt.Println()
	switch voltage {
	case "auto", "can", "nt", "fixed", "off":
	default:
		return errors.New("-voltage is auto, can, nt, fixed or off")
	}
	agent, err := findAgent(agentPath)
	if err != nil {
		return err
	}

	// A bare argument is an image file or a card, whichever it turns out to be.
	if given != "" && image == "" && card == "" {
		if info, err := os.Stat(given); err == nil && info.IsDir() {
			card = given
		} else {
			image = given
		}
	}
	if image == "" && card == "" {
		if image, card, err = askSource(); err != nil {
			return err
		}
	}

	if team == 0 {
		answer := ask("Team number: ")
		if team, err = strconv.Atoi(answer); err != nil {
			return errors.New("a team number is digits only")
		}
	}
	if team < 1 || team > 25599 {
		return errors.New("a team number is between 1 and 25599")
	}
	a := answers{team: team, hat: !noHat, oscillator: oscillator, voltage: voltage}
	if a.hat && a.oscillator == 0 {
		a.oscillator = 16000000
		if asked {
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

	kit, err := mocksystemcore.Archive(agent)
	if err != nil {
		return err
	}
	var v volume
	var target string
	if card != "" {
		// "E:" alone means the drive's current folder on Windows, not its root.
		if runtime.GOOS == "windows" && len(card) == 2 && card[1] == ':' {
			card += `\`
		}
		v, target = folderVolume{root: card}, card
	} else {
		if out == "" {
			out = defaultOutput(image, team)
		}
		if same, _ := sameFile(image, out); same {
			return errors.New("the prepared image must be another file than the image")
		}
		fmt.Printf("Copying %s to %s ...\n", image, out)
		if err := copyImage(image, out); err != nil {
			return err
		}
		opened, err := openImage(out)
		if err != nil {
			os.Remove(out)
			return err
		}
		v, target = opened, out
	}
	remarks, err := prepare(v, a, kit, mocksystemcore.FirstBoot())
	if closeErr := v.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		if card == "" {
			os.Remove(out)
		}
		return err
	}

	for _, remark := range remarks {
		fmt.Println("Note:", remark)
	}
	fmt.Println()
	fmt.Printf("Ready: team %d, robot address 10.%d.%d.2", team, team/100, team%100)
	if a.hat {
		fmt.Printf(", CAN HAT with a %d MHz crystal.\n", a.oscillator/1000000)
	} else {
		fmt.Println(", no CAN HAT.")
	}
	fmt.Println()
	if card == "" {
		fmt.Println("1. Write", target, "to the SD card with Raspberry Pi Imager (Choose OS > Use custom) or")
		fmt.Println("   balenaEtcher. If Imager offers to apply OS customisation settings, answer No.")
		fmt.Println("2. Put the card in the Pi and power it.")
	} else {
		fmt.Println("1. Eject the card safely, put it in the Pi and power it.")
	}
	fmt.Println("   The Pi sets itself up and restarts once by itself. Give it two minutes.")
	fmt.Println("   Afterwards the card's boot drive holds", cardLog, "(what the setup did) and", cardCheck)
	fmt.Println("   (the check of the CAN buses, the address and the voltage).")
	return nil
}

func ask(question string) string {
	fmt.Print(question)
	answer, _ := input.ReadString('\n')
	// A path dropped on the window comes with quotes around it.
	return strings.Trim(strings.TrimSpace(answer), `"'`)
}

// askSource finds a card that is plugged in, or asks for the image.
func askSource() (image string, card string, err error) {
	cards := findCards()
	for _, found := range cards {
		answer := strings.ToLower(ask(fmt.Sprintf("A Raspberry Pi card is at %s. Set that one up (y or n)? ", found)))
		if answer == "" || answer == "y" || answer == "yes" {
			return "", found, nil
		}
	}
	fmt.Println("Give the SystemCore image file: type its path, or drag the file onto this window, then Enter.")
	fmt.Println("(Or the drive of a card that the image was written to, such as E:)")
	answer := ask("> ")
	if answer == "" {
		return "", "", errors.New("nothing was given")
	}
	if len(answer) == 2 && answer[1] == ':' {
		return "", answer, nil
	}
	if info, statErr := os.Stat(answer); statErr != nil {
		return "", "", statErr
	} else if info.IsDir() {
		return "", answer, nil
	}
	return answer, "", nil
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
