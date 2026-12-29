// The export of a match for a team: one file a team can be sent after a match, holding its robot's log, the
// connection report, the events of the match from the journal, the result, and a page that replays it all in a
// browser without the FMS.

package web

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/diag"
	"github.com/DavidMasin/galaxia-fms/model"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// How far from the time in a log's name the match's start event may be. The log is opened in the same pass of
	// the arena loop that starts the match, and its name is to the second.
	playStartTolerance = 5 * time.Second
	// How long before the start events of the match are looked for: the countdown.
	playLeadIn = 60 * time.Second
	// How long after the end events still belong to the match, unless another match is loaded first: committing the
	// score, resetting the field.
	playLeadOut = 5 * time.Minute
	// A journal line can be long (a score change carries the score); this bounds what one line may be.
	journalLineLimit = 4 << 20
	// The Chart.js build the match log page uses, put inside the replay page so that it works offline.
	replayChartScript = "static/js/lib/chart-4.6.1.umd.min.js"
)

// playExport is everything the export of one play holds.
type playExport struct {
	Play       loggedPlay
	Log        MatchLog
	Station    string
	Report     *diag.ConnectionReport
	Match      *model.Match     // nil for a test match.
	Summary    *apiMatchSummary // nil for a test match.
	Events     []bus.Event
	MatchStart time.Time          // When the match clock started: time zero of the log.
	Recording  *reportedRecording // What the field cameras recorded; nil when they did not.
}

// playEvents picks out of a journal the events of one play of a match. The play is found by its start event, which
// is matched to the time in the log's name; it runs from the countdown before it to the next match being loaded or
// started, or to a few minutes after the match ended if the field sat idle. Without a start event (the journal could
// not be written, or was cleared) the events that name the match around the time of the log are used.
func playEvents(events []bus.Event, play loggedPlay, durationSec float64) ([]bus.Event, time.Time) {
	start := -1
	for i, event := range events {
		if event.Type != "match.started" || event.Match != play.ShortName {
			continue
		}
		offset := event.Time.Sub(play.Started)
		// The name is truncated to the second, so the event comes up to a second before it.
		if offset > -playStartTolerance && offset < playStartTolerance+time.Second {
			if start < 0 || absDuration(offset) < absDuration(events[start].Time.Sub(play.Started)) {
				start = i
			}
		}
	}
	if start < 0 {
		from := play.Started.Add(-playLeadIn)
		to := play.Started.Add(time.Duration(durationSec*float64(time.Second)) + playLeadOut)
		picked := []bus.Event{}
		for _, event := range events {
			if event.Match == play.ShortName && !event.Time.Before(from) && !event.Time.After(to) {
				picked = append(picked, event)
			}
		}
		return picked, play.Started
	}

	matchStart := events[start].Time
	if data, ok := events[start].Data.(map[string]any); ok {
		if value, ok := data["time"].(string); ok {
			if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
				matchStart = parsed
			}
		}
	}

	first := start
	for first > 0 {
		previous := events[first-1]
		if previous.Type == "match.loaded" || previous.Type == "match.started" ||
			previous.Time.Before(events[start].Time.Add(-playLeadIn)) || previous.Match != play.ShortName {
			break
		}
		first--
	}
	last := start
	var ended time.Time
	for last+1 < len(events) {
		next := events[last+1]
		if next.Type == "match.loaded" || next.Type == "match.started" {
			break
		}
		if !ended.IsZero() && next.Time.After(ended.Add(playLeadOut)) {
			break
		}
		if ended.IsZero() && next.Time.After(events[start].Time.Add(time.Hour)) {
			// A match does not run for an hour; the journal lost its end.
			break
		}
		if next.Type == "match.ended" || next.Type == "match.aborted" {
			ended = next.Time
		}
		last++
	}
	return append([]bus.Event{}, events[first:last+1]...), matchStart
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// readJournalAround reads the journal's events from the day a play started and the day after (a match can run past
// midnight). Days the journal has nothing for are skipped; lines that cannot be read are left out.
func (web *Web) readJournalAround(started time.Time) []bus.Event {
	if web.arena.Journal == nil {
		return nil
	}
	web.arena.Journal.Flush()
	var events []bus.Event
	for _, day := range []time.Time{started, started.AddDate(0, 0, 1)} {
		path, err := web.arena.Journal.Path(day.Local().Format("2006-01-02"))
		if err != nil {
			continue
		}
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64*1024), journalLineLimit)
		for scanner.Scan() {
			var event bus.Event
			if json.Unmarshal(scanner.Bytes(), &event) == nil {
				events = append(events, event)
			}
		}
		file.Close()
	}
	return events
}

// loadPlayExport reads what the export of a play needs from the arena. It runs with the arena's lock held; the files
// are read afterwards, in finishPlayExport.
func (web *Web) loadPlayExport(play loggedPlay) (*playExport, error) {
	export := &playExport{Play: play}
	match, err := web.findPlayMatch(play)
	if err != nil {
		return nil, err
	}
	if match != nil {
		export.Match = match
		if export.Summary, _, _, err = web.newMatchSummarizer().summarize(match); err != nil {
			return nil, err
		}
	}
	return export, nil
}

// finishPlayExport reads the play's log and its events. It needs nothing of the arena but the journal, which has a
// lock of its own.
func (web *Web) finishPlayExport(export *playExport) error {
	matchLog, err := readMatchLogFile(export.Play.Path)
	if err != nil {
		return err
	}
	export.Log = matchLog
	export.Station = playStation(matchLog)
	export.Report = connectionReport(matchLog)
	if recording, ok := web.cameras.recordingOf(export.Play.Started); ok {
		export.Recording = &recording
	}
	durationSec := 0.0
	if len(matchLog.Rows) > 0 {
		durationSec = matchLog.Rows[len(matchLog.Rows)-1].MatchTimeSec
	}
	export.Events, export.MatchStart = playEvents(web.readJournalAround(export.Play.Started), export.Play, durationSec)
	return nil
}

// exportName is the name of a play's export, without an extension: what the team sees in their downloads.
func exportName(play loggedPlay) string {
	return fmt.Sprintf(
		"team%d-%s-%s", play.Team, strings.ToLower(safeFileName(play.ShortName)), play.Started.Format("20060102-150405"),
	)
}

// safeFileName keeps the letters, digits, dashes and dots of a name, so that it can go into a file name.
func safeFileName(name string) string {
	var out strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.':
			out.WriteRune(r)
		default:
			out.WriteRune('-')
		}
	}
	return out.String()
}

// matchLogFileExportHandler sends one play of one team as a zip file.
func (web *Web) matchLogFileExportHandler(w http.ResponseWriter, r *http.Request) {
	play, ok := parseLoggedPlay(r.PathValue("file"))
	if !ok {
		http.Error(w, "That is not the name of a match log.", http.StatusNotFound)
		return
	}
	if _, err := os.Stat(play.Path); err != nil {
		http.Error(w, "There is no such match log.", http.StatusNotFound)
		return
	}
	export, err := web.loadPlayExport(play)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	// The rest reads files, some of them large; the arena is not kept waiting for that.
	w = streamResponse(w)
	if err = web.finishPlayExport(export); err != nil {
		handleWebErr(w, err)
		return
	}
	var buffer bytes.Buffer
	zipWriter := zip.NewWriter(&buffer)
	if err = web.writePlayExport(zipWriter, "", export); err != nil {
		handleWebErr(w, err)
		return
	}
	if err = zipWriter.Close(); err != nil {
		handleWebErr(w, err)
		return
	}
	sendZip(w, exportName(play)+".zip", buffer.Bytes())
}

// matchLogsExportHandler sends every team's every play of a scheduled match as one zip file, with a folder per team,
// for the field staff to hand out.
func (web *Web) matchLogsExportHandler(w http.ResponseWriter, r *http.Request) {
	matchId, err := strconv.Atoi(r.PathValue("matchId"))
	if err != nil {
		http.Error(w, "The match id must be a number.", http.StatusBadRequest)
		return
	}
	match, err := web.arena.Database.GetMatchById(matchId)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	if match == nil {
		http.Error(w, fmt.Sprintf("There is no match %d.", matchId), http.StatusNotFound)
		return
	}
	plays, err := listLoggedPlays(0)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	var exports []*playExport
	for _, play := range plays {
		if play.MatchType != match.Type || play.ShortName != match.ShortName {
			continue
		}
		export, err := web.loadPlayExport(play)
		if err != nil {
			handleWebErr(w, err)
			return
		}
		exports = append(exports, export)
	}
	if len(exports) == 0 {
		http.Error(w, fmt.Sprintf("No team has a log for %s yet.", match.LongName), http.StatusNotFound)
		return
	}
	w = streamResponse(w)
	var buffer bytes.Buffer
	zipWriter := zip.NewWriter(&buffer)
	for _, export := range exports {
		if err = web.finishPlayExport(export); err != nil {
			handleWebErr(w, err)
			return
		}
		if err = web.writePlayExport(zipWriter, exportName(export.Play)+"/", export); err != nil {
			handleWebErr(w, err)
			return
		}
	}
	if err = zipWriter.Close(); err != nil {
		handleWebErr(w, err)
		return
	}
	sendZip(w, fmt.Sprintf("%s-logs.zip", strings.ToLower(safeFileName(match.ShortName))), buffer.Bytes())
}

func sendZip(w http.ResponseWriter, name string, data []byte) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Write(data)
}

// exportSummary is match.json in an export.
type exportSummary struct {
	Team       int                    `json:"team"`
	Station    string                 `json:"station"`
	MatchType  string                 `json:"matchType"`
	Match      string                 `json:"match"`
	LogStarted time.Time              `json:"logStarted"`
	MatchStart time.Time              `json:"matchStart"`
	Scheduled  *apiMatchSummary       `json:"scheduled"` // The stored match and its result; null for a test match.
	Connection *diag.ConnectionReport `json:"connection"`
	Events     int                    `json:"events"`
	Recording  *reportedRecording     `json:"recording,omitempty"` // The field cameras' film of it, which is not in here.
}

// writePlayExport writes the files of one play into a zip, each name starting with prefix.
func (web *Web) writePlayExport(zipWriter *zip.Writer, prefix string, export *playExport) error {
	add := func(name string, write func(io.Writer) error) error {
		header := &zip.FileHeader{Name: prefix + name, Method: zip.Deflate, Modified: export.Play.Started}
		file, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}
		return write(file)
	}

	if err := add("README.txt", func(out io.Writer) error {
		_, err := io.WriteString(out, exportReadme(export))
		return err
	}); err != nil {
		return err
	}
	if err := add("telemetry.csv", func(out io.Writer) error {
		file, err := os.Open(export.Play.Path)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = io.Copy(out, file)
		return err
	}); err != nil {
		return err
	}
	if err := add("events.jsonl", func(out io.Writer) error {
		encoder := json.NewEncoder(out)
		for _, event := range export.Events {
			if err := encoder.Encode(event); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := add("match.json", func(out io.Writer) error {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(exportSummary{
			Team: export.Play.Team, Station: export.Station, MatchType: export.Play.MatchType.String(),
			Match: export.Play.ShortName, LogStarted: export.Play.Started, MatchStart: export.MatchStart,
			Scheduled: export.Summary, Connection: export.Report, Events: len(export.Events),
			Recording: export.Recording,
		})
	}); err != nil {
		return err
	}
	return add("replay.html", func(out io.Writer) error {
		return web.writeReplayPage(out, export)
	})
}

// exportReadme is the plain text summary at the top of an export, for whoever opens it first.
func exportReadme(export *playExport) string {
	var out strings.Builder
	report := export.Report
	fmt.Fprintf(&out, "Team %d, %s", export.Play.Team, matchLabel(export.Play.MatchType, export.Play.ShortName))
	if export.Station != "" {
		fmt.Fprintf(&out, ", station %s", export.Station)
	}
	fmt.Fprintf(&out, "\nPlayed %s\n\n", export.Play.Started.Format("Monday 2 January 2006, 15:04:05"))

	if summary := export.Summary; summary != nil && summary.Result != nil {
		out.WriteString("Result:")
		for _, alliance := range sortedKeys(summary.Result.Scores) {
			fmt.Fprintf(&out, " %s %g", alliance, summary.Result.Scores[alliance])
		}
		if summary.Result.Winner != "" {
			fmt.Fprintf(&out, ", won by %s", summary.Result.Winner)
		}
		out.WriteString("\n\n")
	}

	verdicts := map[string]string{"good": "Good", "watch": "Worth a look", "poor": "Problems"}
	fmt.Fprintf(&out, "Connection: %s\n", verdicts[report.Verdict])
	for _, finding := range report.Findings {
		fmt.Fprintf(&out, "  - %s\n", finding)
	}
	if report.BatteryVolts.Count > 0 {
		fmt.Fprintf(&out, "Battery: lowest %.2f V at %.1f s, average %.2f V\n",
			report.BatteryVolts.Min, report.LowestBatterySec, report.BatteryVolts.Average)
	}
	fmt.Fprintf(&out, "Packets lost: %d (about %.1f%%)\n", report.LostPackets, report.LossPercent)
	if report.TripTimeMs.Count > 0 {
		fmt.Fprintf(&out, "Round trip: average %.0f ms, 95%% under %.0f ms, worst %.0f ms\n",
			report.TripTimeMs.Average, report.TripTimeMs.P95, report.TripTimeMs.Max)
	}
	fmt.Fprintf(&out, "Robot disconnected: %.1f s\n", report.RobotDownSec)
	if recording := export.Recording; recording != nil && len(recording.Cameras) > 0 {
		fmt.Fprintf(&out, "Film: recorded by the field cameras (%s). It is not in this file; at the field it is called \"%s\".\n",
			strings.Join(recording.Cameras, ", "), recording.Id)
	}
	for _, outage := range report.Outages {
		fmt.Fprintf(&out, "  - %s down from %.1f s to %.1f s\n", outage.Link, outage.StartSec, outage.EndSec)
	}

	out.WriteString(`
What is in this file
  replay.html          Open in any browser: charts of the match and a timeline you can play back.
  telemetry.csv        What the field recorded about the robot every half second (time is seconds since the match
                       started): links, enabled state, battery voltage, lost packets, round trip time, radio link.
  events.jsonl         Everything that happened on the field during the match, one JSON object per line.
  match.json           The match, its result and the connection report, for programs.
`)
	if len(export.Events) == 0 {
		out.WriteString("\nThe field's event journal had nothing for this match, so events.jsonl is empty.\n")
	}
	return out.String()
}

func sortedKeys(values map[string]float64) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// replaySample is one row of the log, as the replay page draws it.
type replaySample struct {
	T       float64 `json:"t"`
	Volts   float64 `json:"v"`
	TripMs  int     `json:"trip"`
	Lost    int     `json:"lost"` // Packets lost since the row before.
	Ds      bool    `json:"ds"`
	Radio   bool    `json:"radio"`
	Rio     bool    `json:"rio"`
	Robot   bool    `json:"robot"`
	Enabled bool    `json:"enabled"`
	Auto    bool    `json:"auto"`
	EStop   bool    `json:"estop"`
	AStop   bool    `json:"astop"`
	Snr     int     `json:"snr"`
}

// replayEvent is one event of the match, timed from the start of the match.
type replayEvent struct {
	T    float64 `json:"t"`
	Type string  `json:"type"`
	Data any     `json:"data,omitempty"`
}

// replayData is everything the replay page shows.
type replayData struct {
	Team    int                    `json:"team"`
	Station string                 `json:"station"`
	Match   string                 `json:"match"`
	Played  string                 `json:"played"`
	Result  *apiResult             `json:"result"`
	Report  *diag.ConnectionReport `json:"report"`
	Samples []replaySample         `json:"samples"`
	Events  []replayEvent          `json:"events"`
	Volts   float64                `json:"brownoutVolts"`
}

// writeReplayPage writes the replay page of a play: one HTML file with the data and the chart library inside it.
func (web *Web) writeReplayPage(out io.Writer, export *playExport) error {
	data := replayData{
		Team: export.Play.Team, Station: export.Station,
		Match:   matchLabel(export.Play.MatchType, export.Play.ShortName),
		Played:  export.Play.Started.Format("Monday 2 January 2006, 15:04"),
		Report:  export.Report,
		Samples: make([]replaySample, 0, len(export.Log.Rows)),
		Events:  make([]replayEvent, 0, len(export.Events)),
		Volts:   diag.BrownoutRiskVolts,
	}
	if export.Summary != nil {
		data.Result = export.Summary.Result
	}
	for i, row := range export.Log.Rows {
		lost := 0
		if i > 0 && row.MissedPacketCount > export.Log.Rows[i-1].MissedPacketCount {
			lost = row.MissedPacketCount - export.Log.Rows[i-1].MissedPacketCount
		}
		data.Samples = append(data.Samples, replaySample{
			T: row.MatchTimeSec, Volts: row.BatteryVoltage, TripMs: row.DsRobotTripTimeMs, Lost: lost,
			Ds: row.DsLinked, Radio: row.RadioLinked, Rio: row.RioLinked, Robot: row.RobotLinked,
			Enabled: row.Enabled, Auto: row.Auto, EStop: row.EmergencyStop, AStop: row.AutonomousStop,
			Snr: row.SignalNoiseRatio,
		})
	}
	for _, event := range export.Events {
		data.Events = append(data.Events, replayEvent{
			T: event.Time.Sub(export.MatchStart).Seconds(), Type: event.Type, Data: event.Data,
		})
	}

	page, err := template.ParseFiles(filepath.Join(model.BaseDir, "templates", "match_replay.html"))
	if err != nil {
		return err
	}
	// Without the chart library the page still shows the timeline and the events.
	chartScript, _ := os.ReadFile(filepath.Join(model.BaseDir, replayChartScript))
	return page.Execute(out, struct {
		Title       string
		Data        replayData
		ChartScript template.JS
	}{
		fmt.Sprintf("Team %d - %s", data.Team, data.Match), data, template.JS(chartScript),
	})
}
