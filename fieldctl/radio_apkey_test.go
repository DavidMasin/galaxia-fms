package fieldctl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The VH-109 refuses an access point configuration with an empty 2.4 GHz key ("invalid wpaKey24 length: 0"), so a
// profile without one sends the 6 GHz key in its place.
func TestTeamAccessPointSendsA24GhzKey(t *testing.T) {
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
	}))
	defer server.Close()
	radio := &Radio{Address: server.URL, Client: server.Client()}
	config := TeamAccessPoint{TeamNumber: 5987, WpaKey6: "abcdefgh12"}
	if err := radio.ConfigureTeamAccessPoint(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	if sent["wpaKey24"] != "abcdefgh12" || sent["wpaKey6"] != "abcdefgh12" {
		t.Fatalf("sent %v", sent)
	}
	config.WpaKey24 = "otherkey24"
	if err := radio.ConfigureTeamAccessPoint(context.Background(), config); err != nil {
		t.Fatal(err)
	}
	if sent["wpaKey24"] != "otherkey24" {
		t.Fatalf("a chosen 2.4 GHz key was replaced: %v", sent)
	}
	if err := radio.ConfigureRobotRadio(context.Background(),
		RobotRadioSettings{TeamNumber: 5987, WpaKey6: "abcdefgh12"}); err != nil {
		t.Fatal(err)
	}
	if sent["wpaKey24"] != "abcdefgh12" {
		t.Fatalf("robot radio sent %v", sent)
	}
}

// Without a saved 6 GHz key the change stops at the access point step and says where to enter one, instead of
// passing on the radio's "invalid wpaKey24 length: 0".
func TestNormalModeWithoutAKeySaysWhereToEnterIt(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	for _, mode := range controller.Profile.Modes {
		if mode.Radio.TeamAccessPoint != nil {
			mode.Radio.TeamAccessPoint.WpaKey6 = ""
		}
	}
	controller.Refresh(t.Context())
	if err := controller.Start("normal"); err != nil {
		t.Fatal(err)
	}
	change := waitForChange(t, controller)
	if change.State != "failed" {
		t.Fatalf("change %s", change.State)
	}
	found := false
	for _, step := range change.Steps {
		for _, line := range step.Log {
			if strings.Contains(line, "6 GHz key on the Radio tab") {
				found = true
			}
		}
		if strings.Contains(step.Error, "6 GHz key on the Radio tab") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no hint about the key in %+v", change.Steps)
	}
}
