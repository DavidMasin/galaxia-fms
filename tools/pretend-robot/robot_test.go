package main

import (
	"context"
	"encoding/binary"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// entry is a name in a log, with what the file says of it.
type entry struct {
	kind, metadata string
	atUs           []int64
	values         [][]byte
}

// readLog is a reader of its own, so that a mistake of the writer is not made twice.
func readLog(t *testing.T, path string) map[string]*entry {
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "WPILOG\x00\x01", string(data[:8]))
	data = data[12+binary.LittleEndian.Uint32(data[8:]):]
	number := func(bytes int) uint64 {
		value := make([]byte, 8)
		copy(value, data[:bytes])
		data = data[bytes:]
		return binary.LittleEndian.Uint64(value)
	}
	byName, byId := map[string]*entry{}, map[uint64]*entry{}
	for len(data) > 0 {
		sizes := number(1)
		id, size, at := number(int(sizes&3)+1), number(int(sizes>>2&3)+1), number(int(sizes>>4&7)+1)
		payload := data[:size]
		data = data[size:]
		if id != 0 {
			require.Contains(t, byId, id)
			byId[id].atUs, byId[id].values = append(byId[id].atUs, int64(at)), append(byId[id].values, payload)
		} else if payload[0] == 0 {
			texts, rest := []string{}, payload[5:]
			for range 3 {
				length := binary.LittleEndian.Uint32(rest)
				texts, rest = append(texts, string(rest[4:4+length])), rest[4+length:]
			}
			one := &entry{kind: texts[1], metadata: texts[2]}
			byName[texts[0]], byId[uint64(binary.LittleEndian.Uint32(payload[1:]))] = one, one
		}
	}
	return byName
}

func onlyFile(t *testing.T, folder string) string {
	files, err := filepath.Glob(filepath.Join(folder, "*"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	return files[0]
}

// quick is a short round: a second and a half at rest, so that the file has its name before the robot is enabled.
func quick(folder string, year int) options {
	return options{rest: 1500 * time.Millisecond, auto: 500 * time.Millisecond, teleop: 500 * time.Millisecond, year: year,
		logs: folder, up: time.Minute, fms: true}
}

type heard struct {
	lock   sync.Mutex
	values map[string]nt4.Value
}

// listen reads what the robot says over the network, as the Robot page does.
func listen(t *testing.T, robot *robot) *heard {
	server := httptest.NewServer(robot.server)
	t.Cleanup(server.Close)
	client, err := nt4.Dial(context.Background(), strings.TrimPrefix(server.URL, "http://"), "test")
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	heard := &heard{values: map[string]nt4.Value{}}
	require.NoError(t, client.SubscribeAllEvery("/", 10*time.Millisecond, func(value nt4.Value) {
		heard.lock.Lock()
		defer heard.lock.Unlock()
		heard.values[value.Topic] = value
	}))
	return heard
}

func (heard *heard) value(name string) any {
	heard.lock.Lock()
	defer heard.lock.Unlock()
	return heard.values[name].Value
}

func TestTheFileIsLikeARealOne(t *testing.T) {
	folder := t.TempDir()
	left := filepath.Join(folder, "WPILIB_TBD_0123456789abcdef.wpilog")
	require.NoError(t, os.WriteFile(left, []byte("a start without a Driver Station"), 0o644))
	robot, err := newProgram(quick(folder, 2027))
	require.NoError(t, err)
	assert.Regexp(t, `^WPILIB_TBD_[0-9a-f]{16}\.wpilog$`, filepath.Base(onlyFile(t, folder)))

	flashes := []int64{}
	onFlash = func(at time.Time, robotUs int64, on bool) {
		assert.WithinDuration(t, time.Now(), at, time.Second)
		flashes = append(flashes, robotUs)
	}
	defer func() { onFlash = func(time.Time, int64, bool) {} }()
	require.NoError(t, robot.play(0))
	require.NoError(t, robot.log.flush())
	path := onlyFile(t, folder)
	assert.Regexp(t, `^WPILIB_\d{8}_\d{6}\.wpilog$`, filepath.Base(path))

	// What both say, they say alike. testdata has the file of examples/robot-doglog, run in WPILib's simulation.
	pretended, real := readLog(t, path), readLog(t, "testdata/doglog-2027.6.0.wpilog")
	both := 0
	for name, one := range real {
		if pretended[name] == nil {
			continue
		}
		both++
		assert.Equal(t, one.kind, pretended[name].kind, name)
		if one.metadata == "" {
			assert.Empty(t, pretended[name].metadata, name)
		} else {
			assert.JSONEq(t, one.metadata, pretended[name].metadata, name)
		}
	}
	assert.Greater(t, both, 20)
	for _, name := range []string{"systemTime", "messages", "DS:controlWord", "NT:/DriverStation/ControlWord",
		"NT:/Telemetry/Moment/Light", "NT:/Telemetry/SystemStats/BatteryVoltage", "NT:/Robot/ProgramStartTime"} {
		assert.Contains(t, real, name)
		assert.Contains(t, pretended, name)
	}
	assert.Equal(t, real["NT:/.schema/struct:ControlWord"].values, pretended["NT:/.schema/struct:ControlWord"].values)

	// Which autonomous it was: chosen, and said by the program when it began.
	assert.Contains(t, real, "DS:opMode")
	require.NotNil(t, pretended["NT:/DriverStation/OpMode"])
	assert.Equal(t, []byte("Two pieces left"), pretended["NT:/DriverStation/OpMode"].values[0])
	assert.Equal(t, []byte("Two pieces left"), pretended["NT:/Tunables/Auto Mode/selected"].values[0])
	assert.Equal(t, []byte("Two pieces left"), pretended["NT:/Telemetry/Auto"].values[0])

	// The light is on for a third of a second from the moment of the enable on, and whoever makes it hears the same times.
	light, control := pretended["NT:/Telemetry/Moment/Light"], pretended["NT:/DriverStation/ControlWord"]
	require.Len(t, light.atUs, 3)
	assert.Equal(t, light.atUs[1:], flashes)
	assert.InDelta(t, control.atUs[1], light.atUs[1], 20_000)
	assert.InDelta(t, flashLasts.Microseconds(), light.atUs[2]-light.atUs[1], 60_000)
	// On a SystemCore the clock runs from when the robot was turned on.
	assert.Greater(t, light.atUs[0], time.Minute.Microseconds())
	// The first value is older than what the file says first, as in the real one.
	for _, file := range []map[string]*entry{pretended, real} {
		assert.Less(t, file["NT:/Robot/ProgramStartTime"].atUs[0], file["NT:/DriverStation/EventName"].atUs[0]-20_000)
	}
}

func TestWhatAFieldChanges(t *testing.T) {
	for year, name := range map[int]string{2027: "/Telemetry/Arm/Angle", 2026: "/Robot/Arm/Angle"} {
		folder := t.TempDir()
		robot, err := newProgram(quick(folder, year))
		require.NoError(t, err)
		heard := listen(t, robot)
		require.NoError(t, robot.play(0))
		time.Sleep(100 * time.Millisecond)
		require.NoError(t, robot.log.flush())
		file := readLog(t, onlyFile(t, folder))
		assert.NotNil(t, heard.value("/Galaxia/Code/GitSHA"), year)
		if year == 2027 {
			assert.NotNil(t, heard.value(name), "DogLog of 2027 goes on with an FMS")
			assert.Greater(t, len(file["NT:"+name].values), 20)

		} else {
			assert.Nil(t, heard.value(name), "DogLog of 2026 falls silent with an FMS")
			assert.Greater(t, len(file[name].values), 20, "and still writes its file")
			assert.NotContains(t, file, "NT:"+name)
			assert.Regexp(t, `^FRC_\d{8}_\d{6}\.wpilog$`, filepath.Base(onlyFile(t, folder)))
		}
	}
}

func TestMatchInTheName(t *testing.T) {
	options := quick(t.TempDir(), 2027)
	options.match = "DEMO_P3"
	robot, err := newProgram(options)
	require.NoError(t, err)
	robot.started = time.Now().Add(-time.Minute)
	require.NoError(t, robot.keepFile())
	assert.Regexp(t, regexp.MustCompile(`^WPILIB_\d{8}_\d{6}_DEMO_P3\.wpilog$`), filepath.Base(onlyFile(t, options.logs)))
	robot.network("/After", "boolean", "", true)
	require.NoError(t, robot.log.flush())
	assert.Contains(t, readLog(t, onlyFile(t, options.logs)), "NT:/After")
}
