package camera

import (
	"encoding/json"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// evenings is a folder of recordings that were made some time ago.
type evenings struct {
	t      *testing.T
	folder string
}

func (evenings evenings) add(recording Recording, values, logs any) string {
	if recording.Match == "" {
		recording.Match = "Robot enabled"
	}
	if recording.Kind == "" {
		recording.Kind = KindEnable
	}
	recording.Id = recording.Started.Format("2006-01-02 15-04-05 ") + recording.Match
	folder := filepath.Join(evenings.folder, recording.Id)
	require.NoError(evenings.t, os.MkdirAll(folder, 0o755))
	write := func(name string, what any) {
		data, err := json.Marshal(what)
		require.NoError(evenings.t, err)
		require.NoError(evenings.t, os.WriteFile(filepath.Join(folder, name), data, 0o644))
	}
	if values != nil {
		recording.RobotData = true
		write(robotValuesFile, values)
	}
	if logs != nil {
		recording.RobotLog = true
		write(robotLogFile, logs)
	}
	write(recordingFile, recording)
	return recording.Id
}

type object = map[string]any

func robotOf(id string, about object, series ...any) object {
	return object{"recordings": []any{object{"id": id, "starts_at": 1, "about": about, "names": []any{}, "series": series}}}
}

func at(day, hour, minute, second int) time.Time {
	return time.Date(2026, 12, day, hour, minute, second, 0, time.Local)
}

func askFor[T any](t *testing.T, receiver *Receiver, address string) (answer T) {
	r := httptest.NewRequest(http.MethodGet, address, nil)
	r.RemoteAddr, r.Host = "127.0.0.1:5000", "localhost:8791"
	w := httptest.NewRecorder()
	receiver.ServeHTTP(w, r)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &answer))
	return answer
}

// settled asks until everything has been looked through.
func settled(t *testing.T, receiver *Receiver, address string) (answer Timeline) {
	require.Eventually(t, func() bool {
		answer = askFor[Timeline](t, receiver, address)
		line := &receiver.Recorder.timeline
		line.mutex.Lock()
		defer line.mutex.Unlock()
		return answer.Reading == 0 && !line.working
	}, 30*time.Second, 5*time.Millisecond)
	return askFor[Timeline](t, receiver, address)
}

func openFolder(t *testing.T, folder string) *Receiver {
	recorder, _ := newTestRecorder(t, folder, 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Recorder = recorder
	return receiver
}

func TestAnEveningOnOneClock(t *testing.T) {
	folder := evenings{t, t.TempDir()}
	code := func(version string) object { return object{"version": version, "branch": "arm", "built": "x"} }
	earlier := folder.add(Recording{Started: at(23, 20, 0, 0), Seconds: 30}, robotOf("a", object{"seconds": 28, "code": code("111")}), nil)
	first := folder.add(Recording{Started: at(24, 23, 50, 0), Seconds: 30}, robotOf("b", object{"seconds": 28, "code": code("111")}), nil)
	second := folder.add(Recording{Started: at(25, 0, 10, 30), Seconds: 60, Kept: true}, robotOf("c", object{
		"seconds": 58, "code": code("222"), "batteryLow": 8.4,
		"alerts": []any{object{"level": "warning", "text": "Arm is hot", "at": 4}, object{"level": "info", "text": "Hello", "at": 5}},
		"marks":  []any{object{"at": 6, "text": "missed", "by": "Noa"}},
	}, object{"name": "/Robot/SystemStats/BrownedOut", "times": []float64{0, 9, 10}, "values": []bool{false, true, false}}), nil)
	third := folder.add(Recording{Started: at(25, 0, 11, 32), Seconds: 20, Match: "Practice", Kind: KindMatch}, nil, object{
		"brownout_risk_volts": 6.8,
		"robots":              []any{object{"samples": object{"battery": []any{nil, 0, 12.1, 6.62, 12}}}},
	})
	clip := folder.add(Recording{Started: at(25, 0, 10, 40), Seconds: 5, Kind: KindClip, Match: "Clip"}, nil, nil)
	receiver := openFolder(t, folder.folder)

	evening := settled(t, receiver, "/recordings/timeline.json")
	assert.Equal(t, "2026-12-24", evening.Day, "an evening goes on after midnight")
	assert.Equal(t, []timelineDay{{"2026-12-24", 4}, {"2026-12-23", 1}}, evening.Days)
	ids, gaps, words := []string{}, []any{}, []string{}
	for _, one := range evening.Recordings {
		ids, words = append(ids, one.Id), append(words, one.GapWords)
		if one.Gap == nil {
			gaps = append(gaps, nil)
		} else {
			gaps = append(gaps, *one.Gap)
		}
	}
	assert.Equal(t, []string{first, second, clip, third}, ids)
	assert.Equal(t, []any{nil, 1200.0, nil, 2.0}, gaps)
	assert.Equal(t, []string{"", "20 minutes later", "", "right after it"}, words)

	assert.False(t, evening.Recordings[0].NewCode, "the same as the evening before")
	block := evening.Recordings[1]
	assert.True(t, block.NewCode && block.Kept)
	assert.Equal(t, "222, arm", block.Code)
	assert.Equal(t, []string{"Arm is hot", "The robot browned out"}, block.Trouble)
	assert.Equal(t, 8.4, *block.Low)
	assert.Equal(t, []Tick{{5, "alert", "Arm is hot"}, {7, "marked", "missed"}, {10, "error", "The robot browned out"}}, block.Ticks)
	assert.Equal(t, []robotPart{{"c", 1, 58}}, block.Parts)
	assert.Equal(t, []string{"The battery fell to 6.6 V"}, evening.Recordings[3].Trouble)
	require.Len(t, evening.Codes, 1)
	assert.Equal(t, second, evening.Codes[0].Before)

	assert.Equal(t, earlier, settled(t, receiver, "/recordings/timeline.json?day=2026-12-23").Recordings[0].Id)
	assert.Equal(t, "2026-12-23", settled(t, receiver, "/recordings/timeline.json?id="+url.QueryEscape(earlier)).Day)

	step := func(way, id, by string) timelineStep {
		return askFor[timelineStep](t, receiver, "/recordings/timeline.json?by="+by+"&"+way+"="+url.QueryEscape(id))
	}
	for _, test := range []struct {
		way, id, by, want, words string
		same                     bool
	}{
		{"after", first, "", second, "20 minutes later", true},
		{"after", second, "any", third, "right after it", true}, // Not the clip.
		{"after", clip, "any", third, "47 seconds later", true},
		{"after", third, "any", "", "There is no later recording.", false},
		{"before", second, "any", first, "20 minutes earlier", true},
		{"before", first, "any", earlier, "1 day earlier", false},
		{"after", earlier, "trouble", second, "1 day later", false},
		{"before", third, "trouble", second, "right before it", true},
		{"after", earlier, "kept", second, "1 day later", false},
		{"after", second, "kept", "", "There is no later kept one.", false},
		{"after", second, "auto", "", "Nobody knows which autonomous this one ran, or it ran none.", false},
	} {
		found := step(test.way, test.id, test.by)
		id := ""
		if found.Recording != nil {
			id = found.Recording.Id
		}
		assert.Equal(t, test.want, id, "%+v", test)
		assert.Equal(t, test.words, found.Words, "%+v", test)
		assert.Equal(t, test.same, found.SameEvening, "%+v", test)
	}

	// What was found is kept, and not looked for again.
	receiver.Recorder.disk.flush()
	require.NoError(t, os.Remove(filepath.Join(folder.folder, second, robotValuesFile)))
	again := askFor[Timeline](t, openFolder(t, folder.folder), "/recordings/timeline.json")
	assert.Zero(t, again.Reading)
	assert.Equal(t, evening.Recordings, again.Recordings)
}

func TestTheFmsSaysWhichAutonomousRan(t *testing.T) {
	folder := evenings{t, t.TempDir()}
	ids := []string{}
	for i, robot := range []string{"left", "right", "left", "gone"} {
		about := object{"seconds": 28, "modes": []any{object{"mode": "auto", "at": 2}, object{"mode": "teleop", "at": 17}}}
		ids = append(ids, folder.add(Recording{Started: at(25, 18, i, 0), Seconds: 30}, robotOf(robot, about), nil))
	}
	busy := true
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		robot, what, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/v1/robot/recordings/"), "/")
		switch {
		case busy:
			w.WriteHeader(http.StatusForbidden) // Until somebody gives the token the right role.
		case robot == "gone", strings.HasSuffix(r.URL.Path, "/journal"):
			http.NotFound(w, r)
		case what == "values":
			answerJson(w, 200, object{"values": []any{
				object{"name": "/SmartDashboard/Auto Chooser/active", "kind": "text"},
				object{"name": "/DriverStation/OpMode", "kind": "text"},
				object{"name": "/SmartDashboard/Speed/active", "kind": "text"}, object{"name": "/Robot/BrownedOut", "kind": "flag"},
			}})
		default:
			assert.Equal(t, []string{"/SmartDashboard/Auto Chooser/active", "/DriverStation/OpMode", "/Robot/BrownedOut"}, r.URL.Query()["name"])
			// The chooser's word only counts for a program that does not say what runs.
			chosen, series := robot, []any{}
			if robot == "right" {
				chosen = "Something else"
				series = append(series, object{"name": "/DriverStation/OpMode", "kind": "text", "times": []float64{2.1, 17}, "values": []string{robot, "Driving"}})
			}
			answerJson(w, 200, object{"series": append(series,
				object{"name": "/SmartDashboard/Auto Chooser/active", "kind": "text", "times": []float64{0, 1, 20}, "values": []string{"None", chosen, "Next"}},
				object{"name": "/Robot/BrownedOut", "kind": "flag", "times": []float64{0, 5}, "values": []bool{false, robot == "right"}},
			)})
		}
	}))
	t.Cleanup(fms.Close)
	recorder, clock := newTestRecorder(t, folder.folder, 0)
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Recorder = recorder
	_, err = NewFmsFollower(fms.URL, "", receiver, recorder, true)
	require.NoError(t, err)

	evening := settled(t, receiver, "/recordings/timeline.json")
	assert.Empty(t, evening.Recordings[0].Autos, "it may not ask")
	recorder.timeline.mutex.Lock()
	busy = false
	recorder.timeline.mutex.Unlock()
	clock.add(askFactsAgain + time.Second)
	evening = settled(t, receiver, "/recordings/timeline.json")
	assert.Equal(t, []string{"left"}, evening.Recordings[0].Autos)
	assert.Equal(t, []string{"right"}, evening.Recordings[1].Autos)
	assert.Equal(t, []string{"The robot browned out"}, evening.Recordings[1].Trouble)
	assert.Empty(t, evening.Recordings[3].Autos)
	found := askFor[timelineStep](t, receiver, "/recordings/timeline.json?by=auto&after="+url.QueryEscape(ids[0]))
	assert.Equal(t, ids[2], found.Recording.Id)

	recorder.timeline.autosOf = func(id string) ([]string, bool) { return []string{"left, corrected"}, id == ids[1] }
	evening = settled(t, receiver, "/recordings/timeline.json")
	assert.Equal(t, []string{"left"}, evening.Recordings[0].Autos)
	assert.Equal(t, []string{"left, corrected"}, evening.Recordings[1].Autos)
}

func TestThePlaceIsRemembered(t *testing.T) {
	folder := evenings{t, t.TempDir()}
	id := folder.add(Recording{Started: at(25, 18, 0, 0), Seconds: 30}, nil, nil)
	receiver := openFolder(t, folder.folder)
	post := func(from, body string) int {
		r := httptest.NewRequest(http.MethodPost, "/recordings/place", strings.NewReader(body))
		r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		receiver.ServeHTTP(w, r)
		return w.Code
	}
	assert.Nil(t, askFor[Timeline](t, receiver, "/recordings/timeline.json").Place)
	assert.Equal(t, http.StatusNotFound, post("127.0.0.1", `{"id": "../elsewhere", "at": 1}`))
	assert.Equal(t, http.StatusForbidden, post("10.0.100.5", fmt.Sprintf(`{"id": %q, "at": 1}`, id)))
	assert.Equal(t, http.StatusOK, post("127.0.0.1", fmt.Sprintf(`{"id": %q, "at": -2.9}`, id)))
	assert.Equal(t, -2.9, askFor[Timeline](t, receiver, "/recordings/timeline.json").Place.At)
	assert.Equal(t, http.StatusOK, post("127.0.0.1", fmt.Sprintf(`{"id": %q, "at": 12.345}`, id)))
	receiver.Recorder.disk.flush()

	receiver = openFolder(t, folder.folder)
	place := askFor[Timeline](t, receiver, "/recordings/timeline.json").Place
	require.NotNil(t, place)
	assert.Equal(t, []any{id, 12.35}, []any{place.Id, place.At})
	require.NoError(t, receiver.Recorder.Delete(id))
	assert.Nil(t, askFor[Timeline](t, receiver, "/recordings/timeline.json").Place)
}

func TestAThousandRecordingsAreFast(t *testing.T) {
	folder := evenings{t, t.TempDir()}
	times, values := make([]float64, 3000), make([]float64, 3000)
	for i := range times {
		times[i], values[i] = float64(i)/50, 12+float64(i%7)/10
	}
	series := object{"name": "/Robot/BatteryVoltage", "kind": "number", "times": times, "values": values}
	for i := range 1000 {
		folder.add(Recording{Started: at(1+i/40, 18, i%40*3, 0), Seconds: 60},
			robotOf(fmt.Sprint(i), object{"seconds": 58, "code": object{"version": fmt.Sprint(i / 9)}}, series), nil)
	}
	receiver := openFolder(t, folder.folder)
	began := time.Now()
	evening := settled(t, receiver, "/recordings/timeline.json")
	t.Logf("looked through a thousand in %v", time.Since(began))
	assert.Len(t, evening.Recordings, 40)
	began = time.Now()
	const count = 20
	for range count {
		askFor[Timeline](t, receiver, "/recordings/timeline.json?day=2026-12-10")
	}
	each := time.Since(began) / count
	t.Logf("an evening in %v", each)
	assert.Less(t, each, 200*time.Millisecond)
}

func TestTimeBetween(t *testing.T) {
	for _, test := range []struct {
		apart time.Duration
		want  string
	}{
		{-time.Minute, "at the same time"}, {-time.Second, "right after it"}, {42 * time.Second, "42 seconds later"},
		{70 * time.Second, "1 minute later"}, {59*time.Minute + 50*time.Second, "1 hour later"}, {2 * time.Hour, "2 hours later"},
		{65 * time.Minute, "1:05 hours later"}, {24 * time.Hour, "1 day later"}, {10 * time.Hour, "1 day later"},
	} {
		assert.Equal(t, test.want, timeBetween(at(25, 20, 0, 0), at(25, 20, 0, 0).Add(test.apart), "later"), test.apart)
	}
}
