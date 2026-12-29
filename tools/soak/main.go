// Soak plays a week of programming evenings on the real FMS program, faster than they happen, and makes the week a hard
// one: the robot comes and goes, its program starts anew, says odd things, the FMS is ended in the middle of a recording
// as by a power cut, files of the last moment are lost with it, and the disk is nearly full. After every start it looks
// at what people would look at, and at the end it says what did not hold:
//
//	go run ./tools/soak                 (from the repository; takes about five minutes)
//	go run ./tools/soak -race           (with Go's race detector in the FMS; needs a C compiler)
//	sudo go run ./tools/soak -small-disk    (the data on a disk of its own that fills up; Linux, as root)
//
// It uses the driver stations' fixed ports, so it does not run beside another FMS, and it is not for the field's
// computer.
package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type finding struct {
	Evening int
	What    string
	Err     error
}

type soak struct {
	repository string
	binary     string
	data       string
	logs       string
	random     *rand.Rand
	evening    int
	findings   []finding
	checked    int
	fms        *fms
	robot      *robot
	quick      time.Duration // The length of one step: an evening is some hundred of them.

	// What the week remembers of its recordings.
	starred, deleted, interrupted, emptied, checkedOnce []string
	sayer                                               *rand.Rand
}

// robotRandom is the chances of the robot's program, which runs beside the people's.
func (s *soak) robotRandom() *rand.Rand { return s.sayer }

func (s *soak) check(what string, err error) bool {
	s.checked++
	if err != nil {
		s.findings = append(s.findings, finding{s.evening, what, err})
		fmt.Printf("  NOT %s: %v\n", what, err)
	}
	return err == nil
}

func main() {
	repository := flag.String("repository", ".", "Folder of the galaxia-fms repository")
	race := flag.Bool("race", false, "Build the FMS with Go's race detector")
	evenings := flag.Int("evenings", 7, "How many evenings to play")
	seed := flag.Uint64("seed", 1, "What the chances start from; the same seed plays the same week")
	smallDisk := flag.Bool("small-disk", false, "Keep the data on a small disk of its own that fills up (Linux, as root)")
	keep := flag.Bool("keep", false, "Keep the data and the FMS's logs afterwards")
	step := flag.Duration("step", 250*time.Millisecond, "The length of one step of an evening")
	flag.Parse()

	begin := time.Now()
	folder, err := os.MkdirTemp("", "galaxia-soak-")
	if err == nil {
		err = run(*repository, folder, *race, *evenings, *seed, *smallDisk, *step)
	}
	if !*keep {
		_ = os.RemoveAll(folder)
	} else {
		fmt.Println("Kept:", folder)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("After %.0f s.\n", time.Since(begin).Seconds())
}

func run(repository, folder string, race bool, evenings int, seed uint64, smallDisk bool, step time.Duration) error {
	repository, err := filepath.Abs(repository)
	if err != nil {
		return err
	}
	s := &soak{
		repository: repository, binary: filepath.Join(folder, "galaxia-fms-soak.exe"), data: filepath.Join(folder, "data"),
		logs: filepath.Join(folder, "logs"), random: rand.New(rand.NewPCG(seed, 5987)), quick: step,
		sayer: rand.New(rand.NewPCG(seed, 254)),
	}
	for _, one := range []string{s.data, s.logs} {
		if err = os.MkdirAll(one, 0o755); err != nil {
			return err
		}
	}
	if smallDisk {
		unmount, err := mountSmallDisk(s.data)
		if err != nil {
			return fmt.Errorf("no small disk: %w", err)
		}
		defer unmount()
	}
	arguments := []string{"build", "-o", s.binary}
	if race {
		arguments = append(arguments, "-race")
	}
	build := exec.Command("go", append(arguments, ".")...)
	build.Dir = repository
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("the FMS does not build: %v\n%s", err, output)
	}
	if s.robot, err = newRobot(); err != nil {
		return err
	}
	defer s.robot.close()

	for s.evening = 1; s.evening <= evenings; s.evening++ {
		fmt.Printf("Evening %d\n", s.evening)
		if err = s.playEvening(smallDisk); err != nil {
			return fmt.Errorf("evening %d: %w", s.evening, err)
		}
	}
	// A last start, as on the morning after: everything that was kept is still there to look at.
	s.evening = evenings + 1
	fmt.Println("The morning after")
	if err = s.start(); err != nil {
		return err
	}
	s.lookAround()
	s.end(endKindly)

	fmt.Printf("\n%d of %d things are as they should be.\n", s.checked-len(s.findings), s.checked)
	for _, one := range s.findings {
		fmt.Printf("- evening %d: %s: %v\n", one.Evening, one.What, one.Err)
	}
	if len(s.findings) > 0 {
		return fmt.Errorf("%d things did not hold", len(s.findings))
	}
	return nil
}
