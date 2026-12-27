// Copyright 2019 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Model representing and methods for tracking the state of a realtime scoring panel.

package field

import (
	"github.com/DavidMasin/galaxia-fms/websocket"
	"sync"
)

// LineRefereePosition is the position under which the line referees' tablets are registered: each says when it is
// done calling fouls for the match, as a scoring panel commits. It cannot clash with a game's panel ids, which are
// plain identifiers.
const LineRefereePosition = "referee:line"

// HeadRefereePosition is the position the head referee's panels are registered under, only to know whether one is open.
const HeadRefereePosition = "referee:head"

type ScoringPanelRegistry struct {
	scoringPanels map[string]map[*websocket.Websocket]bool // The score committed state for each panel.
	mutex         sync.Mutex
}

func (registry *ScoringPanelRegistry) initialize() {
	registry.scoringPanels = map[string]map[*websocket.Websocket]bool{}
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

	delete(registry.scoringPanels[position], ws)
}
