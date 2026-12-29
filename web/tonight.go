// The evening with the robot on one page, and as a PDF, for a mentor who was not there.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/codejournal"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"strings"
	"time"
)

const mostAuditEntries = 5000

func (web *Web) tonightPageHandler(w http.ResponseWriter, r *http.Request) {
	if web.userMay(w, r, model.PermRobot) {
		web.renderPage(w, "templates/tonight.html", struct{ *model.EventSettings }{web.arena.EventSettings})
	}
}

// eveningFor puts the evening of a day together as far as the reader may see it, and otherwise answers the request.
func (web *Web) eveningFor(w http.ResponseWriter, day string, who journalReader) (codejournal.Evening, bool) {
	now := time.Now()
	from, to, err := codejournal.Window(day, now)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return codejournal.Evening{}, false
	}
	told := codejournal.Told{Team: who.team, Recordings: web.recordingsFor(who)}
	told.Starts, told.Running = web.codeJournal.Starts()
	if status := web.arena.Robot.Status(); status.Enabled != nil {
		told.Enabled = *status.Enabled
	}

	web.arena.Journal.Flush()
	paths := []string{}
	for _, at := range []time.Time{from, to} { // It goes on after midnight, in the next day's file.
		path, err := web.arena.Journal.Path(at.Format("2006-01-02"))
		if err != nil {
			writeJsonError(w, http.StatusInternalServerError, err.Error())
			return codejournal.Evening{}, false
		}
		paths = append(paths, path)
	}
	if told.Events, told.HasEvents, err = codejournal.ReadRobotEvents(paths); err != nil {
		writeJsonError(w, http.StatusInternalServerError, "the field's journal could not be read: "+err.Error())
		return codejournal.Evening{}, false
	}
	evening, err := codejournal.NewEvening(day, now, told)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return evening, false
	}
	for i := range evening.Entries {
		evening.Entries[i] = shownTo(who, evening.Entries[i])
	}
	if who.computers {
		if evening.LetIn, err = web.letInBetween(from, to); err != nil {
			writeJsonError(w, http.StatusInternalServerError, err.Error())
			return evening, false
		}
	}
	return evening, true
}

// letInBetween reads from the activity log which computers were let in to the robot, oldest first.
func (web *Web) letInBetween(from, to time.Time) ([]codejournal.LetIn, error) {
	var entries []model.AuditEntry
	var err error
	web.arena.Do(func() { entries, err = web.arena.Database.GetAuditEntries(0, mostAuditEntries) })
	if err != nil {
		return nil, err
	}
	letIn := []codejournal.LetIn{}
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		// The field app says what it did, such as "Dana's laptop: let in to robot until ...".
		if entry.Ok && entry.Action == "access.computer" && strings.Contains(entry.Detail, ": let in to ") &&
			!entry.At.Before(from) && entry.At.Before(to) {
			letIn = append(letIn, codejournal.LetIn{At: entry.At, Text: entry.Detail, By: entry.Who})
		}
	}
	return letIn, nil
}

func (web *Web) apiTonightHandler(w http.ResponseWriter, r *http.Request, who journalReader) {
	if evening, ok := web.eveningFor(w, dayAsked(r), who); ok {
		writeJson(w, http.StatusOK, evening)
	}
}

func dayAsked(r *http.Request) string {
	if day := r.URL.Query().Get("day"); day != "" {
		return day
	}
	return "today"
}

// lengthOf is a time for people: "45 s", or "1 h 05 min".
func lengthOf(seconds float64) string {
	switch whole := int(seconds + 0.5); {
	case whole < 60:
		return fmt.Sprintf("%d s", whole)
	case whole < 3600:
		return fmt.Sprintf("%d min %02d s", whole/60, whole%60)
	default:
		return fmt.Sprintf("%d h %02d min", whole/3600, whole/60%60)
	}
}

func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

// codeName is what an entry's code is called, by what it says of itself.
func codeName(entry codejournal.Entry) string {
	name := entry.Version
	if name == "" {
		if name = entry.Project; name == "" {
			return "Code that does not say which it is"
		}
	}
	if entry.Branch != "" {
		name += ", " + entry.Branch
	}
	if entry.Changed {
		name += ", with changes not committed"
	}
	return name
}

func (web *Web) tonightPdfHandler(w http.ResponseWriter, r *http.Request, who journalReader) {
	evening, ok := web.eveningFor(w, dayAsked(r), who)
	if !ok {
		return
	}
	pdf := newReportPdf()
	pdf.SetTitle("Evening of "+evening.Day, true)
	pdf.AddPage()
	const width, line = 195.9, 5.5
	head := func(text string) {
		if _, height := pdf.GetPageSize(); pdf.GetY() > height-45 {
			pdf.AddPage() // A heading does not stay alone at the foot of a page.
		}
		pdf.Ln(3)
		pdf.SetFont("Arial", "B", 12)
		pdf.CellFormat(width, 8, text, "B", 1, "L", false, 0, "")
		pdf.Ln(1)
		pdf.SetFont("Arial", "", 10)
	}
	say := func(text string) { pdf.MultiCell(width, line, text, "", "L", false) }
	clock := func(at time.Time) string { return at.Local().Format("15:04") }

	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(width, 10, evening.From.Format("Monday 2 January 2006"), "", 1, "L", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	say(tonightSummary(evening))

	head("Code on the robot")
	if len(evening.Entries) == 0 {
		say("No code was seen on a robot.")
	}
	for i := len(evening.Entries) - 1; i >= 0; i-- { // In the order it happened.
		entry := evening.Entries[i]
		pdf.SetFont("Arial", "B", 10)
		when := "before"
		if !entry.At.Before(evening.From) {
			when = clock(entry.At)
		}
		say(when + "   " + codeName(entry))
		pdf.SetFont("Arial", "", 10)
		details := []string{entry.Words + "."}
		if entry.Message != "" {
			details = append(details, "Commit: "+entry.Message+".")
		}
		if entry.BuiltBy != "" || entry.BuiltOn != "" {
			details = append(details, "The code says it was built by "+
				strings.Trim(entry.BuiltBy+" on "+entry.BuiltOn, " ")+".")
		}
		if len(entry.Starts) > 1 {
			details = append(details, counted(len(entry.Starts), "start", "starts")+".")
		}
		if len(entry.Recorded) > 0 {
			details = append(details, counted(len(entry.Recorded), "recording", "recordings")+", enabled for "+
				lengthOf(entry.Driven)+".")
		}
		say(strings.Join(details, " "))
		if entry.Note != "" {
			say("Note: " + entry.Note)
		}
		pdf.Ln(1.5)
	}
	if len(evening.Notes) > 0 {
		head("Notes on recordings")
		for _, note := range evening.Notes {
			words := []string{}
			for _, text := range []string{map[string]string{"good": "Worked", "bad": "Did not work"}[note.Result],
				note.Title, note.Note} {
				if text != "" {
					words = append(words, text)
				}
			}
			say(clock(note.Started) + "   " + strings.Join(words, ". "))
		}
	}
	head("Faults")
	if len(evening.Faults) == 0 {
		say("None that the robot or Galaxia told of.")
	}
	for _, fault := range evening.Faults {
		say(fmt.Sprintf("%s   %s: %s (%s)", clock(fault.First), fault.Level, fault.Text,
			counted(fault.Count, "time", "times")))
	}
	if len(evening.Practice) > 0 {
		head("Driver practice")
		for _, one := range evening.Practice {
			driver := one.Driver
			if driver == "" {
				driver = "Nobody named"
			}
			say(driver + ": " + counted(one.Runs, "run", "runs"))
		}
	}
	if evening.LetIn != nil {
		head("Computers let in to the robot")
		if len(evening.LetIn) == 0 {
			say("None in Galaxia. Those from before may still have been there.")
		}
		for _, one := range evening.LetIn {
			say(clock(one.At) + "   " + one.Text + " (by " + one.By + ")")
		}
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="evening-`+evening.Day+`.pdf"`)
	if err := pdf.Output(w); err != nil {
		handleWebErr(w, err)
	}
}

func tonightSummary(evening codejournal.Evening) string {
	parts := []string{
		"The robot's program started " + counted(evening.Starts, "time", "times") + ", " +
			fmt.Sprint(evening.Codes) + " of them surely with new code.",
		"The robot was enabled " + counted(evening.Enables, "time", "times") + ", for " + lengthOf(evening.Driven) +
			" altogether.",
	}
	if evening.FromRecordings {
		parts = append(parts, "This is from the recordings, which leave out short ones.")
	}
	if evening.Battery != nil {
		parts = append(parts, fmt.Sprintf("Lowest battery: %.1f V at about %s.", evening.Battery.Volts,
			evening.Battery.Started.Local().Format("15:04")))
	}
	return strings.Join(parts, " ")
}
