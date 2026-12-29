package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMatchLogsOfATime(t *testing.T) {
	web := setupTestWeb(t)
	started := time.Date(2026, 12, 3, 17, 30, 0, 0, time.Local)
	writeTestMatchLog(t, started, model.Test, "T", 9872)
	writeTestMatchLog(t, started, model.Test, "T", 9871)
	writeTestMatchLog(t, started.Add(10*time.Minute), model.Test, "T", 9871)
	// The clock starts at a moment that the log's name has only to the second.
	event, err := json.Marshal(bus.Event{Seq: 1, Time: started.Add(420 * time.Millisecond), Type: "match.started", Match: "T"})
	require.NoError(t, err)
	path, err := web.arena.Journal.Path(started.Format("2006-01-02"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, append(event, '\n'), 0o644))
	t.Cleanup(func() { os.Remove(path) })

	ask := func(from, to time.Duration) (logs []robotLog) {
		query := url.Values{"from": {started.Add(from).Format(time.RFC3339Nano)}, "to": {started.Add(to).Format(time.RFC3339Nano)}}
		recorder := web.getHttpResponse("/api/v1/match_logs?" + query.Encode())
		require.Equal(t, 200, recorder.Code, recorder.Body.String())
		var answer struct{ Logs []robotLog }
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		return answer.Logs
	}
	logs := ask(-3*time.Second, time.Minute)
	require.Len(t, logs, 2)
	log := logs[0]
	assert.ElementsMatch(t, []int{9871, 9872}, []int{log.Team, logs[1].Team})
	assert.Equal(t, "B2", log.Station)
	assert.True(t, log.Start.Equal(started.Add(420*time.Millisecond)), log.Start)
	assert.Equal(t, []float64{0.5, 1, 1.5, 2, 2.5, 3}, log.Samples.Time)
	assert.Equal(t, 6.5, *log.Samples.Battery[3])
	assert.Equal(t, 9, *log.Samples.TripMs[0])
	assert.Equal(t, []int{0, 2, 2, 2, 2, 2}, log.Samples.Lost)
	assert.Nil(t, log.Samples.DsEnabled[0], "this log does not have it")
	assert.Equal(t, "watch", log.Report.Verdict)

	assert.Len(t, ask(2*time.Second, 3*time.Second), 2, "a clip from the middle")
	assert.Len(t, ask(0, 15*time.Minute), 3)
	assert.Empty(t, ask(time.Minute, 2*time.Minute))
	assert.Empty(t, ask(-time.Hour, -time.Minute))
	for _, query := range []string{"", "?from=now&to=then", "?from=2026-12-03T18:00:00Z&to=2026-12-03T17:00:00Z"} {
		assert.Equal(t, 400, web.getHttpResponse("/api/v1/match_logs"+query).Code, query)
	}
}

func TestSamplesOfABrokenConnection(t *testing.T) {
	row := func(linked bool, volts float64, lost int) MatchLogRow {
		return MatchLogRow{DsLinked: true, RobotLinked: linked, BatteryVoltage: volts, MissedPacketCount: lost,
			DsReportedStatusValid: true}
	}
	samples := samplesOf(MatchLog{Rows: []MatchLogRow{row(true, 12, 40), row(true, 0, 43), row(false, 12, 50), row(true, 11, 2)}})
	assert.Equal(t, []bool{true, true, false, true}, samples.Connected)
	assert.Equal(t, []int{0, 3, 7, 0}, samples.Lost, "a driver station that starts again counts from the beginning")
	known := ""
	for i := range samples.Battery {
		known += fmt.Sprint(samples.Battery[i] != nil, samples.TripMs[i] != nil, *samples.DsEnabled[i], " ")
	}
	// What was measured last is still in the log after the robot has gone.
	assert.Equal(t, "true true false false true false false false false true true false ", known)
	data, err := json.Marshal(samplesOf(MatchLog{}))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "null")
}
