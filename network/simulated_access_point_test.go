package network

import (
	"testing"
	"time"

	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
)

func TestSimulatedAccessPoint(t *testing.T) {
	simulated := NewSimulatedAccessPoint()
	now := simulated.start
	simulated.Now = func() time.Time { return now }
	SimulatedAccessPoint = simulated
	defer func() { SimulatedAccessPoint = nil }()

	// Whatever the settings say, the pretend access point is the one configured and read.
	var ap AccessPoint
	var statuses [6]*TeamWifiStatus
	for i := range statuses {
		statuses[i] = &TeamWifiStatus{}
	}
	ap.SetSettings("10.0.100.2", "", 69, false, false, statuses)
	teams := [6]*model.Team{nil, {Id: 5987, WpaKey: "11111111"}, nil, nil, {Id: 1690, WpaKey: "22222222"}, nil}
	assert.Nil(t, ap.ConfigureTeamWifi(teams))
	assert.Nil(t, ap.updateMonitoring())
	assert.Equal(t, "CONFIGURING", ap.GetStatus())

	// Once it has applied the configuration, the teams are linked and use some bandwidth.
	now = now.Add(5 * time.Second)
	assert.Nil(t, ap.updateMonitoring())
	assert.Equal(t, "ACTIVE", ap.GetStatus())
	snapshot, _ := ap.Snapshot()
	assert.Equal(t, 5987, snapshot[1].TeamId)
	assert.True(t, snapshot[1].RadioLinked)
	assert.Greater(t, snapshot[1].MBits, 0.5)
	assert.Less(t, snapshot[1].MBits, 4.0)
	assert.Equal(t, 1690, snapshot[4].TeamId)
	assert.Equal(t, 0, snapshot[0].TeamId)
	assert.False(t, snapshot[0].RadioLinked)

	// Only while the limit is on does Red 2 go over it, for ten seconds in every minute.
	now = simulated.start.Add(17 * time.Second)
	assert.Nil(t, ap.updateMonitoring())
	snapshot, _ = ap.Snapshot()
	assert.Less(t, snapshot[1].MBits, 4.0)
	simulated.SetBursts(true)
	assert.Nil(t, ap.updateMonitoring())
	snapshot, _ = ap.Snapshot()
	assert.Greater(t, snapshot[1].MBits, 4.5)
	assert.Less(t, snapshot[4].MBits, 4.0)
}

func TestSimulatedBandwidth(t *testing.T) {
	for second := 0.0; second < 120; second += 0.5 {
		for i, station := range simulatedStations {
			mbps := simulatedBandwidth(station, i, second, true)
			assert.Less(t, simulatedBandwidth(station, i, second, false), 4.0)
			_, bursts := simulatedBursts[station]
			into := second - 60*float64(int(second/60))
			bursting := bursts && into >= simulatedBursts[station] && into < simulatedBursts[station]+10
			assert.Equal(t, bursting, mbps > 4, "%s at %.1f s: %.2f Mbps", station, second, mbps)
			assert.Greater(t, mbps, 0.5)
		}
	}
}
