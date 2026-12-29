package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func eventually(t *testing.T, condition func() bool, message string) {
	t.Helper()
	require.Eventually(t, condition, 8*time.Second, 5*time.Millisecond, message)
}

func (field *Field) sensorState(name string) SensorState {
	for _, sensor := range field.State().Sensors {
		if sensor.Name == name {
			return sensor
		}
	}
	return SensorState{}
}

// start runs a pretended field beside a robot program, which it returns as another client of the same server.
func start(t *testing.T) (*Field, *nt4.TestServer, func(topic, kind string, values ...any)) {
	field, err := NewField(filepath.Join(t.TempDir(), "folder", "field.json"))
	require.NoError(t, err)
	robot := nt4.NewTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		field.Run(ctx, robot.Address())
		close(ended)
	}()
	t.Cleanup(func() {
		cancel()
		<-ended
	})
	eventually(t, func() bool { return field.State().Connected }, "never connected")
	code, err := nt4.Dial(ctx, robot.Address(), "robot-code")
	require.NoError(t, err)
	t.Cleanup(code.Close)
	return field, robot, func(topic, kind string, values ...any) {
		publisher, err := code.Publish(topic, kind)
		require.NoError(t, err)
		for _, value := range values {
			require.NoError(t, publisher.Set(value))
		}
	}
}

func TestSensorsComeFromTheCode(t *testing.T) {
	field, robot, say := start(t)
	say("/Galaxia/Uses/goal/beam", "string", "count", "switch")
	say("/Galaxia/Uses/goal/strip", "string", "lamp")
	say("/Galaxia/Uses/Goal beam", "string", "switch")
	eventually(t, func() bool { return len(field.State().Unknown) == 1 }, "a name that cannot be is not shown")
	assert.Len(t, field.State().Sensors, 1)
	assert.True(t, field.sensorState("goal/beam").Used)

	require.NoError(t, field.Do(Order{Do: "pass", Name: "goal/beam"}))
	eventually(t, func() bool { return robot.Value("/Galaxia/Count/goal/beam") == int64(1) }, "not counted")
	eventually(t, func() bool { return !field.sensorState("goal/beam").On }, "a click does not end")
	assert.Equal(t, true, robot.Value("/Galaxia/Field/goal/Online"))
	eventually(t, func() bool { return robot.Value("/Galaxia/Heartbeat") != nil }, "no heartbeat")

	// They are there the next time.
	again, err := NewField(field.file)
	require.NoError(t, err)
	assert.Equal(t, "goal/beam", again.State().Sensors[0].Name)
}

func TestAShotRunsByItself(t *testing.T) {
	field, robot, say := start(t)
	require.NoError(t, field.Do(Order{Do: "add", Name: "goal/beam", Kind: Switch,
		After: &After{Mark: "shot", Seconds: 0.1, Percent: 100}}))
	require.NoError(t, field.Do(Order{Do: "add", Name: "goal/miss", Kind: Counter,
		After: &After{Mark: "shot", Percent: 0}}))
	require.NoError(t, field.Do(Order{Do: "addStopwatch", Name: "flight", Start: "mark/shot", Stop: "goal/beam"}))
	say("/Galaxia/Mark/shot", "boolean", true, false)
	eventually(t, func() bool { return robot.Value("/Galaxia/Stopwatch/flight") != nil }, "no run")
	assert.InDelta(t, 0.1, robot.Value("/Galaxia/Stopwatch/flight"), 0.09)
	eventually(t, func() bool { return robot.Value("/Galaxia/Measure/flight") != nil }, "no measurement")
	assert.Equal(t, 0.0, field.sensorState("goal/miss").Number)
	assert.Equal(t, 1, field.State().Marks[0].Count)
}

func TestLampsAndTheirWords(t *testing.T) {
	field, _, say := start(t)
	say("/Galaxia/Ask/goal/lamp", "boolean", true)
	say("/Galaxia/Ask/goal/screen", "string", "Auto 3")
	say("/Galaxia/Ask/goal/strip", "string", "blink red 200")
	eventually(t, func() bool { return len(field.State().Lamps) == 3 }, "not shown")
	lamps := field.State().Lamps
	assert.Equal(t, "On", lamps[0].Text)
	assert.Nil(t, lamps[1].Command)
	assert.Equal(t, "blink", lamps[2].Command.P)
}

func TestWithoutTheFieldNothingIsSaid(t *testing.T) {
	field, robot, _ := start(t)
	require.NoError(t, field.Do(Order{Do: "add", Name: "goal/dist", Kind: Number}))
	require.NoError(t, field.Do(Order{Do: "silent", On: true}))
	eventually(t, func() bool { return !field.State().Connected }, "still there")
	number := 4.0
	require.NoError(t, field.Do(Order{Do: "set", Name: "goal/dist", Number: &number}))
	require.NoError(t, field.Do(Order{Do: "silent"}))
	eventually(t, func() bool { return robot.Value("/Galaxia/Field/goal/dist") == 4.0 }, "not told after it came back")

	require.NoError(t, field.Do(Order{Do: "away", Name: "goal", On: true}))
	eventually(t, func() bool { return robot.Value("/Galaxia/Field/goal/Online") == false }, "still online")
	assert.ErrorContains(t, field.Do(Order{Do: "set", Name: "goal/dist", Number: &number}), "not connected")
}

func TestOnlyThisComputer(t *testing.T) {
	for _, own := range []string{"localhost", "localhost:5810", "127.0.0.1:5810"} {
		address, err := thisComputer(own)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1:5810", address)
	}
	for _, other := range []string{"10.59.87.2", "10.59.87.2:5810", "robot.local", "localhost.example:5810", ""} {
		_, err := thisComputer(other)
		assert.Error(t, err, other)
	}

	field, err := NewField(filepath.Join(t.TempDir(), "field.json"))
	require.NoError(t, err)
	for _, test := range []struct {
		host, origin string
		status       int
	}{
		{"127.0.0.1:8790", "", 200}, {"localhost:8790", "http://localhost:8790", 200},
		{"evil.example:8790", "", 403}, {"127.0.0.1:8790", "https://evil.example", 403},
	} {
		body, _ := json.Marshal(Order{Do: "stop", On: true})
		request := httptest.NewRequest("POST", "http://"+test.host+"/api/do", bytes.NewReader(body))
		request.Header.Set("Origin", test.origin)
		recorder := httptest.NewRecorder()
		field.Page().ServeHTTP(recorder, request)
		assert.Equal(t, test.status, recorder.Code, test)
	}
	recorder := httptest.NewRecorder()
	field.Page().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/", nil))
	assert.Contains(t, recorder.Body.String(), "Nothing here is real")
}

func TestABrokenFileIsNotOverwritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "field.json")
	for _, text := range []string{"{", `{"sensors":[null]}`, `{"sensors":[{"name":"goal/beam","kind":"gate"}]}`} {
		require.NoError(t, os.WriteFile(file, []byte(text), 0o644))
		_, err := NewField(file)
		assert.ErrorContains(t, err, "field.json")
	}
}
