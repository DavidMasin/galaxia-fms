package main

import (
	"crypto/ed25519"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReachTheRobotToo(t *testing.T) {
	fieldKey, _, _ := ed25519.GenerateKey(nil)
	stationState, heardJoin := fieldctl.StationAsking, ""
	fieldMux := http.NewServeMux()
	fieldMux.HandleFunc("POST "+fieldctl.StationHelloPath, func(w http.ResponseWriter, r *http.Request) {
		var hello fieldctl.StationHello
		_ = json.NewDecoder(r.Body).Decode(&hello)
		heardJoin = hello.Join
		writeJson(w, http.StatusOK, fieldctl.StationAnswer{State: stationState, Session: "word", Field: fieldKey})
	})
	field := httptest.NewServer(fieldMux)
	defer field.Close()
	a := appWithKey(t, field)

	// Nothing on this computer: nothing to offer either, where the program did not come with the app.
	a.reach.page = "http://127.0.0.1:1"
	a.lookAtReach(t.Context())
	assert.Equal(t, reachView{}, a.reachState())
	assert.ErrorContains(t, a.putReachOn(), "/join")
	assert.False(t, a.sayHello(t.Context()))
	assert.Empty(t, heardJoin)
	stationCode := a.keyState().Code
	assert.NotEmpty(t, stationCode)

	status := join.Status{Found: true, State: join.Asking, Code: "JOIN-CODE", Key: fieldKey, Id: "join-id",
		Station: a.key.key.Id()}
	var confirmed []byte
	joinMux := http.NewServeMux()
	joinMux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, status)
	})
	joinMux.HandleFunc("POST /api/confirm", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Key []byte }
		_ = json.NewDecoder(r.Body).Decode(&request)
		confirmed = request.Key
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	})
	program := httptest.NewServer(joinMux)
	defer program.Close()
	a.reach.page = program.URL

	// Both ask: the field is told that they are one computer, and shows the app's code for both.
	a.lookAtReach(t.Context())
	assert.False(t, a.sayHello(t.Context()))
	assert.Equal(t, "join-id", heardJoin)
	assert.Equal(t, stationCode, a.reachState().Code)
	assert.ErrorContains(t, a.confirmReach(t.Context(), "JOIN-CODE"), "compare it again")
	assert.ErrorContains(t, a.confirmReach(t.Context(), ""), "compare it again")
	assert.Nil(t, confirmed)

	// Let in before anybody pressed here: the code to compare is still the one that the field showed.
	stationState, status.State = fieldctl.StationIn, join.In
	assert.True(t, a.sayHello(t.Context()))
	a.lookAtReach(t.Context())
	assert.Equal(t, stationCode, a.reachState().Code)

	// Another field answers Galaxia Join than the one that this code was made with: nothing is confirmed with it.
	other, _, _ := ed25519.GenerateKey(nil)
	a.reach.joined.Key = other
	assert.ErrorContains(t, a.confirmReach(t.Context(), stationCode), "compare it again")
	assert.Nil(t, confirmed)
	a.lookAtReach(t.Context())
	assert.NoError(t, a.confirmReach(t.Context(), stationCode))
	assert.Equal(t, []byte(fieldKey), confirmed)
	status.Confirmed = true
	a.lookAtReach(t.Context())
	assert.Empty(t, a.reachState().Code)

	// A driver station that was let in long ago gets Galaxia Join later: the field shows that one's own code.
	status.Confirmed, status.State = false, join.Asking
	a.lookAtReach(t.Context())
	assert.Equal(t, "JOIN-CODE", a.reachState().Code)
}
