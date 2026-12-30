// Rehearsal plays an evening of matches on the real FMS program with nothing real around it: ready-made devices
// without hardware, a stage that moves, automations, driver stations with pretended robots, and people with the app.
// It says what works and what does not:
//
//	go run ./tools/rehearsal            (from the repository; takes about two minutes)
//	go run ./tools/rehearsal -race      (with Go's race detector in the FMS; needs a C compiler)
//	sudo go run ./tools/rehearsal -network   (another evening, on a network of pretended computers; see evening.go)
//	sudo go run ./tools/rehearsal -team      (the team's own evening there: programming and practice; see team_evening.go)
//	sudo go run ./tools/rehearsal -logs      (an evening of enables, filmed and sent to DogLog; see logs_evening.go)
//
// It uses the driver stations' fixed ports, so it does not run beside another FMS, and it is not for the field's
// computer: it answers on every network that computer is on.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func main() {
	repository := flag.String("repository", ".", "Folder of the galaxia-fms repository")
	race := flag.Bool("race", false, "Build the FMS with Go's race detector")
	onNetwork := flag.Bool("network", false, "Play the evening on a network of pretended computers (Linux, as root)")
	ownEvening := flag.Bool("team", false, "Play the team's own evening on such a network: programming and practice")
	ofLogs := flag.Bool("logs", false, "Play an evening of enables on such a network: films, logs and DogLog")
	enables := flag.Int("enables", 8, "With -logs, how many times about the robot is enabled")
	programs := flag.String("programs", "", "With -network, -team or -logs, the folder of programs that are built already")
	flag.Parse()
	begin := time.Now()
	play := run
	if *onNetwork || *ownEvening || *ofLogs {
		packages, evening := eveningPrograms, playEvening
		if *ownEvening {
			packages, evening = teamEveningPrograms, playTeamEvening
		} else if *ofLogs {
			packages, evening = logsEveningPrograms, playLogsEvening(*enables)
		}
		play = func(repository string, race bool, out io.Writer) ([]finding, error) {
			return runOnNetwork(repository, *programs, packages, evening, race, out)
		}
	}
	findings, err := play(*repository, *race, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	broken := failed(findings)
	fmt.Printf("\n%d of %d things are as they should be, after %.0f s.\n",
		len(findings)-len(broken), len(findings), time.Since(begin).Seconds())
	for _, one := range broken {
		fmt.Printf("- %s: %s: %v\n", one.Part, one.What, one.Err)
	}
	if len(broken) > 0 {
		os.Exit(1)
	}
}

// run builds the FMS and plays the rehearsal on it.
func run(repository string, race bool, out io.Writer) ([]finding, error) {
	repository, err := filepath.Abs(repository)
	if err != nil {
		return nil, err
	}
	folder, err := os.MkdirTemp("", "galaxia-rehearsal-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	binary, err := buildFms(repository, folder, race)
	if err != nil {
		return nil, err
	}
	return rehearse(repository, binary, out)
}

// runOnNetwork plays the evening on a network, with the programs in a folder, or with ones it builds if there is none.
func runOnNetwork(
	repository, programs string, packages []string, play func(repository, programs string, out io.Writer) ([]finding, error),
	race bool, out io.Writer,
) ([]finding, error) {
	repository, err := filepath.Abs(repository)
	if err != nil {
		return nil, err
	}
	if programs != "" {
		if programs, err = filepath.Abs(programs); err != nil {
			return nil, err
		}
		return play(repository, programs, out)
	}
	if programs, err = os.MkdirTemp("", "galaxia-evening-build-"); err != nil {
		return nil, err
	}
	defer os.RemoveAll(programs)
	if err = buildPrograms(repository, programs, packages, race); err != nil {
		return nil, err
	}
	return play(repository, programs, out)
}

func failed(findings []finding) []finding {
	var broken []finding
	for _, one := range findings {
		if one.Err != nil {
			broken = append(broken, one)
		}
	}
	return broken
}
