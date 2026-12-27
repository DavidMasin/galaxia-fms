package main

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const stationAddress, fieldAddress = "10.0.100.20:5000", "10.0.100.5:8770"

// matchField is a field where a match runs, when match says so.
type matchField struct {
	fieldctl.Hardware
	match bool
}

func (hardware *matchField) FmsRunning(ctx context.Context) bool {
	return hardware.match || hardware.Hardware.FmsRunning(ctx)
}

func (hardware *matchField) FieldStatus(ctx context.Context) (*fieldctl.FieldStatus, error) {
	return &fieldctl.FieldStatus{MatchRunning: hardware.match}, nil
}

func stationKey(t *testing.T) *fieldctl.StationKey {
	base := secrets.Base
	defer func() { secrets.Base = base }()
	secrets.Base = t.TempDir()
	key, err := fieldctl.LoadStationKey()
	require.Nil(t, err)
	return key
}

func send(handler http.Handler, key *fieldctl.StationKey, method, path, body, remote, host string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr, r.Host = remote, host
	if key != nil {
		if header := key.Sign(fieldAddress, method, path, []byte(body)); header != "" {
			r.Header.Set(fieldctl.StationHeader, header)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func hello(t *testing.T, handler http.Handler, key *fieldctl.StationKey) string {
	state := ""
	for i := 0; i < 2 && state == ""; i++ {
		code, body := send(handler, key, "POST", fieldctl.StationHelloPath, `{"name":"GALAXIA"}`, stationAddress, fieldAddress)
		require.Equal(t, http.StatusOK, code, body)
		var answer fieldctl.StationAnswer
		require.Nil(t, json.Unmarshal([]byte(body), &answer))
		key.Take(fieldAddress, answer)
		state = answer.State
	}
	return state
}

func letIn(t *testing.T, handler http.Handler, key *fieldctl.StationKey) string {
	hello(t, handler, key)
	_, body := send(handler, nil, "GET", "/api/driver-stations", "", "127.0.0.1:5000", "localhost:8770")
	var views []fieldctl.StationView
	require.Nil(t, json.Unmarshal([]byte(body), &views))
	require.NotEmpty(t, views)
	code, body := send(handler, nil, "POST", "/api/driver-stations", `{"action":"accept","key":"`+views[0].Key+`"}`,
		"127.0.0.1:5000", "localhost:8770")
	require.Equal(t, http.StatusOK, code, body)
	return views[0].Key
}

func TestTheKeyInPlaceOfASignInAndOfTheFieldKey(t *testing.T) {
	for _, fieldKey := range []string{"", "letmein"} {
		s := testServer(t)
		s.profile.Key = fieldKey
		handler := s.routes()
		key := stationKey(t)
		mode := func(key *fieldctl.StationKey) (int, string) {
			return send(handler, key, "POST", "/api/mode", `{"mode":"nope"}`, stationAddress, fieldAddress)
		}
		code, _ := mode(nil)
		assert.Equal(t, http.StatusForbidden, code, "an app of before is refused as before")
		hello(t, handler, key)
		code, body := mode(key)
		assert.Equal(t, http.StatusForbidden, code)
		assert.Contains(t, body, "let this computer in first")

		id := letIn(t, handler, key)
		code, _ = mode(key)
		assert.Equal(t, http.StatusBadRequest, code, "it reaches the handler, which does not know the mode")
		code, _ = mode(nil)
		assert.Equal(t, http.StatusForbidden, code, "the address alone gives nothing")
		// The stop panel's join gets past the key as well (there is no Galaxia here to join).
		code, _ = send(handler, key, "POST", "/api/ds/join", `{"deviceId":"ds-x","station":"R1"}`, stationAddress, fieldAddress)
		assert.Equal(t, http.StatusUnprocessableEntity, code)
		// Setup stays with the field computer.
		code, _ = send(handler, key, "GET", "/api/profile", "", stationAddress, fieldAddress)
		assert.Equal(t, http.StatusForbidden, code)

		code, _ = send(handler, nil, "POST", "/api/driver-stations", `{"action":"remove","key":"`+id+`"}`,
			"127.0.0.1:5000", "localhost:8770")
		assert.Equal(t, http.StatusOK, code)
		code, body = mode(key)
		assert.Equal(t, http.StatusForbidden, code)
		assert.Contains(t, body, "let this computer in first")
	}
}

func TestOnlyTheFieldComputerLetsDriverStationsIn(t *testing.T) {
	handler := testServer(t).routes()
	key := stationKey(t)
	letIn(t, handler, key)
	for _, method := range []string{"GET", "POST"} {
		code, _ := send(handler, key, method, "/api/driver-stations", `{"action":"accept","key":"x"}`, stationAddress, fieldAddress)
		assert.Equal(t, http.StatusForbidden, code, method)
	}
	assert.Equal(t, http.StatusForbidden, request(handler, "POST", "/api/driver-stations", "127.0.0.1:5000",
		"localhost:8770", map[string]string{"Origin": "https://evil.example"}))
	code, _ := send(handler, nil, "POST", fieldctl.StationHelloPath, `{"name":"X"}`, stationAddress, fieldAddress)
	assert.Equal(t, http.StatusBadRequest, code, "a hello has to be signed")
}

func TestAKeyDoesNotGetPastARefusal(t *testing.T) {
	s := testServer(t)
	hardware := &matchField{Hardware: s.controller.Hardware}
	s.controller.Hardware = hardware
	handler := s.routes()
	key := stationKey(t)
	letIn(t, handler, key)
	mode := func(target string) (int, string) {
		return send(handler, key, "POST", "/api/mode", `{"mode":"`+target+`"}`, stationAddress, fieldAddress)
	}

	hardware.match = true
	code, body := mode("fms")
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Contains(t, body, "match is running")
	assert.Nil(t, s.controller.State().Change)

	hardware.match = false
	s.controller.Refresh(t.Context())
	code, body = mode("fms")
	require.Equal(t, http.StatusOK, code, body)
	code, _ = mode("fms-ds")
	assert.Equal(t, http.StatusConflict, code, "another change runs")
	s.controller.Cancel()

	// Kept out on the map wins over the key.
	var ip, mac string
	neighbors, _ := hardware.Neighbors(t.Context())
	for _, neighbor := range neighbors {
		if strings.HasPrefix(neighbor.Ip, "10.0.100.") {
			ip, mac = neighbor.Ip, neighbor.Mac
		}
	}
	require.NotEmpty(t, mac)
	require.Nil(t, s.profile.SetDeviceAccess(mac, &fieldctl.Access{FieldApp: "blocked"}))
	s.controller.RefreshNetwork(t.Context())
	code, body = send(handler, key, "POST", "/api/mode", `{"mode":"normal"}`, ip+":5000", fieldAddress)
	assert.Equal(t, http.StatusForbidden, code)
	assert.Contains(t, body, "has not let this computer into")
}
