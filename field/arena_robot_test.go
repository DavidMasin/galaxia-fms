package field

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// The recording of the robot belongs to the practice runs that went on in it, also when the robot was enabled long
// before the clock started, and holds what the field's devices and stopwatches said, in the .wpilog file too.
func TestRecordingHoldsTheField(t *testing.T) {
	arena := setupTestArena(t)
	robot := nt4.NewServer()
	server := httptest.NewServer(robot)
	robot.Set("/FMSInfo/FMSControlWord", "int", "", int64(0))
	_, err := arena.Robot.ChangeSettings(func(settings *robotdata.Settings) {
		settings.Team, settings.Address = 254, strings.TrimPrefix(server.URL, "http://")
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		arena.Robot.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		server.Close()
	})
	go arena.noteFieldForRobot()
	wait := func(what string, condition func(status robotdata.Status) bool) {
		require.Eventually(t, func() bool { return condition(arena.Robot.Status()) }, 10*time.Second, 5*time.Millisecond, what)
	}
	wait("connected", func(status robotdata.Status) bool { return status.Enabled != nil })

	arena.Bus.Publish("device.input", map[string]any{"id": "gate", "channel": "open", "value": true})
	time.Sleep(100 * time.Millisecond) // It stays so, and is in the recording that begins after it.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", int64(1))
	wait("recording", func(status robotdata.Status) bool { return status.Recording != nil })
	on := 1.0
	arena.Bus.Publish("practice.started", map[string]any{"run": 7, "driver": "Noa"})
	arena.Bus.Publish("device.input", map[string]any{"id": "goal", "channel": "beam", "value": true})
	arena.Bus.Publish("device.output", map[string]any{"id": "goal", "channel": "lamp", "command": &device.Command{V: &on}})
	arena.Bus.Publish("bench.run", map[string]any{"stopwatch": "s1", "name": "Cycle", "seconds": 3.25, "at": time.Now()})
	arena.Bus.Publish("practice.ended", map[string]any{"run": 7})
	arena.Bus.Publish("practice.started", map[string]any{"run": 8})
	wait("both runs", func(status robotdata.Status) bool {
		return status.Recording != nil && len(status.Recording.Runs) == 2
	})
	time.Sleep(1100 * time.Millisecond) // A shorter recording is not kept.
	robot.Set("/FMSInfo/FMSControlWord", "int", "", int64(0))
	wait("saved", func(status robotdata.Status) bool { return status.Newest != nil })

	for run, count := range map[string]int{"7": 1, "8": 1, "9": 0} {
		list, _ := arena.Robot.Recordings(robotdata.Query{Run: run, Limit: 5})
		assert.Len(t, list, count, run)
	}
	newest := arena.Robot.Status().Newest
	assert.Equal(t, []string{"7", "Noa", ""}, []string{newest.Run, newest.Driver, newest.Match})
	values, err := arena.Robot.Summary(newest.Id)
	require.NoError(t, err)
	last := map[string]any{}
	for _, value := range values {
		last[value.Name] = value.Last
	}
	assert.Equal(t, true, last["/Field/goal/beam"])
	assert.Equal(t, true, last["/Field/gate/open"])
	assert.Equal(t, 1.0, last["/Field/goal/lamp"])
	assert.Equal(t, 3.25, last["/Field/stopwatch/Cycle"])
	path, err := arena.Robot.LogPath(newest.Id)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	for _, name := range []string{"/Field/goal/beam", "/Field/goal/lamp", "/Field/stopwatch/Cycle"} {
		assert.Contains(t, string(data), name)
	}
}
