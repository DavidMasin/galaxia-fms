package field

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestBandwidthLimit(t *testing.T) {
	arena := setupTestArena(t)
	events := arena.Bus.Subscribe([]string{"station.bandwidth"}, 10)
	defer events.Close()
	assert.Equal(t, 4.0, arena.EventSettings.TeamBandwidthLimitMbps)

	// Off, which it is unless turned on, nobody is ever over it and nothing is published.
	arena.AllianceStations["R2"].WifiStatus.MBits = 50
	arena.checkBandwidth(time.Now())
	assert.False(t, arena.AllianceStations["R2"].Bandwidth.OverLimit)
	assert.Equal(t, 0.0, arena.AllianceStations["R2"].Bandwidth.LimitMbps)
	assert.Empty(t, drainEvents(events))
	arena.EventSettings.TeamBandwidthLimitEnabled = true

	// Before the match a team over the limit is shown, but nothing is counted.
	start := time.Now()
	red2 := arena.AllianceStations["R2"]
	red2.WifiStatus.MBits = 5.5
	arena.checkBandwidth(start)
	arena.checkBandwidth(start.Add(time.Second))
	assert.True(t, red2.Bandwidth.OverLimit)
	assert.Equal(t, 4.0, red2.Bandwidth.LimitMbps)
	assert.Equal(t, 0.0, red2.Bandwidth.SecondsOver)
	assert.Equal(t, 0.0, red2.Bandwidth.PeakMbps)
	if published := drainEvents(events); assert.Len(t, published, 1) {
		data := published[0].Data.(map[string]any)
		assert.Equal(t, "R2", data["station"])
		assert.Equal(t, true, data["overLimit"])
		assert.Equal(t, 5.5, data["mbps"])
	}

	// In the match the time over the limit and the peak are kept, starting from nothing.
	red2.Bandwidth.SecondsOver = 9
	startTestMatch(t, arena)
	assert.Equal(t, 0.0, red2.Bandwidth.SecondsOver)
	now := time.Now()
	arena.checkBandwidth(now)
	red2.WifiStatus.MBits = 6.25
	arena.checkBandwidth(now.Add(2 * time.Second))
	red2.WifiStatus.MBits = 3
	arena.checkBandwidth(now.Add(5 * time.Second))
	assert.False(t, red2.Bandwidth.OverLimit)
	assert.InDelta(t, 2.0, red2.Bandwidth.SecondsOver, 0.01)
	assert.Equal(t, 6.25, red2.Bandwidth.PeakMbps)
	if published := drainEvents(events); assert.Len(t, published, 1) {
		data := published[0].Data.(map[string]any)
		assert.Equal(t, false, data["overLimit"])
		assert.Equal(t, 6.25, data["peakMbps"])
	}

	// Turned off again, nobody is over it.
	arena.EventSettings.TeamBandwidthLimitEnabled = false
	red2.WifiStatus.MBits = 50
	arena.checkBandwidth(now.Add(6 * time.Second))
	assert.False(t, red2.Bandwidth.OverLimit)
	assert.Equal(t, 0.0, red2.Bandwidth.LimitMbps)
}
