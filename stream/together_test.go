package stream

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestJudgeTogether(t *testing.T) {
	good := judgeTogether(0, 30, "")
	assert.Equal(t, "good", good.State)
	assert.Contains(t, good.Text, "70%")
	assert.Equal(t, "good", judgeTogether(0, -1, "").State, "OBS on another computer")
	assert.Equal(t, "note", judgeTogether(0, 95, "").State)
	assert.Contains(t, judgeTogether(12, 95, "").Text, "12%")
	assert.Contains(t, judgeTogether(0, 50, "Red side").Text, "Red side")
}

func TestThePageWarnsOfAComputerThatIsTooSlow(t *testing.T) {
	studio := newTestStudio(t)
	studio.together = "too much"
	found := false
	for _, check := range studio.State().Checks {
		found = found || check.Text == "too much" && check.State == "note"
	}
	assert.True(t, found, "and it does not keep anybody from going live")
}

func TestStateHasWhatOtherProgramsGoBy(t *testing.T) {
	studio := newTestStudio(t)
	assert.Nil(t, studio.State().Upload, "nobody has tested the internet")
	studio.uploadRates, studio.testingUpload = []float64{10e6, 10e6}, true
	state := studio.State()
	assert.InDelta(t, 10, state.Upload.Mbps, 0.001)
	assert.True(t, state.TestingUpload)
}
