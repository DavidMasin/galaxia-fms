package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLoggedPlay(t *testing.T) {
	play, ok := parseLoggedPlay("20261202173000_Qualification_Match_Q12_254.csv")
	if assert.True(t, ok) {
		assert.Equal(t, model.Qualification, play.MatchType)
		assert.Equal(t, "Q12", play.ShortName)
		assert.Equal(t, 254, play.Team)
		assert.Equal(t, time.Date(2026, 12, 2, 17, 30, 0, 0, time.Local), play.Started)
		assert.Equal(t, filepath.Join(matchLogsDir(), play.File), play.Path)
	}

	play, ok = parseLoggedPlay("20261202173000_Playoff_Match_F_1_2_1678.csv")
	if assert.True(t, ok, "a short name may hold underscores") {
		assert.Equal(t, "F_1_2", play.ShortName)
		assert.Equal(t, 1678, play.Team)
	}

	for _, name := range []string{
		"../20261202173000_Test_Match_T_254.csv", "20261202173000_Test_Match_T_254.csv/x", "notes.txt",
		"20261202173000_Nonsense_Match_T_254.csv", "20261302173000_Test_Match_T_254.csv",
		"20261202173000_Test_Match_T_0.csv",
	} {
		_, ok := parseLoggedPlay(name)
		assert.False(t, ok, name)
	}
}

func TestPlayEventsPicksOutOneMatch(t *testing.T) {
	logStarted := time.Date(2026, 12, 2, 17, 30, 0, 0, time.Local)
	at := func(seconds float64) time.Time {
		return logStarted.Add(time.Duration(seconds * float64(time.Second)))
	}
	matchStart := at(0.4)
	events := []bus.Event{
		{Seq: 1, Time: at(-200), Type: "match.started", Match: "T"},
		{Seq: 2, Time: at(-60), Type: "match.ended", Match: "T"},
		{Seq: 3, Time: at(-30), Type: "match.loaded", Match: "T"},
		{Seq: 4, Time: at(-5), Type: "match.countdown", Match: "T"},
		{Seq: 5, Time: at(0.4), Type: "match.started", Match: "T",
			Data: map[string]any{"time": matchStart.UTC().Format(time.RFC3339Nano)}},
		{Seq: 6, Time: at(0.5), Type: "match.phase_changed", Match: "T", Data: map[string]any{"phase": "auto"}},
		{Seq: 7, Time: at(10), Type: "score.changed", Match: "T"},
		{Seq: 8, Time: at(150), Type: "match.ended", Match: "T"},
		{Seq: 9, Time: at(200), Type: "match.committed", Match: "T"},
		{Seq: 10, Time: at(260), Type: "match.loaded", Match: "T"},
		{Seq: 11, Time: at(290), Type: "match.started", Match: "T"},
	}
	picked, start := playEvents(events, loggedPlay{ShortName: "T", Started: logStarted}, 150)
	assert.True(t, start.Equal(matchStart), "time zero is the match's own start time")
	var seqs []uint64
	for _, event := range picked {
		seqs = append(seqs, event.Seq)
	}
	assert.Equal(t, []uint64{4, 5, 6, 7, 8, 9}, seqs, "from the countdown to before the next match is loaded")

	// An idle field: nothing after the match is loaded, so the events stop a while after it ended.
	idle := append(append([]bus.Event{}, events[:9]...), bus.Event{Seq: 12, Time: at(1000), Type: "device.input"})
	picked, _ = playEvents(idle, loggedPlay{ShortName: "T", Started: logStarted}, 150)
	assert.Equal(t, uint64(9), picked[len(picked)-1].Seq)

	// Without the start event, the events naming the match around the log are used.
	var withoutStart []bus.Event
	for _, event := range events {
		if event.Seq != 5 {
			withoutStart = append(withoutStart, event)
		}
	}
	picked, start = playEvents(withoutStart, loggedPlay{ShortName: "T", Started: logStarted}, 150)
	assert.True(t, start.Equal(logStarted))
	seqs = nil
	for _, event := range picked {
		seqs = append(seqs, event.Seq)
	}
	assert.Equal(t, []uint64{2, 3, 4, 6, 7, 8, 9, 10, 11}, seqs, "a minute before to five minutes after")
}

// writeTestMatchLog writes a small log for a team, and removes it when the test ends.
func writeTestMatchLog(t *testing.T, started time.Time, matchType model.MatchType, shortName string, team int) string {
	require.Nil(t, os.MkdirAll(matchLogsDir(), 0755))
	name := fmt.Sprintf("%s_%s_Match_%s_%d.csv", started.Format(matchLogFileTimeLayout), matchType, shortName, team)
	path := filepath.Join(matchLogsDir(), name)
	csv := "matchTimeSec,packetType,teamId,allianceStation,dsLinked,radioLinked,rioLinked,robotLinked,auto," +
		"enabled,emergencyStop,autonomousStop,batteryVoltage,missedPacketCount,dsRobotTripTimeMs,rxRate,txRate," +
		"signalNoiseRatio\n"
	for i := 1; i <= 6; i++ {
		volts := 12.4
		if i == 4 {
			volts = 6.5
		}
		csv += fmt.Sprintf("%.1f,22,%d,B2,true,true,true,true,%v,true,false,false,%.2f,%d,%d,-1,-1,-1\n",
			float64(i)*0.5, team, i < 3, volts, i*2, 8+i)
	}
	require.Nil(t, os.WriteFile(path, []byte(csv), 0644))
	t.Cleanup(func() { os.Remove(path) })
	return name
}

func readZip(t *testing.T, body []byte) map[string]string {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	require.Nil(t, err)
	files := map[string]string{}
	for _, file := range reader.File {
		opened, err := file.Open()
		require.Nil(t, err)
		data, err := io.ReadAll(opened)
		require.Nil(t, err)
		opened.Close()
		files[file.Name] = string(data)
	}
	return files
}

func TestTeamMatchLogsAndExport(t *testing.T) {
	web := setupTestWeb(t)
	started := time.Date(2026, 12, 2, 17, 30, 0, 0, time.Local)
	name := writeTestMatchLog(t, started, model.Test, "T", 9871)
	older := writeTestMatchLog(t, started.Add(-time.Hour), model.Test, "T", 9871)
	writeTestMatchLog(t, started, model.Test, "T", 9872)

	// The field's journal for that day, with this match and one after it.
	day := started.Format("2006-01-02")
	journalPath, err := web.arena.Journal.Path(day)
	require.Nil(t, err)
	require.Nil(t, os.MkdirAll(filepath.Dir(journalPath), 0755))
	var journal strings.Builder
	for _, event := range []bus.Event{
		{Seq: 1, Time: started.Add(-3 * time.Second), Type: "match.countdown", Match: "T"},
		{Seq: 2, Time: started.Add(200 * time.Millisecond), Type: "match.started", Match: "T"},
		{Seq: 3, Time: started.Add(time.Second), Type: "match.phase_changed", Match: "T",
			Data: map[string]any{"phase": "auto"}},
		{Seq: 4, Time: started.Add(3 * time.Second), Type: "match.ended", Match: "T"},
		{Seq: 5, Time: started.Add(time.Minute), Type: "match.loaded", Match: "T"},
	} {
		line, _ := json.Marshal(event)
		journal.Write(append(line, '\n'))
	}
	require.Nil(t, os.WriteFile(journalPath, []byte(journal.String()), 0644))
	t.Cleanup(func() { os.Remove(journalPath) })

	// The field cameras recorded it, and not the older one.
	assert.Equal(t, 204, reportCameras(t, web, `{"recordings":[{"id":"evening T","kind":"match","match":"Test Match",
		"seconds":60,"cameras":["pi"],"started":"`+started.Add(-3*time.Second).Format(time.RFC3339)+`"}]}`))

	recorder := web.getHttpResponse("/match_logs/team/9871")
	assert.Equal(t, 200, recorder.Code)
	body := recorder.Body.String()
	assert.Equal(t, 1, strings.Count(body, `href="/cameras?recording=evening+T"`))
	assert.Contains(t, body, "Test match")
	assert.Contains(t, body, "6.50 V", "the lowest battery")
	assert.Contains(t, body, "0.5 s under\n          7 V")
	assert.Contains(t, body, "/match_logs/file/"+name+"/export")
	assert.Less(t, strings.Index(body, name), strings.Index(body, older), "newest first")
	assert.NotContains(t, body, "_9872.csv", "only the team asked for")

	recorder = web.getHttpResponse("/match_logs/team?team=9871")
	assert.Equal(t, 303, recorder.Code)
	assert.Equal(t, "/match_logs/team/9871", recorder.Header().Get("Location"))

	recorder = web.getHttpResponse("/match_logs")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `href="/match_logs/team/9871"`)

	recorder = web.getHttpResponse("/match_logs/file/" + name)
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Download for the team")

	assert.Equal(t, 404, web.getHttpResponse("/match_logs/file/..%2Fevent.db").Code)
	assert.Equal(t, 404, web.getHttpResponse("/match_logs/file/20200101000000_Test_Match_T_1.csv/export").Code)

	recorder = web.getHttpResponse("/match_logs/file/" + name + "/export")
	require.Equal(t, 200, recorder.Code)
	assert.Equal(t, "application/zip", recorder.Header().Get("Content-Type"))
	assert.Contains(t, recorder.Header().Get("Content-Disposition"), "team9871-t-20261202-173000.zip")
	files := readZip(t, recorder.Body.Bytes())
	assert.ElementsMatch(
		t, []string{"README.txt", "telemetry.csv", "events.jsonl", "match.json", "replay.html"}, keys(files),
	)
	assert.Contains(t, files["README.txt"], "Team 9871, Test match, station B2")
	assert.Contains(t, files["README.txt"], "Battery: lowest 6.50 V at 2.0 s")
	assert.Contains(t, files["README.txt"], `field cameras (pi). It is not in this file; at the field it is called "evening T".`)
	assert.Equal(t, 4, strings.Count(files["events.jsonl"], "\n"), "the countdown to the end, not the next match")
	assert.Contains(t, files["telemetry.csv"], "batteryVoltage")
	var summary map[string]any
	require.Nil(t, json.Unmarshal([]byte(files["match.json"]), &summary))
	assert.Equal(t, 9871.0, summary["team"])
	assert.Nil(t, summary["scheduled"], "a test match is not stored")
	assert.Contains(t, files["replay.html"], "<title>Team 9871 - Test match</title>")
	assert.Contains(t, files["replay.html"], `"phase":"auto"`)
	assert.Contains(t, files["replay.html"], "Chart.js", "the chart library goes inside the page")
}

func TestMatchLogsExportOfAScheduledMatch(t *testing.T) {
	web := setupTestWeb(t)
	match := &model.Match{Type: model.Qualification, ShortName: "Q9871", LongName: "Qualification 9871",
		Red1: 9873, Blue2: 9874}
	require.Nil(t, web.arena.Database.CreateMatch(match))
	started := time.Date(2026, 12, 2, 18, 0, 0, 0, time.Local)
	redName := writeTestMatchLog(t, started, model.Qualification, "Q9871", 9873)
	writeTestMatchLog(t, started, model.Qualification, "Q9871", 9874)
	writeTestMatchLog(t, started, model.Qualification, "Q98710", 9875)

	recorder := web.getHttpResponse(fmt.Sprintf("/match_logs/export/%d", match.Id))
	require.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Header().Get("Content-Disposition"), "q9871-logs.zip")
	files := readZip(t, recorder.Body.Bytes())
	assert.Len(t, files, 10, "a folder of five files for each of the two teams")
	assert.Contains(t, files["team9873-q9871-20261202-180000/README.txt"], "Team 9873, Qualification Q9871")
	assert.Contains(t, files, "team9874-q9871-20261202-180000/replay.html")
	var summary map[string]any
	require.Nil(t, json.Unmarshal([]byte(files["team9873-q9871-20261202-180000/match.json"]), &summary))
	assert.Equal(t, "Q9871", summary["scheduled"].(map[string]any)["shortName"])

	// The page of a scheduled match's play names the match it belongs to.
	recorder = web.getHttpResponse("/match_logs/file/" + redName)
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Q9871")

	assert.Equal(t, 404, web.getHttpResponse("/match_logs/export/12345").Code)
	empty := &model.Match{Type: model.Qualification, ShortName: "Q9872", LongName: "Qualification 9872"}
	require.Nil(t, web.arena.Database.CreateMatch(empty))
	assert.Equal(t, 404, web.getHttpResponse(fmt.Sprintf("/match_logs/export/%d", empty.Id)).Code)
}

func keys(files map[string]string) []string {
	var names []string
	for name := range files {
		names = append(names, name)
	}
	return names
}
