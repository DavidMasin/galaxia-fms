// What scoring and referee panels need to go on where they were after their connection was lost.

package web

import (
	"github.com/DavidMasin/galaxia-fms/websocket"
	"net/http"
)

// maxPanelPageLength limits the name a panel's page makes up for itself.
const maxPanelPageLength = 64

// panelResumed tells a page that has connected what of it arrived before, and the clock it comes back to, so that it
// knows whether the presses that did not arrive can still be sent.
type panelResumed struct {
	LastPress  int
	Committed  bool
	MatchId    int
	MatchState int
	PhaseIndex int // As in the matchTime message: -1 between matches.
}

// resumePanel carries on for a panel whose page names itself. The panel has to be registered, and the arena locked.
func (web *Web) resumePanel(r *http.Request, position string, ws *websocket.Websocket) {
	page := r.URL.Query().Get("page")
	if page == "" || len(page) > maxPanelPageLength {
		return
	}
	previous, lastPress, committed := web.arena.ScoringPanelRegistry.ResumePanel(position, page, ws)
	if previous != nil {
		// Closing may wait for a network that is gone.
		go previous.Close()
	}
	resumed := panelResumed{
		LastPress: lastPress, Committed: committed, MatchId: web.arena.CurrentMatch.Id,
		MatchState: int(web.arena.MatchState), PhaseIndex: -1,
	}
	if web.arena.CurrentPhase() != nil {
		resumed.PhaseIndex = web.arena.PhaseIndex
	}
	writeWebsocketMessage(ws, "panelResumed", resumed)
}

// takePress reports whether a panel's command is to be carried out. A press that has a number is answered with it, so
// that the page knows that it arrived, and one that is sent a second time is not carried out again.
func (web *Web) takePress(ws *websocket.Websocket, data any) bool {
	fields, ok := data.(map[string]any)
	if !ok {
		return true
	}
	number, ok := fields["press"].(float64)
	if !ok {
		return true
	}
	delete(fields, "press")
	isNew := web.arena.ScoringPanelRegistry.TakePress(ws, int(number))
	writeWebsocketMessage(ws, "pressArrived", int(number))
	return isNew
}
