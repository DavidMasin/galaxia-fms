package web

import (
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strconv"
	"testing"
)

func TestPracticeQueuePages(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/queue")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Get in line")

	recorder = web.getHttpResponse("/practice/queue")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Make the next match")
}

func TestPracticeQueueFlow(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.postHttpResponse("/queue/join", "team=254&note=Alice")
	assert.Equal(t, 200, recorder.Code)
	recorder = web.postHttpResponse("/queue/join", "team=254")
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "already in the queue")
	recorder = web.postHttpResponse("/queue/join", "team=abc")
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Enter your team number")
	recorder = web.postHttpResponse("/practice/queue/add", "team=1114")
	assert.Equal(t, 200, recorder.Code)
	recorder = web.postHttpResponse("/practice/queue/add", "team=5987")
	assert.Equal(t, 200, recorder.Code)

	state := func() queueState {
		recorder := web.getHttpResponse("/queue/state")
		require.Equal(t, 200, recorder.Code)
		var state queueState
		require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &state))
		return state
	}
	current := state()
	require.Len(t, current.Entries, 3)
	assert.Equal(t, "Alice", current.Entries[0].Note)
	assert.Equal(t, 6, current.MatchSize)
	assert.Empty(t, current.Matches)

	// Move 5987 to the front, and remove 1114.
	recorder = web.postHttpResponse("/practice/queue/"+strconv.Itoa(current.Entries[2].Id)+"/up", "")
	assert.Equal(t, 200, recorder.Code)
	recorder = web.postHttpResponse("/practice/queue/"+strconv.Itoa(current.Entries[2].Id)+"/up", "")
	assert.Equal(t, 200, recorder.Code)
	recorder = web.postHttpResponse("/practice/queue/"+strconv.Itoa(current.Entries[1].Id)+"/remove", "")
	assert.Equal(t, 200, recorder.Code)
	recorder = web.postHttpResponse("/practice/queue/"+strconv.Itoa(current.Entries[1].Id)+"/fly", "")
	assert.Equal(t, 404, recorder.Code)
	current = state()
	require.Len(t, current.Entries, 2)
	assert.Equal(t, 5987, current.Entries[0].TeamId)
	assert.Equal(t, 254, current.Entries[1].TeamId)

	// The queueing display shows nothing coming before a match is made.
	recorder = web.getHttpResponse("/displays/queueing/match_load")
	assert.Equal(t, 200, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), "P1")

	recorder = web.postHttpResponse("/practice/queue/make_match", "teams=6&rejoin=false")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"ShortName":"P1"`)
	current = state()
	assert.Empty(t, current.Entries)
	require.Len(t, current.Matches, 1)
	assert.True(t, current.Matches[0].OnField)
	assert.Equal(t, [][]int{{5987, 0, 0}, {254, 0, 0}}, current.Matches[0].Alliances)

	recorder = web.getHttpResponse("/displays/queueing/match_load")
	assert.Contains(t, recorder.Body.String(), "P1")
	assert.Contains(t, recorder.Body.String(), "On Field")

	recorder = web.postHttpResponse("/practice/queue/make_match", "")
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "no teams are waiting")
}

func TestQueueingDisplayShowsPracticeMatchesWhileTestMatchIsLoaded(t *testing.T) {
	web := setupTestWeb(t)
	_, err := web.arena.JoinQueue(254, "")
	require.Nil(t, err)
	_, err = web.arena.MakeQueueMatch(0, false)
	require.Nil(t, err)
	_, err = web.arena.JoinQueue(1114, "")
	require.Nil(t, err)
	_, err = web.arena.MakeQueueMatch(0, false)
	require.Nil(t, err)
	require.Nil(t, web.arena.LoadTestMatch())

	recorder := web.getHttpResponse("/displays/queueing/match_load")
	body := recorder.Body.String()
	assert.Contains(t, body, "P1")
	assert.Contains(t, body, "P2")
	assert.Contains(t, body, "On Deck")
	assert.Contains(t, body, "Up In 2")
	assert.NotContains(t, body, "On Field")
}
