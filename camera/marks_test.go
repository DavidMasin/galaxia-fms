package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/annotate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMarkWithOnePress(t *testing.T) {
	bench := newReplayBench(t)
	mark := func(body string) *httptest.ResponseRecorder {
		return bench.ask("POST", "/recordings/mark", "127.0.0.1", body)
	}
	assert.Equal(t, 409, mark(`{}`).Code, "nothing is recorded")
	assert.JSONEq(t, `{"recording": false}`, bench.ask("GET", "/recordings/mark", "127.0.0.1", "").Body.String())

	camera := plugIn(t, bench.recorder, bench.clock, "pi")
	camera.send(30)
	made, err := bench.recorder.StartByHand("Noas test")
	require.NoError(t, err)
	camera.send(10)
	assert.JSONEq(t, `{"recording": true}`, bench.ask("GET", "/recordings/mark", "127.0.0.1", "").Body.String())
	assert.Equal(t, 403, bench.ask("POST", "/recordings/mark", "10.0.100.7", `{}`).Code)
	assert.Equal(t, 409, mark(`{"ago": 31}`).Code)
	assert.Equal(t, 409, mark(`{"ago": -1}`).Code)
	assert.Equal(t, 200, mark(`{}`).Code, "at once")
	bench.clock.add(20 * time.Second)
	assert.Equal(t, 200, mark(`{"ago": 0.5, "text": " it  shook\n"}`).Code)
	require.NoError(t, bench.recorder.StopByHand())
	bench.recorder.finishing.Wait()

	marks := func() []Mark { return bench.recorder.List().Recordings[0].Marks }
	require.Len(t, marks(), 2)
	assert.Equal(t, Mark{At: -2.34, Kind: "marked", Text: "Marked", markPress: markPress{Late: 3}}, marks()[0])
	assert.Equal(t, Mark{At: 17.16, Kind: "marked", Text: "it shook", markPress: markPress{Late: 3, Note: "it shook"}}, marks()[1])

	// Afterwards: a note for one that is there, a new one, and one taken away.
	target := "/recordings/" + url.PathEscape(made.Id) + "/marks"
	edit := func(body string) int { return bench.ask("POST", target, "127.0.0.1", body).Code }
	assert.Equal(t, 200, edit(`{"at": -2.34, "text": "start"}`))
	assert.Equal(t, 200, edit(`{"at": 5, "text": "slipped"}`))
	assert.Equal(t, 200, edit(`{"at": 17.16, "remove": true}`))
	assert.Equal(t, 409, edit(`{"at": 17.16, "remove": true}`))
	assert.Equal(t, 409, edit(`{"at": 500}`))
	assert.Equal(t, 404, bench.ask("POST", "/recordings/none/marks", "127.0.0.1", `{"at": 1}`).Code)
	require.Len(t, marks(), 2)
	assert.Equal(t, "start", marks()[0].Text)
	assert.Equal(t, 3.0, marks()[0].Late)
	assert.Equal(t, "slipped", marks()[1].Text)

	// They are there after a restart, and in a file that an older program reads.
	bench.recorder.Close()
	again, err := NewRecorder(bench.folder, 0)
	require.NoError(t, err)
	defer again.Close()
	assert.Equal(t, marks(), again.List().Recordings[0].Marks)
}

func TestLogNotesNameNobody(t *testing.T) {
	bench := newReplayBench(t)
	recorder := bench.recorder
	id := "2026-12-29 20-15-01 Noas test"
	recording := &Recording{
		Id: id, Kind: KindMatch, Match: "Noas test", Seconds: 30, RobotData: true, Robots: []string{"a", "b"},
		Marks: []Mark{
			{At: 0, Kind: "phase", Text: "Shift 1"},
			{At: 4, Kind: marked, Text: "Marked by Dana"},
			{At: 7, Kind: marked, Text: "Noa slipped", markPress: markPress{Late: 3, Note: "Noa slipped"}},
			{At: 20, Kind: marked, Text: "Marked", markPress: markPress{Late: 1.5}},
		},
		Run: &RecordedRun{Id: 7, Driver: "Noa", Part: "Danas cones", PartId: "drill:4", Note: "Noa again", StartsAt: 1, Marks: []float64{24}},
		Cameras: []*RecordedCamera{
			{Name: "noas-laptop", File: "x", StartsAt: -3, Seconds: 13, base: "noas-laptop"},
			{Name: "noas-laptop", File: "y", StartsAt: 14, Seconds: 19, base: "noas-laptop_2"},
			{Name: "pi", Problem: "Nothing was recorded", base: "pi"},
		},
	}
	recorder.mutex.Lock()
	recorder.list = append(recorder.list, recording)
	recorder.mutex.Unlock()
	require.NoError(t, os.MkdirAll(recorder.folder+"/"+id, 0o755))
	robot := func(name string, startsAt float64, startUs int64, battery string) keptRobot {
		about := fmt.Sprintf(`{"id": %q, "driver": "Noa", "title": "Noa", "startUs": %d, "modes": [{"mode": "auto", "at": 0}, {"mode": "disabled", "at": 9}],
			"marks": [{"at": 2, "text": "Dana saw it", "by": "Dana"}], "limits": [{"name": "Danas limit", "topic": "/Arm/Current", "at": 3}],
			"code": {"version": "1a2b3c4d5", "branch": "arm-tuning", "changed": true, "project": "Danas robot"}}`, name, startUs)
		return keptRobot{Id: name, StartsAt: startsAt, About: json.RawMessage(about), Battery: battery}
	}
	data, err := json.Marshal(robotValues{Recordings: []keptRobot{robot("a", 0.5, 100_500_000, "3"), robot("b", 12, 112_000_000, "")}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(recorder.folder+"/"+id+"/"+robotValuesFile, data, 0o644))

	rename := func(name string) string { return map[string]string{"noas-laptop": "Stands", "pi": "Pi"}[name] }
	notes, err := recorder.LogNotes(id, false, rename)
	require.NoError(t, err)
	assert.EqualValues(t, 100_000_000, notes.StartUs)
	assert.Equal(t, []annotate.Text{{At: 7}, {At: 10}, {At: 21.5}, {At: 25}, {At: 2.5}, {At: 14}}, notes.Marks, "when it was pressed")
	assert.Equal(t, []annotate.Text{{At: 1, Text: "Drill"}}, notes.Practice)
	assert.Equal(t, []annotate.Text{{At: 0, Text: "Shift 1"}}, notes.Match)
	assert.Equal(t, []annotate.Text{{At: 0.5, Text: "Battery 3"}}, notes.Batteries)
	assert.Equal(t, annotate.Text{At: 9.5, Text: "Disabled"}, notes.Modes[1])
	assert.Equal(t, []annotate.Camera{{Name: "Stands", Films: []annotate.Span{{From: -3, To: 10}, {From: 14, To: 33}}}, {Name: "Pi"}}, notes.Cameras)

	log := func(notes annotate.Notes) string {
		var out bytes.Buffer
		// One entry "a", a boolean, with one value at 97 s.
		start := "\x00\x01\x00\x00\x00\x01\x00\x00\x00a\x07\x00\x00\x00boolean\x00\x00\x00\x00"
		plain := "WPILOG\x00\x01\x00\x00\x00\x00" + "\x00\x00" + string(rune(len(start))) + "\x00" + start + "\x30\x01\x01\x40\x1b\xc8\x05\x01"
		require.NoError(t, annotate.Write(&out, strings.NewReader(plain), notes))
		return out.String()
	}
	made := log(notes)
	assert.Contains(t, made, "arm-tuning")
	for _, private := range []string{"noa", "dana"} {
		assert.NotContains(t, strings.ToLower(made), private)
	}

	// Allowed: what was typed at marks, and still not who did it, nor the names of drills and limits.
	allowed, err := recorder.LogNotes(id, true, rename)
	require.NoError(t, err)
	assert.NotEqual(t, notes.Fingerprint(), allowed.Fingerprint())
	made = log(allowed)
	assert.Contains(t, made, "Noa slipped")
	assert.Contains(t, made, "Dana saw it")
	for _, private := range []string{"Marked by", "Danas", "Noa again"} {
		assert.NotContains(t, made, private)
	}

	_, err = recorder.LogNotes("none", false, nil)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestBatteryOfARobotsRecording(t *testing.T) {
	began := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)
	asked := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		uses := map[string]any{"uses": []any{map[string]any{"recording": "early"}}}
		if r.URL.Path == "/api/v1/batteries" {
			uses = map[string]any{
				"current": map[string]any{"battery": "2", "name": "Noas", "since": began.Add(10 * time.Minute)},
				"batteries": []any{
					map[string]any{"id": "1", "name": "Danas", "lastUsed": began}, map[string]any{"id": "2", "lastUsed": nil},
					map[string]any{"id": "3", "lastUsed": began.Add(-24 * time.Hour)},
				},
			}
		}
		answerJson(w, 200, uses)
	}))
	defer server.Close()
	follower, err := NewFmsFollower(server.URL, "", nil, &Recorder{}, true)
	require.NoError(t, err)
	batteries := follower.askBatteries(context.Background(), began.Add(-time.Minute))
	assert.Equal(t, []string{"/api/v1/batteries", "/api/v1/batteries/1"}, asked, "only those that were used since")
	assert.Equal(t, "1", batteries.of(robotRecording{Id: "early", Started: began}))
	assert.Equal(t, "", batteries.of(robotRecording{Id: "between", Started: began.Add(5 * time.Minute)}), "nobody knows")
	assert.Equal(t, "2", batteries.of(robotRecording{Id: "new", Started: began.Add(15 * time.Minute)}))

	server.Close()
	assert.Equal(t, "", follower.askBatteries(context.Background(), began).of(robotRecording{Id: "early", Started: began}))
}
