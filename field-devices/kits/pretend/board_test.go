package pretend

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"net"
	"strconv"
	"testing"
	"time"
)

type fixture struct {
	t       *testing.T
	manager *device.Manager
	board   *Board
	id      string
}

func parts() []kits.Part {
	return []kits.Part{
		{Type: "stop", ID: "estop", Job: "estop", Pin: 25, Pin2: 26},
		{Type: "counter", ID: "count", Pin: 27},
		{Type: "button", ID: "end", Pin: 32, Open: true},
		{Type: "lamp", ID: "lamp", Pin: 33},
		{Type: "relay", ID: "motor", Pin: 16, Moving: true, Until: "end"},
		{Type: "relay", ID: "horn", Pin: 17, Max: 700, Rest: 300},
		{Type: "strip", ID: "light", Pin: 4, N: 30},
		{Type: "matrix", ID: "clock", Pin: 5, N: 4, Show: "clock"},
	}
}

// start runs a board against the FMS's own device manager and broker.
func start(t *testing.T) *fixture {
	t.Helper()
	bootMs, restartMs, firstBackoffMs = 50, 50, 50
	manager, err := device.NewManager(device.Options{})
	require.Nil(t, err)
	mqtt := device.NewMqttTransport(device.MqttConfig{TCPAddress: "127.0.0.1:0"})
	require.Nil(t, manager.AddTransport(mqtt))
	require.Nil(t, manager.Start())
	t.Cleanup(manager.Stop)
	host, port, err := net.SplitHostPort(mqtt.Addresses()[0][len("tcp://"):])
	require.Nil(t, err)
	number, _ := strconv.Atoi(port)
	config := kits.Config{
		Kind: "try-out", Board: kits.BoardDevKit, Net: kits.NetWifi, SSID: "field", Pass: "galaxia-field", FMS: host,
		Port: number, Parts: parts(),
	}
	require.Nil(t, config.Check())
	board := New(config, "")
	t.Cleanup(board.Close)
	hello := board.Ask(map[string]any{"galaxia": "hello"})
	return &fixture{t: t, manager: manager, board: board, id: "try-out-" + hello["board_id"].(string)}
}

func (f *fixture) until(what string, timeout time.Duration, condition func() bool) time.Duration {
	f.t.Helper()
	begin := time.Now()
	for !condition() {
		if time.Since(begin) > timeout {
			f.t.Fatalf("not within %v: %s", timeout, what)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return time.Since(begin)
}

func (f *fixture) state(want string) func() bool {
	return func() bool { return f.board.Ask(map[string]any{"galaxia": "values"})["state"] == want }
}

func (f *fixture) sees(channel, what string) any {
	outputs := f.board.Ask(map[string]any{"galaxia": "look"})["outputs"].(map[string]any)
	return outputs[channel].(map[string]any)[what]
}

func (f *fixture) on(channel string) func() bool {
	return func() bool { return f.sees(channel, "on") == true }
}

func (f *fixture) off(channel string) func() bool {
	return func() bool { return f.sees(channel, "on") == false }
}

func (f *fixture) ask(request map[string]any) {
	f.t.Helper()
	answer := f.board.Ask(request)
	require.Equal(f.t, true, answer["ok"], answer["error"])
}

func (f *fixture) press(channel string, value any) {
	f.t.Helper()
	f.ask(map[string]any{"galaxia": "press", "ch": channel, "v": value})
}

func (f *fixture) fault(what string, on bool) {
	f.t.Helper()
	f.ask(map[string]any{"galaxia": "fault", "what": what, "on": on})
}

func (f *fixture) input(channel string) any {
	info, _ := f.manager.Device(f.id)
	return info.Inputs[channel].Value
}

func (f *fixture) command(channel string, value float64) {
	f.t.Helper()
	ref := device.ChannelRef{Device: f.id, Channel: channel}
	if channel == "motor" {
		// The FMS moves nothing for a hand test; an automation borrows the output of a part that may move.
		f.manager.SetMovingParts([]device.MovingPart{{ChannelRef: ref, During: device.MoveAnyTime}})
		require.Nil(f.t, f.manager.BorrowOutput(ref, &device.Command{V: &value}))
		return
	}
	require.Nil(f.t, f.manager.TestOutput(ref, &device.Command{V: &value}))
}

func (f *fixture) approve() {
	f.t.Helper()
	f.until("the board to wait for approval", 3*time.Second, func() bool {
		info, _ := f.manager.Device(f.id)
		return info.State == "pending" && f.state("pending")()
	})
	require.Nil(f.t, f.manager.Approve(f.id))
	f.until("the board to be ready", 3*time.Second, f.state("ready"))
}

func TestApproveAndInputs(t *testing.T) {
	f := start(t)
	f.until("pending", 3*time.Second, f.state("pending"))
	assert.Equal(t, true, f.sees("light", "offline"))
	assert.Equal(t, "----", f.sees("clock", "text"))
	f.approve()
	info, _ := f.manager.Device(f.id)
	assert.Equal(t, "try-out", info.Name[:7])
	f.until("the strip to go dark", 3*time.Second, f.off("light"))

	f.until("a safe stop", time.Second, func() bool { return f.input("estop") == 1.0 })
	f.press("estop", 0)
	took := f.until("a pressed stop", time.Second, func() bool { return f.input("estop") == 0.0 })
	assert.Less(t, took, 100*time.Millisecond)
	f.press("estop", 1)
	f.until("a safe stop again", time.Second, func() bool { return f.input("estop") == 1.0 })

	f.press("count", "+2")
	f.until("two counted", time.Second, func() bool { return f.input("count") == 2.0 })
	assert.Equal(t, false, f.board.Ask(map[string]any{"galaxia": "press", "ch": "nothing", "v": 1})["ok"])
}

func TestOutputsWithoutTheFMS(t *testing.T) {
	f := start(t)
	f.approve()
	f.command("lamp", 1)
	f.command("motor", 1)
	f.until("the lamp", time.Second, f.on("lamp"))
	f.until("the motor", time.Second, f.on("motor"))

	// The end switch stops the motor by itself, and the motor waits for a new command.
	f.press("end", 1)
	f.until("the end switch to stop the motor", 100*time.Millisecond, f.off("motor"))
	f.press("end", 0)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, false, f.sees("motor", "on"))
	f.command("motor", 0)
	f.command("motor", 1)
	f.until("the motor again", time.Second, f.on("motor"))

	f.manager.Stop()
	f.until("the motor to stop with the connection", 300*time.Millisecond, f.off("motor"))
	assert.Equal(t, true, f.sees("lamp", "on"))
	took := f.until("the lamp to go off", 2*time.Second, f.off("lamp"))
	assert.Greater(t, took, 600*time.Millisecond)
	assert.Equal(t, true, f.sees("light", "offline"))
}

func TestLongestTime(t *testing.T) {
	f := start(t)
	f.approve()
	f.command("horn", 1)
	f.until("the horn", time.Second, f.on("horn"))
	took := f.until("the horn to end", 2*time.Second, f.off("horn"))
	assert.InDelta(t, 700, took.Milliseconds(), 100)
	f.command("horn", 1)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, false, f.sees("horn", "on"), "it has to be switched off first")
}

func TestHang(t *testing.T) {
	watchdogMs = 1500
	defer func() { watchdogMs = 10000 }()
	f := start(t)
	f.approve()
	f.command("horn", 1)
	f.command("lamp", 1)
	f.until("the horn", time.Second, f.on("horn"))
	f.until("the lamp", time.Second, f.on("lamp"))
	f.fault("hang", true)
	assert.Equal(t, false, f.board.Ask(map[string]any{"galaxia": "hello"})["ok"])
	f.until("the timer to stop the horn", time.Second, f.off("horn"))
	assert.Equal(t, true, f.sees("lamp", "on"), "nobody switches a lamp off while the program hangs")
	f.until("the chip to restart the program", 2*time.Second, f.state("ready"))
	f.until("the lamp to come back", 2*time.Second, f.on("lamp"))
}

func TestNetworkCable(t *testing.T) {
	deadMs = 3000
	defer func() { deadMs = 8000 }()
	f := start(t)
	f.approve()
	f.command("lamp", 1)
	f.until("the lamp", time.Second, f.on("lamp"))

	// Out for a moment: what was pressed arrives when the cable is back.
	f.fault("network", true)
	f.press("estop", 0)
	time.Sleep(300 * time.Millisecond)
	assert.Equal(t, 1.0, f.input("estop"))
	f.fault("network", false)
	f.until("the press to arrive", time.Second, func() bool { return f.input("estop") == 0.0 })

	// Out for long: the board notices the silence, then gives the connection up.
	f.fault("network", true)
	took := f.until("the lamp to go off", 4*time.Second, f.off("lamp"))
	assert.Greater(t, took, time.Second)
	f.until("the connection to be given up", 3*time.Second, f.state("fms"))
	f.fault("network", false)
	f.until("the board to be back", 5*time.Second, f.state("ready"))
	f.until("the lamp to come back", 2*time.Second, f.on("lamp"))
}

func TestPowerKeepsTheBoardsIdentity(t *testing.T) {
	f := start(t)
	f.approve()
	f.press("estop", 0)
	f.fault("power", true)
	info, _ := f.manager.Device(f.id)
	assert.True(t, info.Online, "nothing tells the FMS at once")
	assert.Equal(t, false, f.board.Ask(map[string]any{"galaxia": "values"})["ok"])
	f.fault("power", false)
	f.until("the board to be back", 3*time.Second, f.state("ready"))
	assert.Equal(t, 0.0, f.input("estop"), "the button is still pressed")
	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, true, f.state("ready")(), "the old connection does not take the new one along")
}

func TestRequests(t *testing.T) {
	f := start(t)
	f.approve()
	f.ask(map[string]any{"galaxia": "test", "ch": "motor", "v": 1})
	f.until("the motor", 200*time.Millisecond, f.on("motor"))
	f.until("the test to end", time.Second, f.off("motor"))
	f.ask(map[string]any{"galaxia": "test", "ch": "light", "p": "rainbow"})
	assert.Equal(t, command{"p": "rainbow", "ttl": 3000.0}, f.sees("light", "look"))

	hello := f.board.Ask(map[string]any{"galaxia": "hello"})
	config := hello["config"].(kits.Config)
	assert.Equal(t, "", config.Pass)
	config.Name = "Another name"
	config.Parts = config.Parts[:1]
	f.ask(map[string]any{"galaxia": "set", "config": config})
	f.until("the new settings", 3*time.Second, func() bool {
		info, _ := f.manager.Device(f.id)
		return info.Name == "Another name" && f.state("ready")()
	})
	assert.Equal(t, "galaxia-field", f.board.config.Pass)
	config.Parts = nil
	assert.Equal(t, false, f.board.Ask(map[string]any{"galaxia": "set", "config": config})["ok"])

	f.ask(map[string]any{"galaxia": "forget"})
	f.until("an empty board", time.Second, f.state("new"))
}

func TestLimits(t *testing.T) {
	motor := limits{moving: true}
	assert.True(t, motor.ask(true, 1000, 0, 0))
	assert.True(t, motor.ask(true, 1000, 0, 900))
	assert.False(t, motor.expired(1899))
	assert.True(t, motor.cut(1900))
	assert.False(t, motor.cut(1901))

	// A command of the same movement that comes after a silence is a repeat, and nobody asked anew.
	assert.True(t, motor.ask(true, 1000, 7, 2000))
	assert.True(t, motor.cut(3000))
	assert.False(t, motor.ask(true, 1000, 7, 3100))
	assert.True(t, motor.refused)
	motor.ask(false, 0, 0, 3200)
	assert.False(t, motor.ask(true, 1000, 7, 3300))
	assert.True(t, motor.ask(true, 1000, 8, 3400))

	horn := limits{maxOn: 2000, minOff: 500}
	assert.True(t, horn.ask(true, 0, 0, 0))
	assert.True(t, horn.ask(true, 0, 0, 1900))
	assert.True(t, horn.cut(2000))
	assert.False(t, horn.ask(true, 0, 0, 2100))
	horn.ask(false, 0, 0, 2200)
	assert.False(t, horn.ask(true, 0, 0, 2300))
	horn.ask(false, 0, 0, 2350)
	assert.True(t, horn.ask(true, 0, 0, 2600))
}

func TestFace(t *testing.T) {
	for _, one := range []struct {
		fms           bool
		state         string
		left, toStart float64
		text, color   string
	}{
		{false, "running", 90, math.NaN(), "----", "#603000"},
		{true, "idle", math.NaN(), math.NaN(), "-:--", "#ffffff"},
		{true, "countdown", math.NaN(), 2.2, "0:03", "#ffffff"},
		{true, "running", 134.2, math.NaN(), "2:15", "#ffffff"},
		{true, "running", 10, math.NaN(), "0:10", "#ffc000"},
		{true, "post", math.NaN(), math.NaN(), "0:00", "#ffffff"},
	} {
		text, color := face(one.fms, one.state, one.left, one.toStart)
		assert.Equal(t, one.text, text)
		assert.Equal(t, one.color, color)
	}
}

// Every kit in the catalog introduces itself with a manifest that the FMS takes.
func TestManifests(t *testing.T) {
	for _, kit := range kits.All() {
		for _, board := range kit.Boards {
			config := kit.Config(board, true)
			if len(config.Parts) == 0 {
				continue
			}
			config.ID = kit.ID
			manifest, err := device.ParseManifest(config.Manifest(Firmware))
			require.Nil(t, err, kit.ID)
			assert.Len(t, manifest.Channels, len(config.Parts))
			assert.True(t, json.Valid(config.Manifest(Firmware)))
		}
	}
}
