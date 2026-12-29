// Which code ran on the robot, and when: the page and the version 1 API of the journal that package codejournal keeps.
// Like the robot page (api_robot.go) it only reads the robot, and runs without the arena's lock but to ask who is there.

package web

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/codejournal"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"net/http"
	"path/filepath"
	"strings"
)

const (
	codeJournalFile = "robot-code/journal.json" // Beside the database file.
	allRecordings   = 1 << 30
)

// newCodeJournal makes the journal. It learns nothing until it is run.
func (web *Web) newCodeJournal() {
	folder := filepath.Dir(web.arena.Database.Path)
	web.codeJournal = codejournal.New(filepath.Join(folder, codeJournalFile), web.arena.Robot, web.arena.Bus)
	web.codeJournal.Computers = askComputersAtRobot
}

// askComputersAtRobot names the computers that are let in to the robot and there now.
func askComputersAtRobot(ctx context.Context) ([]string, error) {
	var computers fieldctl.RobotComputers
	if err := askFieldApp(ctx, http.MethodGet, "/api/robot-computers", nil, &computers); err != nil {
		return nil, err
	}
	names := []string{}
	for _, computer := range computers.Computers {
		if computer.Here {
			names = append(names, computer.Name)
		}
	}
	return names, nil
}

// journalReader is who asks for the journal.
type journalReader struct {
	robotRequest
	// May see which computers are let in to the robot.
	computers bool
}

type journalHandler func(web *Web, w http.ResponseWriter, r *http.Request, who journalReader)

var codeJournalRoutes = []struct {
	pattern string
	handler journalHandler
}{
	{"GET /api/v1/robot/code", (*Web).apiCodeHandler},
	{"GET /api/v1/robot/code/journal", (*Web).apiCodeJournalHandler},
	{"PATCH /api/v1/robot/code/journal/{id}", (*Web).apiCodeNoteHandler},
	{"GET /api/v1/robot/tonight", (*Web).apiTonightHandler},
	{"GET /reports/pdf/tonight", (*Web).tonightPdfHandler},
}

func (web *Web) addCodeJournalRoutes(mux *routeMux) {
	mux.HandleFunc("GET /robot/code", web.codePageHandler)
	mux.HandleFunc("GET /tonight", web.tonightPageHandler)
	for _, route := range codeJournalRoutes {
		mux.HandleUnlocked(route.pattern, func(w http.ResponseWriter, r *http.Request) {
			var who journalReader
			if web.lockedPart(w, func(w http.ResponseWriter) bool {
				var may bool
				who.robotRequest, may = web.mayReadRobot(w, r)
				who.computers = may && who.team == 0 && (who.manage || web.requestMay(r, model.PermLetIn))
				return may
			}) {
				route.handler(web, w, r, who)
			}
		})
	}
}

func (web *Web) codePageHandler(w http.ResponseWriter, r *http.Request) {
	if web.userMay(w, r, model.PermRobot) {
		web.renderPage(w, "templates/robot_code.html", struct{ *model.EventSettings }{web.arena.EventSettings})
	}
}

// recordingsFor gives every recording that the reader may see.
func (web *Web) recordingsFor(who journalReader) []robotdata.Recording {
	recordings, _ := web.arena.Robot.Recordings(robotdata.Query{Team: who.team, Limit: allRecordings})
	return recordings
}

// codeEntries is the journal as the reader may see it, newest first.
func (web *Web) codeEntries(who journalReader) []codejournal.Entry {
	starts, running := web.codeJournal.Starts()
	shown := []codejournal.Entry{}
	for _, entry := range codejournal.Entries(starts, running, web.recordingsFor(who)) {
		if who.team == 0 || entry.Team == who.team {
			shown = append(shown, shownTo(who, entry))
		}
	}
	return shown
}

func shownTo(who journalReader, entry codejournal.Entry) codejournal.Entry {
	if !who.computers {
		entry.Computers = nil
	}
	return entry
}

func (web *Web) apiCodeHandler(w http.ResponseWriter, _ *http.Request, who journalReader) {
	var answer struct {
		Connected bool               `json:"connected"`
		Running   *codejournal.Entry `json:"running"`
		Last      *codejournal.Entry `json:"last"`
	}
	status := web.arena.Robot.Status()
	answer.Connected = status.Connected
	for _, entry := range web.codeEntries(who) {
		if status.Team != 0 && entry.Team != status.Team {
			continue
		}
		if answer.Last = &entry; entry.Running && status.Connected {
			answer.Running = &entry
		}
		break
	}
	writeJson(w, http.StatusOK, answer)
}

func (web *Web) apiCodeJournalHandler(w http.ResponseWriter, r *http.Request, who journalReader) {
	query := r.URL.Query()
	entries := web.codeEntries(who)
	if day := query.Get("day"); day != "" {
		evening, ok := web.eveningFor(w, day, who)
		if !ok {
			return
		}
		entries = evening.Entries
	}
	limit, passed := queryNumber(r, "limit", 50, 500), query.Get("before") == ""
	shown, more := []codejournal.Entry{}, false
	for _, entry := range entries {
		if !passed {
			passed = entry.Id == query.Get("before")
			continue
		}
		if more = len(shown) == limit; more {
			break
		}
		shown = append(shown, entry)
	}
	writeJson(w, http.StatusOK, map[string]any{"entries": shown, "more": more})
}

func (web *Web) apiCodeNoteHandler(w http.ResponseWriter, r *http.Request, who journalReader) {
	var request struct {
		Note *string `json:"note"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	if request.Note == nil {
		writeJsonError(w, http.StatusBadRequest, "note is missing; an empty one takes the note away")
		return
	}
	id := r.PathValue("id")
	find := func() *codejournal.Entry {
		for _, entry := range web.codeEntries(who) {
			if entry.Id == id {
				return &entry
			}
		}
		return nil
	}
	if find() == nil {
		writeJsonError(w, http.StatusNotFound, codejournal.ErrNoEntry.Error())
		return
	}
	err := web.codeJournal.Annotate(id, *request.Note, who.name)
	web.auditRobot(r, "robot.code.note", strings.TrimSpace(id+" "+*request.Note), err)
	if errors.Is(err, codejournal.ErrNoEntry) {
		writeJsonError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, find())
}
