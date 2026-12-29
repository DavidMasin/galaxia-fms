package fieldctl

import (
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestRobotLinksFromTheRadio(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name, body string
		links      []RobotLink
	}{
		{"normal mode, numbers as words", `{"mode":"TEAM_ACCESS_POINT","teamNumber":"5987","networkStatus6":{"ssid":"5987",
			"isLinked":true,"signalNoiseRatio":"41","rxRateMbps":"516.2","txRateMbps":288,"bandwidthUsedMbps":"1.5"}}`,
			[]RobotLink{{Team: 5987, Linked: true, SignalDb: 41, RxMbps: 516.2, TxMbps: 288, UsedMbps: 1.5}}},
		{"nothing measured", `{"mode":"TEAM_ACCESS_POINT","teamNumber":5987,"networkStatus6":{"ssid":"5987","isLinked":true,
			"signalNoiseRatio":-999,"rxRateMbps":-999,"txRateMbps":-999,"bandwidthUsedMbps":-999}}`,
			[]RobotLink{{Team: 5987, Linked: true}}},
		{"FMS mode", `{"stationStatuses":{"red2":{"ssid":"254","isLinked":false},"blue1":{"ssid":"5987-a","isLinked":true,
			"signalNoiseRatio":30},"red1":null,"red3":{"ssid":""}}}`,
			[]RobotLink{{Team: 5987, Station: "blue1", Linked: true, SignalDb: 30}, {Team: 254, Station: "red2"}}},
		{"a robot radio is not the field's", `{"mode":"TEAM_ROBOT_RADIO","teamNumber":5987,"networkStatus6":{"isLinked":true}}`,
			[]RobotLink{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			status := &RadioStatus{}
			require.NoError(t, json.Unmarshal([]byte(test.body), status))
			links := robotLinksOf(status, now)
			assert.True(t, links.Reachable)
			assert.Equal(t, test.links, links.Links)
		})
	}
	assert.Equal(t, RobotLinks{Checked: now, Links: []RobotLink{}}, robotLinksOf(nil, now))
}
