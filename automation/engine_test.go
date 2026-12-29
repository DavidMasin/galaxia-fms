package automation

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/rules"
	"github.com/DavidMasin/galaxia-fms/scoring"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

// harness is an engine with a database on a device manager with the box, on a clock the test moves.
type harness struct {
	t       *testing.T
	db      *model.Database
	devices *device.Manager
	box     *device.VirtualDevice
	engine  *Engine
	game    *gamedef.Game
	now     time.Time
	info    FieldInfo
	clock   scoring.Clock
}

func newHarness(t *testing.T) *harness {
	h := &harness{
		t: t, db: model.SetupTestDb(t), game: model.TestGame("ball-count"), clock: scoring.Clock{State: "running"},
		now: time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC),
	}
	_, err := h.db.GetAllFieldProfiles()
	require.Nil(t, err)
	now := func() time.Time { return h.now }
	h.devices, err = device.NewManager(device.Options{Database: h.db, Now: now})
	require.Nil(t, err)
	virtual := device.NewVirtualTransport()
	require.Nil(t, h.devices.AddTransport(virtual))
	require.Nil(t, h.devices.Start())
	t.Cleanup(h.devices.Stop)
	h.devices.SetGame(h.game, testStations)
	_, err = h.devices.AuthenticateLocal(device.VirtualTransportName, "box")
	require.Nil(t, err)
	require.Nil(t, h.devices.Approve("box"))
	h.box, err = virtual.Connect(testManifest())
	require.Nil(t, err)
	h.engine = NewEngine(Options{
		Devices: h.devices, Database: h.db, Now: now, Field: func() FieldInfo { return h.info },
	})
	h.now = h.now.Add(5 * time.Second)
	return h
}

func (h *harness) load(config string) {
	h.t.Helper()
	problems, err := h.engine.Import(h.game, model.DefaultFieldProfile, []byte(config))
	require.Nil(h.t, err, "%v", problems)
	h.tick()
}

func (h *harness) tick(events ...string) {
	h.t.Helper()
	h.now = h.now.Add(50 * time.Millisecond)
	result, err := scoring.Compute(h.game, scoring.NewState(h.game), scoring.Options{})
	require.Nil(h.t, err)
	h.devices.SetMatch(device.MatchInfo{Running: h.clock.State == "running"})
	h.devices.UpdateOutputs(&device.Snapshot{
		Time: h.now, Game: h.game, Clock: h.clock, Events: events,
		Eval: func(program *rules.Program, own string, extra map[string]any) (any, error) {
			return result.Eval(program, own, h.clock, extra)
		},
	})
}

func (h *harness) on(channel string) bool {
	command := h.box.Output(channel)
	return command != nil && command.V != nil && *command.V != 0
}

const lampOnStart = `
automations:
  - id: lamp
    name: Lamp
    button: true
    when: { event: match.start }
    steps: [{ output: box/lamp, level: "1", for: 9 }]
moving_parts: [{ output: box/motor, name: Lift, max_on: 3 }]
checks: [{ id: gate, that: "inputs['box'].home == 1" }]
`

func TestStoredPerGameAndForEveryGame(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	_, err := h.engine.SaveAutomation(h.game, model.DefaultFieldProfile, "", &Automation{
		Name: "Every game", EveryGame: true, When: Trigger{Hand: true}, Steps: []Step{{Say: "hello"}},
	})
	require.Nil(t, err)

	other := model.TestGame("rebuilt-style")
	config, problems, err := h.engine.Load(other, model.DefaultFieldProfile)
	require.Nil(t, err)
	assert.Empty(t, problems)
	require.Len(t, config.Automations, 1)
	assert.Equal(t, "every-game", config.Automations[0].ID)
	assert.Len(t, config.MovingParts, 1, "a motor is a motor in every game")
	assert.Len(t, config.Checks, 1)

	config, _, err = h.engine.Load(h.game, model.DefaultFieldProfile)
	require.Nil(t, err)
	assert.Len(t, config.Automations, 2)

	// A file without moving parts leaves them guarded.
	h.load("automations: []")
	config, _, _ = h.engine.Load(h.game, model.DefaultFieldProfile)
	assert.Empty(t, config.Automations)
	assert.Len(t, config.MovingParts, 1)
}

func TestMistakesAreNotStored(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	for want, rule := range map[string]*Automation{
		"it has no steps": {ID: "a", When: Trigger{Hand: true}},
		"when needs one":  {ID: "a", Steps: []Step{{Say: "x"}}},
		"stay with a person": {
			ID: "a", When: Trigger{Hand: true}, Steps: []Step{{Field: "start_match"}},
		},
		"committing a score stay": {ID: "a", When: Trigger{Hand: true}, Steps: []Step{{Field: "commit"}}},
		"id is used twice":        {ID: "lamp", When: Trigger{Hand: true}, Steps: []Step{{Say: "x"}}},
		"unknown name":            {ID: "a", When: Trigger{Becomes: "nonsense > 2"}, Steps: []Step{{Say: "x"}}},
		"has no input \"nose\"":   {ID: "a", When: Trigger{Becomes: "inputs['box'].nose == 1"}, Steps: []Step{{Say: "x"}}},
		// The robot says that of itself, so it must never move a part of the field.
		"robot.enabled": {
			ID: "a", When: Trigger{Event: "robot.enabled"}, Steps: []Step{{Output: "box/motor", Level: "1", For: 1}},
		},
		"until needs for": {
			ID: "a", When: Trigger{Hand: true}, Steps: []Step{{Output: "box/motor", Level: "1", Until: "true"}},
		},
		"a moving part needs for": {
			ID: "a", When: Trigger{Hand: true}, While: "true", Steps: []Step{{Output: "box/motor", Level: "1", Stay: true}},
		},
		"stay needs a while": {
			ID: "a", When: Trigger{Hand: true}, Steps: []Step{{Output: "box/lamp", Level: "1", Stay: true}},
		},
	} {
		_, err := h.engine.SaveAutomation(h.game, model.DefaultFieldProfile, "", rule)
		if assert.NotNil(t, err, want) {
			assert.Contains(t, err.Error(), want)
		}
	}
	config, _, _ := h.engine.Load(h.game, model.DefaultFieldProfile)
	assert.Len(t, config.Automations, 1)
}

func TestChangesWhileRunning(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	h.tick(device.EventMatchStart)
	require.True(t, h.on("lamp"))

	// Another automation is added: this one goes on.
	add := &Automation{ID: "other", When: Trigger{Hand: true}, Steps: []Step{{Say: "x"}}}
	_, err := h.engine.SaveAutomation(h.game, model.DefaultFieldProfile, "", add)
	require.Nil(t, err)
	h.tick()
	assert.True(t, h.on("lamp"))

	// It is switched off itself: its lamp goes out.
	require.Nil(t, h.engine.SetOff(h.game, model.DefaultFieldProfile, "lamp", true))
	h.tick()
	assert.False(t, h.on("lamp"))
	assert.NotNil(t, h.engine.Run("lamp", "David"))
}

func TestPause(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	h.tick(device.EventMatchStart)
	require.True(t, h.on("lamp"))
	require.Nil(t, h.engine.SetPaused(h.game, true, "David"))
	h.tick()
	assert.False(t, h.on("lamp"))
	h.tick(device.EventMatchStart)
	assert.False(t, h.on("lamp"))
	assert.EqualError(t, h.engine.Run("lamp", "David"), "the automations are paused")
	assert.True(t, h.engine.Status().Paused)
	require.Nil(t, h.engine.SetPaused(h.game, false, "David"))
	require.Nil(t, h.engine.Run("lamp", "David"))
	h.tick()
	assert.True(t, h.on("lamp"))
	require.Nil(t, h.engine.Cancel("lamp", "David"))
	h.tick()
	assert.False(t, h.on("lamp"))
}

// A mistake in the engine must not take the field down: outputs go back, stops and parts are guarded as before.
func TestPanicIsContained(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	h.tick(device.EventMatchStart)
	require.True(t, h.on("lamp"))
	h.engine.program.rules[0].groups[0][0].show = nil
	h.engine.rules["lamp"].run.borrows[0].step = nil
	h.tick()
	assert.False(t, h.on("lamp"))
	assert.Contains(t, h.engine.Status().Broken, "a mistake in the FMS")
	assert.NotNil(t, h.engine.Run("lamp", "David"))
	require.Nil(t, h.engine.Reload(h.game))
	assert.Empty(t, h.engine.Status().Broken)
}

// When the checks cannot be worked out, a match does not start as if they were fine; a person can set that aside once.
func TestLostChecksKeepAMatchFromStarting(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	h.tick(device.EventMatchStart)
	h.engine.rules["lamp"].run.borrows[0].step = nil
	h.engine.program.rules[0].groups[0][0].show = nil
	h.tick()
	require.NotEmpty(t, h.engine.Status().Broken)
	lost := []string{"field check: the field checks are not running: the automations stopped working"}
	assert.Equal(t, lost, h.engine.StartConditions())
	require.Nil(t, h.engine.IgnoreCheck(lostChecksID, "David", true))
	h.tick()
	assert.Empty(t, h.engine.StartConditions())
	h.tick(EventMatchLoaded)
	assert.Equal(t, lost, h.engine.StartConditions(), "it counts again for the next match")

	require.Nil(t, h.engine.Reload(h.game))
	h.clock.State = "pre_match"
	h.engine.mu.Lock()
	h.engine.loadError = "the database is gone"
	h.engine.mu.Unlock()
	h.tick()
	assert.Contains(t, h.engine.StartConditions(), "field check: the field checks are not running: they could not be read")
}

// A check with a mistake fails; it is not forgotten.
func TestBrokenCheckKeepsAMatchFromStarting(t *testing.T) {
	h := newHarness(t)
	h.clock.State = "pre_match"
	h.load(lampOnStart)
	h.engine.use(&Config{Checks: []*Check{{ID: "gate", That: "nonsense ("}}}, h.engine.requested)
	require.NotEmpty(t, h.engine.program.problems)
	h.tick()
	assert.Equal(t, []string{
		"field check: gate: this check has a mistake to correct (Setup > Automation)",
	}, h.engine.StartConditions())
}

func TestRestoredDatabase(t *testing.T) {
	h := newHarness(t)
	h.load(lampOnStart)
	restored := model.SetupTestDb(t)
	_, err := restored.GetAllFieldProfiles()
	require.Nil(t, err)
	require.Nil(t, h.engine.SetDatabase(restored, h.game))
	assert.Empty(t, h.engine.Status().Automations)

	// One that cannot be read changes nothing: a motor stays guarded.
	h.load(lampOnStart)
	require.Nil(t, restored.SaveAutomationSet("ball-count", 1, "automations: 5"))
	assert.NotNil(t, h.engine.Reload(h.game))
	assert.Len(t, h.engine.Status().Automations, 1)
	assert.Contains(t, h.engine.Status().LoadError, "could not be read")
}

func TestDescriptions(t *testing.T) {
	game := model.TestGame("ball-count")
	words := Describer{Game: game, Manifests: map[string]*device.Manifest{"box": testManifest()}}
	above := 5.0
	assert.Equal(t, "When Teleop starts", words.Trigger(&Trigger{Event: "phase.teleop.start"}))
	assert.Equal(t, "When Box, button turns on", words.Trigger(&Trigger{Input: "box/button", Is: "pressed"}))
	assert.Equal(t, "When Box, level is above 5 for 2 seconds",
		words.Trigger(&Trigger{Input: "box/level", Is: "above", Than: &above, For: 2}))
	assert.Equal(t, "Turn on Box, lamp for 2.5 seconds", words.Step(&Step{Output: "box/lamp", Level: "1", For: 2.5}))
	assert.Equal(t, "Load the next match", words.Step(&Step{Field: DoNextMatch}))
	for _, action := range FieldActions {
		assert.NotEqual(t, action, FieldActionWords(action))
	}
}

// An automation that is refused says why in words, and tells a condition that is false from one nobody can answer.
func TestRefusalSaysWhy(t *testing.T) {
	h := newHarness(t)
	h.load(`
automations:
  - id: back
    name: Back
    when: { hand: true }
    if: "!(inputs['box'].home == 1)"
    steps: [{ output: box/lamp, level: "1", for: 1 }]
`)
	refusal := func() string {
		require.Nil(t, h.engine.Run("back", "David"))
		h.tick()
		require.Equal(t, LogSkipped, h.engine.Log(1)[0].Kind)
		return h.engine.Log(1)[0].Text
	}
	require.Nil(t, h.box.SetInput("home", 1))
	assert.Contains(t, refusal(), "this is not true: ")
	assert.Contains(t, refusal(), "home is off")
	h.box.Disconnect()
	assert.Contains(t, refusal(), `device "box" is offline or has only just connected`)
}

// Between a reload and the next tick a match must not start as if there were no checks.
func TestReloadLeavesNoGapInTheChecks(t *testing.T) {
	h := newHarness(t)
	h.clock.State = "pre_match"
	h.load(lampOnStart)
	open := []string{"field check: gate"}
	require.Equal(t, open, h.engine.StartConditions())
	require.Nil(t, h.engine.Reload(h.game))
	assert.Equal(t, open, h.engine.StartConditions(), "what did not change keeps its answer")

	require.Nil(t, h.box.SetInput("home", 1))
	h.tick()
	require.Empty(t, h.engine.StartConditions())
	require.Nil(t, h.engine.Reload(h.game))
	assert.Empty(t, h.engine.StartConditions())

	// A new check has no answer yet, so it does not count as in order.
	_, err := h.engine.Import(h.game, model.DefaultFieldProfile, []byte(`
checks: [{ id: button, that: "inputs['box'].button == 0" }]
`))
	require.Nil(t, err)
	assert.Equal(t, []string{"field check: button: not looked at yet"}, h.engine.StartConditions())
	h.tick()
	assert.Empty(t, h.engine.StartConditions())

	// Another game: the checks belong to the field, and stay until its program is loaded.
	require.Nil(t, h.box.SetInput("button", 1))
	h.tick()
	closed := h.engine.StartConditions()
	require.NotEmpty(t, closed)
	h.engine.mu.Lock()
	h.engine.reloading = true // Keeps the load from finishing meanwhile.
	h.engine.mu.Unlock()
	h.game = model.TestGame("orbital-rush")
	h.tick()
	assert.Equal(t, closed, h.engine.StartConditions())
}
