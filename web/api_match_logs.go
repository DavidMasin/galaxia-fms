// The robots' match logs over the API, for a stretch of time: the program that keeps the cameras' films of a match asks
// for what the robots did in it.

package web

import (
	"cmp"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/diag"
	"math"
	"net/http"
	"slices"
	"time"
)

const (
	// Longer than a recording of the cameras can be, and short enough that all of it is in the journal of two days.
	longestLogQuery = 6 * time.Hour
	// A match that began this long before the time asked for is over by then.
	longestLoggedMatch = time.Hour
)

// robotLog is what one robot did in one play of a match.
type robotLog struct {
	Match     string                 `json:"match"`
	MatchType string                 `json:"matchType"`
	Team      int                    `json:"team"`
	Station   string                 `json:"station"`
	Start     time.Time              `json:"start"` // When the match's clock started, by this computer's.
	Samples   robotSamples           `json:"samples"`
	Report    *diag.ConnectionReport `json:"report"`
}

// robotSamples has a list for each thing that is measured, all of the same length. What is not known is null.
type robotSamples struct {
	Time      []float64  `json:"time"` // Seconds since the match's start.
	Connected []bool     `json:"connected"`
	Enabled   []bool     `json:"enabled"`   // By the FMS.
	DsEnabled []*bool    `json:"dsEnabled"` // As the driver station says; it can also disable the robot by itself.
	EStop     []bool     `json:"eStop"`
	AStop     []bool     `json:"aStop"`
	Battery   []*float64 `json:"battery"`
	TripMs    []*int     `json:"tripMs"`
	Lost      []int      `json:"lost"` // Packets lost since the sample before.
}

func samplesOf(log MatchLog) robotSamples {
	count := len(log.Rows)
	samples := robotSamples{
		Time: make([]float64, count), Connected: make([]bool, count), Enabled: make([]bool, count),
		DsEnabled: make([]*bool, count), EStop: make([]bool, count), AStop: make([]bool, count),
		Battery: make([]*float64, count), TripMs: make([]*int, count), Lost: diag.LostPackets(diagSamples(log)),
	}
	for i, row := range log.Rows {
		samples.Time[i] = math.Round(row.MatchTimeSec*1000) / 1000
		samples.Connected[i], samples.Enabled[i] = row.DsLinked && row.RobotLinked, row.Enabled
		samples.EStop[i], samples.AStop[i] = row.EmergencyStop, row.AutonomousStop
		if row.DsReportedStatusValid {
			samples.DsEnabled[i] = &row.DsReportedEnabled
		}
		if samples.Connected[i] {
			samples.TripMs[i] = &row.DsRobotTripTimeMs
			if row.BatteryVoltage > 0 {
				volts := math.Round(row.BatteryVoltage*100) / 100
				samples.Battery[i] = &volts
			}
		}
	}
	return samples
}

// apiMatchLogsHandler gives the logs of all robots in the matches that ran between two moments.
func (web *Web) apiMatchLogsHandler(w http.ResponseWriter, r *http.Request) {
	w = streamResponse(w) // It reads files, and the journal has a lock of its own: nothing here is the arena's.
	from, fromErr := time.Parse(time.RFC3339Nano, r.URL.Query().Get("from"))
	to, toErr := time.Parse(time.RFC3339Nano, r.URL.Query().Get("to"))
	if fromErr != nil || toErr != nil || to.Before(from) || to.Sub(from) > longestLogQuery {
		writeJsonError(w, http.StatusBadRequest,
			"from and to must be times such as 2026-12-26T18:30:00Z, at most 6 hours apart")
		return
	}
	plays, err := listLoggedPlays(0)
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	plays = slices.DeleteFunc(plays, func(play loggedPlay) bool {
		return play.Started.Before(from.Add(-longestLoggedMatch)) || play.Started.After(to)
	})
	var events []bus.Event
	if len(plays) > 0 {
		events = web.readJournalAround(plays[len(plays)-1].Started) // The newest play is first.
	}
	logs := []robotLog{}
	for _, play := range plays {
		matchLog, err := readMatchLogFile(play.Path)
		if err != nil || len(matchLog.Rows) == 0 {
			continue // One unreadable file should not hide the other robots.
		}
		length := matchLog.Rows[len(matchLog.Rows)-1].MatchTimeSec
		_, start := playEvents(events, play, length)
		if start.After(to) || start.Add(time.Duration(length*float64(time.Second))).Before(from) {
			continue
		}
		logs = append(logs, robotLog{
			Match: matchLabel(play.MatchType, play.ShortName), MatchType: play.MatchType.String(), Team: play.Team,
			Station: playStation(matchLog), Start: start, Samples: samplesOf(matchLog),
			Report: connectionReport(matchLog),
		})
	}
	slices.SortStableFunc(logs, func(a, b robotLog) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.Station, b.Station))
	})
	writeJson(w, http.StatusOK, map[string]any{"brownoutRiskVolts": diag.BrownoutRiskVolts, "logs": logs})
}
