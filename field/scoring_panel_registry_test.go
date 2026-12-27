// Copyright 2019 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package field

import (
	"github.com/DavidMasin/galaxia-fms/websocket"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestScoringPanelRegistry(t *testing.T) {
	var registry ScoringPanelRegistry
	registry.initialize()
	assert.Equal(t, 0, registry.GetNumPanels("red"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("red"))
	assert.Equal(t, 0, registry.GetNumPanels("blue"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("blue"))

	ws1 := new(websocket.Websocket)
	ws2 := new(websocket.Websocket)
	ws3 := new(websocket.Websocket)
	registry.RegisterPanel("red", ws1)
	registry.RegisterPanel("blue", ws2)
	registry.RegisterPanel("red", ws3)
	assert.Equal(t, 2, registry.GetNumPanels("red"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("red"))
	assert.Equal(t, 1, registry.GetNumPanels("blue"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("blue"))

	registry.SetScoreCommitted("red", ws3)
	registry.SetScoreCommitted("blue", ws2)
	registry.SetScoreCommitted("blue", ws2)
	assert.Equal(t, 2, registry.GetNumPanels("red"))
	assert.Equal(t, 1, registry.GetNumScoreCommitted("red"))
	assert.Equal(t, 1, registry.GetNumPanels("blue"))
	assert.Equal(t, 1, registry.GetNumScoreCommitted("blue"))

	registry.UnregisterPanel("red", ws1)
	registry.UnregisterPanel("blue", ws2)
	assert.Equal(t, 1, registry.GetNumPanels("red"))
	assert.Equal(t, 1, registry.GetNumScoreCommitted("red"))
	assert.Equal(t, 0, registry.GetNumPanels("blue"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("blue"))

	registry.resetScoreCommitted()
	assert.Equal(t, 1, registry.GetNumPanels("red"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("red"))
	assert.Equal(t, 0, registry.GetNumPanels("blue"))
	assert.Equal(t, 0, registry.GetNumScoreCommitted("blue"))
}

func TestScoringPanelRegistryResume(t *testing.T) {
	var registry ScoringPanelRegistry
	registry.initialize()
	first, second, third := new(websocket.Websocket), new(websocket.Websocket), new(websocket.Websocket)

	registry.RegisterPanel("red", first)
	previous, lastPress, committed := registry.ResumePanel("red", "tablet", first)
	assert.Nil(t, previous)
	assert.Equal(t, 0, lastPress)
	assert.False(t, committed)
	assert.True(t, registry.TakePress(first, 1))
	assert.True(t, registry.TakePress(first, 2))
	assert.False(t, registry.TakePress(first, 2))
	registry.SetScoreCommitted("red", first)

	// The tablet is back before the server knows that its first connection is dead: it is still one panel, and done.
	registry.RegisterPanel("red", second)
	previous, lastPress, committed = registry.ResumePanel("red", "tablet", second)
	assert.Same(t, first, previous)
	assert.Equal(t, 2, lastPress)
	assert.True(t, committed)
	assert.False(t, registry.IsRegistered("red", first))
	assert.Equal(t, 1, registry.GetNumPanels("red"))
	assert.Equal(t, 1, registry.GetNumScoreCommitted("red"))
	registry.UnregisterPanel("red", first)
	assert.Equal(t, 1, registry.GetNumScoreCommitted("red"))

	// It is gone for good meanwhile, and still remembered, but a commit does not outlast its match.
	registry.UnregisterPanel("red", second)
	assert.Equal(t, 0, registry.GetNumPanels("red"))
	registry.resetScoreCommitted()
	registry.RegisterPanel("red", third)
	previous, lastPress, committed = registry.ResumePanel("red", "tablet", third)
	assert.Nil(t, previous)
	assert.Equal(t, 2, lastPress)
	assert.False(t, committed)

	// Another position is another panel.
	_, lastPress, _ = registry.ResumePanel("blue", "tablet", new(websocket.Websocket))
	assert.Equal(t, 0, lastPress)
}
