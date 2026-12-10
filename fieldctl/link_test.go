package fieldctl

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOtherStopPanelsOnTheSameStation(t *testing.T) {
	set := &device.BindingSet{Inputs: []*device.InputBinding{
		{ID: "ds-a-estop", Device: "ds-a", Channel: "estop", Action: device.Action{Field: "estop", Station: "R1"}},
		{ID: "ds-b-estop", Device: "ds-b", Channel: "estop", Action: device.Action{Field: "estop", Station: "R1"}},
		{ID: "ds-c-estop", Device: "ds-c", Channel: "estop", Action: device.Action{Field: "estop", Station: "B2"}},
		// A field E-stop box on R1 is not a driver station's stop panel.
		{ID: "box-r1", Device: "estop-box", Channel: "stop", Action: device.Action{Field: "estop", Station: "R1"}},
	}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(BindingsState{Set: set})
	}))
	defer server.Close()
	fms := NewFms(FmsSettings{Url: server.URL})

	others, err := OtherStopPanels(t.Context(), fms, StopPanel{DeviceId: "ds-a", Station: "r1"})
	assert.NoError(t, err)
	assert.Equal(t, []string{"ds-b"}, others)
	others, _ = OtherStopPanels(t.Context(), fms, StopPanel{DeviceId: "ds-c", Station: "B2"})
	assert.Empty(t, others)
}

// With logins on, Galaxia sends a request without a token it takes to its login page: the field app says to make a
// token, rather than that a login page does not read as JSON.
func TestFmsSaysWhenItWantsALogin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			_, _ = w.Write([]byte("<!DOCTYPE html><html>log in</html>"))
			return
		}
		http.Redirect(w, r, "/login?redirect="+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	_, err := NewFms(FmsSettings{Url: server.URL}).Devices(t.Context())
	assert.ErrorContains(t, err, "wants a login")
	_, err = NewFms(FmsSettings{Url: server.URL, Token: "old"}).Bindings(t.Context())
	assert.ErrorContains(t, err, "did not take the field app's API token")
}

func TestTheRadioSaysWhenItWantsAPassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer right" {
			http.Error(w, "Invalid authorization token", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	config := TeamAccessPoint{TeamNumber: 5987}
	err := NewRadio(server.URL, "").ConfigureTeamAccessPoint(context.Background(), config)
	assert.EqualError(t, err, "the radio's API has a password: enter it as Field radio password on the Radio tab")
	err = NewRadio(server.URL, "wrong").ConfigureTeamAccessPoint(context.Background(), config)
	assert.EqualError(t, err, "the radio refused the password: check Field radio password on the Radio tab")
	assert.Nil(t, NewRadio(server.URL, "right").ConfigureTeamAccessPoint(context.Background(), config))
}
