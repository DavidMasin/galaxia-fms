package automation

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

var testStations = []string{"R1", "R2", "R3", "B1", "B2", "B3"}

// testManifest is a device with one of everything the tests need.
func testManifest() *device.Manifest {
	in := func(id, channelType string) *device.Channel {
		return &device.Channel{ID: id, Dir: device.DirIn, Type: channelType}
	}
	out := func(id, channelType string) *device.Channel {
		return &device.Channel{ID: id, Dir: device.DirOut, Type: channelType}
	}
	motor := out("motor", device.TypeRelay)
	motor.Moving = true
	strip := out("strip", device.TypeLEDStrip)
	strip.Pixels = 10
	stop := in("stop", device.TypeDigital)
	stop.Safety = true
	maximum := 100.0
	level := in("level", device.TypeAnalog)
	level.Max = &maximum
	return &device.Manifest{Proto: 1, ID: "box", Name: "Box", Channels: []*device.Channel{
		in("button", device.TypeDigital), in("home", device.TypeDigital), in("balls", device.TypeCounter), level,
		in("tag", device.TypeText), stop, out("lamp", device.TypeDigital), out("dimmer", device.TypePWM), motor, strip,
		out("screen", device.TypeDisplay), out("speaker", device.TypeSound),
	}}
}

func dryRunOf(t *testing.T, config string, script ...ScriptItem) *DryResult {
	t.Helper()
	parsed, err := ParseConfig([]byte(config))
	require.Nil(t, err)
	result, err := DryRun{
		Game: model.TestGame("ball-count"), Stations: testStations, Config: parsed, Script: script,
		Manifests: map[string]*device.Manifest{"box": testManifest()},
	}.Run()
	require.Nil(t, err)
	return result
}

// on returns when an output was on, as "from-to" in seconds.
func (result *DryResult) on(output string) [][2]float64 {
	var spans [][2]float64
	for _, track := range result.Outputs {
		if track.Output == "box/"+output {
			for _, span := range track.Spans {
				if span.On {
					spans = append(spans, [2]float64{span.From, span.To})
				}
			}
		}
	}
	return spans
}

func (result *DryResult) text() string {
	var lines []string
	for _, event := range result.Events {
		lines = append(lines, event.Kind+": "+event.Name+" "+event.Text)
	}
	return strings.Join(lines, "\n")
}

func TestStepsFollowEachOther(t *testing.T) {
	result := dryRunOf(t, `
automations:
  - id: start
    name: Start show
    when: { event: match.start }
    steps:
      - { output: box/lamp, level: "1", for: 2 }
      - { output: box/dimmer, level: "0.5", for: 1, together: true }
      - { wait: true, for: 1 }
      - { sound: start }
      - { output: box/speaker, play: fanfare }
      - { output: box/lamp, level: "1", for: 0.5 }
      - { say: "All done" }
`)
	assert.Empty(t, result.Problems)
	assert.Equal(t, [][2]float64{{0, 2}, {3, 3.5}}, result.on("lamp"))
	assert.Equal(t, [][2]float64{{0, 1}}, result.on("dimmer"))
	assert.Contains(t, result.text(), "sound:  start")
	assert.Contains(t, result.text(), "sound: Box, speaker fanfare")
	assert.Contains(t, result.text(), "notice:  All done")
	assert.Equal(t, []DrySpan{{From: 0, To: 15, Name: "Autonomous"}, {From: 15, To: 17, Name: "Pause"},
		{From: 17, To: 137, Name: "Teleop"}}, result.Phases)
}

func TestTriggers(t *testing.T) {
	result := dryRunOf(t, `
automations:
  - { id: press, when: { input: box/button, is: pressed }, steps: [{ output: box/lamp, level: "1", for: 1 }] }
  - { id: held, when: { input: box/home, is: pressed, for: 3 }, steps: [{ output: box/dimmer, level: "1", for: 1 }] }
  - { id: count, when: { input: box/balls, is: counted }, steps: [{ say: "a ball" }] }
  - { id: above, when: { input: box/level, is: above, than: 50, margin: 10 }, steps: [{ say: "full" }] }
  - { id: read, when: { input: box/tag, is: read, text: "5987" }, steps: [{ say: "our tag" }] }
  - { id: becomes, when: { becomes: "phase == 'teleop' && phase_elapsed > 3" }, steps: [{ say: "three in" }] }
  - { id: up, alliance: red, when: { changes: "own.score", to: up }, steps: [{ say: "red scored" }] }
  - { id: last, when: { event: cue.endgame }, steps: [{ say: "endgame" }] }
`,
		ScriptItem{At: 5, Input: "box/button"},
		ScriptItem{At: 10, Input: "box/home"}, // Too short.
		ScriptItem{At: 20, Input: "box/home", Value: 1}, ScriptItem{At: 25, Input: "box/home", Value: 0},
		ScriptItem{At: 30, Input: "box/balls"},
		ScriptItem{At: 40, Input: "box/level", Value: 60}, ScriptItem{At: 41, Input: "box/level", Value: 45},
		ScriptItem{At: 42, Input: "box/level", Value: 60}, ScriptItem{At: 43, Input: "box/level", Value: 30},
		ScriptItem{At: 44, Input: "box/level", Value: 60},
		ScriptItem{At: 50, Input: "box/tag", Value: "254"}, ScriptItem{At: 51, Input: "box/tag", Value: "5987"},
	)
	assert.Empty(t, result.Problems)
	assert.Equal(t, [][2]float64{{5, 6}}, result.on("lamp"))
	assert.Equal(t, [][2]float64{{23, 24}}, result.on("dimmer"))
	said := map[string][]float64{}
	for _, event := range result.Events {
		if event.Kind == "notice" {
			said[event.Text] = append(said[event.Text], event.At)
		}
	}
	assert.Equal(t, map[string][]float64{
		"a ball": {30}, "full": {40, 44}, "our tag": {51}, "three in": {20.05}, "endgame": {117},
	}, said)
	assert.Equal(t, []string{"up"}, result.Unused)
}

func TestMovingPartRunsUntilItsSwitch(t *testing.T) {
	config := `
automations:
  - id: gate
    name: Gate
    when: { event: phase.teleop.start }
    steps:
      - { output: box/motor, level: "1", for: 5, until: "inputs['box'].home == 1" }
      - { output: box/lamp, level: "1", for: 1 }
`
	// It reaches the switch.
	result := dryRunOf(t, config, ScriptItem{At: 19, Input: "box/home", Value: 1})
	assert.Equal(t, [][2]float64{{17, 19}}, result.on("motor"))
	assert.Equal(t, [][2]float64{{19, 20}}, result.on("lamp"))

	// It never does: the motor stops, and what would follow does not happen.
	result = dryRunOf(t, config)
	assert.Equal(t, [][2]float64{{17, 22}}, result.on("motor"))
	assert.Empty(t, result.on("lamp"))
	assert.Contains(t, result.text(), `notice:  "Gate" stopped: after 5 seconds this was still not true`)

	result = dryRunOf(t, strings.Replace(config, "== 1\" }", "== 1\", late: go_on }", 1))
	assert.Equal(t, [][2]float64{{22, 23}}, result.on("lamp"))

	// Its device goes away.
	result = dryRunOf(t, config, ScriptItem{At: 19, Offline: "box"}, ScriptItem{At: 21, Online: "box"})
	assert.Contains(t, result.text(), `"Gate" stopped: Box, motor may not move: its device is offline`)
	for _, span := range result.on("motor") {
		assert.LessOrEqual(t, span[1], 19.05)
	}
}

func TestStopsEndAutomations(t *testing.T) {
	config := `
automations:
  - id: gate
    when: { event: phase.teleop.start }
    steps: [{ output: box/motor, level: "1", for: 8 }]
  - id: lamp
    when: { event: phase.teleop.start }
    steps: [{ output: box/lamp, level: "1", for: 8 }]
  - id: warning
    during_stop: true
    when: { event: stop.pressed }
    while: "match_state != 'idle'"
    steps: [{ output: box/dimmer, level: "1", stay: true }]
  - id: press
    when: { input: box/button, is: pressed }
    steps: [{ output: box/lamp, level: "1", for: 1 }]
`
	result := dryRunOf(t, config,
		ScriptItem{At: 20, Field: "stop"}, ScriptItem{At: 22, Input: "box/button"}, ScriptItem{At: 23, Field: "release"},
	)
	assert.Equal(t, [][2]float64{{17, 20}}, result.on("motor"))
	assert.Equal(t, [][2]float64{{17, 20}}, result.on("lamp"), "a press while a stop is pressed starts nothing")
	require.Len(t, result.on("dimmer"), 1)
	assert.InDelta(t, 32, result.on("dimmer")[0][1], 0.2, "the warning goes on until the next match is loaded")

	// An abort by itself.
	result = dryRunOf(t, config, ScriptItem{At: 20, Field: "abort"}, ScriptItem{At: 22, Input: "box/button"})
	assert.Equal(t, [][2]float64{{17, 20}}, result.on("motor"))
	assert.Equal(t, [][2]float64{{17, 20}, {22, 23}}, result.on("lamp"))
}

func TestMovingPartsMoveOnlyWhenTheyMay(t *testing.T) {
	config := `
automations:
  - id: hand
    name: Raise
    when: { hand: true }
    steps: [{ output: box/motor, level: "1", for: 3 }]
moving_parts:
  - { output: box/motor, name: Lift, max_on: 2 }
`
	// Not before the match, and not for longer than it may.
	result := dryRunOf(t, config, ScriptItem{At: -4, Button: "hand"}, ScriptItem{At: 5, Button: "hand"})
	assert.Equal(t, [][2]float64{{5, 7}}, result.on("motor"))
	assert.Contains(t, result.text(), "it only moves during a match")
	assert.Contains(t, result.text(), "it moved for 2 seconds, the longest it may")

	// Allowed at any time, but never while the field is marked safe to enter.
	config = strings.Replace(config, "max_on: 2", "during: any", 1)
	result = dryRunOf(t, config,
		ScriptItem{At: -4, Button: "hand"}, ScriptItem{At: 140, Field: "reset"}, ScriptItem{At: 141, Button: "hand"},
	)
	assert.Equal(t, [][2]float64{{-4, -1}}, result.on("motor"))
	assert.Contains(t, result.text(), "the field is marked safe to enter")

	// Between matches only because of a person, not of a sensor or the clock.
	for trigger, moves := range map[string]bool{
		"event: match.loaded": false, "input: box/button, is: pressed": false,
		"input: box/button, is: pressed, person: true": true,
	} {
		result = dryRunOf(t, strings.Replace(config, "hand: true", trigger, 1), ScriptItem{At: -4, Input: "box/button"})
		assert.Equal(t, moves, len(result.on("motor")) > 0, trigger)
	}

	// After a stop, a person must allow it again.
	result = dryRunOf(t, config,
		ScriptItem{At: 5, Button: "hand"}, ScriptItem{At: 6, Field: "stop"}, ScriptItem{At: 7, Field: "release"},
		ScriptItem{At: 8, Button: "hand"}, ScriptItem{At: 9, Field: "allow"}, ScriptItem{At: 10, Button: "hand"},
	)
	assert.Equal(t, [][2]float64{{5, 6}, {10, 13}}, result.on("motor"))
}

func TestConditions(t *testing.T) {
	press := func(times ...float64) []ScriptItem {
		var items []ScriptItem
		for _, at := range times {
			items = append(items, ScriptItem{At: at, Input: "box/button"})
		}
		return items
	}
	rule := func(extra string) string {
		return `
automations:
  - id: flash
    ` + extra + `
    when: { input: box/button, is: pressed }
    steps: [{ output: box/lamp, level: "1", for: 2 }]
`
	}
	assert.Equal(t, [][2]float64{{20, 22}}, dryRunOf(t, rule("phases: [teleop]"), press(5, 20)...).on("lamp"))
	assert.Equal(t, [][2]float64{{20, 22}}, dryRunOf(t, rule("if: \"match_time > 10\""), press(5, 20)...).on("lamp"))
	assert.Equal(t, [][2]float64{{5, 7}, {20, 22}}, dryRunOf(t, rule("cooldown: 10"), press(5, 8, 20)...).on("lamp"))
	assert.Equal(t, [][2]float64{{5, 7}}, dryRunOf(t, rule("again: ignore"), press(5, 6)...).on("lamp"))
	assert.Equal(t, [][2]float64{{5, 8}}, dryRunOf(t, rule("again: restart"), press(5, 6)...).on("lamp"))
	assert.Empty(t, dryRunOf(t, rule("off: true"), press(5)...).on("lamp"))
	assert.Empty(t, dryRunOf(t, "paused: true\n"+rule("name: Flash"), press(5)...).on("lamp"))

	// It ends when its while does, and repeats its steps.
	result := dryRunOf(t, `
automations:
  - id: blink
    when: { event: match.start }
    while: "match_time < 7"
    repeat: 10
    steps:
      - { output: box/lamp, level: "1", for: 1 }
      - { wait: true, for: 1 }
`)
	require.Len(t, result.on("lamp"), 4)
	assert.InDelta(t, 7, result.on("lamp")[3][1], 0.01)
}

func TestLaterAutomationWinsAnOutput(t *testing.T) {
	result := dryRunOf(t, `
automations:
  - id: calm
    when: { event: match.start }
    while: "match_time < 10"
    steps: [{ output: box/strip, look: { p: solid, c: ["#00ff00"] }, stay: true }]
  - id: flash
    when: { input: box/button, is: pressed }
    steps: [{ output: box/strip, look: { p: blink, c: ["#ffffff"] }, for: 2 }]
`, ScriptItem{At: 4, Input: "box/button"})
	var seen []string
	for _, track := range result.Outputs {
		if track.Output == "box/strip" {
			for _, span := range track.Spans {
				if span.On {
					seen = append(seen, span.Command.P)
				}
			}
		}
	}
	assert.Equal(t, []string{"solid", "blink", "solid"}, seen)
}

func TestFieldActions(t *testing.T) {
	result := dryRunOf(t, `
automations:
  - { id: after, when: { event: match.end }, steps: [{ wait: true, for: 2 }, { field: volunteers }] }
  - { id: early, name: Early, when: { event: match.start }, steps: [{ field: field_reset }] }
`)
	assert.Contains(t, result.text(), "field:  Call the volunteers to the field")
	assert.Contains(t, result.text(),
		`notice:  "Early" stopped: it could not mark the field safe to enter: not while a match is in progress`)
}

func TestExpressionsFromAnAbsentDeviceStartNothing(t *testing.T) {
	result := dryRunOf(t, `
automations:
  - id: open
    when: { becomes: "inputs['box'].home == 0" }
    steps: [{ say: "it opened" }]
  - id: ghost
    when: { becomes: "inputs['ghost'].home == 0" }
    steps: [{ say: "never" }]
`, ScriptItem{At: 2, Input: "box/home", Value: 1}, ScriptItem{At: 4, Offline: "box"}, ScriptItem{At: 10, Online: "box"})
	assert.NotContains(t, result.text(), "notice:")
}

func TestEverythingIsPressedOnce(t *testing.T) {
	parsed, err := ParseConfig([]byte(`
automations:
  - { id: press, when: { input: box/button, is: pressed }, steps: [{ output: box/lamp, level: "1", for: 1 }] }
`))
	require.Nil(t, err)
	score := device.Action{Score: "balls", Op: "increment", Alliance: "red"}
	result, err := DryRun{
		Game: model.TestGame("ball-count"), Stations: testStations, Config: parsed, PressAll: true,
		Manifests: map[string]*device.Manifest{"box": testManifest(), "new": nil},
		Bindings: &device.BindingSet{Inputs: []*device.InputBinding{
			{ID: "red", Device: "box", Channel: "balls", Action: score},
			{ID: "broken", Device: "box", Channel: "nothing", Action: score},
		}},
	}.Run()
	require.Nil(t, err)
	assert.Len(t, result.on("lamp"), 1)
	assert.Equal(t, map[string]float64{"red": 1, "blue": 0}, result.Scores)
	assert.Len(t, result.Problems, 2)
}
