package main

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"log"
	"math"
	"sync"
	"time"
)

// A real SystemCore publishes its battery voltage as this topic on its system server, and both the robot program
// (RobotController.getBatteryVoltage) and the Driver Station link read it there (ROBOT_BATTERY_VOLTAGE_PATH in
// WPILib 2027's mrc/NtNetComm.h).
const batteryTopic = "/sys/battery"

// A CAN reading older than this is not the battery's voltage any more: the power distribution board sends it
// many times a second.
const canFreshFor = time.Second

type voltageOptions struct {
	systemServer string
	robotServer  string
	source       string
	topics       []string
	fixed        float64
	rateHz       float64
}

func checkSource(source string) error {
	switch source {
	case "auto", "can", "nt", "fixed", "off":
		return nil
	}
	return fmt.Errorf("unknown voltage source %q: use auto, can, nt, fixed or off", source)
}

// readings holds the latest voltage from each place it can come from.
type readings struct {
	lock sync.Mutex

	canVolts float64
	canFrom  string
	canAt    time.Time

	// Values from the robot program by topic. They are dropped when its connection ends, because NetworkTables
	// only sends changes: a steady value is still current while the robot program is there.
	ntVolts map[string]float64
}

func (r *readings) setCan(volts float64, from string, at time.Time) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.canVolts, r.canFrom, r.canAt = volts, from, at
}

func (r *readings) setNt(topic string, volts float64) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if r.ntVolts == nil {
		r.ntVolts = map[string]float64{}
	}
	r.ntVolts[topic] = volts
}

func (r *readings) clearNt() {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.ntVolts = nil
}

// choose picks the voltage to report now and says where it came from. With nothing to go on it reports 0 V, which
// the Driver Station and the FMS show as no reading, rather than a voltage that stopped being true.
func (r *readings) choose(options voltageOptions, now time.Time) (float64, string) {
	r.lock.Lock()
	defer r.lock.Unlock()
	fromCan := func() (float64, string, bool) {
		if r.canAt.IsZero() || now.Sub(r.canAt) > canFreshFor {
			return 0, "", false
		}
		return r.canVolts, r.canFrom, true
	}
	fromNt := func() (float64, string, bool) {
		for _, topic := range options.topics {
			if volts, ok := r.ntVolts[topic]; ok {
				return volts, "robot program topic " + topic, true
			}
		}
		return 0, "", false
	}
	var volts float64
	var from string
	var ok bool
	switch options.source {
	case "off":
		return 0, "off"
	case "fixed":
		return options.fixed, "fixed"
	case "can":
		volts, from, ok = fromCan()
	case "nt":
		volts, from, ok = fromNt()
	default:
		if volts, from, ok = fromCan(); !ok {
			volts, from, ok = fromNt()
		}
	}
	if !ok || math.IsNaN(volts) || volts < 0 || volts > 60 {
		return 0, "nothing"
	}
	return volts, from
}

// follow keeps the readings up to date until ctx ends.
func follow(ctx context.Context, options voltageOptions, latest *readings) {
	if options.source == "auto" || options.source == "can" {
		go func() {
			for ctx.Err() == nil {
				err := readCan(ctx, func(volts float64, from string) { latest.setCan(volts, from, time.Now()) })
				if err != nil && ctx.Err() == nil {
					log.Printf("CAN: %v. Trying again in 5 s.", err)
					sleep(ctx, 5*time.Second)
				}
			}
		}()
	}
	if (options.source == "auto" || options.source == "nt") && len(options.topics) > 0 {
		go func() {
			for ctx.Err() == nil {
				followRobotProgram(ctx, options, latest)
				latest.clearNt()
				sleep(ctx, time.Second)
			}
		}()
	}
}

func followRobotProgram(ctx context.Context, options voltageOptions, latest *readings) {
	client, err := nt4.Dial(ctx, options.robotServer, "galaxia-sc-agent")
	if err != nil {
		return
	}
	defer client.Close()
	err = client.Subscribe(options.topics, false, func(value nt4.Value) {
		switch volts := value.Value.(type) {
		case float64:
			latest.setNt(value.Topic, volts)
		case int64:
			latest.setNt(value.Topic, float64(volts))
		}
	})
	if err != nil {
		return
	}
	select {
	case <-client.Done():
	case <-ctx.Done():
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}

// runVoltage publishes the battery voltage on the system server until ctx ends, reconnecting as needed.
func runVoltage(ctx context.Context, options voltageOptions) {
	if options.source == "off" {
		log.Print("The voltage source is off: nothing to do.")
		<-ctx.Done()
		return
	}
	latest := &readings{}
	follow(ctx, options, latest)
	waiting := false
	for ctx.Err() == nil {
		connected, err := publishVoltage(ctx, options, latest)
		if ctx.Err() != nil {
			return
		}
		if connected {
			// The system server was there and went away: say so, and say again when it cannot be reached.
			log.Printf("Lost the system server at %s: %v.", options.systemServer, err)
			waiting = false
		}
		if !waiting {
			log.Printf("System server at %s: %v. Trying again every 2 s.", options.systemServer, err)
			waiting = true
		}
		sleep(ctx, 2*time.Second)
	}
}

// publishVoltage publishes until the connection ends, and says whether it had connected.
func publishVoltage(ctx context.Context, options voltageOptions, latest *readings) (bool, error) {
	client, err := nt4.Dial(ctx, options.systemServer, "galaxia-sc-agent")
	if err != nil {
		return false, err
	}
	defer client.Close()
	publisher, err := client.Publish(batteryTopic, "double")
	if err != nil {
		return false, err
	}
	log.Printf("Connected to the system server at %s, publishing %s.", options.systemServer, batteryTopic)
	ticker := time.NewTicker(time.Duration(float64(time.Second) / options.rateHz))
	defer ticker.Stop()
	lastFrom := ""
	for {
		volts, from := latest.choose(options, time.Now())
		if from != lastFrom {
			log.Printf("Battery voltage now comes from %s (%.2f V).", from, volts)
			lastFrom = from
		}
		if err := publisher.Set(volts); err != nil {
			return true, err
		}
		select {
		case <-ticker.C:
		case <-client.Done():
			return true, client.Err()
		case <-ctx.Done():
			return true, nil
		}
	}
}

// probeVoltage listens for a while and prints what each source gave. It returns the process's exit code: 0 when
// a voltage was found.
func probeVoltage(ctx context.Context, options voltageOptions, listen time.Duration) int {
	latest := &readings{}
	follow(ctx, options, latest)
	sleep(ctx, listen)
	volts, from := latest.choose(options, time.Now())
	if from == "nothing" {
		fmt.Println("no voltage found")
		return 1
	}
	fmt.Printf("%.2f V from %s\n", volts, from)
	return 0
}
