package device

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func codes(health Health) []string {
	var found []string
	for _, item := range health.Items {
		found = append(found, item.Code)
	}
	return found
}

func (h *harness) health(id string) Health {
	h.t.Helper()
	info, ok := h.m.Device(id)
	require.True(h.t, ok)
	return info.Health
}

func TestCopyJobsToTheOtherSide(t *testing.T) {
	h := newHarness(t)
	h.connect("goal-red", digital("beam"), digital("stop"), output("lamp", TypeRelay), output("sign", TypeDisplay))
	h.connect("goal-blue", digital("beam"), digital("stop"), output("lamp", TypeRelay))
	red := func(channel string) ChannelRef { return ChannelRef{Device: "goal-red", Channel: channel} }
	require.Nil(t, h.m.SetJob(red("beam"), JobCount, JobAnswers{"element": "balls", "alliance": "red"}))
	require.Nil(t, h.m.SetJob(red("stop"), ActionEStop, JobAnswers{"station": "R2"}))
	require.Nil(t, h.m.SetJob(red("lamp"), JobLamp, JobAnswers{"when": "ready", "station": "R3"}))
	require.Nil(t, h.m.SetJob(red("sign"), JobScore, JobAnswers{"alliance": "red"}))

	mirror, err := NewMirror(h.m.Environment())
	require.Nil(t, err)
	copied, err := h.m.CopyJobs("goal-red", "goal-blue", mirror)
	require.Nil(t, err)
	assert.ElementsMatch(t, []string{"beam", "stop", "lamp"}, copied)
	jobs := h.m.Jobs()
	assert.Len(t, jobs["goal-red"], 4)
	answers := make(map[string]JobAnswers)
	for _, job := range jobs["goal-blue"] {
		answers[job.Channel] = job.Answers
	}
	assert.Equal(t, "blue", answers["beam"]["alliance"])
	assert.Equal(t, "B2", answers["stop"]["station"])
	assert.Equal(t, "B3", answers["lamp"]["station"])

	// Copying again replaces the jobs, and without a mirror they stay on the same side.
	_, err = h.m.CopyJobs("goal-red", "goal-blue", nil)
	require.Nil(t, err)
	jobs = h.m.Jobs()
	assert.Len(t, jobs["goal-blue"], 3)
	assert.Len(t, h.m.Bindings().Set.Inputs, 4)
}

func TestReplaceDevice(t *testing.T) {
	h := newHarness(t)
	h.connect("old", digital("beam"), safety("stop"))
	x, y := 0.25, 0.5
	require.Nil(t, h.m.SetName("old", "Red goal"))
	require.Nil(t, h.m.SetPlace("old", "Red side"))
	require.Nil(t, h.m.SetMapPosition("old", &x, &y))
	require.Nil(t, h.m.SetRequired("old", true))
	require.Nil(t, h.db.CreateFieldProfile(&model.FieldProfile{Name: "gym"}))
	set := func(id string) string {
		return `
inputs:
  - { id: ` + id + `, device: old, channel: beam, action: { score: balls, op: increment, alliance: red } }
  - { id: stop, device: old, channel: stop, action: { field: field_stop } }
`
	}
	h.bind(set("beam"))
	require.Nil(t, h.db.SaveBindingSet("device-test", "gym", set("gym-beam")))

	// The new board waits to be let in, and calls its beam something else.
	fresh, err := h.virtual.Connect(&Manifest{Proto: 1, ID: "new", Channels: []*Channel{
		digital("sensor"), digital("spare"), safety("stop"),
	}})
	require.Nil(t, err)
	swaps, err := h.m.PlanReplacement("old", "new", nil)
	require.Nil(t, err)
	require.Len(t, swaps, 2)
	assert.Equal(t, "sensor", swaps[0].To)
	assert.Equal(t, []string{"sensor", "spare"}, swaps[0].Choices)
	assert.Equal(t, []string{"stop"}, swaps[1].Choices, "only a stop circuit takes over from a stop circuit")

	assert.NotNil(t, h.m.Replace("old", "new", map[string]string{"beam": "stop"}, nil))
	require.Nil(t, h.m.Replace("old", "new", map[string]string{"beam": "spare"}, nil))
	info, _ := h.m.Device("new")
	assert.Equal(t, "Red goal", info.Name)
	assert.Equal(t, "Red side", info.Place)
	assert.Equal(t, 0.25, *info.MapX)
	assert.True(t, info.Required)
	assert.Equal(t, model.DeviceApproved, info.State)
	old, _ := h.m.Device("old")
	assert.False(t, old.Required)

	h.scorer.take()
	require.Nil(t, fresh.SetInput("spare", 0))
	require.Nil(t, fresh.SetInput("spare", 1))
	h.m.Tick(h.clock.Advance(time.Second))
	assert.Len(t, h.scorer.take(), 1)

	stored, err := h.db.GetBindingSet("device-test", "gym")
	require.Nil(t, err)
	assert.NotContains(t, stored.Yaml, "old")
	assert.Contains(t, stored.Yaml, "spare")
	require.Nil(t, h.m.Delete("old"))
}

func TestReplacementNeedsAFreeDevice(t *testing.T) {
	h := newHarness(t)
	h.connect("old", digital("beam"))
	h.connect("busy", digital("beam"))
	h.connect("other", output("lamp", TypeRelay))
	count := JobAnswers{"element": "balls", "alliance": "red"}
	require.Nil(t, h.m.SetJob(ChannelRef{Device: "old", Channel: "beam"}, JobCount, count))
	require.Nil(t, h.m.SetJob(ChannelRef{Device: "busy", Channel: "beam"}, JobCount, count))
	for _, id := range []string{"old", "busy", "nobody", PlcDeviceID} {
		_, err := h.m.PlanReplacement("old", id, nil)
		assert.NotNil(t, err, id)
	}
	// Nothing on this one can do it: the plan says so, and the replacement is refused.
	swaps, err := h.m.PlanReplacement("old", "other", nil)
	require.Nil(t, err)
	assert.Equal(t, "", swaps[0].To)
	assert.NotNil(t, h.m.Replace("old", "other", nil, nil))
	assert.Len(t, h.m.Jobs()["old"], 1)
}

func TestTrustNewToken(t *testing.T) {
	h := newHarness(t)
	h.connect("goal", digital("beam"))
	assert.NotNil(t, h.m.TrustNewToken("goal"), "it was never refused")
	first, second := "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	_, err := h.m.Authenticate("mqtt", "board", first)
	require.Nil(t, err)
	require.Nil(t, h.m.Approve("board"))
	_, err = h.m.Authenticate("mqtt", "board", second)
	require.NotNil(t, err)
	assert.Contains(t, codes(h.health("board")), "new_token")
	require.Nil(t, h.m.TrustNewToken("board"))
	assert.NotContains(t, codes(h.health("board")), "new_token")
	access, err := h.m.Authenticate("mqtt", "board", second)
	require.Nil(t, err)
	assert.Equal(t, AccessApproved, access)
	_, err = h.m.Authenticate("mqtt", "board", first)
	assert.NotNil(t, err)
}

func TestHealthInWords(t *testing.T) {
	h := newHarness(t)
	h.m.SetMatch(MatchInfo{})
	goal := h.connect("goal", digital("beam"), output("lamp", TypeRelay))
	assert.Equal(t, HealthNote, h.health("goal").Level)
	assert.Equal(t, []string{"no_job"}, codes(h.health("goal")))

	ref := ChannelRef{Device: "goal", Channel: "beam"}
	require.Nil(t, h.m.SetJob(ref, JobCount, JobAnswers{"element": "balls", "alliance": "red"}))
	assert.Equal(t, []string{"unchecked"}, codes(h.health("goal")))
	require.Nil(t, h.m.ReportCheck(ref, false))
	assert.Equal(t, HealthProblem, h.health("goal").Level)
	require.Nil(t, h.m.ReportCheck(ref, true))
	assert.Equal(t, HealthGood, h.health("goal").Level)

	weak, low := -82.0, 12.0
	goal.SendStatus(Status{RSSI: &weak, Batt: &low})
	assert.Equal(t, []string{"weak_signal", "battery"}, codes(h.health("goal")))

	// A beam that stays broken does not count, and nobody would notice.
	require.Nil(t, goal.SetInput("beam", 1))
	h.m.Tick(h.clock.Advance(time.Second))
	h.m.Tick(h.clock.Advance(3 * time.Minute))
	assert.Contains(t, codes(h.health("goal")), "stuck")

	goal.Disconnect()
	health := h.health("goal")
	assert.Equal(t, HealthProblem, health.Level)
	assert.Equal(t, "offline", health.Items[0].Code)
	assert.NotEmpty(t, h.m.History("goal"))
}

// A button may stay silent until it is pressed: its first report is then the press, and the release completes it.
func TestCheckingAButtonThatNeverReported(t *testing.T) {
	h := newHarness(t)
	goal := h.connect("goal", digital("start"))
	h.m.SetMatch(MatchInfo{})
	require.Nil(t, h.m.StartCheck([]string{"goal"}))
	require.Nil(t, goal.SetInput("start", 1))
	info, _ := h.m.Device("goal")
	assert.NotEqual(t, CheckOk, info.Checking["start"])
	require.Nil(t, goal.SetInput("start", 0))
	info, _ = h.m.Device("goal")
	assert.Equal(t, CheckOk, info.Checking["start"])
}

func TestAnUntriedStopNeedsALook(t *testing.T) {
	h := newHarness(t)
	h.connect("box", safety("stop"))
	h.bind(`
inputs:
  - { id: stop, device: box, channel: stop, action: { field: field_stop } }
`)
	health := h.health("box")
	assert.Equal(t, HealthWarning, health.Level)
	assert.Equal(t, "stop_unchecked", health.Items[0].Code)
}

func TestCheckingByHand(t *testing.T) {
	h := newHarness(t)
	assert.NotNil(t, h.m.StartCheck([]string{"goal"}))
	goal := h.connect("goal", digital("start"), &Channel{ID: "weight", Dir: DirIn, Type: TypeAnalog}, output("lamp", TypeRelay))
	assert.NotNil(t, h.m.StartCheck([]string{"goal"}), "a match is running")
	h.m.SetMatch(MatchInfo{})
	require.Nil(t, h.m.SetJob(ChannelRef{Device: "goal", Channel: "start"}, ActionVolunteers, nil))
	require.Nil(t, goal.SetInput("start", 0))

	require.Nil(t, h.m.StartCheck([]string{"goal"}))
	state := func(channel string) string {
		info, _ := h.m.Device("goal")
		return info.Checking[channel]
	}
	assert.Equal(t, CheckWaiting, state("start"))
	require.Nil(t, goal.SetInput("start", 1))
	h.m.Tick(h.clock.Advance(time.Second))
	assert.Equal(t, CheckHalf, state("start"))
	require.Nil(t, goal.SetInput("start", 0))
	assert.Equal(t, CheckOk, state("start"))
	assert.Empty(t, h.m.TakeFieldActions(), "a button that is being checked does nothing to the field")
	require.Nil(t, goal.SetInput("weight", 3.5))
	assert.Equal(t, CheckWaiting, state("weight"), "the first reading is only where it starts")
	require.Nil(t, goal.SetInput("weight", 4.5))
	assert.Equal(t, CheckOk, state("weight"))

	// The lamp shows itself on top of what drives it, blinking, and is given back.
	lamp := ChannelRef{Device: "goal", Channel: "lamp"}
	require.Nil(t, h.m.SetJob(lamp, JobLamp, JobAnswers{"when": "running"}))
	h.m.UpdateOutputs(h.snapshot("", 0))
	assert.Equal(t, 0.0, *goal.Output("lamp").V)
	require.Nil(t, h.m.ShowOutput(lamp))
	assert.Equal(t, 1.0, *goal.Output("lamp").V)
	h.m.UpdateOutputs(h.snapshot("", 0))
	assert.Equal(t, 1.0, *goal.Output("lamp").V)
	h.m.Tick(h.clock.Advance(300 * time.Millisecond))
	assert.Equal(t, 0.0, *goal.Output("lamp").V)
	h.m.Tick(h.clock.Advance(300 * time.Millisecond))
	assert.Equal(t, 1.0, *goal.Output("lamp").V)
	h.m.Tick(h.clock.Advance(5 * time.Second))
	assert.Equal(t, 0.0, *goal.Output("lamp").V)

	h.m.PrepareForMatch()
	info, _ := h.m.Device("goal")
	assert.Nil(t, info.Checking)
	assert.True(t, info.Checks["start"].Ok)
	require.Nil(t, goal.SetInput("start", 1))
	h.m.Tick(h.clock.Advance(time.Second))
	assert.Len(t, h.m.TakeFieldActions(), 1)
}

func TestHandTestsEndByThemselves(t *testing.T) {
	h := newHarness(t)
	goal := h.connect("goal", output("lamp", TypeRelay))
	lamp := ChannelRef{Device: "goal", Channel: "lamp"}
	assert.NotNil(t, h.m.TestOutput(lamp, &Command{V: number(1)}), "a match is running")
	h.m.SetMatch(MatchInfo{})
	require.Nil(t, h.m.TestOutput(lamp, &Command{V: number(1)}))
	h.m.Tick(h.clock.Advance(20 * time.Second))
	require.NotNil(t, goal.Output("lamp"))
	h.m.Tick(h.clock.Advance(20 * time.Second))
	assert.Nil(t, goal.Output("lamp"))
	assert.Empty(t, h.m.Claims())

	require.Nil(t, h.m.TestOutput(lamp, &Command{V: number(1)}))
	h.m.PrepareForMatch()
	assert.Nil(t, goal.Output("lamp"))
}

func TestUpdateFirmware(t *testing.T) {
	h := newHarness(t)
	h.m.SetMatch(MatchInfo{})
	h.connect("plain", digital("beam"))
	assert.NotNil(t, h.m.UpdateFirmware("plain", DeviceCommand{URL: "x"}), "it cannot be updated over the network")
	_, err := h.m.AuthenticateLocal(VirtualTransportName, "goal")
	require.Nil(t, err)
	goal, err := h.virtual.Connect(&Manifest{Proto: 1, ID: "goal", OTA: true, Channels: []*Channel{digital("beam")}})
	require.Nil(t, err)
	assert.NotNil(t, h.m.UpdateFirmware("goal", DeviceCommand{URL: "x"}), "it is not let in")
	require.Nil(t, h.m.Approve("goal"))
	require.Nil(t, h.m.UpdateFirmware("goal", DeviceCommand{URL: "x"}))
	commands := goal.Commands()
	require.NotEmpty(t, commands)
	assert.Equal(t, CommandUpdate, commands[len(commands)-1].Do)
	h.running("auto")
	assert.NotNil(t, h.m.UpdateFirmware("goal", DeviceCommand{URL: "x"}))
}

func TestPlaceChoosesTheAlliance(t *testing.T) {
	h := newHarness(t)
	h.connect("goal", digital("beam"))
	for place, alliance := range map[string]any{"Station B2": "blue", "Red side": "red", "Scoring table": nil} {
		require.Nil(t, h.m.SetPlace("goal", place))
		jobs, err := h.m.JobsFor(ChannelRef{Device: "goal", Channel: "beam"})
		require.Nil(t, err)
		assert.Equal(t, alliance, jobs[0].Questions[1].Default, place)
	}
}
