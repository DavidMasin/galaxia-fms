package web

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"testing"
	"time"
)

// noticeTest looks at made-up things for some time. The feed has a clock of its own, so times between notices are not
// tried here but in package notices.
type noticeTest struct {
	*noticeSources
	t   *testing.T
	now time.Time
}

func newNoticeTest(t *testing.T) *noticeTest {
	feed := notices.New(filepath.Join(t.TempDir(), "notices.json"))
	return &noticeTest{newNoticeSources(feed), t, time.Now()}
}

func (test *noticeTest) look(length time.Duration, look func(now time.Time)) {
	for end := test.now.Add(length); !test.now.After(end); test.now = test.now.Add(noticeLookEvery) {
		look(test.now)
	}
}

// is gives the notice about something while it is so.
func (test *noticeTest) is(key string) *notices.Notice {
	for _, notice := range test.feed.List() {
		if notice.Key == key && notice.OverAt == nil {
			return &notice
		}
	}
	return nil
}

func robotSays(volts float64, enabled bool) robotdata.Status {
	return robotdata.Status{Team: 9999, Connected: true, Battery: &volts, Enabled: &enabled}
}

func TestNoticeOfALowBattery(t *testing.T) {
	for _, one := range []struct {
		name    string
		volts   float64
		enabled bool
		length  time.Duration
		low     bool
	}{
		{"full", 12.8, false, time.Minute, false},
		{"low at rest", 11.5, false, time.Minute, true},
		{"low for a moment", 11.5, false, 20 * time.Second, false},
		{"driving", 10.5, true, time.Minute, false},
		{"low while driving", 8, true, 15 * time.Second, true},
		{"on a USB cable", 4.7, false, time.Minute, false},
	} {
		t.Run(one.name, func(t *testing.T) {
			test := newNoticeTest(t)
			test.look(one.length, func(now time.Time) { test.robotStatus(robotSays(one.volts, one.enabled), now) })
			assert.Equal(t, one.low, test.is("robot.battery") != nil)
			if one.low {
				// Between the two it is still low; a changed battery is not.
				test.look(time.Minute, func(now time.Time) { test.robotStatus(robotSays(12.1, false), now) })
				assert.NotNil(t, test.is("robot.battery"))
				test.look(time.Minute, func(now time.Time) { test.robotStatus(robotSays(12.7, false), now) })
				assert.Nil(t, test.is("robot.battery"))
			}
		})
	}
}

func TestNoticeOfTheBatteryAdvice(t *testing.T) {
	test := newNoticeTest(t)
	test.batteryAdvice("nonsense")
	assert.False(t, test.batteryAdvised)
	test.batteryAdvice(map[string]any{"team": 9999, "level": "change", "words": "Take battery 3."})
	require.NotNil(t, test.is("robot.battery"))
	assert.Equal(t, "Take battery 3.", test.is("robot.battery").Text)
	test.batteryAdvice(map[string]any{"team": 9999, "level": "", "words": ""})
	test.look(time.Minute, func(now time.Time) { test.robotStatus(robotSays(11, false), now) })
	assert.Nil(t, test.is("robot.battery"), "one part says it, not two")
}

func TestNoticeOfALostRobot(t *testing.T) {
	gone := robotdata.Status{Team: 9999}
	for _, enabled := range []bool{false, true} {
		test := newNoticeTest(t)
		test.look(time.Minute, func(now time.Time) { test.robotStatus(gone, now) })
		assert.Nil(t, test.is("robot.lost"), "it was never there")
		test.look(time.Minute, func(now time.Time) { test.robotStatus(robotSays(12.5, enabled), now) })
		test.look(10*time.Second, func(now time.Time) { test.robotStatus(gone, now) })
		assert.Nil(t, test.is("robot.lost"), "new code takes a moment")
		test.look(20*time.Second, func(now time.Time) { test.robotStatus(gone, now) })
		notice := test.is("robot.lost")
		require.NotNil(t, notice)
		// Nothing says that it is stopped, as nobody knows.
		assert.NotContains(t, notice.Text, "stopped")
		if enabled {
			assert.Equal(t, notices.Problem, notice.Level)
			assert.Contains(t, notice.Text, "may still be")
		} else {
			assert.Equal(t, notices.Info, notice.Level)
		}
		test.robotStatus(robotSays(12.5, false), test.now)
		assert.Nil(t, test.is("robot.lost"))

		// A match leaves the robots alone, and another robot is not this one.
		for _, other := range []robotdata.Status{{Team: 9999, Resting: true}, {Team: 9998}} {
			test.look(time.Minute, func(now time.Time) { test.robotStatus(other, now) })
			assert.Nil(t, test.is("robot.lost"))
		}
	}
}

func TestNoticeOfRobotCode(t *testing.T) {
	test := newNoticeTest(t)
	status := robotSays(12.5, false)
	status.Alerts = []robotdata.Alert{{Level: "error", Text: "Arm: no encoder"}, {Level: "warning", Text: "Warm"}}
	status.Limits = []robotdata.LimitStatus{
		{Limit: robotdata.Limit{Name: "Motor heat"}, Over: true}, {Limit: robotdata.Limit{Name: "Speed"}},
	}
	test.robotStatus(status, test.now)
	first := test.is("robot.errors")
	require.NotNil(t, first)
	assert.Equal(t, "Arm: no encoder", first.Text)
	assert.Equal(t, "Motor heat", test.is("robot.limits").Text)

	// One more is told, but not at once.
	status.Alerts = append(status.Alerts, robotdata.Alert{Level: "error", Text: "Wrist: no encoder"})
	test.robotStatus(status, test.now.Add(noticeLookEvery))
	assert.Equal(t, first.Id, test.is("robot.errors").Id)
	assert.Equal(t, "Arm: no encoder and Wrist: no encoder", test.is("robot.errors").Text)
	test.robotStatus(status, test.now.Add(groupPause))
	second := test.is("robot.errors")
	assert.Greater(t, second.Id, first.Id)
	// New code without the one, then the other again: nothing new.
	test.robotStatus(robotdata.Status{Team: 9999}, test.now.Add(2*groupPause))
	assert.Nil(t, test.is("robot.errors"))
	test.robotStatus(status, test.now.Add(3*groupPause))
	assert.Equal(t, second.Id, test.is("robot.errors").Id)
}

func TestNoticeOfDevices(t *testing.T) {
	test := newNoticeTest(t)
	info := func(name string, online bool) device.Info {
		one := device.Info{ID: name, Name: name, State: model.DeviceApproved, Online: online}
		if !online {
			one.Health.Items = []device.HealthItem{{Level: device.HealthProblem, Code: "offline"}}
		}
		return one
	}
	look := func(length time.Duration, devices ...device.Info) {
		test.look(length, func(now time.Time) { test.devices(devices, now) })
	}
	look(time.Minute, info("Gate", false), info("Lamp", true), info("Stop", true))
	assert.Nil(t, test.is("devices.quiet"), "it was not there this evening")
	look(10*time.Second, info("Gate", false), info("Lamp", false), info("Stop", true))
	assert.Nil(t, test.is("devices.quiet"))
	look(20*time.Second, info("Gate", false), info("Lamp", false), info("Stop", true))
	require.NotNil(t, test.is("devices.quiet"))
	assert.Equal(t, "A field device went quiet", test.is("devices.quiet").Title)
	id := test.is("devices.quiet").Id
	look(time.Minute, info("Gate", false), info("Lamp", false), info("Stop", false))
	assert.Equal(t, "2 field devices went quiet", test.is("devices.quiet").Title)
	assert.Greater(t, test.is("devices.quiet").Id, id)

	broken := info("Stop", true)
	broken.Faults = []device.Fault{{Device: "Stop", Binding: "b", Reason: "it disconnected"}}
	look(0, info("Lamp", true), broken)
	assert.Nil(t, test.is("devices.quiet"))
	assert.Equal(t, "Stop: it disconnected", test.is("devices.fault").Text)
	look(0)
	assert.Nil(t, test.is("devices.fault"))
}

func TestNoticeOfComputers(t *testing.T) {
	test := newNoticeTest(t)
	waiting := fieldctl.WaitingComputer{Key: "k1", Name: "Dana's laptop", Code: "ABCD-EFGH"}
	test.computers(fieldctl.RobotComputers{Waiting: []fieldctl.WaitingComputer{waiting}}, test.now)
	notice := test.is("computers.waiting")
	require.NotNil(t, notice)
	assert.NotContains(t, notice.Title+notice.Text, "Dana", "A computer names itself.")
	assert.NotContains(t, notice.Text, waiting.Code)
	test.computers(fieldctl.RobotComputers{}, test.now)
	assert.Nil(t, test.is("computers.waiting"))

	ends := func(in time.Duration, here bool) fieldctl.RobotComputers {
		until := test.now.Add(in).UTC().Format(time.RFC3339)
		return fieldctl.RobotComputers{Computers: []fieldctl.ComputerAtRobot{
			{Key: "k1", Name: "Dana's laptop", Here: here, Until: &until}, {Key: "k2", Name: "For good", Here: true},
		}}
	}
	for _, one := range []struct {
		in   time.Duration
		here bool
		told bool
	}{{time.Hour, true, false}, {5 * time.Minute, false, false}, {5 * time.Minute, true, true}, {time.Hour, true, false}} {
		test.computers(ends(one.in, one.here), test.now)
		assert.Equal(t, one.told, test.is("access.ends.k1") != nil)
	}
}

// A computer that asks with another key all evening is told more and more seldom.
func TestNoticeOfAComputerThatKeepsAsking(t *testing.T) {
	test := newNoticeTest(t)
	told, last := 0, int64(0)
	asks := func(at time.Duration, key string) {
		waiting := []fieldctl.WaitingComputer{{Key: key}}
		test.computers(fieldctl.RobotComputers{Waiting: waiting}, test.now.Add(at))
		if id := test.is("computers.waiting").Id; id != last {
			told, last = told+1, id
		}
	}
	for at := time.Duration(0); at < 2*time.Hour; at += groupPause {
		asks(at, at.String())
	}
	assert.Less(t, told, 15)
	before := told
	asks(3*time.Hour, "another")
	assert.Equal(t, before+1, told)
}

func TestNoticeOfTheFieldAppAndTheDisk(t *testing.T) {
	test := newNoticeTest(t)
	app := func(off bool) {
		test.look(30*time.Second, func(now time.Time) { test.fieldApp(off, now) })
	}
	app(true)
	assert.Nil(t, test.is("field_app"), "a field without the field app")
	app(false)
	app(true)
	assert.NotNil(t, test.is("field_app"))
	app(false)
	assert.Nil(t, test.is("field_app"))

	test.disk("0.2 GB left.")
	assert.Equal(t, "0.2 GB left.", test.is("disk").Text)
	test.disk("")
	assert.Nil(t, test.is("disk"))
}
