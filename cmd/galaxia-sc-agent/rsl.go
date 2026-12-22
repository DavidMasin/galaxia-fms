package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

// The SystemCore image's robot_heartbeat module holds the state that enables the motor controllers, and gives it
// here as "1" or "0". A real SystemCore's own I/O program reads the same file.
const enabledFile = "/dev/mrccan/enabledro"

const (
	// The Robot Signal Light is solid while the robot is on and disabled, and blinks while it is enabled.
	rslHalfBlink = 250 * time.Millisecond
	// How often the enabled state is looked at, and so how late the light can be.
	rslPoll = 20 * time.Millisecond
)

type rslOptions struct {
	pin         int
	activeLow   bool
	enabledFile string
}

// lamp is the pin the light is on. Close lets go of it, which switches the light off.
type lamp interface {
	Set(on bool) error
	Close() error
}

type robotState int

const (
	// The heartbeat module is not there: this is no working robot controller, and the light stays off.
	robotUnknown robotState = iota
	robotDisabled
	robotEnabled
)

func (s robotState) String() string {
	return [...]string{"unknown", "disabled", "enabled"}[s]
}

func readRobotState(path string) (robotState, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return robotUnknown, err
	}
	switch text := strings.TrimSpace(string(content)); text {
	case "0":
		return robotDisabled, nil
	case "1":
		return robotEnabled, nil
	default:
		return robotUnknown, fmt.Errorf("%s holds %q, not 0 or 1", path, text)
	}
}

// rslOn says whether the light is lit, inState being how long the robot has been in that state. A robot that is
// just enabled starts with the light going dark, so that the change shows at once.
func rslOn(state robotState, inState time.Duration) bool {
	switch state {
	case robotDisabled:
		return true
	case robotEnabled:
		return inState/rslHalfBlink%2 == 1
	default:
		return false
	}
}

// runRsl keeps the light showing the robot's state until ctx ends.
func runRsl(ctx context.Context, options rslOptions) {
	waiting := false
	for ctx.Err() == nil {
		light, err := openLamp(options.pin, options.activeLow)
		if err == nil {
			log.Printf("The robot signal light is on GPIO %d.", options.pin)
			waiting = false
			err = showRsl(ctx, options, light)
			light.Close()
		}
		if ctx.Err() != nil {
			return
		}
		if !waiting {
			log.Printf("Robot signal light: %v. Trying again every 5 s.", err)
			waiting = true
		}
		sleep(ctx, 5*time.Second)
	}
}

// showRsl drives light until ctx ends or the pin fails.
func showRsl(ctx context.Context, options rslOptions, light lamp) error {
	ticker := time.NewTicker(rslPoll)
	defer ticker.Stop()
	var state robotState
	var since time.Time
	lit := false
	for first := true; ; first = false {
		now, err := readRobotState(options.enabledFile)
		if first || now != state {
			state, since = now, time.Now()
			if err != nil {
				log.Printf("The robot's state is unknown, the light is off: %v.", err)
			} else {
				log.Printf("The robot is %s.", state)
			}
		}
		if on := rslOn(state, time.Since(since)); first || on != lit {
			if err := light.Set(on); err != nil {
				return err
			}
			lit = on
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return light.Set(false)
		}
	}
}

// testRsl shows both patterns whatever the robot does, for checking the wiring. It returns the process's exit code.
func testRsl(ctx context.Context, options rslOptions) int {
	light, err := openLamp(options.pin, options.activeLow)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer light.Close()
	for _, part := range []struct {
		state robotState
		text  string
	}{
		{robotDisabled, "solid for 4 s (what a disabled robot shows)"},
		{robotEnabled, "blinking for 4 s (what an enabled robot shows)"},
		{robotUnknown, "off"},
	} {
		fmt.Printf("GPIO %d: %s\n", options.pin, part.text)
		start := time.Now()
		for time.Since(start) < 4*time.Second && ctx.Err() == nil {
			if err := light.Set(rslOn(part.state, time.Since(start))); err != nil {
				fmt.Println(err)
				return 1
			}
			if part.state == robotUnknown {
				break
			}
			sleep(ctx, rslPoll)
		}
	}
	return 0
}
