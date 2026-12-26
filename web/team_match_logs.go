// Match logs by team: every match a team has played on this field, test matches included, with how its robot's
// battery, packet loss and round trip held up in each; and the export of one play as a file to send to the team.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/diag"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
)

// matchLogFilePattern is the name field.NewTeamMatchLog gives a log: when it started, the match type, the match's
// short name (which may itself hold underscores) and the team.
var matchLogFilePattern = regexp.MustCompile(`^(\d{14})_([A-Za-z]+)_Match_(.+)_(\d+)\.csv$`)

// matchLogFileTimeLayout is the layout of the time at the start of a log's name, in the field computer's time zone.
const matchLogFileTimeLayout = "20060102150405"

// matchLogSamplePeriodSec is how often the arena writes a row to a team's log.
const matchLogSamplePeriodSec = 0.5

// loggedPlay is one log file: one team in one play of a match. A replayed match has a play for each time it ran.
type loggedPlay struct {
	File      string // The file's own name.
	Path      string // Where it is, relative to the working directory.
	Started   time.Time
	MatchType model.MatchType
	ShortName string
	Team      int
}

// matchLogsDir is where the team match logs are, as the rest of the match log pages find them.
func matchLogsDir() string {
	if model.DataDir != "" {
		return model.DataPath("static", "logs")
	}
	return filepath.Join(".", "static", "logs")
}

// parseLoggedPlay reads what a log's name says about it. A name that is not a match log's is refused, which also
// keeps a name taken from a request from pointing anywhere else.
func parseLoggedPlay(file string) (loggedPlay, bool) {
	parts := matchLogFilePattern.FindStringSubmatch(file)
	if parts == nil || filepath.Base(file) != file {
		return loggedPlay{}, false
	}
	started, err := time.ParseInLocation(matchLogFileTimeLayout, parts[1], time.Local)
	if err != nil {
		return loggedPlay{}, false
	}
	matchType, err := model.MatchTypeFromString(parts[2])
	if err != nil {
		return loggedPlay{}, false
	}
	team, err := strconv.Atoi(parts[4])
	if err != nil || team <= 0 {
		return loggedPlay{}, false
	}
	return loggedPlay{
		File: file, Path: filepath.Join(matchLogsDir(), file), Started: started, MatchType: matchType,
		ShortName: parts[3], Team: team,
	}, true
}

// listLoggedPlays finds the logs of one team, or of every team when team is 0, newest first.
func listLoggedPlays(team int) ([]loggedPlay, error) {
	pattern := "*_*_Match_*.csv"
	if team > 0 {
		pattern = "*_*_Match_*_" + strconv.Itoa(team) + ".csv"
	}
	files, err := filepath.Glob(filepath.Join(matchLogsDir(), pattern))
	if err != nil {
		return nil, err
	}
	plays := make([]loggedPlay, 0, len(files))
	for _, file := range files {
		if play, ok := parseLoggedPlay(filepath.Base(file)); ok && (team == 0 || play.Team == team) {
			plays = append(plays, play)
		}
	}
	sort.Slice(plays, func(i, j int) bool {
		if !plays[i].Started.Equal(plays[j].Started) {
			return plays[i].Started.After(plays[j].Started)
		}
		return plays[i].File > plays[j].File
	})
	return plays, nil
}

// teamsWithLogs lists every team that has at least one match log, in number order.
func teamsWithLogs() ([]int, error) {
	plays, err := listLoggedPlays(0)
	if err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	teams := []int{}
	for _, play := range plays {
		if !seen[play.Team] {
			seen[play.Team] = true
			teams = append(teams, play.Team)
		}
	}
	sort.Ints(teams)
	return teams, nil
}

// findPlayMatch finds the scheduled match a play belongs to. Test matches are not stored, and a schedule may have been
// replaced since, so there may be none.
func (web *Web) findPlayMatch(play loggedPlay) (*model.Match, error) {
	if play.MatchType == model.Test {
		return nil, nil
	}
	matches, err := web.arena.Database.GetMatchesByType(play.MatchType, true)
	if err != nil {
		return nil, err
	}
	for i := range matches {
		if matches[i].ShortName == play.ShortName {
			return &matches[i], nil
		}
	}
	return nil, nil
}

// playStation is the station a team played from, as its log recorded it.
func playStation(matchLog MatchLog) string {
	for _, row := range matchLog.Rows {
		if row.AllianceStation != "" {
			return row.AllianceStation
		}
	}
	return ""
}

// matchLabel names a match for a person: "Test match", "Qualification Q12".
func matchLabel(matchType model.MatchType, shortName string) string {
	if matchType == model.Test {
		return "Test match"
	}
	return matchType.String() + " " + shortName
}

// teamLogPlay is one row of a team's match log page.
type teamLogPlay struct {
	File       string
	When       string
	Match      string
	Station    string
	Report     *diag.ConnectionReport
	LowSec     float64 // About how long the battery was in brownout risk.
	ViewUrl    string
	ExportUrl  string
	VideoUrl   string // Empty when the field cameras have no recording of it.
	ReadFailed string
}

// teamMatchLogsHandler shows every match a team has a log for, newest first, with a summary of each.
func (web *Web) teamMatchLogsHandler(w http.ResponseWriter, r *http.Request) {
	team, err := strconv.Atoi(r.PathValue("team"))
	if err != nil || team <= 0 {
		// The team picker on the match logs page sends the number as a query.
		team, err = strconv.Atoi(r.URL.Query().Get("team"))
		if err != nil || team <= 0 {
			http.Error(w, "The team number must be a positive number.", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/match_logs/team/%d", team), http.StatusSeeOther)
		return
	}
	plays, err := listLoggedPlays(team)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	rows := make([]teamLogPlay, 0, len(plays))
	for _, play := range plays {
		row := teamLogPlay{
			File: play.File, When: play.Started.Format("Mon 1/02 15:04:05"),
			Match:     matchLabel(play.MatchType, play.ShortName),
			ViewUrl:   "/match_logs/file/" + play.File,
			ExportUrl: "/match_logs/file/" + play.File + "/export",
		}
		if recording, ok := web.cameras.recordingOf(play.Started); ok {
			row.VideoUrl = "/cameras?recording=" + url.QueryEscape(recording.Id)
		}
		matchLog, err := readMatchLogFile(play.Path)
		if err != nil {
			// One unreadable file should not hide the rest of the team's matches.
			row.ReadFailed = err.Error()
		} else {
			row.Station = playStation(matchLog)
			row.Report = connectionReport(matchLog)
			row.LowSec = float64(row.Report.LowBatterySamples) * matchLogSamplePeriodSec
		}
		rows = append(rows, row)
	}

	template, err := web.parseFiles("templates/team_match_logs.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		Team              int
		Plays             []teamLogPlay
		BrownoutRiskVolts float64
	}{web.arena.EventSettings, team, rows, diag.BrownoutRiskVolts}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// matchLogFileViewHandler shows one play's log on the same page as a scheduled match's, which also serves test
// matches: those are not stored, so they have no match number to find them by.
func (web *Web) matchLogFileViewHandler(w http.ResponseWriter, r *http.Request) {
	play, ok := parseLoggedPlay(r.PathValue("file"))
	if !ok {
		http.Error(w, "That is not the name of a match log.", http.StatusNotFound)
		return
	}
	matchLog, err := readMatchLogFile(play.Path)
	if err != nil {
		http.Error(w, "The match log could not be read: "+err.Error(), http.StatusNotFound)
		return
	}
	match := &model.Match{Type: play.MatchType, ShortName: play.ShortName}
	if found, err := web.findPlayMatch(play); err == nil && found != nil {
		match = found
	}
	template, err := web.parseFiles("templates/view_match_log.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		Match      *model.Match
		MatchLogs  *MatchLogs
		FirstMatch string
		Reports    map[string]*diag.ConnectionReport
	}{
		web.arena.EventSettings, match,
		&MatchLogs{TeamId: play.Team, AllianceStation: playStation(matchLog), Logs: []MatchLog{matchLog}},
		matchLog.StartTime, map[string]*diag.ConnectionReport{matchLog.StartTime: connectionReport(matchLog)},
	}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}
