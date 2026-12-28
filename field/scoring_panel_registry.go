// Copyright 2019 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Model representing and methods for tracking the state of a realtime scoring panel.

package field

import (
	"github.com/DavidMasin/galaxia-fms/websocket"
	"sync"
	"time"
)

// LineRefereePosition is the position under which the line referees' tablets are registered: each says when it is
// done calling fouls for the match, as a scoring panel commits. It cannot clash with a game's panel ids, which are
// plain identifiers.
const LineRefereePosition = "referee:line"

// HeadRefereePosition is the position the head referee's panels are registered under, only to know whether one is open.
const HeadRefereePosition = "referee:head"

type ScoringPanelRegistry struct {
	scoringPanels map[string]map[*websocket.Websocket]bool // The score committed state for each panel.
	pages         map[string]*panelPage
	mutex         sync.Mutex
}

// panelPage is what is kept of one open page over a lost connection, by the name the page made up for itself.
type panelPage struct {
	position  string
	ws        *websocket.Websocket // The page's latest connection, also after it has ended.
	committed bool                 // As it was when that connection ended.
	lastPress int
	seen      time.Time
}

// panelPageMemory is how long a page that is gone is remembered.
const panelPageMemory = time.Hour

func (registry *ScoringPanelRegistry) initialize() {
	registry.scoringPanels = map[string]map[*websocket.Websocket]bool{}
	registry.pages = map[string]*panelPage{}
}

// Resets the score committed state for each registered panel to false.
func (registry *ScoringPanelRegistry) resetScoreCommitted() {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	for _, panels := range registry.scoringPanels {
		for key := range panels {
			panels[key] = false
		}
	}
	for _, page := range registry.pages {
		page.committed = false
	}
}

// Returns the number of registered panels for the given position.
func (registry *ScoringPanelRegistry) GetNumPanels(position string) int {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	return len(registry.scoringPanels[position])
}

// Returns the number of registered panels whose score is committed for the given position.
func (registry *ScoringPanelRegistry) GetNumScoreCommitted(position string) int {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	numCommitted := 0
	for _, panel := range registry.scoringPanels[position] {
		if panel {
			numCommitted++
		}
	}
	return numCommitted
}

// Adds a panel to the registry, referenced by its websocket pointer.
func (registry *ScoringPanelRegistry) RegisterPanel(position string, ws *websocket.Websocket) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	if registry.scoringPanels[position] == nil {
		registry.scoringPanels[position] = make(map[*websocket.Websocket]bool)
	}
	registry.scoringPanels[position][ws] = false
}

// Sets the score committed state to true for the given panel, referenced by its websocket pointer. One that is not
// registered, such as the head referee's saying it is done as a line referee would, is not counted.
func (registry *ScoringPanelRegistry) SetScoreCommitted(position string, ws *websocket.Websocket) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	if _, ok := registry.scoringPanels[position][ws]; ok {
		registry.scoringPanels[position][ws] = true
	}
}

// Sets the score committed state back to false for the given panel, as when a line referee calls another foul after
// saying they were done.
func (registry *ScoringPanelRegistry) ClearScoreCommitted(position string, ws *websocket.Websocket) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	if _, ok := registry.scoringPanels[position][ws]; ok {
		registry.scoringPanels[position][ws] = false
	}
}

// Removes a panel from the registry, referenced by its websocket pointer.
func (registry *ScoringPanelRegistry) UnregisterPanel(position string, ws *websocket.Websocket) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	for _, page := range registry.pages {
		if page.ws == ws {
			page.committed = registry.scoringPanels[position][ws]
			page.seen = time.Now()
		}
	}
	delete(registry.scoringPanels[position], ws)
}

// ResumePanel tells the registry which page a registered panel is. A page that was here before goes on where it was:
// its commit stands, and the connection it had, which the server may not know to be dead yet, does not count any more
// and is returned for the caller to close. The number is that of the last press from the page that arrived.
func (registry *ScoringPanelRegistry) ResumePanel(
	position, pageName string, ws *websocket.Websocket,
) (previous *websocket.Websocket, lastPress int, committed bool) {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	for name, page := range registry.pages {
		if _, open := registry.scoringPanels[page.position][page.ws]; !open && time.Since(page.seen) > panelPageMemory {
			delete(registry.pages, name)
		}
	}
	page := registry.pages[pageName]
	if page == nil || page.position != position {
		registry.pages[pageName] = &panelPage{position: position, ws: ws, seen: time.Now()}
		return nil, 0, false
	}
	if committed, open := registry.scoringPanels[position][page.ws]; open && page.ws != ws {
		page.committed = committed
		previous = page.ws
		delete(registry.scoringPanels[position], page.ws)
	}
	page.ws = ws
	registry.scoringPanels[position][ws] = page.committed
	return previous, page.lastPress, page.committed
}

// IsRegistered reports whether the panel still counts: not when its page has come back on another connection.
func (registry *ScoringPanelRegistry) IsRegistered(position string, ws *websocket.Websocket) bool {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	_, ok := registry.scoringPanels[position][ws]
	return ok
}

// TakePress notes that a numbered press of the page on this connection arrived, and reports whether it is new.
func (registry *ScoringPanelRegistry) TakePress(ws *websocket.Websocket, number int) bool {
	registry.mutex.Lock()
	defer registry.mutex.Unlock()

	for _, page := range registry.pages {
		if page.ws == ws {
			if number <= page.lastPress {
				return false
			}
			page.lastPress = number
		}
	}
	return true
}
