package robot

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Both libraries speak of the same topics, and of those only that docs/programming.md names or that robot code owns.
func TestLibrariesUseTheSameTopics(t *testing.T) {
	topics := func(name string) []string {
		data, err := fs.ReadFile(Files(), name)
		require.NoError(t, err)
		found := regexp.MustCompile(`"((?:Field|Count|Stopwatch|Measure|Ask|Mark|Uses|Code)/|Heartbeat|Stopped|Problem)`).
			FindAllStringSubmatch(string(data), -1)
		var names []string
		for _, one := range found {
			names = append(names, one[1])
		}
		slices.Sort(names)
		return slices.Compact(names)
	}
	java := topics("java/galaxia/Field.java")
	assert.Len(t, java, 11)
	assert.Equal(t, java, topics("python/galaxia_field.py"))
}

// field is the real thing or the pretended one, as the test needs it.
type field interface {
	set(channel string, value any)
	stop(on bool)
	leave()        // The field is gone.
	lamp() string  // What the strip "goal/strip" was asked for: "", "blink", "solid".
	relay() string // The same for "goal/lamp": "", "on", "off".
	horns() int    // How often the horn "goal/horn" played.
}

// The libraries on WPILib's own NetworkTables, with the real field's code and with the pretended field. It needs WPILib,
// which is not here: sdk/robot/README.md says how to run it.
func TestWithWPILib(t *testing.T) {
	programs := map[string]string{
		"java": os.Getenv("GALAXIA_TRY_JAVA"), "python": os.Getenv("GALAXIA_TRY_PYTHON"),
	}
	fields := map[string]func(*testing.T, int) field{"real": newRealField, "pretend": newPretendField}
	for language, command := range programs {
		for kind, start := range fields {
			t.Run(language+" with the "+kind+" field", func(t *testing.T) {
				if command == "" {
					t.Skip("no WPILib given")
				}
				t.Parallel()
				tryLibrary(t, command, start)
			})
		}
	}
}

func freePort(t *testing.T) int {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

type program struct {
	t     *testing.T
	input io.Writer
	lock  sync.Mutex
	said  string
}

func (p *program) do(line string) {
	p.t.Helper()
	_, err := fmt.Fprintln(p.input, line)
	require.NoError(p.t, err)
}

func (p *program) last() string {
	p.lock.Lock()
	defer p.lock.Unlock()
	return p.said
}

func (p *program) sees(words ...string) {
	p.t.Helper()
	until(p.t, func() bool {
		return !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(" "+p.last()+" ", " "+word+" ") })
	}, func() string { return fmt.Sprintf("wanted %v, the robot code says: %s", words, p.last()) })
}

func until(t *testing.T, condition func() bool, message func() string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !condition(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(message())
		}
	}
}

func startProgram(t *testing.T, command string, port int) *program {
	words := append(strings.Fields(command), strconv.Itoa(port))
	process := exec.Command(words[0], words[1:]...)
	input, err := process.StdinPipe()
	require.NoError(t, err)
	output, err := process.StdoutPipe()
	require.NoError(t, err)
	process.Stderr = os.Stderr
	require.NoError(t, process.Start())
	p := &program{t: t, input: input}
	ended := make(chan struct{})
	t.Cleanup(func() {
		_ = process.Process.Kill()
		<-ended
	})
	go func() {
		defer close(ended)
		for lines := bufio.NewScanner(output); lines.Scan(); {
			if strings.HasPrefix(lines.Text(), "field=") {
				p.lock.Lock()
				p.said = lines.Text()
				p.lock.Unlock()
			}
		}
		_ = process.Wait()
	}()
	return p
}

func tryLibrary(t *testing.T, command string, start func(*testing.T, int) field) {
	port := freePort(t)
	code := startProgram(t, command, port)
	code.sees("field=false", "on=false", "shots=0", "dist=-1.0", "tag=", "stop=false", "run=false")
	code.do("odd") // Names that are none do no harm, also before there is a field.
	f := start(t, port)
	code.sees("field=true", "on=false", "shots=0")

	// Nothing that passes between two loops is lost.
	for range 20 {
		f.set("beam", 1)
		f.set("beam", 0)
	}
	f.set("beam", 1)
	code.sees("on=true", "shots=21")
	f.set("beam", 0)
	code.do("reset")
	code.sees("on=false", "shots=0")
	f.set("dist", 12.5)
	f.set("tag", "abc")
	code.sees("dist=12.5", "tag=abc")

	// A device that counts by itself.
	f.set("balls", 1)
	f.set("balls", 2)
	code.sees("balls=2")

	// The mark is a moment, twice in a row too.
	code.do("mark shot")
	time.Sleep(200 * time.Millisecond)
	f.set("beam", 1)
	code.sees("run=true", "runs=1", "shots=1")
	f.set("beam", 0)
	code.do("mark shot")
	time.Sleep(200 * time.Millisecond)
	f.set("beam", 1)
	code.sees("runs=2", "shots=2")

	// Lamps, and giving one back that was switched with another type of value.
	shows := func(what func() string, want string) {
		t.Helper()
		until(t, func() bool { return what() == want }, func() string { return "it shows " + what() + ", not " + want })
	}
	code.do("show goal/strip blink red 300")
	shows(f.lamp, "blink")
	code.do("show goal/strip green")
	shows(f.lamp, "solid")
	code.do("back goal/strip")
	shows(f.lamp, "")
	code.do("switch goal/lamp true")
	shows(f.relay, "on")
	code.do("switch goal/lamp false")
	shows(f.relay, "off")
	code.do("back goal/lamp")
	shows(f.relay, "")
	code.do("switch goal/lamp true")
	shows(f.relay, "on")

	// The same sound twice is played twice.
	code.do("play goal/horn buzzer")
	until(t, func() bool { return f.horns() == 1 }, func() string { return "no horn" })
	code.do("play goal/horn buzzer")
	until(t, func() bool { return f.horns() == 2 }, func() string { return "no second horn" })

	f.stop(true)
	code.sees("stop=true")
	f.leave()
	code.sees("field=false", "on=false", "stop=false", "dist=-1.0", "tag=", "run=false", "shots=2")
}

type realField struct {
	t      *testing.T
	b      *bench.Bench
	box    *device.VirtualDevice
	cancel context.CancelFunc
}

type fixedRobot string

func (r fixedRobot) Address() string { return string(r) }
func (r fixedRobot) Team() int       { return 1 }

func newRealField(t *testing.T, port int) field {
	db, err := model.OpenDatabase(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	_, err = db.GetEventSettings()
	require.NoError(t, err)
	events := bus.New(100)
	manager, err := device.NewManager(device.Options{Database: db, Bus: events})
	require.NoError(t, err)
	virtual := device.NewVirtualTransport()
	require.NoError(t, manager.AddTransport(virtual))
	require.NoError(t, manager.Start())
	t.Cleanup(manager.Stop)
	in, out := device.DirIn, device.DirOut
	f := &realField{t: t}
	f.box, err = virtual.Connect(&device.Manifest{Proto: 1, ID: "goal", Name: "Goal", Channels: []*device.Channel{
		{ID: "beam", Dir: in, Type: device.TypeDigital}, {ID: "balls", Dir: in, Type: device.TypeCounter},
		{ID: "dist", Dir: in, Type: device.TypeAnalog}, {ID: "tag", Dir: in, Type: device.TypeText},
		{ID: "lamp", Dir: out, Type: device.TypeDigital}, {ID: "strip", Dir: out, Type: device.TypeLEDStrip, Pixels: 30},
		{ID: "horn", Dir: out, Type: device.TypeSound},
	}})
	require.NoError(t, err)
	require.NoError(t, manager.Approve("goal"))
	ref := func(channel string) device.ChannelRef { return device.ChannelRef{Device: "goal", Channel: channel} }
	require.NoError(t, manager.SetNothingMoves(ref("lamp"), true))
	address := fixedRobot(fmt.Sprintf("127.0.0.1:%d", port))
	f.b = bench.New(bench.Options{Devices: manager, Database: db, Bus: events, Robot: address})
	require.NoError(t, f.b.SetDatabase(db))
	for _, channel := range []string{"lamp", "strip", "horn"} {
		require.NoError(t, f.b.LetRobotSwitch(ref(channel), true))
	}
	_, err = f.b.SaveStopwatch(model.BenchStopwatch{Name: "Shot to goal",
		Start: model.BenchTrigger{Device: bench.MarkDevice, Channel: "shot"},
		Stop:  model.BenchTrigger{Device: "goal", Channel: "beam"}})
	require.NoError(t, err)
	require.NoError(t, f.b.SetRobotLink(true))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f.cancel = cancel
	f.b.Start(ctx)
	return f
}

func (f *realField) set(channel string, value any) {
	if number, ok := value.(int); ok {
		value = float64(number)
	}
	require.NoError(f.t, f.box.SetInput(channel, value))
}

func (f *realField) stop(on bool) {
	f.b.SetField(map[bool]string{true: "the field stop is pressed"}[on], false)
}
func (f *realField) leave() { f.cancel() }

func (f *realField) lamp() string {
	if command := f.box.Output("strip"); command != nil {
		return command.P
	}
	return ""
}

func (f *realField) relay() string {
	command := f.box.Output("lamp")
	if command == nil || command.V == nil {
		return ""
	}
	return map[bool]string{true: "on", false: "off"}[*command.V != 0]
}

func (f *realField) horns() int {
	played := 0
	for _, command := range f.box.History() {
		if command.Channel == "horn" && command.Command != nil && command.Command.Play == "buzzer" {
			played++
		}
	}
	return played
}

// pretendField is the program tools/pretend-field, pressed through its page.
type pretendField struct {
	t       *testing.T
	url     string
	process *exec.Cmd
	seen    float64 // When the last sound was played, by the page's count of seconds.
	played  int
}

func newPretendField(t *testing.T, port int) field {
	folder, page := t.TempDir(), freePort(t)
	binary := filepath.Join(folder, "pretend-field")
	output, err := exec.Command("go", "build", "-o", binary, "../../tools/pretend-field").CombinedOutput()
	require.NoError(t, err, string(output))
	f := &pretendField{t: t, url: fmt.Sprintf("http://127.0.0.1:%d/api/", page)}
	f.process = exec.Command(binary, "-robot", fmt.Sprintf("localhost:%d", port), "-page", strconv.Itoa(page),
		"-file", filepath.Join(folder, "field.json"), "-no-window")
	require.NoError(t, f.process.Start())
	t.Cleanup(func() {
		_ = f.process.Process.Kill()
		_ = f.process.Wait()
	})
	// The sensors come from what the code reads. Only a counter and the stopwatch have to be told.
	until(t, func() bool { return len(f.state().Sensors) >= 4 }, func() string { return "the sensors did not appear" })
	f.do(map[string]any{"do": "change", "name": "goal/balls", "kind": "counter"})
	f.do(map[string]any{"do": "addStopwatch", "name": "shot-to-goal", "start": "mark/shot", "stop": "goal/beam"})
	return f
}

type pretendState struct {
	Sensors []struct{ Name, Kind string }
	Lamps   []struct {
		Name, Text string
		Command    *device.Command
		Ago        float64
	}
}

func (f *pretendField) state() (state pretendState) {
	response, err := http.Get(f.url + "state")
	if err != nil {
		return state // It is starting.
	}
	defer response.Body.Close()
	require.NoError(f.t, json.NewDecoder(response.Body).Decode(&state))
	return state
}

func (f *pretendField) do(order map[string]any) {
	f.t.Helper()
	body, _ := json.Marshal(order)
	response, err := http.Post(f.url+"do", "application/json", bytes.NewReader(body))
	require.NoError(f.t, err)
	defer response.Body.Close()
	answer, _ := io.ReadAll(response.Body)
	require.Equal(f.t, http.StatusOK, response.StatusCode, string(answer))
}

func (f *pretendField) set(channel string, value any) {
	order := map[string]any{"do": "set", "name": "goal/" + channel}
	switch channel {
	case "beam":
		order["on"] = value == 1
	case "balls":
		order["do"] = "pass"
	case "dist":
		order["number"] = value
	case "tag":
		order["text"] = value
	}
	f.do(order)
}

func (f *pretendField) stop(on bool) { f.do(map[string]any{"do": "stop", "on": on}) }
func (f *pretendField) leave()       { f.do(map[string]any{"do": "silent", "on": true}) }

func (f *pretendField) lamp() string {
	for _, lamp := range f.state().Lamps {
		if lamp.Name == "goal/strip" && lamp.Command != nil {
			return lamp.Command.P
		}
	}
	return ""
}

func (f *pretendField) relay() string {
	for _, lamp := range f.state().Lamps {
		if lamp.Name == "goal/lamp" && (lamp.Text == "On" || lamp.Text == "Off") {
			return strings.ToLower(lamp.Text)
		}
	}
	return ""
}

func (f *pretendField) horns() int {
	now := float64(time.Now().UnixMicro()) / 1e6
	for _, lamp := range f.state().Lamps {
		if at := now - lamp.Ago; lamp.Name == "goal/horn" && lamp.Text == "buzzer" && at > f.seen+0.02 {
			f.seen = at
			f.played++
		}
	}
	return f.played
}
