package stream

import (
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func testRecording(t *testing.T, marks string) recording {
	var one recording
	require.NoError(t, json.Unmarshal([]byte(`{"id": "r1", "kind": "match", "match": "Q1: a/b",
		"started": "2026-12-26T10:00:00Z", "seconds": 150, "marks": [`+marks+`], "cameras": [
		{"name": "a", "file": "/recordings/r1/a.mp4", "starts_at": -1, "seconds": 152},
		{"name": "b", "file": "/recordings/r1/b.mp4", "starts_at": 40, "seconds": 111}]}`), &one))
	return one
}

func TestPlanFilm(t *testing.T) {
	one := testRecording(t, `{"at": 3, "kind": "phase"}, {"at": 20, "kind": "score"}, {"at": 23, "kind": "foul"},
		{"at": 60, "kind": "score"}, {"at": 149, "kind": "score"}`)
	activity := activityLog{}
	for second := range 150 {
		at := one.Started.Add(time.Duration(second) * time.Second)
		activity.add("a", at, 20)
		level := 25 // Not enough more to change the camera for.
		if second > 50 && second < 70 {
			level = 60
		}
		activity.add("b", at, level)
	}
	assert.Equal(t, []cut{{0, 16, 26}, {1, 56, 63}, {1, 145, 150}}, planFilm(one, activity))
	assert.Equal(t, []cut{{0, 16, 26}, {0, 56, 63}, {0, 145, 150}}, planFilm(one, activityLog{}),
		"without knowing the movement")

	early := testRecording(t, `{"at": -2, "kind": "marked"}, {"at": 40, "kind": "score"}, {"at": 90, "kind": "score"}`)
	assert.Equal(t, cut{0, 0, 3}, planFilm(early, activityLog{})[0])

	one.Cameras[0].Seconds = 30 // The camera went off.
	assert.Equal(t, []cut{{0, 16, 26}, {1, 56, 63}, {1, 145, 150}}, planFilm(one, activityLog{}))
	one.Cameras[0].File, one.Cameras[1].File = "", ""
	assert.Empty(t, planFilm(one, activity))
}

func TestPlanFilmIsShort(t *testing.T) {
	marks := []string{}
	for _, second := range []string{"10", "20", "30", "40", "50", "60", "70", "80", "90", "100", "110", "120", "122",
		"130", "140"} {
		marks = append(marks, `{"at": `+second+`, "kind": "score"}`)
	}
	total, before := 0.0, -1.0
	both := false
	for _, cut := range planFilm(testRecording(t, strings.Join(marks, ",")), activityLog{}) {
		total += cut.to - cut.from
		assert.GreaterOrEqual(t, cut.from, before, "in the order it happened")
		before = cut.to
		both = both || cut.from <= 120 && cut.to >= 122
	}
	assert.LessOrEqual(t, total, filmLongest)
	assert.Greater(t, total, filmLongest-10)
	assert.True(t, both, "the scene with two scores stays")
}

func TestPlanFilmOpensFewVideos(t *testing.T) {
	marks := []string{}
	for second := range 150 { // Something happens all the time, and the cameras take turns.
		marks = append(marks, fmt.Sprintf(`{"at": %d, "kind": "score"}`, second))
	}
	one, activity := testRecording(t, strings.Join(marks, ",")), activityLog{}
	one.Cameras[1].StartsAt, one.Cameras[1].Seconds = 0, 151
	for second := range 150 {
		at := one.Started.Add(time.Duration(second) * time.Second)
		activity.add("a", at, 100*(second/4%2))
		activity.add("b", at, 100-100*(second/4%2))
	}
	cuts := planFilm(one, activity)
	assert.LessOrEqual(t, len(cuts), filmMostCuts)
	assert.NotEmpty(t, cuts)
}

func TestPlanFilmOfAPracticeRun(t *testing.T) {
	one, activity := testRecording(t, `{"at": 0, "kind": "phase"}`), activityLog{}
	assert.Empty(t, planFilm(one, activity))
	for second := range 150 {
		level := 5
		if second >= 70 && second <= 74 {
			level = 80
		}
		activity.add("a", one.Started.Add(time.Duration(second)*time.Second), level)
	}
	cuts := planFilm(one, activity)
	require.Len(t, cuts, 1)
	assert.InDelta(t, 72, (cuts[0].from+cuts[0].to)/2, 2)

	for second := range 150 { // The other camera is as lively all the time.
		activity.add("b", one.Started.Add(time.Duration(second)*time.Second), 100)
	}
	cuts = planFilm(one, activity)
	assert.Less(t, cuts[0].from, 10.0)
	assert.Greater(t, cuts[len(cuts)-1].to, 140.0, "from the whole match")
}

func TestFilmArguments(t *testing.T) {
	one := testRecording(t, "")
	arguments := strings.Join(filmArguments(one, []cut{{0, 16, 26}, {1, 56, 63}}, "http://localhost:8791", "x"), " ")
	assert.Contains(t, arguments, "-ss 17.000 -t 10.000 -i http://localhost:8791/recordings/r1/a.mp4 "+
		"-ss 16.000 -t 7.000 -i http://localhost:8791/recordings/r1/b.mp4")
	assert.Contains(t, arguments, "[v0][v1]concat=n=2:v=1:a=0[film]")
	assert.Regexp(t, `^Q1- a-b 2026-12-26 \d\d-00-00\.mp4$`, filmName(one))
}

func TestActivityLogForgets(t *testing.T) {
	activity, start := activityLog{}, time.Now()
	for i := range 10 {
		activity.add("a", start.Add(time.Duration(i)*time.Hour), i)
	}
	assert.Len(t, activity["a"], 7)
	assert.Equal(t, 8.0, activity.between("a", start.Add(7*time.Hour), start.Add(9*time.Hour)))
	assert.Zero(t, activity.between("b", start, start.Add(time.Hour)))
}

func TestAFilmUsesOnlyWhatMayBeSeen(t *testing.T) {
	var recording recording
	require.NoError(t, json.Unmarshal([]byte(`{"cameras":[{"name":"a","file":"a"},{"name":"b","file":"b",
		"blur":{"state":"ready"}},{"name":"c","file":"c","blur":{"state":"problem"}}]}`), &recording))
	assert.False(t, recording.blurred())
	assert.Equal(t, []string{"a", "b", ""}, []string{recording.Cameras[0].File, recording.Cameras[1].File, recording.Cameras[2].File})
	require.NoError(t, json.Unmarshal([]byte(`{"cameras":[{"name":"a","file":"a","blur":{"state":"waiting"}}]}`), &recording))
	assert.True(t, recording.blurred())
}
