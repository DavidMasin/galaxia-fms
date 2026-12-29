package robotdata

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVitalNames(t *testing.T) {
	for topic, want := range map[string]string{
		"/AdvantageKit/SystemStats/BrownedOut":                    fmt.Sprint(vitalBrownout, ""),
		"/AdvantageKit/SystemStats/Faults/Brownout":               fmt.Sprint(vitalBrownout, ""),
		"/AdvantageKit/SystemStats/CANBus/Utilization":            fmt.Sprint(vitalCanUse, "CAN"),
		"/AdvantageKit/SystemStats/Network/CAN1/Utilization":      fmt.Sprint(vitalCanUse, "CAN1"),
		"/AdvantageKit/SystemStats/Network/CAN1/RX/Errors":        fmt.Sprint(vitalCanCount, "CAN1"),
		"/AdvantageKit/SystemStats/Network/WiFi/Utilization":      fmt.Sprint(notVital, ""),
		"/AdvantageKit/SystemStats/Network/can is ok/Utilization": fmt.Sprint(notVital, ""),
		"/AdvantageKit/DriverStation/Joystick2/Name":              fmt.Sprint(vitalJoystick, "2"),
		"/AdvantageKit/DriverStation/Joystick9/Name":              fmt.Sprint(notVital, ""),
		"/AdvantageKit/RealOutputs/LoggedRobot/FullCycleMS":       fmt.Sprint(vitalLoop, ""),
		"/Arm/Name": fmt.Sprint(notVital, ""),
	} {
		kind, of := vitalOf(topic)
		assert.Equal(t, want, fmt.Sprint(kind, of), topic)
	}
}

func TestVitalsTake(t *testing.T) {
	known := &vitals{}
	known.forget()
	now := time.Now()
	set := func(topic string, value any) { known.take("/AdvantageKit/"+topic, value, now, now) }
	const stats = "SystemStats/"
	set(stats+"BrownedOut", true)
	set(stats+"BrownedOut", true)
	set(stats+"BrownedOut", false)
	set(stats+"BrownedOut", true)
	assert.Equal(t, 2, known.brownouts.since(now))
	set(stats+"CANBus/Utilization", 0.5)
	set(stats+"CANBus/OffCount", int64(7))
	assert.Zero(t, known.canErrors.since(now), "what was there before is not new")
	set(stats+"CANBus/OffCount", int64(9))
	assert.Equal(t, 2, known.canErrors.since(now))
	assert.Equal(t, 50.0, known.canUse["CAN"])
	set("RealOutputs/Console", "CAN frame not received/too-stale. Talon 12\nLoop time of 0.02s overrun\n"+
		"Joystick Button 3 on port 1 not available, check if controller is plugged in\nall is well")
	assert.Equal(t, 3, known.canErrors.since(now))
	assert.Equal(t, 1, known.overruns.since(now))
	assert.Equal(t, 1, known.stickMissing.since(now))
	assert.Contains(t, known.canLine, "Talon 12")
	set(stats+"EpochTimeMicros", now.Add(-time.Hour).UnixMicro())
	assert.InDelta(t, -time.Hour, *known.clockOff, float64(time.Millisecond))

	// False and wild values change nothing, or stay within what is possible.
	before := *known.clockOff
	for _, value := range []any{math.NaN(), math.Inf(1), -5.0, 1e300, "a word", true, []any{1.0}, nil} {
		for _, topic := range []string{"BrownoutVoltage", "CANBus/Utilization", "EpochTimeMicros", "CPUTempCelsius"} {
			set(stats+topic, value)
		}
		set("DriverStation/Joystick0/Name", value)
		set("RealOutputs/LoggedRobot/FullCycleMS", value)
	}
	assert.Equal(t, before, *known.clockOff)
	assert.Zero(t, known.brownVolts)
	assert.LessOrEqual(t, known.canUse["CAN"], 100.0)

	for range 5000 {
		set("RealOutputs/LoggedRobot/FullCycleMS", 12.0)
	}
	assert.LessOrEqual(t, len(known.loops), mostLoops)
	for second := range 5000 {
		known.canErrors.add(1, now.Add(time.Duration(second)*10*time.Millisecond))
	}
	assert.LessOrEqual(t, len(known.canErrors), mostMoments)

	known.forget()
	assert.NotZero(t, known.brownouts.since(now), "why the connection broke stays known")
	assert.Nil(t, known.clockOff)
	assert.False(t, known.saysCan)
}

func TestFactsOfARobot(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	robot.Set("/AdvantageKit/SystemStats/BatteryVoltage", "double", "V", 12.4)
	robot.Set("/AdvantageKit/DriverStation/Joystick0/Name", "string", "", "Pad")
	robot.Set("/AdvantageKit/DriverStation/Joystick1/Name", "string", "", "")
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Facts(time.Minute).Battery != nil }, "connected")
	require.NoError(t, recorder.Measure(context.Background(), 500*time.Millisecond))
	facts := recorder.Facts(time.Minute)
	assert.True(t, facts.Fresh)
	assert.False(t, *facts.Enabled)
	assert.Equal(t, []string{"Pad"}, facts.Sticks)
	assert.GreaterOrEqual(t, facts.Link.Asked, 5)
	assert.Less(t, facts.Link.Usual, Late)
	assert.Nil(t, facts.Radio)
	assert.Empty(t, robot.Writes(), "measuring writes nothing")

	recorder.SetRadio(&Radio{Linked: true, SignalDb: 30})
	assert.Equal(t, 30, recorder.Facts(time.Minute).Radio.SignalDb)
	recorder.mutex.Lock()
	recorder.now = func() time.Time { return time.Now().Add(radioLasts + time.Second) }
	recorder.mutex.Unlock()
	facts = recorder.Facts(time.Minute)
	assert.Nil(t, facts.Radio, "what the radio said is old")
	assert.False(t, facts.Fresh)
	assert.Nil(t, facts.Attached)
}

func TestMeasureWithoutARobot(t *testing.T) {
	assert.ErrorIs(t, New(t.TempDir(), nil).Measure(context.Background(), time.Second), ErrNotConnected)
}

// The program that starts anew behind a radio that was away does not always begin its clock anew.
func TestProgramStartWithoutItsClock(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	set := func() {
		for i := range fewTopics {
			robot.Set(fmt.Sprintf("/Robot/Value%d", i), "double", "", float64(i))
		}
	}
	set()
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Connected }, "connected")
	time.Sleep(200 * time.Millisecond)
	starts := func() int { return recorder.Facts(time.Minute).Starts }
	look := func(before time.Time) int {
		recorder.mutex.Lock()
		recorder.heardBefore, recorder.vitals.starts = before, nil
		recorder.lookForStart(recorder.connected.Add(knowCode + time.Second))
		recorder.mutex.Unlock()
		return starts()
	}
	assert.Zero(t, look(time.Now().Add(time.Minute)), "its values are older than the break")
	assert.Equal(t, 1, look(time.Now().Add(-time.Minute)), "all of its values are newer than the break")
}

func TestConnectionOfTheEvening(t *testing.T) {
	folder := t.TempDir()
	settings := defaultSettings()
	settings.Team = 254
	require.NoError(t, saveFile(filepath.Join(folder, settingsFile), settings))
	now := time.Now().Truncate(time.Second)
	recorder := New(folder, nil)
	recorder.now = func() time.Time { return now }
	for range 60 {
		recorder.sample()
		now = now.Add(time.Second)
	}
	points := recorder.Connection(time.Hour)
	require.Len(t, points, 1, "a robot that is away is one point")
	assert.Equal(t, LinkAway, points[0].State)

	connection := &recorder.connection
	connection.current = &Point{At: now, Team: 254, State: LinkConnected}
	connection.took = []time.Duration{4 * time.Millisecond, 5 * time.Millisecond, 300 * time.Millisecond}
	recorder.writeConnection(true)
	file, err := os.OpenFile(recorder.connectionPath(), os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, _ = file.WriteString("{\"at\":\"half a li\n" + `{"at":"2001-01-01T00:00:00Z","team":254}` + "\n")
	require.NoError(t, file.Close())

	again := New(folder, nil)
	again.now = func() time.Time { return now.Add(time.Minute) }
	again.loadConnection()
	points = again.Connection(time.Hour)
	require.Len(t, points, 2)
	assert.Equal(t, 5.0, *points[1].DelayMs)
	assert.Equal(t, 300.0, *points[1].WorstMs)
	assert.Equal(t, 1, points[1].Late)
}

func TestLostPackets(t *testing.T) {
	connection, now := &connection{}, time.Now()
	for i, count := range []int{0, 40, 41, 43, 5, 6, 100000} {
		now = now.Add(time.Second)
		connection.setStation(&Station{Linked: true, Lost: count}, now)
		link := connection.now(time.Minute, now)
		// The first look only says where the count is, also after it began anew.
		want := []any{nil, 0, 1, 3, nil, 4, 4 + 2*packetsASecond}[i]
		if want == nil {
			assert.Nil(t, link.Lost, i)
		} else if assert.NotNil(t, link.Lost, i) {
			assert.Equal(t, want, *link.Lost, i)
		}
	}
	connection.setStation(nil, now)
	assert.Nil(t, connection.now(time.Minute, now).Lost, "nobody counts in normal mode")
}

func TestMarksOfTheField(t *testing.T) {
	t.Parallel()
	robot := newPretend(t)
	robot.enable("")
	recorder, _ := startRecorder(t, t.TempDir(), robot)
	eventually(t, func() bool { return recorder.Status().Connected }, "connected")
	recorder.MarkField("nobody records", "gate", time.Now(), 0)
	robot.enable(ModeTeleop)
	eventually(t, func() bool { return recorder.Status().Recording != nil }, "recording")
	time.Sleep(1200 * time.Millisecond)
	recorder.FieldAt("gate/open", true, time.Now().Add(-500*time.Millisecond))
	recorder.MarkField("Run 1: 3.21 s", "gate", time.Now().Add(-500*time.Millisecond), 20*time.Millisecond)
	recorder.MarkField("later", "gate", time.Now().Add(time.Hour), 0)
	for range mostFieldMarks + 5 {
		recorder.MarkField(strings.Repeat("x", 400), "gate", time.Time{}, 0)
	}
	recording := recorder.Status().Recording
	require.NotNil(t, recording)
	marks := recorder.session.recording.FieldMarks
	require.Len(t, marks, mostFieldMarks)
	assert.Equal(t, "Run 1: 3.21 s", marks[0].Text)
	assert.Equal(t, 20.0, marks[0].ExactMs)
	assert.InDelta(t, marks[1].At-0.5, marks[0].At, 0.15)
	assert.Less(t, marks[1].At, 10.0, "nothing is marked in the future")
	assert.LessOrEqual(t, len([]rune(marks[2].Text)), 301)
}
