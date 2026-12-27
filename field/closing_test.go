package field

import (
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

func TestPrepareToClose(t *testing.T) {
	arena := setupTestArena(t)
	for _, state := range []MatchState{Countdown, InMatch, PostMatch, TimeoutActive, PostTimeout} {
		arena.MatchState = state
		assert.Error(t, arena.PrepareToClose(), state)
		assert.False(t, arena.closing, state)
	}
	arena.MatchState = PreMatch
	assert.NotContains(t, strings.Join(arena.getStartMatchConditions(), "; "), "closing")
	assert.NoError(t, arena.PrepareToClose())
	assert.ErrorContains(t, arena.StartMatch(), "closing for an update")
}
