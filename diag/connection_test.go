package diag

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

// steadyMatch returns samples every half second for the given number of seconds with a healthy robot.
func steadyMatch(seconds float64) []Sample {
	var samples []Sample
	for t := 0.0; t <= seconds; t += 0.5 {
		samples = append(samples, Sample{
			MatchTimeSec: t, DsLinked: true, RadioLinked: true, RioLinked: true, RobotLinked: true, Enabled: true,
			BatteryVoltage: 12.4 - t/100, TripTimeMs: 4, RxRate: 433, TxRate: 400, SignalNoiseRatio: 38,
		})
	}
	return samples
}

func TestHealthyRobot(t *testing.T) {
	report := AnalyzeConnection(steadyMatch(150))
	assert.Equal(t, "good", report.Verdict)
	assert.Empty(t, report.Findings)
	assert.Empty(t, report.Outages)
	assert.Equal(t, 301, report.Samples)
	assert.Equal(t, 150.0, report.DurationSec)
	assert.Equal(t, 0.0, report.LossPercent)
	assert.Equal(t, 4.0, report.TripTimeMs.P95)
	assert.InDelta(t, 10.9, report.BatteryVolts.Min, 1e-9)
	assert.Equal(t, 150.0, report.LowestBatterySec)
	assert.Equal(t, 433.0, report.RxRateMbps.Average)
}

func TestDisconnectsAndProblems(t *testing.T) {
	samples := steadyMatch(150)
	// The robot drops out from 40 s to 43 s, then from 149.5 s to the end.
	for i := range samples {
		t := samples[i].MatchTimeSec
		if (t >= 40 && t < 43) || t >= 149.5 {
			samples[i].RobotLinked = false
			samples[i].RioLinked = false
		}
		// A sag below 7 V at 90 s, slow trips late, packet loss growing steadily, a weak signal for a while.
		if t == 90 {
			samples[i].BatteryVoltage = 6.6
		}
		if t > 120 {
			samples[i].TripTimeMs = 80
		}
		samples[i].MissedPacketCount = int(t * 4)
		if t >= 60 && t < 70 {
			samples[i].SignalNoiseRatio = 12
		}
	}
	// The driver station restarts its loss count once; only increases count.
	samples[200].MissedPacketCount = 0

	report := AnalyzeConnection(samples)
	assert.Equal(t, "poor", report.Verdict)
	if assert.Len(t, report.Outages, 2) {
		assert.Equal(t, Outage{Link: "robot", StartSec: 40, EndSec: 43}, report.Outages[0])
		assert.Equal(t, Outage{Link: "robot", StartSec: 149.5, EndSec: 150}, report.Outages[1])
	}
	assert.InDelta(t, 3.5, report.RobotDownSec, 1e-9)
	assert.Equal(t, 1, report.LowBatterySamples)
	assert.Equal(t, 6.6, report.BatteryVolts.Min)
	assert.Equal(t, 90.0, report.LowestBatterySec)
	assert.Greater(t, report.LossPercent, LossWatchPercent)
	assert.Equal(t, 80.0, report.TripTimeMs.P95)
	assert.Equal(t, 12.0, report.SignalNoiseDb.Min)
	assert.Len(t, report.Findings, 5)
	assert.Contains(t, report.Findings[0], "lost its connection 2 time(s), for 3.5 s")
	assert.Contains(t, report.Findings[1], "lowest 6.60 V, 90.0 s into the match")
}

func TestRobotNeverConnected(t *testing.T) {
	samples := steadyMatch(10)
	for i := range samples {
		samples[i].RobotLinked = false
		samples[i].BatteryVoltage = 0
		samples[i].RxRate, samples[i].TxRate, samples[i].SignalNoiseRatio = -1, -1, -1
	}
	report := AnalyzeConnection(samples)
	assert.Equal(t, "poor", report.Verdict)
	assert.Equal(t, []string{"The robot never connected during the match."}, report.Findings)
	assert.Equal(t, 0, report.RxRateMbps.Count)

	empty := AnalyzeConnection(nil)
	assert.Equal(t, "poor", empty.Verdict)
	assert.Equal(t, 0, empty.Samples)
}

func TestARobotWithNoVoltageReadingStillConnected(t *testing.T) {
	samples := steadyMatch(150)
	for i := range samples {
		samples[i].BatteryVoltage = 0 // A Driver Station that reports none, and no SystemCore to ask.
	}
	report := AnalyzeConnection(samples)
	assert.Equal(t, "good", report.Verdict)
	assert.Empty(t, report.Findings)
	assert.Equal(t, 0, report.BatteryVolts.Count)
}

func TestLostPackets(t *testing.T) {
	type at struct {
		time  float64
		count int
		away  bool // The driver station.
	}
	for name, test := range map[string]struct {
		samples []at
		lost    []int
	}{
		"a count from before the match": {
			[]at{{0, 0, false}, {.5, 480, false}, {1, 482, false}}, []int{0, 0, 2}},
		"a small one from before the match": {
			[]at{{0, 0, false}, {.5, 8, false}, {1, 9, false}}, []int{0, 0, 1}},
		"the first loss late in the match": {
			[]at{{0, 0, false}, {.5, 0, false}, {1, 0, false}, {1.5, 3, false}}, []int{0, 0, 0, 3}},
		"back with a small count": {
			[]at{{0, 5, false}, {.5, 6, false}, {1, 0, true}, {1.5, 0, true}, {2, 8, false}, {2.5, 9, false}},
			[]int{0, 1, 0, 0, 0, 1}},
		"back with a large count": {
			[]at{{0, 5, false}, {.5, 0, true}, {30, 0, true}, {30.5, 900, false}, {31, 903, false}}, []int{0, 0, 0, 0, 3}},
		"started again": {
			[]at{{0, 60, false}, {.5, 2, false}, {1, 4, false}}, []int{0, 0, 2}},
		"the packets of a break come at once": {
			[]at{{0, 1, false}, {.5, 26, false}, {1, 26, false}, {1.5, 26, false}, {2, 106, false}}, []int{0, 25, 0, 0, 80}},
		"the time stands still": {
			[]at{{0, 1, false}, {1, 1, false}, {1, 4, false}, {1, 500, false}}, []int{0, 0, 3, 0}},
		"the time goes back": {
			[]at{{9, 1, false}, {9.5, 2, false}, {3, 4, false}, {3.5, 900, false}, {4, 901, false}}, []int{0, 1, 2, 0, 1}},
		"nothing": {nil, []int{}},
	} {
		samples, sum := []Sample{}, 0
		for _, one := range test.samples {
			samples = append(samples, Sample{MatchTimeSec: one.time, MissedPacketCount: one.count, DsLinked: !one.away})
		}
		assert.Equal(t, test.lost, LostPackets(samples), name)
		for _, lost := range test.lost {
			sum += lost
		}
		assert.Equal(t, sum, AnalyzeConnection(samples).LostPackets, name)
	}
}

func TestNoRadioData(t *testing.T) {
	samples := steadyMatch(20)
	for i := range samples {
		samples[i].RxRate, samples[i].TxRate, samples[i].SignalNoiseRatio = 0, 0, 0
	}
	report := AnalyzeConnection(samples)
	assert.Equal(t, "good", report.Verdict)
	assert.Zero(t, report.SignalNoiseDb.Count)
	assert.Zero(t, report.RxRateMbps.Count)

	samples[4].RxRate, samples[4].SignalNoiseRatio = 30, 12
	assert.Contains(t, AnalyzeConnection(samples).Findings[0], "lowest 12 dB")
}
