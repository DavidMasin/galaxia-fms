package fieldctl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The ordinary VH-109 firmware sends some numbers as strings; reading its status must not fail on them.
func TestRadioStatusTakesNumbersAsStrings(t *testing.T) {
	cases := map[string]struct {
		body              string
		channel, team     int
		snr               int
		bandwidth         float64
		accessPointStatus bool
	}{
		"numbers": {
			body:    `{"version":"VH-109_AP_PRACTICE_1.2.9","status":"ACTIVE","channel":5,"stationStatuses":{"red1":{"ssid":"5987","signalNoiseRatio":40,"bandwidthUsedMbps":1.5}}}`,
			channel: 5, snr: 40, bandwidth: 1.5, accessPointStatus: true,
		},
		"strings": {
			body:    `{"version":"VH-109_2.0.1","status":"ACTIVE","mode":"TEAM_ACCESS_POINT","channel":"37","teamNumber":"5987","networkStatus6":{"ssid":"5987","signalNoiseRatio":"40","bandwidthUsedMbps":"1.5"}}`,
			channel: 37, team: 5987, snr: 40, bandwidth: 1.5,
		},
		"words and nulls": {
			body: `{"version":"VH-109_2.0.1","status":"ACTIVE","mode":"TEAM_ROBOT_RADIO","channel":"auto","teamNumber":null,"networkStatus6":{"ssid":"","signalNoiseRatio":"","bandwidthUsedMbps":null}}`,
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(test.body))
			}))
			defer server.Close()
			status, err := NewRadio(server.URL, "").Status(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			link := status.NetworkStatus6
			if link == nil {
				link = status.StationStatuses["red1"]
			}
			if status.Channel != test.channel || status.TeamNumber != test.team || link.SignalNoiseRatio != test.snr ||
				link.BandwidthUsedMbps != test.bandwidth || status.IsAccessPointFirmware() != test.accessPointStatus {
				t.Errorf("read %+v with link %+v", status, link)
			}
			if status.Version == "" || link.Ssid != map[bool]string{true: "5987", false: ""}[test.team != 0 || test.channel == 5] {
				t.Errorf("other fields lost: %+v %+v", status, link)
			}
		})
	}
	if err := (&RadioStatus{}).UnmarshalJSON([]byte(`{"channel":[1]}`)); err == nil {
		t.Error("a channel that is neither a number nor a string should still fail")
	}
}
