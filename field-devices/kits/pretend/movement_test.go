// What a board does with a moving part when something goes wrong in the middle of the movement, and what the FMS does
// when the board is back: the part stops, and it does not start again until it is asked anew.

package pretend

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sync"
	"testing"
	"time"
)

// moving starts a board whose motor an automation keeps asking to move, with the FMS's loop running as in a match.
func moving(t *testing.T) *fixture {
	t.Helper()
	f := start(t)
	f.approve()
	stop := make(chan struct{})
	var loop sync.WaitGroup
	loop.Add(1)
	go func() {
		defer loop.Done()
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				f.manager.Tick(time.Now())
				f.manager.UpdateOutputs(&device.Snapshot{})
			}
		}
	}()
	t.Cleanup(func() { close(stop); loop.Wait() })
	f.manager.SetMovingParts([]device.MovingPart{
		{ChannelRef: f.motor(), During: device.MoveAnyTime, MaxOn: time.Minute},
	})
	f.askMotor(1)
	f.until("the motor", time.Second, f.on("motor"))
	time.Sleep(1200 * time.Millisecond)
	require.Equal(t, true, f.sees("motor", "on"), "the FMS goes on asking")
	return f
}

func (f *fixture) motor() device.ChannelRef { return device.ChannelRef{Device: f.id, Channel: "motor"} }

func (f *fixture) askMotor(value float64) {
	f.t.Helper()
	require.Nil(f.t, f.manager.BorrowOutput(f.motor(), &device.Command{V: &value}))
}

// staysOff watches the motor for longer than the FMS takes to repeat a command, and then asks anew.
func (f *fixture) staysOff() {
	f.t.Helper()
	for begin := time.Now(); time.Since(begin) < 1500*time.Millisecond; time.Sleep(5 * time.Millisecond) {
		require.Equal(f.t, false, f.sees("motor", "on"), "it moves again and nobody asked anew")
	}
	assert.NotEmpty(f.t, f.manager.MotionBlocked(f.motor()), "the FMS says why it is still")
	f.askMotor(0)
	f.askMotor(1)
	f.until("the motor, asked anew", time.Second, f.on("motor"))
}

func TestMovementCableOutForAMoment(t *testing.T) {
	f := moving(t)
	f.fault("network", true)
	f.until("the motor to stop by itself", 1200*time.Millisecond, f.off("motor"))
	time.Sleep(500 * time.Millisecond)
	f.fault("network", false)
	f.staysOff()
}

func TestMovementCableOutForLong(t *testing.T) {
	deadMs = 3000
	defer func() { deadMs = 8000 }()
	f := moving(t)
	f.fault("network", true)
	f.until("the motor to stop by itself", 1200*time.Millisecond, f.off("motor"))
	f.until("the connection to be given up", 4*time.Second, f.state("fms"))
	f.fault("network", false)
	f.until("the board to be back", 5*time.Second, f.state("ready"))
	f.staysOff()
}

func TestMovementPowerOut(t *testing.T) {
	f := moving(t)
	f.fault("power", true)
	f.fault("power", false)
	f.until("the board to be back", 3*time.Second, f.state("ready"))
	f.staysOff()
}

func TestMovementRestart(t *testing.T) {
	f := moving(t)
	require.Nil(t, f.manager.Reboot(f.id))
	f.until("the motor to stop", time.Second, f.off("motor"))
	f.until("the board to be back", 3*time.Second, f.state("ready"))
	f.staysOff()
}

func TestMovementHang(t *testing.T) {
	watchdogMs = 2500
	defer func() { watchdogMs = 10000 }()
	t.Run("until the chip restarts the program", func(t *testing.T) {
		f := moving(t)
		f.fault("hang", true)
		f.until("the timer to stop the motor", 1200*time.Millisecond, f.off("motor"))
		f.until("the board to be back", 4*time.Second, f.state("ready"))
		f.staysOff()
	})
	t.Run("for a moment", func(t *testing.T) {
		f := moving(t)
		f.fault("hang", true)
		f.until("the timer to stop the motor", 1200*time.Millisecond, f.off("motor"))
		f.fault("hang", false)
		f.staysOff()
	})
}

// The connection is closed properly and is back at once: the least the board can notice.
func TestMovementFmsLosesTheBoard(t *testing.T) {
	f := moving(t)
	f.manager.SetMotionStop("the field stop is pressed")
	f.until("the motor to stop", 300*time.Millisecond, f.off("motor"))
	f.fault("network", true)
	f.manager.SetMotionStop("")
	require.Nil(t, f.manager.AllowMotion())
	f.fault("network", false)
	f.staysOff()
}
