//go:build !windows

package load

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ObsRuns says whether OBS runs on this computer.
func ObsRuns() (bool, error) {
	var none *exec.ExitError
	err := exec.Command("pgrep", "-x", "obs").Run()
	if errors.As(err, &none) {
		return false, nil
	}
	return err == nil, err
}

// processor is how long this computer's processors had something to do, and how long there was in all, since it started.
func processor() (busy, all time.Duration, err error) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	first, _, _ := strings.Cut(string(data), "\n")
	numbers := strings.Fields(first)
	if len(numbers) < 9 {
		return 0, 0, errors.New("the system does not say how busy it is")
	}
	for i, number := range numbers[1:9] { // What comes after is counted in these already.
		ticks, _ := strconv.ParseInt(number, 10, 64)
		span := time.Duration(ticks) * time.Second / 100
		all += span
		if i != 3 && i != 4 { // Waiting for work, or for the disk.
			busy += span
		}
	}
	return busy, all, nil
}

// Background makes a program, before it starts, stay out of the way of everything else on this computer.
func Background(command *exec.Cmd) {
	if nice, err := exec.LookPath("nice"); err == nil && command.Err == nil {
		command.Args = append([]string{"nice", "-n", "19", command.Path}, command.Args[1:]...)
		command.Path = nice
	}
}
