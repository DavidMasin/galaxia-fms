// Web handlers for the self-serve practice queue: the join page teams open from a phone (no login, like the
// displays), and the operator's page that turns the front of the queue into the next practice match.

package web

import (
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"net/http"
	"strconv"
)

// queueMatchView is a practice match not played yet, as the queue pages list it.
type queueMatchView struct {
	Id        int
	ShortName string
	// The teams by alliance of the active game, in station order; zero where a station is empty.
	Alliances [][]int
	OnField   bool
}

// queueState is what the queue pages draw: the queue and the practice matches still to play.
type queueState struct {
	Entries   []model.QueueEntry
	MatchSize int
	Matches   []queueMatchView
}

func (web *Web) buildQueueState() (*queueState, error) {
	entries, err := web.arena.QueueEntries()
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []model.QueueEntry{}
	}
	state := &queueState{Entries: entries, MatchSize: web.arena.QueueMatchSize(), Matches: []queueMatchView{}}
	matches, err := web.arena.Database.GetMatchesByType(model.Practice, false)
	if err != nil {
		return nil, err
	}
	for _, match := range matches {
		if match.IsComplete() {
			continue
		}
		view := queueMatchView{
			Id:        match.Id,
			ShortName: match.ShortName,
			Alliances: [][]int{{match.Red1, match.Red2, match.Red3}, {match.Blue1, match.Blue2, match.Blue3}},
			OnField:   web.arena.CurrentMatch.Id == match.Id,
		}
		if web.arena.Game != nil {
			size := min(web.arena.Game.Alliances.Size, 3)
			view.Alliances = [][]int{view.Alliances[0][:size], view.Alliances[1][:size]}
		}
		state.Matches = append(state.Matches, view)
	}
	return state, nil
}

func writeQueueError(w http.ResponseWriter, err error) {
	writeJsonError(w, http.StatusBadRequest, err.Error())
}

// The page a team opens from the QR code on the queueing display to put itself in line.
func (web *Web) queueJoinPageHandler(w http.ResponseWriter, r *http.Request) {
	template, err := web.parseFiles("templates/queue_join.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		MaxNoteLength int
	}{web.arena.EventSettings, field.MaxQueueNoteLength}
	if err = template.ExecuteTemplate(w, "queue_join.html", data); err != nil {
		handleWebErr(w, err)
	}
}

// The queue and the practice matches still to play, for the join page, the operator's page and the queueing display.
func (web *Web) queueStateHandler(w http.ResponseWriter, r *http.Request) {
	state, err := web.buildQueueState()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	writeJson(w, http.StatusOK, state)
}

// Puts a team in line. Anyone who can open the join page can do this, as with the displays.
func (web *Web) queueJoinPostHandler(w http.ResponseWriter, r *http.Request) {
	teamId, err := strconv.Atoi(r.PostFormValue("team"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "Enter your team number.")
		return
	}
	entry, err := web.arena.JoinQueue(teamId, r.PostFormValue("note"))
	if err != nil {
		writeQueueError(w, err)
		return
	}
	writeJson(w, http.StatusOK, entry)
}

// Pushes the queue and match changes to the join page and the operator's page; each then asks for the state again.
func (web *Web) queueWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)
	ws.HandleNotifiers(
		web.arena.GameNotifier,
		web.arena.PracticeQueueNotifier,
		web.arena.MatchLoadNotifier,
		web.arena.ReloadDisplaysNotifier,
	)
}

// The operator's page: the queue, and the button that makes the next match from it.
func (web *Web) practiceQueueGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermQueue) {
		return
	}
	template, err := web.parseFiles("templates/practice_queue.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		MatchSize int
	}{web.arena.EventSettings, web.arena.QueueMatchSize()}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// Adds a team to the back of the queue for someone who has not got a phone to hand.
func (web *Web) practiceQueueAddPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermQueue) {
		return
	}
	web.queueJoinPostHandler(w, r)
}

// Takes an entry out of the queue, or moves it one place up or down.
func (web *Web) practiceQueueEntryPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermQueue) {
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	var err error
	switch r.PathValue("action") {
	case "remove":
		err = web.arena.LeaveQueue(id)
	case "up":
		err = web.arena.MoveQueueEntry(id, true)
	case "down":
		err = web.arena.MoveQueueEntry(id, false)
	default:
		writeJsonError(w, http.StatusNotFound, "unknown action")
		return
	}
	if err != nil {
		writeQueueError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"ok": true})
}

// Makes the next practice match from the front of the queue.
func (web *Web) practiceQueueMakeMatchPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermQueue) {
		return
	}
	teamCount, _ := strconv.Atoi(r.PostFormValue("teams"))
	match, err := web.arena.MakeQueueMatch(teamCount, r.PostFormValue("rejoin") == "true")
	if err != nil {
		writeQueueError(w, err)
		return
	}
	writeJson(w, http.StatusOK, match)
}
