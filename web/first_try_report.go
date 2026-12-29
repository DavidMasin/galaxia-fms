// The report of the first evening: one text file that a person can read, and send to whoever looks for the faults. It is
// only a download. What is in it is said on the page: change both together.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"net/http"
	"runtime"
	"strings"
	"time"
)

const (
	firstTryReportRecordings = 10
	firstTryReportRuns       = 10
	firstTryReportActions    = 300
)

var firstTryAnswerWords = map[string]string{
	firstTryWorked: "worked", firstTryFailed: "DID NOT WORK", firstTrySkipped: "skipped", "": "not answered",
}

// firstTryReport writes the report. Line breaks are Windows', as Notepad there is what opens it.
type firstTryReport struct {
	strings.Builder
}

func (report *firstTryReport) line(format string, args ...any) {
	fmt.Fprintf(report, format+"\r\n", args...)
}

func (report *firstTryReport) title(text string) {
	report.line("")
	report.line("== %s ==", text)
}

func (web *Web) firstTryReportHandler(w http.ResponseWriter, r *http.Request) {
	if !web.mayFirstTry(w, r) {
		return
	}
	parts, err := web.firstTryParts()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	record, err := web.firstTry.Read(web.firstTryPath())
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	facts := web.firstTryFactsOf(r.Context(), parts, record.Started)
	look := web.firstTryLooks.now(r.Context())
	if look.since = record.Started; look.since.IsZero() {
		look.since = time.Now().Add(-firstTryEvening)
	}
	now := time.Now()
	report := &firstTryReport{}
	report.line("Galaxia, the first evening on the real field")
	report.line("Written %s", now.Format("2006-01-02 15:04:05 MST"))
	report.line("")
	report.line("In this file: the answers and notes, who gave them, the names and addresses of the field's equipment and")
	report.line("computers, what was done in Galaxia, and a line for each recording and practice run without the robot's")
	report.line("values. No passwords and no keys.")
	web.writeFirstTrySteps(report, parts, record, facts)
	web.arena.Do(func() {
		web.writeFirstTryField(report, &look)
		web.writeFirstTryActions(report, r, look.since)
	})
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="galaxia-first-evening-%s.txt"`, now.Format("2006-01-02-1504")))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\ufeff" + report.String())) // The mark tells Windows' programs that it is UTF-8.
}

// indented puts a text of several lines under its step.
func indented(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n      ")
}

func (web *Web) writeFirstTrySteps(
	report *firstTryReport, parts []firstTryPart, record firstTryRecord, facts map[string]firstTryFact,
) {
	state := firstTryStateOf(parts, record, facts)
	report.title("Result")
	if state.Started != nil {
		report.line("Started: %s", state.Started.Local().Format("2006-01-02 15:04"))
	}
	report.line("%d worked, %d did not, %d skipped, %d not answered", state.Worked, state.Failed, state.Skipped,
		len(state.Steps)-state.Worked-state.Failed-state.Skipped)
	if state.NoGo != "" {
		report.line("%s", state.NoGo)
	}
	for _, part := range parts {
		report.title(part.Title)
		for _, step := range part.Steps {
			answer := record.Answers[step.Id]
			report.line("%2d. %s [%s]: %s", step.Number, step.Title, step.Id, firstTryAnswerWords[answer.Answer])
			if answer.Open && answer.Answer != firstTryFailed {
				report.line("      It did not work before, and was not seen to work since.")
			}
			if answer.Answer != "" {
				by := ""
				if answer.By != "" {
					by = ", " + answer.By
				}
				report.line("      Answered %s%s", answer.At.Local().Format("2006-01-02 15:04:05"), by)
			}
			if answer.Note != "" {
				report.line("      Note: %s", indented(answer.Note))
			}
			if answer.Saw != "" {
				report.line("      The field saw then: %s", answer.Saw)
			}
			if fact, ok := facts[step.Id]; ok {
				report.line("      The field sees now: %s", fact.Words)
			}
		}
	}
}

func joined(parts ...string) string {
	var said []string
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			said = append(said, part)
		}
	}
	return strings.Join(said, ", ")
}

// writeFirstTryField writes how the field is now. The arena's lock is held.
func (web *Web) writeFirstTryField(report *firstTryReport, look *firstTryLook) {
	report.title("The field now")
	report.line("Galaxia FMS %s on %s", galaxiaVersion(), runtime.GOOS)
	report.line("Used for: %s. Game: %s", web.fieldUse(), web.arena.Game.Name)
	if look.fieldErr != nil {
		report.line("Galaxia Field: %s", look.fieldErr)
	} else {
		field := &look.field
		if field.Simulated {
			report.line("THIS IS A SIMULATED FIELD")
		}
		version := field.Version
		if version == "" {
			version = "without a version, so not installed by a setup program"
		}
		report.line("Galaxia Field: %s", version)
		report.line("Mode: %s", joined(field.Mode))
		report.line("Radio: %s", joined(field.Radio.Address, field.Radio.Firmware, field.Radio.Version, field.Radio.Detail))
		report.line("Switch: %s", joined(field.Switch.Model, field.Switch.Address, field.Switch.Detail))
		report.line("This computer: %s", joined(append([]string{field.Computer.Adapter}, field.Computer.Addresses...)...))
		if change := field.Change; change != nil {
			report.line("Last change of the mode: to %s, %s, %s", change.Target, change.State,
				change.Started.Local().Format("2006-01-02 15:04:05"))
			for _, step := range change.Steps {
				report.line("  %s: %s", step.Title, joined(step.State, step.Detail, step.Error))
			}
		}
		for _, problem := range field.Problems {
			report.line("Problem (%s): %s %s", problem.Level, problem.Title, problem.Detail)
		}
		for _, link := range field.Links {
			report.line("Connection %s: %s", link.Name, joined(link.State, link.Target, link.Detail, link.Error))
		}
	}
	for _, computer := range look.computers.Computers {
		report.line("Computer %s: %s", computer.Name, joined(computer.State, computer.Address, computer.RobotAddress))
	}

	status := web.arena.Robot.Status()
	report.line("Robot: team %d, %s, connected: %t", status.Team, joined(status.Address, status.Problem), status.Connected)
	if code := status.Code; code != nil {
		report.line("Robot code: %s", joined(code.Project, code.Branch, code.Version, code.Built))
	}
	recordings, _ := web.arena.Robot.Recordings(robotdata.Query{Limit: firstTryReportRecordings})
	for _, recording := range recordings {
		if recording.Started.Before(look.since) {
			continue
		}
		text := fmt.Sprintf("%.1f s, ended: %s", recording.Seconds, recording.End)
		if recording.BatteryLow != nil {
			text += fmt.Sprintf(", lowest battery %.1f V", *recording.BatteryLow)
		}
		if recording.Incomplete {
			text += ", INCOMPLETE"
		}
		report.line("Recording %s: %s", recording.Started.Local().Format("15:04:05"), text)
	}
	runs, _ := web.arena.Database.GetPracticeRuns(0, firstTryReportRuns)
	for _, run := range runs {
		if run.StartedAt.Before(look.since) {
			continue
		}
		report.line("Practice run %s: %s, %.0f s, Galaxia held the robots: %t, connection lost for %.1f s, marks: %d",
			run.StartedAt.Local().Format("15:04:05"), run.PartName, run.Seconds, run.RobotsHeld, run.LinkLostSec, len(run.Marks))
	}
	for _, info := range web.approvedDevices() {
		state := "not connected, last seen " + info.LastSeen.Local().Format("2006-01-02 15:04")
		if info.LastSeen.IsZero() {
			state = "never connected"
		}
		if info.Online {
			state = "connected"
		}
		var notes []string
		for _, item := range info.Health.Items {
			notes = append(notes, item.Text)
		}
		report.line("Device %s [%s]: %s", info.Name, info.ID, joined(append([]string{state}, notes...)...))
	}
}

// writeFirstTryActions writes what was done in Galaxia since the evening began, for whoever may read the activity log.
// The arena's lock is held.
func (web *Web) writeFirstTryActions(report *firstTryReport, r *http.Request, since time.Time) {
	report.title("What was done in Galaxia")
	if !web.requestMay(r, model.PermAccounts) {
		report.line("Left out: the account that made this file may not read the activity log.")
		return
	}
	entries, err := web.arena.Database.GetAuditEntries(0, firstTryReportActions)
	if err != nil {
		report.line("%s", err)
		return
	}
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if entry.At.Before(since) {
			continue
		}
		detail := entry.Detail
		if entry.Action == "login" {
			detail = "" // What was typed as the name may be a password.
		}
		failed := ""
		if !entry.Ok {
			failed = "FAILED"
		}
		report.line("%s %s", entry.At.Local().Format("2006-01-02 15:04:05"), joined(entry.Action, detail, entry.Who, failed))
	}
}
