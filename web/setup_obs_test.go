package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
)

func readObsState(t *testing.T, body []byte) obsState {
	var state obsState
	require.NoError(t, json.Unmarshal(body, &state))
	return state
}

func TestObsPage(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/setup/obs")
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "OBS and Streaming")
	assert.Contains(t, recorder.Body.String(), "/static/js/setup_obs.js")

	recorder = web.getHttpResponse("/setup/obs/state")
	assert.Equal(t, http.StatusOK, recorder.Code)
	state := readObsState(t, recorder.Body.Bytes())
	assert.False(t, state.Settings.Enabled)
	assert.Equal(t, model.DefaultObsAddress, state.Settings.Address)
	assert.True(t, state.Settings.RecordMatches)
	assert.Equal(t, model.DefaultObsRecordAfterSec, state.Settings.RecordAfterSec)
	assert.False(t, state.Status.Connected)
}

func TestObsGuidePage(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/setup/obs")
	assert.Contains(t, recorder.Body.String(), `href="/setup/obs/guide"`)

	recorder = web.getHttpResponse("/setup/obs/guide")
	assert.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	for _, text := range []string{"Set up OBS", "Scenes and sources", "Connect Galaxia to OBS",
		"What happens in a match", "Streaming to YouTube", "Internet on a field without it", "Other ways to record",
		"Enable WebSocket server", "YouTube - RTMPS", "6000 Kbps"} {
		assert.Contains(t, body, text)
	}
}

func TestObsSettingsSave(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.postHttpResponse("/setup/obs/settings", `{"enabled": true, "address": " 10.0.100.40 ",
		"password": "hunter2", "recordMatches": false, "recordAfterSec": 20, "preMatchScene": "Pre",
		"matchScene": " Match ", "resultsScene": "Results"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	assert.NotContains(t, recorder.Body.String(), "hunter2", "the password is never sent back")
	state := readObsState(t, recorder.Body.Bytes())
	assert.True(t, state.Settings.PasswordSet)
	assert.True(t, state.Status.Enabled)

	settings, err := web.arena.Database.GetEventSettings()
	require.NoError(t, err)
	assert.True(t, settings.ObsEnabled)
	assert.Equal(t, "10.0.100.40", settings.ObsAddress)
	assert.Equal(t, "hunter2", settings.ObsPassword)
	assert.False(t, settings.ObsRecordMatches)
	assert.Equal(t, 20, settings.ObsRecordAfterSec)
	assert.Equal(t, "Match", settings.ObsMatchScene)

	// Without a password in the save, the saved one is kept; an empty address goes back to the default.
	recorder = web.postHttpResponse("/setup/obs/settings", `{"enabled": false, "address": "", "recordAfterSec": 5}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	settings, _ = web.arena.Database.GetEventSettings()
	assert.Equal(t, "hunter2", settings.ObsPassword)
	assert.Equal(t, model.DefaultObsAddress, settings.ObsAddress)
	assert.False(t, settings.ObsEnabled)

	for _, body := range []string{
		`{"address": "http://obs:4455"}`,
		`{"recordAfterSec": -1}`,
		`{"recordAfterSec": 601}`,
		`not json`,
	} {
		recorder = web.postHttpResponse("/setup/obs/settings", body)
		assert.Equal(t, http.StatusBadRequest, recorder.Code, body)
		assert.Contains(t, recorder.Body.String(), `"error"`, body)
	}
}

func TestObsCommandWithoutConnection(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.postHttpResponse("/setup/obs/command", `{"command": "startStream"}`)
	assert.Equal(t, http.StatusConflict, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "not running")
}

// The OBS settings take a small JSON body; one far past it is refused instead of read into memory.
func TestObsSettingsRefuseAHugeBody(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.postHttpResponse("/setup/obs/settings", `{"host":"`+strings.Repeat("a", 2<<20)+`"}`)
	assert.Equal(t, 400, recorder.Code)
}
