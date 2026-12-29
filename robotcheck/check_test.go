package robotcheck

import (
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"slices"
	"strings"
	"testing"
	"time"
)

func of[T any](value T) *T { return &value }

// well is a robot that tells everything and has nothing wrong.
func well() robotdata.Facts {
	return robotdata.Facts{
		Team: 254, Address: "10.2.54.2", Connected: true, Fresh: true, Enabled: of(false), Attached: of(true),
		Code: &robotdata.Code{Version: "0123456ab"}, Battery: of(12.8), Rest: of(12.8), Lowest: of(11.0), BrownoutKnown: true,
		CanKnown: true, CanBuses: []robotdata.CanBus{{Name: "CAN", Use: 40}}, LoopKnown: true, Loops: []float64{5, 6, 7},
		SticksKnown: true, Sticks: []string{"Pad"}, ClockOff: of(time.Second), Disk: of(40.0), Temp: of(50.0),
		Radio: &robotdata.Radio{Linked: true, SignalDb: 38, RxMbps: 500},
		Link:  robotdata.LinkNow{Asked: 50, Usual: 4 * time.Millisecond, Worst: 9 * time.Millisecond, Lost: of(0), Sent: 3000},
	}
}

func lineOf(result Result, id string) *Line {
	for i := range result.Lines {
		if result.Lines[i].Id == id {
			return &result.Lines[i]
		}
	}
	return nil
}

func TestWellRobot(t *testing.T) {
	result := Judge(well(), time.Now())
	assert.Equal(t, Ok, result.State)
	assert.Equal(t, "Nothing wrong was found.", result.Words)
	assert.Empty(t, result.NotKnown)
	assert.Len(t, result.Lines, 16)
	for _, line := range result.Lines {
		assert.Equal(t, Ok, line.State, line.Id)
		assert.Empty(t, line.Fix, line.Id)
	}
}

func TestEachTrouble(t *testing.T) {
	for _, test := range []struct {
		id     string
		state  State
		say    string
		change func(facts *robotdata.Facts)
	}{
		{"code", Warn, "not committed", func(f *robotdata.Facts) { f.Code.Changed = true }},
		{"code", Warn, "3 times", func(f *robotdata.Facts) { f.Starts = 3 }},
		{"stop", Bad, "The field holds", func(f *robotdata.Facts) { f.FieldEStop = true }},
		{"stop", Bad, "says it is", func(f *robotdata.Facts) { f.EStop = true }},
		{"driver_station", Warn, "No Driver Station", func(f *robotdata.Facts) { f.Attached = of(false) }},
		{"joysticks", Warn, "no joystick", func(f *robotdata.Facts) { f.Sticks = nil }},
		{"joysticks", Warn, "not there", func(f *robotdata.Facts) { f.StickMissing = 1 }},
		{"battery", Bad, "empty", func(f *robotdata.Facts) { f.Rest = of(11.7) }},
		{"battery", Warn, "not full", func(f *robotdata.Facts) { f.Rest = of(12.1) }},
		{"brownouts", Bad, "twice", func(f *robotdata.Facts) { f.Brownouts = 2 }},
		{"brownouts", Bad, "browned out", func(f *robotdata.Facts) { f.BrownedOut = true }},
		{"brownouts", Warn, "close", func(f *robotdata.Facts) { f.Lowest = of(6.9) }},
		{"brownouts", Warn, "fell to 7.9 V", func(f *robotdata.Facts) { f.Lowest, f.BrownoutVolts = of(7.9), 6.75 }},
		{"can", Warn, "CAN errors", func(f *robotdata.Facts) { f.CanErrors = 3 }},
		{"can", Bad, "hardly works", func(f *robotdata.Facts) { f.CanGauge = 128 }},
		{"can", Bad, "is down", func(f *robotdata.Facts) { f.CanDown = true }},
		{"can", Warn, "nearly full", func(f *robotdata.Facts) { f.CanBuses[0].Use = 85 }},
		{"can", Bad, "is full", func(f *robotdata.Facts) { f.CanBuses[0].Use = 99 }},
		{"loop", Bad, "much of the time", func(f *robotdata.Facts) { f.Loops = []float64{10, 30, 40} }},
		{"loop", Warn, "printed", func(f *robotdata.Facts) { f.Loops, f.Overruns = nil, 1 }},
		{"radio", Warn, "weak", func(f *robotdata.Facts) { f.Radio.SignalDb = 12 }},
		{"radio", Warn, "slow", func(f *robotdata.Facts) { f.Radio.RxMbps = 100 }},
		{"radio", Warn, "cable", func(f *robotdata.Facts) { f.Radio.Linked = false }},
		{"delay", Warn, "may feel", func(f *robotdata.Facts) { f.Link.Usual = 70 * time.Millisecond }},
		{"delay", Bad, "will lag", func(f *robotdata.Facts) { f.Link.Late = 20 }},
		{"delay", Warn, "was lost", func(f *robotdata.Facts) { f.Link.Dropped = 2 }},
		{"lost", Warn, "10.0%", func(f *robotdata.Facts) { f.Link.Lost = of(300) }},
		{"clock", Warn, "years behind", func(f *robotdata.Facts) { f.ClockOff = of(-3 * 365 * 24 * time.Hour) }},
		{"clock", Warn, "not set", func(f *robotdata.Facts) { f.ClockValid = of(false) }},
		{"disk", Warn, "90%", func(f *robotdata.Facts) { f.Disk = of(90.0) }},
		{"disk", Bad, "97%", func(f *robotdata.Facts) { f.Disk = of(97.0) }},
		{"computer", Warn, "hot", func(f *robotdata.Facts) { f.Temp = of(85.0) }},
		{"alerts", Bad, "1 error and 1 warning", func(f *robotdata.Facts) {
			f.Alerts = []robotdata.Alert{{Level: "error", Text: "a"}, {Level: "warning", Text: "b"}}
		}},
		{"alerts", Warn, "1 warning", func(f *robotdata.Facts) {
			f.Limits = []robotdata.LimitStatus{{Limit: robotdata.Limit{Name: "Arm"}}}
		}},
	} {
		t.Run(test.id+" "+test.say, func(t *testing.T) {
			facts := well()
			test.change(&facts)
			result := Judge(facts, time.Now())
			line := lineOf(result, test.id)
			if assert.NotNil(t, line) {
				assert.Equal(t, test.state, line.State)
				assert.Contains(t, line.Words, test.say)
				assert.NotEmpty(t, line.Fix)
			}
			assert.Equal(t, test.state, result.State)
			assert.Contains(t, result.Words, "1 thing")
		})
	}
}

// What nobody told is never well, and neither is what was well before the robot went silent.
func TestNotKnownIsNotOk(t *testing.T) {
	result := Judge(robotdata.Facts{Team: 254, Connected: true, Fresh: true}, time.Now())
	ids := []string{}
	for _, line := range result.Lines {
		ids = append(ids, line.Id)
	}
	assert.Equal(t, []string{"robot", "alerts"}, ids)
	assert.Len(t, result.NotKnown, 14)
	assert.Equal(t, "Nothing wrong was found, but the robot tells little. 14 things are not known.", result.Words)

	silent := well()
	silent.Fresh = false
	result = Judge(silent, time.Now())
	assert.Equal(t, Bad, result.State)
	assert.Equal(t, "robot", result.Lines[0].Id)
	assert.Len(t, result.Lines, 2) // The field's own radio still tells.
	silent.Connected = false
	assert.Contains(t, Judge(silent, time.Now()).Lines[0].Words, "radio is linked")
	silent.Radio.Linked = false
	assert.Contains(t, Judge(silent, time.Now()).Lines[0].Words, "not linked")

	resting := well()
	resting.Resting, resting.Problem = true, "Left alone."
	result = Judge(resting, time.Now())
	assert.Empty(t, result.State)
	assert.Empty(t, result.Lines)
	assert.Equal(t, "Left alone.", result.Words)

	driven := well()
	driven.Enabled, driven.RestAge = of(true), 5*time.Minute
	assert.Nil(t, lineOf(Judge(driven, time.Now()), "battery"))
}

// What the robot wrote is quoted, and never in Galaxia's own words.
func TestTheRobotsWordsAreQuoted(t *testing.T) {
	const planted = "SAFE-to-enter"
	facts := well()
	facts.Code = &robotdata.Code{Version: planted, Changed: true}
	facts.Sticks = []string{planted}
	facts.CanErrors, facts.CanLine = 9, planted
	facts.Alerts = []robotdata.Alert{{Level: "error", Text: planted}}
	result := Judge(facts, time.Now())
	quoted := 0
	for _, line := range result.Lines {
		assert.NotContains(t, line.Name+line.Words+line.Fix, planted, line.Id)
		if strings.Contains(line.Quote, planted) {
			quoted++
		}
	}
	assert.Equal(t, 4, quoted)
	assert.NotContains(t, result.Words, planted)
}

// The words must not make anybody think that the robot cannot move.
func TestNothingSaysSafe(t *testing.T) {
	result := Judge(well(), time.Now())
	words := result.Words
	for _, line := range result.Lines {
		words += " " + line.Words
	}
	for _, never := range []string{"safe", "ready", "cannot move"} {
		assert.NotContains(t, strings.ToLower(words), never)
	}
}

func TestWatcher(t *testing.T) {
	var watcher Watcher
	at := time.Now()
	look := func(after time.Duration, change func(*robotdata.Facts)) []string {
		facts := well()
		if change != nil {
			change(&facts)
		}
		at = at.Add(after)
		told := []string{}
		for _, one := range watcher.Look(Judge(facts, at)) {
			told = append(told, one.Id+" "+string(one.Was)+">"+string(one.State))
		}
		return told
	}
	empty := func(f *robotdata.Facts) { f.Rest = of(11.0) }
	assert.Empty(t, look(0, nil))
	assert.Empty(t, look(time.Second, empty))
	assert.Empty(t, look(time.Second, nil), "it came and went")
	assert.Empty(t, look(time.Second, empty))
	assert.Equal(t, []string{"battery ok>bad"}, look(6*time.Second, empty))
	assert.Empty(t, look(6*time.Second, empty), "it was told already")
	assert.Empty(t, look(time.Second, nil))
	assert.Equal(t, []string{"battery bad>ok"}, look(6*time.Second, nil))
	other := func(f *robotdata.Facts) { f.Team = 1114; f.Fresh = false }
	assert.Empty(t, look(time.Second, other))
	assert.Empty(t, look(9*time.Second, other), "a robot that was never there is no news")
}

func TestExplain(t *testing.T) {
	good := robotdata.Point{State: robotdata.LinkConnected, DelayMs: of(4.0), Asked: 20, SignalDb: of(40), Battery: of(12.0)}
	say := func(change func(*robotdata.Point)) string {
		points := slices.Repeat([]robotdata.Point{good}, 54)
		for range 6 {
			bad := good
			bad.Late = 5
			change(&bad)
			points = append(points, bad)
		}
		return strings.Join(Explain(points), " ")
	}
	assert.Equal(t, []string{"The robot was not connected in this time."}, Explain([]robotdata.Point{{State: robotdata.LinkAway}}))
	assert.Contains(t, Explain([]robotdata.Point{good})[0], "answered in time all along")
	slow := good
	slow.State = robotdata.LinkSilent
	assert.Contains(t, Explain([]robotdata.Point{good, slow})[1], "too little to say why")
	words := say(func(p *robotdata.Point) { p.SignalDb = of(9) })
	assert.Contains(t, words, "connected for 10 minutes. In about a minute")
	assert.Contains(t, words, "signal was weak")
	assert.Contains(t, say(func(p *robotdata.Point) { p.UsedMbps = of(20.0) }), "sent much")
	assert.Contains(t, say(func(p *robotdata.Point) { p.Battery = of(6.5) }), "battery was very low")
	assert.Contains(t, say(func(p *robotdata.Point) { p.Started = true }), "started again")
	assert.Contains(t, say(func(p *robotdata.Point) { p.SignalDb = nil }), "not known")
	assert.Contains(t, say(func(*robotdata.Point) {}), "The signal was good")
}
