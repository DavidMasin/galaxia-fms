// pretend-robot is a robot program that is not there: a NetworkTables server with the values of a small swerve robot, for
// trying the robot page without one. It enables itself for a while, again and again: autonomous, then driving. With each
// round its arm is tuned a little better, so that there is something to compare.
//
//	go run ./tools/pretend-robot
//
// Then, on the robot page, Settings: the address localhost:5810.
//
// It speaks as a program of 2027 with DogLog does. More to try:
//
//	-logs DIR        also writes the file that such a program writes on the robot, WPILIB_<time>.wpilog
//	-fms             an FMS is attached, as in FMS mode
//	-match DEMO_P3   and says which match it is, which the file is then called after
//	-year 2026       speaks as programs up to 2026 did, whose DogLog falls silent with an FMS
//	-flash 5s        how often Moment/Light is true for a moment while it is enabled, beside each time it is enabled
package main

import (
	"encoding/binary"
	"flag"
	"log"
	"math"
	"net/http"
	"regexp"
	"time"
)

const (
	pass       = 20 * time.Millisecond
	flashLasts = 330 * time.Millisecond // As examples/robot-doglog does it.
)

// onFlash hears of every change of the light that is there to line up a film and a log: when it was, by this computer's
// clock and by the robot's.
var onFlash = func(at time.Time, robotUs int64, on bool) {}

var matchName = regexp.MustCompile(`^([A-Za-z0-9]*)_([PQE])([0-9]{1,4})$`)

func pose(x, y, angle float64) []byte {
	data := []byte{}
	for _, value := range []float64{x, y, angle} {
		data = binary.LittleEndian.AppendUint64(data, math.Float64bits(value))
	}
	return data
}

// options are the flags.
type options struct {
	auto, teleop, rest, flash, up time.Duration
	year                          int
	fms                           bool
	match, logs                   string
}

func main() {
	var options options
	listen := flag.String("listen", ":5810", "address to serve on")
	flag.DurationVar(&options.auto, "auto", 6*time.Second, "length of autonomous")
	flag.DurationVar(&options.teleop, "teleop", 14*time.Second, "length of driving")
	flag.DurationVar(&options.rest, "rest", 8*time.Second, "how long it stays disabled")
	flag.DurationVar(&options.flash, "flash", 5*time.Second, "how often the light flashes while enabled; 0 for only once")
	flag.DurationVar(&options.up, "up", 3*time.Minute, "how long the robot was on before its program started (2027)")
	flag.IntVar(&options.year, "year", 2027, "speak as a program of this year does, 2026 or 2027")
	flag.BoolVar(&options.fms, "fms", false, "an FMS is attached")
	flag.StringVar(&options.match, "match", "", "the match an FMS says, such as DEMO_P3 (event, P, Q or E, number)")
	flag.StringVar(&options.logs, "logs", "", "folder for the file that the program writes on the robot; none is written without")
	flag.Parse()
	if options.match != "" && !matchName.MatchString(options.match) {
		log.Fatalf("-match %s is not a match. Write it as DEMO_P3.", options.match)
	}
	if options.year != 2026 && options.year != 2027 {
		log.Fatal("-year is 2026 or 2027.")
	}
	robot, err := newProgram(options)
	if err != nil {
		log.Fatalf("The robot's own file could not be begun: %v", err)
	}
	go func() { log.Fatal(http.ListenAndServe(*listen, robot.server)) }()
	log.Printf("A pretend robot serves NetworkTables on %s. Stop it with Ctrl+C.", *listen)
	for round := 0; ; round++ {
		if err := robot.play(round); err != nil {
			log.Fatalf("The robot's own file could not be written: %v", err)
		}
	}
}
