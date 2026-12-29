package codejournal

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	night := time.Date(2026, 12, 30, 1, 30, 0, 0, time.Local)
	assert.Equal(t, "2026-12-29", DayOf(night))
	from, to, err := Window("today", night)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 29, 5, 0, 0, 0, time.Local), from)
	assert.Equal(t, time.Date(2026, 12, 30, 5, 0, 0, 0, time.Local), to)
	for _, day := range []string{"", "../secrets", "2026-13-01", "29.12.2026"} {
		_, _, err = Window(day, night)
		assert.ErrorIs(t, err, ErrNoDay, day)
	}
}

// The events are read as the field's own journal writes them.
func TestReadRobotEvents(t *testing.T) {
	events, dir := bus.New(50), t.TempDir()
	journal := bus.NewJournal(events, dir, 3)
	require.NoError(t, journal.Start())
	events.Publish("device.input", map[string]any{"id": "robot."})
	events.Publish("robot.enabled", map[string]any{"team": 5987, "mode": "teleop"})
	events.Publish("robot.disabled", map[string]any{"team": 5987, "reason": "lost"})
	events.Publish("robot.alert", map[string]any{"team": 5987, "level": "error", "text": "CAN bus"})
	journal.Stop()
	path, err := journal.Path(time.Now().Format(dayFormat))
	require.NoError(t, err)
	read, found, err := ReadRobotEvents([]string{path, filepath.Join(dir, "2020-01-01.jsonl")})
	require.NoError(t, err)
	assert.True(t, found)
	require.Len(t, read, 3)
	assert.Equal(t, 5987, read[0].Data.Team)
	assert.Equal(t, "lost", read[1].Data.Reason)
	assert.Equal(t, "CAN bus", read[2].Data.Text)
	_, found, err = ReadRobotEvents([]string{filepath.Join(dir, "2020-01-01.jsonl")})
	assert.NoError(t, err)
	assert.False(t, found)
}

func TestOnlySoManyFaults(t *testing.T) {
	evening := Evening{}
	for i := range 1000 {
		evening.fault("error", fmt.Sprint(i), time.Now())
	}
	require.Len(t, evening.Faults, mostFaults+1)
	assert.Equal(t, 900, evening.Faults[mostFaults].Count)
}

func TestEvening(t *testing.T) {
	at := func(minutes int) time.Time {
		return time.Date(2026, 12, 29, 18, 0, 0, 0, time.Local).Add(time.Duration(minutes) * time.Minute)
	}
	event := func(minutes int, kind string, set func(event *RobotEvent)) RobotEvent {
		event := RobotEvent{Time: at(minutes), Type: kind}
		event.Data.Team = 5987
		if set != nil {
			set(&event)
		}
		return event
	}
	alert := func(event *RobotEvent) { event.Data.Level, event.Data.Text = "error", "CAN bus" }
	start := func(id string, minutes int, version string) Start {
		return Start{Id: id, Team: 5987, At: at(minutes), Connected: at(minutes),
			Build: Build{Code: robotdata.Code{Version: version}}}
	}
	low := 9.8
	told := Told{
		HasEvents: true, Enabled: true, Running: "3",
		Starts: []Start{start("0", -5000, "0"), start("1", -1500, "a"), start("2", 10, "a"), start("3", 30, "b")},
		Events: []RobotEvent{
			event(-2000, "robot.enabled", nil),
			event(0, "robot.enabled", nil),
			event(1, "robot.enabled", nil), // Another mode.
			event(2, "robot.disabled", func(event *RobotEvent) { event.Data.Reason = "lost" }),
			event(3, "robot.alert", func(event *RobotEvent) { event.Data.Level, event.Data.Text = "info", "Hello" }),
			event(3, "robot.alert", alert), event(4, "robot.alert", alert),
			event(5, "robot.enabled", nil),
			event(9, "robot.connected", nil), // Galaxia was closed.
			event(38, "robot.enabled", nil),
		},
		Recordings: []robotdata.Recording{
			{Id: "r0", Team: 5987, Started: at(-1400), Seconds: 50, Note: "yesterday"},
			{Id: "r1", Team: 5987, Started: at(0), Seconds: 120, Modes: []robotdata.ModeChange{{Mode: "teleop", At: 0}},
				Note: "Too fast", BatteryLow: &low, Run: "1",
				Runs: []string{"1", "2"}, Driver: "Noa"},
			{Id: "r2", Team: 254, Started: at(1), Seconds: 1, Modes: []robotdata.ModeChange{{Mode: "teleop", At: 0}},
				Run: "2", Runs: []string{"2"}, Driver: "Noa"},
		},
	}
	evening, err := NewEvening("2026-12-29", at(40), told)
	require.NoError(t, err)
	assert.Equal(t, 3, evening.Enables)
	assert.Equal(t, 240.0, evening.Driven, "the recordings, of 121 seconds, know less")
	assert.False(t, evening.FromRecordings)
	assert.Equal(t, 2, evening.Starts)
	assert.Equal(t, 1, evening.Codes)
	require.Len(t, evening.Entries, 2)
	assert.Equal(t, "1", evening.Entries[1].Id, "it still ran at the start of this evening")
	assert.Len(t, evening.Entries[1].Recorded, 1)
	assert.Equal(t, []Fault{{"error", "The robot was lost while it was enabled", 1, at(2)}, {"error", "CAN bus", 2, at(3)}},
		[]Fault{evening.Faults[1], evening.Faults[0]})
	assert.Equal(t, 9.8, evening.Battery.Volts)
	assert.Equal(t, 2, evening.Recordings)
	require.Len(t, evening.Notes, 1)
	assert.Equal(t, []Practised{{"Noa", 1}, {"", 1}}, evening.Practice)

	// The next day it is over: nobody knows how long the last enable went on.
	evening, err = NewEvening("2026-12-29", at(40+1440), told)
	require.NoError(t, err)
	assert.Equal(t, 121.0, evening.Driven)

	told.HasEvents, told.Team = false, 5987
	evening, err = NewEvening("2026-12-29", at(40), told)
	require.NoError(t, err)
	assert.True(t, evening.FromRecordings)
	assert.Equal(t, 1, evening.Enables)
}
