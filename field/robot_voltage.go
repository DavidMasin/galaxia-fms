// Reads a robot's battery voltage from the robot itself when its Driver Station reports none.
//
// A SystemCore, real or mock (see mock-systemcore/), holds its battery voltage in the NetworkTables topic
// /sys/battery of its system server, port 6810. The Driver Station normally passes it on. When a station's robot
// is linked and the Driver Station says 0 V, the arena asks the robot directly, so the field still shows and logs
// a voltage.

package field

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"sync"
	"time"
)

const (
	robotVoltageTopic     = "/sys/battery"
	robotVoltageIdleAfter = 10 * time.Second
	robotVoltageRetry     = 3 * time.Second
)

// Where a team's robot serves its system NetworkTables. A variable so that tests can point it at a stand-in.
var robotVoltageAddress = func(teamId int) string {
	return fmt.Sprintf("10.%d.%d.2:6810", teamId/100, teamId%100)
}

type robotVoltageReader struct {
	address string

	lock      sync.Mutex
	running   bool
	lastAsked time.Time
	// The robot's voltage, while connected to it and once it has sent one. NetworkTables sends only changes (a
	// SystemCore's ntcore leaves out a value equal to the last), so a steady battery is still current while the
	// connection lasts; the connection's own time checks notice a robot that goes away.
	voltage  float64
	received bool
	stop     context.CancelFunc
}

// latest returns the robot's own voltage, or 0 while there is none. Asking keeps the reader connected; when
// nothing has asked for a while it hangs up, so a robot whose Driver Station reports its voltage is left alone.
func (reader *robotVoltageReader) latest() float64 {
	reader.lock.Lock()
	defer reader.lock.Unlock()
	reader.lastAsked = time.Now()
	if !reader.running {
		ctx, cancel := context.WithCancel(context.Background())
		reader.running = true
		reader.stop = cancel
		go reader.run(ctx)
	}
	if !reader.received {
		return 0
	}
	return reader.voltage
}

func (reader *robotVoltageReader) close() {
	reader.lock.Lock()
	defer reader.lock.Unlock()
	if reader.stop != nil {
		reader.stop()
	}
}

func (reader *robotVoltageReader) idle() bool {
	reader.lock.Lock()
	defer reader.lock.Unlock()
	return time.Since(reader.lastAsked) > robotVoltageIdleAfter
}

func (reader *robotVoltageReader) run(ctx context.Context) {
	defer func() {
		reader.lock.Lock()
		reader.running = false
		reader.lock.Unlock()
	}()
	for ctx.Err() == nil && !reader.idle() {
		reader.follow(ctx)
		select {
		case <-ctx.Done():
		case <-time.After(robotVoltageRetry):
		}
	}
}

// follow stays connected to the robot until the connection ends or nothing asks any more.
func (reader *robotVoltageReader) follow(ctx context.Context) {
	dialCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	client, err := nt4.Dial(dialCtx, reader.address, "galaxia-fms")
	cancel()
	if err != nil {
		return
	}
	defer func() {
		client.Close()
		reader.lock.Lock()
		reader.voltage, reader.received = 0, false
		reader.lock.Unlock()
	}()
	err = client.Subscribe([]string{robotVoltageTopic}, false, func(value nt4.Value) {
		voltage, ok := value.Value.(float64)
		if !ok {
			return
		}
		reader.lock.Lock()
		reader.voltage, reader.received = voltage, true
		reader.lock.Unlock()
	})
	if err != nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-client.Done():
			return
		case <-ticker.C:
			if reader.idle() {
				return
			}
		}
	}
}
