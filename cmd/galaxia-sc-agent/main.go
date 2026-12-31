// galaxia-sc-agent runs on a mock SystemCore (a Raspberry Pi with the SystemCore image, see mock-systemcore/).
// A real SystemCore measures its own battery; the Pi cannot, so this program finds the voltage somewhere else and
// publishes it where the SystemCore software looks for it. It drives a Robot Signal Light on one of the Pi's pins,
// which stands in for the SystemCore's RSL port. It also prints what a NetworkTables server holds, for
// the kit's checks.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch os.Args[1] {
	case "voltage":
		flags := flag.NewFlagSet("voltage", flag.ExitOnError)
		options := voltageOptions{}
		flags.StringVar(&options.systemServer, "system", "127.0.0.1:6810", "the SystemCore system server")
		flags.StringVar(&options.robotServer, "robot", "127.0.0.1:5810", "the robot program's NetworkTables server")
		flags.StringVar(&options.source, "source", "auto", "auto, can, nt, fixed or off")
		topics := flags.String("topics", "/Galaxia/BatteryVoltage",
			"robot program topics to read, in order of preference, separated by commas or spaces")
		flags.Float64Var(&options.fixed, "fixed", 0, "the voltage to report when the source is fixed")
		flags.Float64Var(&options.rateHz, "rate", 20, "how many times a second to publish")
		probe := flags.Duration("probe", 0, "listen for this long, say what was found and stop, publishing nothing")
		flags.Parse(os.Args[2:])
		options.topics = strings.FieldsFunc(*topics, func(r rune) bool { return r == ',' || r == ' ' })
		if options.rateHz <= 0 {
			options.rateHz = 20
		}
		if err := checkSource(options.source); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if *probe > 0 {
			os.Exit(probeVoltage(ctx, options, *probe))
		}
		runVoltage(ctx, options)
	case "rsl":
		flags := flag.NewFlagSet("rsl", flag.ExitOnError)
		options := rslOptions{}
		pin := flags.String("gpio", "16", "the GPIO number of the pin the light is on, or off for no light")
		flags.BoolVar(&options.activeLow, "invert", false, "the light is on while the pin is low")
		flags.StringVar(&options.enabledFile, "enabled-file", enabledFile, "where the robot's enabled state is read")
		test := flags.Bool("test", false, "show the light's patterns once, whatever the robot does, and stop")
		flags.Parse(os.Args[2:])
		if *pin == "off" {
			log.Print("RSL_GPIO is off: nothing to do.")
			if !*test {
				<-ctx.Done()
			}
			return
		}
		var err error
		// The header's pins are GPIO 2 to 27; 0 and 1 are kept for a HAT's identification.
		if options.pin, err = strconv.Atoi(*pin); err != nil || options.pin < 2 || options.pin > 27 {
			fmt.Fprintf(os.Stderr, "RSL_GPIO is %q: use a GPIO number from 2 to 27, or off\n", *pin)
			os.Exit(2)
		}
		if *test {
			os.Exit(testRsl(ctx, options))
		}
		runRsl(ctx, options)
	case "nt-dump":
		flags := flag.NewFlagSet("nt-dump", flag.ExitOnError)
		server := flags.String("server", "127.0.0.1:6810", "the NetworkTables server")
		prefix := flags.String("prefix", "/sys/", "print the topics that start with this")
		wait := flags.Duration("wait", 1500*time.Millisecond, "how long to collect values")
		flags.Parse(os.Args[2:])
		if err := dump(ctx, os.Stdout, *server, *prefix, *wait); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr,
		"usage: galaxia-sc-agent voltage [flags] | rsl [flags] | nt-dump [flags]   (-h after each lists its flags)")
	os.Exit(2)
}
