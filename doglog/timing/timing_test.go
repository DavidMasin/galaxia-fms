package timing

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var evening = time.Date(2027, 1, 5, 18, 30, 0, 0, time.UTC)

func after0(value float64) time.Time { return evening.Add(seconds(value)) }

func TestOffsets(t *testing.T) {
	films := []Film{{File: "front.mp4", StartsAt: -2.95, Seconds: 60}, {File: "front_2.mp4", StartsAt: 40.5, Seconds: 20, Checked: true}}
	robot := Robot{Id: "a", StartUs: 500e6, Started: after0(-0.1), WithinMs: 2}
	recording := Recording{Started: evening, Seconds: 60, ClockMs: 3, Robots: []Robot{robot}, Films: films}

	plan := LineUp(recording)
	assert.Equal(t, after0(-3), plan.Zero)
	assert.Equal(t, int64(500e6-2.9e6), plan.ZeroUs)
	assert.Equal(t, Offset{Seconds: -0.05, WithinMs: 48, Sure: true}, plan.Film("front.mp4"))
	assert.Equal(t, Offset{Seconds: -43.5, WithinMs: 46, Sure: true, Checked: true}, plan.Film("front_2.mp4"))
	assert.False(t, plan.Film("side.mp4").Sure)

	early := recording
	early.Robots = []Robot{{Id: "a", StartUs: 500e6, Started: after0(-12), WithinMs: 2}}
	assert.Equal(t, after0(-12), LineUp(early).Zero, "a robot that was enabled before the film")
	early.Robots[0].Started = after0(-500)
	assert.Equal(t, after0(-30), LineUp(early).Zero, "but not all of what it did before")

	clip := recording
	clip.Clip = true
	assert.Equal(t, evening, LineUp(clip).Zero)

	for name, change := range map[string]func(*Recording){
		"The clocks of this computer":   func(one *Recording) { one.ClockUnknown = true },
		"The FMS is from before":        func(one *Recording) { one.Robots = []Robot{{Id: "a", StartUs: 5e6, Started: evening}} },
		"The clocks could only be comp": func(one *Recording) { one.ClockMs = 400 },
	} {
		guess := recording
		change(&guess)
		offset := LineUp(guess).Film("front.mp4")
		assert.False(t, offset.Sure)
		assert.Contains(t, offset.Why, name)
		assert.Equal(t, -0.05, offset.Seconds, "a guess is told too")
	}
	recording.Robots = nil
	assert.Equal(t, -0.05, LineUp(recording).Film("front.mp4").Seconds, "a film has its offset before there is a log")
}

// written is a log with values of one name, as [when in seconds, text], and one that was set at its beginning.
func written(startUs int64, values ...any) []byte {
	var log bytes.Buffer
	writer := newLogWriter(&log)
	writer.write(writer.entry(entry{"NT:/Set", "string", ""}, 0), startUs, []byte("held"))
	id := writer.entry(entry{"NT:/Value", "string", ""}, 0)
	for i := 0; i < len(values); i += 2 {
		writer.write(id, int64(values[i].(float64)*1e6), []byte(values[i+1].(string)))
	}
	_ = writer.to.Flush()
	return log.Bytes()
}

type value struct {
	seconds    float64
	name, text string
}

func read(t *testing.T, log []byte) (found []value) {
	reader, err := newLogReader(bytes.NewReader(log))
	require.NoError(t, err)
	names := map[uint32]string{}
	for {
		one, err := reader.next()
		if errors.Is(err, io.EOF) {
			return found
		}
		require.NoError(t, err)
		if one.entry == 0 {
			if id, begun, ok := started(one.payload); ok {
				names[id] = begun.name
			}
			continue
		}
		found = append(found, value{float64(one.atUs) / 1e6, names[one.entry], string(one.payload)})
	}
}

func joined(t *testing.T, plan Plan, logs map[string][]byte) []value {
	var log bytes.Buffer
	require.NoError(t, plan.Join(&log, func(robot string) (io.ReadCloser, error) {
		if data, ok := logs[robot]; ok {
			return io.NopCloser(bytes.NewReader(data)), nil
		}
		return nil, os.ErrNotExist
	}))
	start, err := Start(bytes.NewReader(log.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, plan.ZeroUs, start, "Studio counts from there")
	found := read(t, log.Bytes())
	assert.Equal(t, "systemTime", found[0].name)
	return found[1:]
}

func TestJoin(t *testing.T) {
	recording := Recording{Started: evening, Seconds: 60, Robots: []Robot{
		{Id: "b", StartUs: 530e6, Started: after0(30.004), WithinMs: 9}, // The same run of the program, a little off.
		{Id: "a", StartUs: 500e6, Started: evening, WithinMs: 2},
	}}
	plan := LineUp(recording)
	logs := map[string][]byte{
		"a": written(500e6, 501.5, "one", 509.0, "two", 531.0, "after the next one began"),
		"b": written(530e6, 535.0, "three", 900.0, "long after the film"),
	}
	assert.Equal(t, []value{{500, "NT:/Set", "held"}, {501.5, "NT:/Value", "one"}, {509, "NT:/Value", "two"},
		{530, "NT:/Set", "held"}, {535, "NT:/Value", "three"}}, joined(t, plan, logs))

	delete(logs, "a")
	assert.Len(t, joined(t, plan, logs), 2, "one that is gone is left out, and zero stays where it was")
	var log bytes.Buffer
	missing := func(string) (io.ReadCloser, error) { return nil, os.ErrNotExist }
	assert.ErrorIs(t, plan.Join(&log, missing), ErrNoLog)
	assert.Zero(t, log.Len())
	odd := func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("no log at all")), nil }
	assert.Error(t, plan.Join(&log, odd))
}

func TestJoinWhenTheProgramStartedAgain(t *testing.T) {
	plan := LineUp(Recording{Started: evening, Seconds: 60, Robots: []Robot{
		{Id: "a", StartUs: 500e6, Started: evening, WithinMs: 2},
		{Id: "b", StartUs: 4e6, Started: after0(30), WithinMs: 2},
	}})
	require.Len(t, plan.Parts, 2)
	assert.True(t, plan.Parts[1].Restarted)
	found := joined(t, plan, map[string][]byte{"a": written(500e6, 501.0, "one"), "b": written(4e6, 6.0, "two")})
	assert.Equal(t, []value{{500, "NT:/Set", "held"}, {501, "NT:/Value", "one"},
		{530, "/Galaxia/Clock", "The robot's program started again. Its own clock from here on is this one -526.000000 seconds."},
		{530, "NT:/Set", "held"}, {532, "NT:/Value", "two"}}, found)
}

// The robot was enabled a second after its program started: the log begins before the program's clock was at zero.
func TestJoinOfAYoungProgram(t *testing.T) {
	plan := LineUp(Recording{Started: evening, Seconds: 20, Robots: []Robot{{Id: "a", StartUs: 1e6, Started: evening, WithinMs: 2}}})
	assert.GreaterOrEqual(t, plan.ZeroUs, int64(0))
	found := joined(t, plan, map[string][]byte{"a": written(1e6, 1.5, "one")})
	assert.Equal(t, []value{{3, "NT:/Set", "held"}, {3.5, "NT:/Value", "one"}}, found, "moved by whole seconds")
}

func TestJoinOfAClip(t *testing.T) {
	plan := LineUp(Recording{Started: evening, Seconds: 10, Clip: true,
		Robots: []Robot{{Id: "a", StartUs: 500e6, Started: after0(-20), WithinMs: 2}}})
	found := joined(t, plan, map[string][]byte{"a": written(500e6, 510.0, "before", 519.0, "now", 525.0, "in it", 531.0, "after")})
	assert.Equal(t, []value{{520, "NT:/Set", "held"}, {520, "NT:/Value", "now"}, {525, "NT:/Value", "in it"}}, found)
}

func TestStart(t *testing.T) {
	start, err := Start(bytes.NewReader(written(100e6, 105.0, "one", 90.0, "told late", 120.0, "last")))
	require.NoError(t, err)
	assert.Equal(t, int64(90e6), start, "the earliest value, wherever it is, and no record that begins an entry")
	_, err = Start(strings.NewReader("WPILOG"))
	assert.Error(t, err)
	var empty bytes.Buffer
	require.NoError(t, newLogWriter(&empty).to.Flush())
	_, err = Start(&empty)
	assert.Error(t, err)
}
