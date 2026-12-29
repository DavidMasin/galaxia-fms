package codejournal

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// played is a robot whose program starts, runs and loses its connection as a test says.
type played struct {
	now       time.Time
	connected bool
	heard     time.Time
	started   time.Time // When the oldest value was set; zero without any value.
	code      *robotdata.Code
	texts     map[string]string
	holder    *robotdata.Holder
}

func (robot *played) Status() robotdata.Status {
	age := robot.now.Sub(robot.heard).Seconds()
	return robotdata.Status{Team: 5987, Connected: robot.connected, Age: &age, Code: robot.code, Holder: robot.holder}
}

func (robot *played) Values(string, []string, int) ([]robotdata.ValueNow, int) {
	values := []robotdata.ValueNow{}
	if !robot.started.IsZero() {
		values = append(values, robotdata.ValueNow{Name: "/a", Value: 1.0, Age: robot.now.Sub(robot.started).Seconds()})
	}
	for name, text := range robot.texts {
		values = append(values, robotdata.ValueNow{Name: name, Value: text})
	}
	return values, len(values)
}

func newPlayed(t *testing.T) (*played, *Journal) {
	robot := &played{now: time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)}
	journal := New(filepath.Join(t.TempDir(), "code", "journal.json"), robot, bus.New(10))
	journal.now = func() time.Time { return robot.now }
	return robot, journal
}

// run lets time pass, a second at a time.
func (robot *played) run(journal *Journal, seconds int) {
	for range seconds {
		robot.now = robot.now.Add(time.Second)
		if robot.connected {
			robot.heard = robot.now
		}
		journal.look()
	}
}

func code(version string, changed bool, built string) *robotdata.Code {
	return &robotdata.Code{Version: version, Changed: changed, Built: built}
}

func TestStartsAndBreaks(t *testing.T) {
	robot, journal := newPlayed(t)
	robot.run(journal, 10)
	starts, running := journal.Starts()
	assert.Empty(t, starts)
	assert.Empty(t, running)

	// A program that says nothing of its build, reached a minute after it started.
	robot.started, robot.connected = robot.now.Add(-time.Minute), true
	began := robot.started
	robot.run(journal, 4)
	starts, _ = journal.Starts()
	assert.Empty(t, starts, "it has not had the time to say what it is")
	robot.run(journal, 10)
	starts, running = journal.Starts()
	require.Len(t, starts, 1)
	assert.Equal(t, starts[0].Id, running)
	assert.WithinDuration(t, began, starts[0].At, 0)

	// The radio was away. The values are older than that, so it is the same program.
	robot.connected = false
	robot.run(journal, 30)
	_, running = journal.Starts()
	assert.Empty(t, running)
	robot.connected = true
	robot.run(journal, 10)
	starts, running = journal.Starts()
	assert.Len(t, starts, 1)
	assert.Equal(t, starts[0].Id, running)

	// It started again, on a robot controller whose clock went on.
	robot.connected = false
	robot.run(journal, 4)
	robot.started, robot.connected = robot.now.Add(-time.Second), true
	robot.run(journal, 10)
	starts, running = journal.Starts()
	require.Len(t, starts, 2)
	assert.Equal(t, starts[1].Id, running)
	assert.WithinDuration(t, robot.started, starts[1].At, 0)

	// Galaxia was closed and opened: the same program is no new start, and what is known stays known.
	journal.mutex.Lock()
	require.NoError(t, journal.save())
	journal.mutex.Unlock()
	again := New(journal.path, robot, bus.New(10))
	again.now = journal.now
	robot.run(again, 10)
	starts, running = again.Starts()
	assert.Len(t, starts, 2)
	assert.Equal(t, starts[1].Id, running)

	// While it was closed, the program started again.
	again = New(journal.path, robot, bus.New(10))
	again.now = journal.now
	robot.started = robot.now.Add(5 * time.Second)
	robot.now = robot.now.Add(time.Minute)
	robot.run(again, 10)
	starts, _ = again.Starts()
	assert.Len(t, starts, 3)
}

func TestClockThatBeganAnew(t *testing.T) {
	robot, journal := newPlayed(t)
	robot.connected = true // It has no values at all.
	robot.run(journal, 10)
	robot.connected = false
	robot.run(journal, 4)
	robot.connected = true
	robot.run(journal, 10)
	starts, _ := journal.Starts()
	assert.Len(t, starts, 1, "nothing says that it started again")

	robot.connected = false
	robot.run(journal, 4)
	robot.connected = true
	journal.heardOf(connectEvent)
	robot.run(journal, 3)
	journal.heardOf(startEvent)
	robot.run(journal, 10)
	starts, _ = journal.Starts()
	assert.Len(t, starts, 2)

	// Told of late, it still counts, and once.
	robot.connected = false
	robot.run(journal, 4)
	robot.connected = true
	robot.run(journal, 8)
	journal.heardOf(startEvent)
	robot.run(journal, 3)
	journal.heardOf(startEvent)
	robot.run(journal, 3)
	starts, running := journal.Starts()
	require.Len(t, starts, 3)
	assert.Equal(t, starts[2].Id, running)
}

func TestWhatTheProgramSays(t *testing.T) {
	robot, journal := newPlayed(t)
	robot.connected, robot.started = true, robot.now
	robot.holder = &robotdata.Holder{Name: "Dana"}
	robot.run(journal, 10)
	// It says what it is late, which is no start.
	robot.code = code("aaaaaaaaa", false, "18:00")
	robot.texts = map[string]string{"/Galaxia/Code/BuiltOn": "DANA-LAPTOP", "/Galaxia/Code/BuiltBy": "dana",
		"/Galaxia/Code/GitMessage": "Tune the arm\nmore"}
	robot.run(journal, 2)
	starts, _ := journal.Starts()
	require.Len(t, starts, 1)
	assert.Equal(t, Build{Code: *robot.code, Message: "Tune the arm", By: "dana", On: "DANA-LAPTOP"}, starts[0].Build)
	assert.Equal(t, "Dana", starts[0].Holder)

	// It says that it is other code and never went away, as simulated robots do. One that says so all the time makes few entries.
	robot.code = code("ccccccccc", false, "18:05")
	robot.run(journal, 6)
	starts, running := journal.Starts()
	require.Len(t, starts, 2)
	assert.Equal(t, starts[1].Id, running)
	for i := range 60 {
		robot.code = code(fmt.Sprint(i/2), false, "")
		robot.run(journal, 1)
	}
	starts, _ = journal.Starts()
	assert.LessOrEqual(t, len(starts), 14)
	journal.kept.Starts = journal.kept.Starts[:1]

	// Other code, though its values seem old.
	robot.connected = false
	robot.run(journal, 4)
	robot.connected, robot.code = true, code("bbbbbbbbb", false, "18:10")
	robot.run(journal, 10)
	starts, _ = journal.Starts()
	require.Len(t, starts, 2)
	assert.Equal(t, "bbbbbbbbb", starts[1].Build.Version)
	assert.Equal(t, starts[1].Connected, starts[1].At, "not before the last one was heard")

	require.NoError(t, journal.Annotate(starts[1].Id, "  tuned the arm ", "Dana"))
	assert.ErrorIs(t, journal.Annotate("20200101-000000", "x", ""), ErrNoEntry)
	starts, _ = New(journal.path, robot, bus.New(10)).Starts()
	assert.Equal(t, "tuned the arm", starts[1].Note)
	assert.Equal(t, "Dana", starts[1].NoteBy)

	journal.Computers = func(context.Context) ([]string, error) { return nil, nil }
	journal.askComputers(t.Context(), starts[1].Id)
	starts, _ = journal.Starts()
	assert.Equal(t, []string{}, starts[1].Computers, "nobody was there, which is known")
	assert.Nil(t, starts[0].Computers)
}

func TestDamagedFileIsKept(t *testing.T) {
	robot, journal := newPlayed(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(journal.path), 0o755))
	require.NoError(t, os.WriteFile(journal.path, []byte(`{"starts": [`), 0o644))
	starts, _ := New(journal.path, robot, bus.New(10)).Starts()
	assert.Empty(t, starts)
	files, err := filepath.Glob(journal.path + ".damaged-*")
	require.NoError(t, err)
	assert.Len(t, files, 1)
}

func TestSameCode(t *testing.T) {
	for _, test := range []struct {
		name        string
		a, b        *robotdata.Code
		same, known bool
	}{
		{"nothing said", code("", false, ""), code("", false, ""), false, false},
		{"one says", code("a", false, "1"), code("", false, ""), false, false},
		{"one commit built twice", code("a", false, "1"), code("a", false, "2"), true, true},
		{"other commit", code("a", false, "1"), code("b", false, "1"), false, true},
		{"changed since", code("a", false, "1"), code("a", true, "2"), false, true},
		{"changed, one build", code("a", true, "1"), code("a", true, "1"), true, true},
		{"changed, two builds", code("a", true, "1"), code("a", true, "2"), false, true},
		{"changed, no time", code("a", true, ""), code("a", true, ""), false, false},
		{"only times", code("", false, "1"), code("", false, "2"), false, true},
	} {
		same, known := SameCode(Build{Code: *test.a}, Build{Code: *test.b})
		assert.Equal(t, test.same, same, test.name)
		assert.Equal(t, test.known, known, test.name)
	}
}

func TestEntries(t *testing.T) {
	at := func(minutes float64) time.Time {
		return time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC).Add(time.Duration(minutes * float64(time.Minute)))
	}
	start := func(id string, minutes float64, code *robotdata.Code) Start {
		return Start{Id: id, Team: 5987, At: at(minutes), Connected: at(minutes), Build: Build{Code: *code}}
	}
	a, b, none := code("a", false, ""), code("b", false, ""), code("", false, "")
	other := start("other", 25, a)
	other.Team = 254
	low := 11.2
	recording := func(id string, minutes float64, run string) robotdata.Recording {
		return robotdata.Recording{Id: id, Team: 5987, Started: at(minutes), Seconds: 20, BatteryLow: &low,
			Modes: []robotdata.ModeChange{{Mode: "auto", At: 0}, {Mode: "disabled", At: 5}, {Mode: "teleop", At: 6}},
			Run:   run, Runs: []string{run}, Driver: "Noa"}
	}
	entries := Entries(
		[]Start{start("1", 0, a), start("2", 10, a), start("3", 20, b), other, start("4", 30, a), start("5", 40, none)}, "5",
		[]robotdata.Recording{recording("r1", -5, "1"), recording("r2", 12, "2"), recording("r3", 21, "3"),
			recording("r4", 19.99, "3"), recording("r5", 45, "4")},
	)
	ids, kinds := []string{}, []string{}
	for _, entry := range entries {
		ids, kinds = append(ids, entry.Id), append(kinds, entry.Kind)
	}
	assert.Equal(t, []string{"5", "4", "other", "3", "1"}, ids)
	assert.Equal(t, []string{KindUnknown, KindNew, KindFirst, KindNew, KindFirst}, kinds)
	assert.True(t, entries[0].Running)
	assert.Equal(t, "/robot/recordings/r5?with=r3", entries[0].Compare, "nothing was recorded with the code between")
	assert.Empty(t, entries[1].Compare)
	assert.Equal(t, "1", entries[1].SameAs)
	assert.Equal(t, "/robot/recordings/r3?with=r2", entries[3].Compare)
	assert.Equal(t, []RunOf{{"3", "Noa"}}, entries[3].Runs)
	assert.Equal(t, 38.0, entries[3].Driven, "r4 began just before the connection was noted")
	assert.Len(t, entries[4].Starts, 2)
	assert.Len(t, entries[4].Recorded, 1, "r1 was before anything known")
	assert.Equal(t, 11.2, *entries[4].Battery)
}

// A program that crashes over and over does not fill the disk, and does not push out what people wrote.
func TestOnlySoManyStarts(t *testing.T) {
	robot, journal := newPlayed(t)
	for i := range mostStarts {
		journal.kept.Starts = append(journal.kept.Starts, &Start{Id: fmt.Sprint(i), Team: 5987,
			Connected: robot.now.Add(time.Duration(i-mostStarts) * time.Hour)})
	}
	journal.kept.Starts[0].Note = "tuned the arm"
	robot.connected, robot.started = true, robot.now
	robot.run(journal, 10)
	starts, running := journal.Starts()
	assert.Len(t, starts, mostStarts)
	assert.Equal(t, []string{"0", "2"}, []string{starts[0].Id, starts[1].Id})
	assert.Equal(t, starts[mostStarts-1].Id, running)

	// Now it crashes all the time: those take each other's place and no older one's.
	for range 20 {
		robot.connected = false
		robot.run(journal, 4)
		robot.connected, robot.started = true, robot.now
		robot.run(journal, 8)
	}
	starts, running = journal.Starts()
	assert.Len(t, starts, mostStarts)
	assert.Equal(t, []string{"0", "2"}, []string{starts[0].Id, starts[1].Id})
	assert.Equal(t, starts[mostStarts-1].Id, running)
	info, err := os.Stat(journal.path)
	require.NoError(t, err)
	assert.Less(t, info.Size(), int64(4<<20))
}
