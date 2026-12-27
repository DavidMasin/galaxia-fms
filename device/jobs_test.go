package device

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/games"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io/fs"
	"testing"
)

// jobGames are the test game and every game that comes with the FMS.
func jobGames(t *testing.T) map[string]*gamedef.Game {
	found := map[string]*gamedef.Game{"test": testGame(t)}
	files, err := fs.Glob(games.FS, "*/game.yaml")
	require.Nil(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		data, err := fs.ReadFile(games.FS, file)
		require.Nil(t, err)
		game, diagnostics := gamedef.Parse(data)
		require.NotNil(t, game, "%s: %v", file, diagnostics)
		found[game.ID] = game
	}
	return found
}

// answerAll answers every question of a job, with the given option of each choice where it has that many.
func answerAll(job Job, choice int) JobAnswers {
	answers := JobAnswers{}
	for _, question := range job.Questions {
		switch question.Kind {
		case questionChoice:
			if len(question.Options) > 0 {
				answers[question.ID] = question.Options[choice%len(question.Options)].ID
			}
		case questionMany:
			if len(question.Options) > 0 && choice%2 == 1 {
				answers[question.ID] = []any{question.Options[choice%len(question.Options)].ID}
			}
		case questionNumber:
			answers[question.ID] = 2.0
		case questionText:
			answers[question.ID] = "horn"
		case questionYesNo:
			answers[question.ID] = choice%2 == 1
		case questionCalibrate:
			answers["scale"], answers["offset"] = 0.5, -3.0
		}
	}
	return answers
}

// Every job that is offered works in every game with any of its answers, and is recognised again afterwards.
func TestEveryJobWorksInEveryGame(t *testing.T) {
	var channels []*Channel
	for _, kind := range []string{TypeDigital, TypeCounter, TypeAnalog, TypeEncoder, TypeText} {
		channels = append(channels, &Channel{ID: "in_" + kind, Dir: DirIn, Type: kind})
	}
	channels = append(channels, safety("in_stop"))
	for _, kind := range []string{TypeDigital, TypeRelay, TypePWM, TypeLEDStrip, TypeDisplay, TypeSound} {
		channels = append(channels, output("out_"+kind, kind))
	}
	for name, game := range jobGames(t) {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.game = game
			h.m.SetGame(game, testStations)
			h.m.SetMatch(MatchInfo{})
			h.connect("board", channels...)
			tried := 0
			for _, channel := range channels {
				ref := ChannelRef{Device: "board", Channel: channel.ID}
				jobs, err := h.m.JobsFor(ref)
				require.Nil(t, err)
				for _, job := range jobs {
					if job.ID == JobLights {
						continue
					}
					most := 1
					for _, question := range job.Questions {
						most = max(most, len(question.Options))
					}
					for choice := 0; choice < most; choice++ {
						label := fmt.Sprintf("%s %s %d", channel.ID, job.ID, choice)
						answers := answerAll(job, choice)
						require.Nil(t, h.m.SetJob(ref, job.ID, answers), label)
						installed := h.m.Jobs()["board"]
						require.Len(t, installed, 1, label)
						assert.Equal(t, job.ID, installed[0].Job, label)
						assert.Empty(t, installed[0].Problems, label)
						assert.NotEmpty(t, installed[0].Text, label)
						// What it says about itself makes it again.
						before, err := h.m.ExportBindings()
						require.Nil(t, err)
						require.Nil(t, h.m.SetJob(ref, installed[0].Job, installed[0].Answers), label)
						after, err := h.m.ExportBindings()
						require.Nil(t, err)
						assert.Equal(t, string(before), string(after), label)
						h.m.UpdateOutputs(h.snapshot(game.Match.Phases[0].ID, 1))
						for _, binding := range h.m.set.outputs {
							assert.False(t, binding.errorLogged, "%s cannot be evaluated: %+v", label, binding.def)
						}
						tried++
					}
				}
				require.Nil(t, h.m.ClearJob(ref))
			}
			assert.Greater(t, tried, 50)
		})
	}
}

func TestJobsOfferedForStops(t *testing.T) {
	h := newHarness(t)
	ids := func(manifest *Manifest, channel string) map[string]Job {
		jobs, err := JobsFor(manifest, channel, h.m.Environment())
		require.Nil(t, err)
		found := make(map[string]Job)
		for _, job := range jobs {
			found[job.ID] = job
		}
		return found
	}
	board := &Manifest{ID: "board", Channels: []*Channel{digital("button"), safety("stop")}}
	button := ids(board, "button")
	assert.Contains(t, button[ActionEStop].Warning, "not a stop circuit")
	assert.Contains(t, button, ActionStartMatch)

	stop := ids(board, "stop")
	assert.Len(t, stop, 3, "a stop circuit is only ever a stop")
	assert.NotContains(t, stop[ActionEStop].Warning, "not a stop circuit")

	phone := &Manifest{ID: "phone", SDK: PhoneSDK, Channels: []*Channel{digital("button")}}
	for _, action := range []string{ActionEStop, ActionAStop, ActionFieldStop, ActionStartMatch} {
		assert.NotContains(t, ids(phone, "button"), action)
	}
	assert.Contains(t, ids(phone, "button"), JobCount)
}

func TestJobsSuggestedByTheDevice(t *testing.T) {
	h := newHarness(t)
	beam := digital("beam")
	beam.Job = JobTimer
	manifest := &Manifest{ID: "goal", Place: "blue", Channels: []*Channel{beam}}
	jobs, err := JobsFor(manifest, "beam", h.m.Environment())
	require.Nil(t, err)
	assert.Equal(t, JobTimer, jobs[0].ID)
	assert.True(t, jobs[0].Suggested)
	assert.Equal(t, "blue", jobs[0].Questions[1].Default)

	manifest.Place = "R2"
	jobs, err = JobsFor(manifest, "beam", h.m.Environment())
	require.Nil(t, err)
	assert.Equal(t, "red", jobs[0].Questions[1].Default)
}

func TestJobAnswersAreChecked(t *testing.T) {
	h := newHarness(t)
	h.connect("goal", digital("beam"), output("horn", TypeRelay))
	beam, horn := ChannelRef{Device: "goal", Channel: "beam"}, ChannelRef{Device: "goal", Channel: "horn"}
	for _, test := range []struct {
		ref     ChannelRef
		job     string
		answers JobAnswers
	}{
		{beam, JobCount, nil},
		{beam, JobCount, JobAnswers{"element": "balls"}},
		{beam, JobCount, JobAnswers{"element": "manual", "alliance": "red"}},
		{beam, JobCount, JobAnswers{"element": "balls", "alliance": "green"}},
		{beam, JobChoose, JobAnswers{"element": "climb:high", "alliance": "red"}},
		{beam, JobLamp, JobAnswers{"when": "running"}},
		{horn, JobPulse, JobAnswers{"event": "match.start", "seconds": 60}},
		{horn, JobLamp, JobAnswers{"when": "ready"}},
		{ChannelRef{Device: "goal", Channel: "none"}, JobCount, nil},
		{ChannelRef{Device: "none", Channel: "beam"}, JobCount, nil},
	} {
		assert.NotNil(t, h.m.SetJob(test.ref, test.job, test.answers), "%+v", test)
	}
	assert.Empty(t, h.m.Bindings().Set.Inputs)
	assert.Empty(t, h.m.Bindings().Set.Outputs)

	// A question the chosen answer does not need is ignored.
	assert.Nil(t, h.m.SetJob(beam, JobCount, JobAnswers{"element": "comets", "alliance": "red", "robot": "2"}))
	assert.Equal(t, "", h.m.Bindings().Set.Inputs[0].Action.Alliance)
}

// A binding written by hand that no job makes is shown as such and left alone.
func TestCustomBindingsAreDescribed(t *testing.T) {
	h := newHarness(t)
	h.connect("goal", digital("beam"), digital("other"))
	h.bind(`
inputs:
  - id: odd
    device: goal
    channel: beam
    edge: both
    min_interval_ms: 777
    action: { score: balls, op: increment, alliance: red }
`)
	require.Nil(t, h.m.SetJob(
		ChannelRef{Device: "goal", Channel: "other"}, JobMark, JobAnswers{"element": "lit", "alliance": "blue"},
	))
	jobs := h.m.Jobs()["goal"]
	require.Len(t, jobs, 2)
	assert.Equal(t, JobCustom, jobs[0].Job)
	assert.Equal(t, []string{"odd"}, jobs[0].Bindings)
	assert.Equal(t, JobMark, jobs[1].Job)
}
