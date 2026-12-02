// How each team stands against the per-team bandwidth limit. Nothing on a practice field can hold a team to the
// limit (the access point's API and a web-managed ProCurve have no bandwidth cap), so the FMS watches what the access
// point measures, shows a team that goes over it, and counts the time it spends over it in each match.

package field

import (
	"log"
	"time"
)

// BandwidthStatus is how a station's team stands against the limit.
type BandwidthStatus struct {
	LimitMbps   float64 // The limit, 0 when it is off.
	OverLimit   bool    // Whether the access point's last reading is over the limit.
	PeakMbps    float64 // The highest reading since the match started.
	SecondsOver float64 // The time spent over the limit since the match started.
}

// checkBandwidth compares each station's latest reading with the limit. While a match runs it keeps each team's peak
// and the time it spends over the limit; whenever a team goes over the limit or comes back under it, the event bus is
// told.
func (arena *Arena) checkBandwidth(now time.Time) {
	elapsed := 0.0
	if !arena.lastBandwidthCheck.IsZero() {
		elapsed = now.Sub(arena.lastBandwidthCheck).Seconds()
	}
	arena.lastBandwidthCheck = now
	limit := 0.0
	if arena.EventSettings.TeamBandwidthLimitEnabled {
		limit = arena.EventSettings.TeamBandwidthLimitMbps
	}
	inMatch := arena.MatchState == InMatch
	for _, stationIds := range fieldStationIds {
		for _, stationId := range stationIds {
			station := arena.AllianceStations[stationId]
			bandwidth := &station.Bandwidth
			mbps := station.WifiStatus.MBits
			over := limit > 0 && mbps > limit
			bandwidth.LimitMbps = limit
			if inMatch {
				bandwidth.PeakMbps = max(bandwidth.PeakMbps, mbps)
				if over {
					bandwidth.SecondsOver += elapsed
				}
			}
			if over == bandwidth.OverLimit {
				continue
			}
			bandwidth.OverLimit = over
			team := 0
			if station.Team != nil {
				team = station.Team.Id
			}
			if over {
				log.Printf("Team %d at %s is over the bandwidth limit: %.2f Mbps of %.2f.", team, stationId, mbps, limit)
			}
			arena.Bus.Publish(
				"station.bandwidth",
				map[string]any{
					"station": stationId, "team": team, "overLimit": over, "mbps": mbps, "limitMbps": limit,
					"peakMbps": bandwidth.PeakMbps, "secondsOver": bandwidth.SecondsOver,
				},
			)
		}
	}
}

// resetBandwidthRecords starts each station's peak and time over the limit again, for a match that is starting.
func (arena *Arena) resetBandwidthRecords() {
	for _, station := range arena.AllianceStations {
		station.Bandwidth.PeakMbps, station.Bandwidth.SecondsOver = 0, 0
	}
}
