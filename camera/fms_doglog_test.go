package camera

import (
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestTheFmsIsToldOfDoglog(t *testing.T) {
	report := func(follower *FmsFollower) string {
		report := cameraReport{Recordings: []recordingReport{{Id: "a"}, {Id: "b"}, {Id: "c"}}}
		follower.addDoglog(&report)
		data, err := json.Marshal(report)
		require.NoError(t, err)
		return string(data)
	}
	assert.NotContains(t, report(&FmsFollower{}), "doglog", "without DogLog the report is as it always was")

	text := report(&FmsFollower{DoglogStates: func() (DoglogSummary, map[string]DoglogState) {
		return DoglogSummary{Connected: true, Storage: "films", Waiting: 1}, map[string]DoglogState{
			"a": {State: "registered", Run: "galaxia-a", Link: "https://doglog.studio/runs/x"}, "b": {State: "waiting"},
		}
	}})
	assert.Contains(t, text, `"doglog":{"connected":true,"storage":"films","waiting":1}`)
	assert.Contains(t, text, `{"state":"registered","run":"galaxia-a","link":"https://doglog.studio/runs/x"}`)
	assert.Contains(t, text, `{"state":"waiting"}`, "each recording has its own")
}
