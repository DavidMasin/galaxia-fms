package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/url"
	"testing"
	"time"
)

// playMatch starts the loaded match with every robot bypassed and ends it at once.
func playMatch(t *testing.T, web *Web) {
	for _, station := range web.arena.AllianceStations {
		station.Bypass = true
	}
	require.Nil(t, web.arena.StartMatch())
	web.arena.Update()
	web.arena.MatchStartTime = time.Now().Add(-time.Hour)
	require.Nil(t, web.arena.AbortMatch())
	if web.arena.MatchState != field.PostMatch {
		t.Fatalf("the match is not over: %v", web.arena.MatchState)
	}
}

func TestPlayAgainWithSameTeams(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.TbaDownloadEnabled = false // No names are fetched beside the test.
	teams := map[string]any{"Red1": 254, "Blue2": 1114}
	require.NotNil(t, web.matchPlayCommand("substituteTeams", teams))
	teams["AddTeams"] = true
	require.Nil(t, web.matchPlayCommand("substituteTeams", teams))
	team, err := web.arena.Database.GetTeamById(1114)
	require.Nil(t, err)
	require.NotNil(t, team)

	assert.NotNil(t, web.matchPlayCommand("loadSameTeams", nil))
	assert.NotNil(t, web.matchPlayCommand("commitAndPlayAgain", nil))
	web.arena.EventSettings.CountdownMode = model.CountdownOff
	playMatch(t, web)
	assert.ErrorContains(t, web.matchPlayCommand("loadSameTeams", nil), "committed or discarded first")

	require.Nil(t, web.matchPlayCommand("commitAndPlayAgain", nil))
	assert.Equal(t, field.PreMatch, web.arena.MatchState)
	assert.Equal(t, 254, web.arena.AllianceStations["R1"].Team.Id)
	assert.Equal(t, 1114, web.arena.AllianceStations["B2"].Team.Id)
	assert.False(t, web.arena.AllianceStations["R1"].Bypass)
	assert.True(t, web.arena.AllianceStations["R2"].Bypass)

	// A false start: discarding a test match keeps its teams.
	playMatch(t, web)
	require.Nil(t, web.matchPlayCommand("discardResults", nil))
	assert.Equal(t, 254, web.arena.CurrentMatch.Red1)
	assert.False(t, web.arena.AllianceStations["R1"].Bypass)

	// Committing the ordinary way clears the field, as before, and the teams can still be asked back.
	playMatch(t, web)
	require.Nil(t, web.matchPlayCommand("commitAndPost", nil))
	assert.Equal(t, 0, web.arena.CurrentMatch.Red1)
	require.Nil(t, web.matchPlayCommand("loadSameTeams", nil))
	assert.Equal(t, 254, web.arena.CurrentMatch.Red1)
}

func TestTeamsAreNotAddedAfterQualificationSchedule(t *testing.T) {
	web := setupTestWeb(t)
	require.Nil(t, web.arena.Database.CreateMatch(&model.Match{Type: model.Qualification, ShortName: "Q1"}))
	err := web.matchPlayCommand("substituteTeams", map[string]any{"Red1": 254, "AddTeams": true})
	assert.ErrorContains(t, err, "qualification schedule")
	assert.ErrorContains(
		t, web.matchPlayCommand("substituteTeams", map[string]any{"Red1": 1000000, "AddTeams": true}), "not a team number",
	)
}

func TestLeaveQueueOnOwnPhone(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.postHttpResponse("/queue/join", "team=254")
	require.Equal(t, 200, recorder.Code)
	var joined struct {
		Id       int
		TeamId   int
		LeaveKey string
	}
	require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &joined))
	assert.Equal(t, 254, joined.TeamId)
	assert.NotContains(t, web.getHttpResponse("/queue/state").Body.String(), joined.LeaveKey)

	leave := func(key string) int {
		body := fmt.Sprintf("id=%d&key=%s", joined.Id, url.QueryEscape(key))
		return web.postHttpResponse("/queue/leave", body).Code
	}
	assert.Equal(t, 403, leave(""))
	assert.Equal(t, 403, leave("guess"))
	assert.Equal(t, 200, leave(joined.LeaveKey))
	assert.Equal(t, 403, leave(joined.LeaveKey))
	entries, err := web.arena.QueueEntries()
	require.Nil(t, err)
	assert.Empty(t, entries)
}

func TestQueueOptions(t *testing.T) {
	web := setupTestWeb(t)
	assert.Equal(t, 200, web.postHttpResponse("/practice/queue/options", "auto=true&teams=2&rejoin=true").Code)
	var state queueState
	require.Nil(t, json.Unmarshal(web.getHttpResponse("/queue/state").Body.Bytes(), &state))
	assert.True(t, state.AutoLoad && state.Rejoin)
	assert.Equal(t, 2, state.MatchSize)

	// They need the right to manage the queue.
	_, err := web.arena.Database.CreateUser("ref", "password-of-ref", model.RoleReferee)
	require.Nil(t, err)
	assert.NotEqual(t, 200, web.postHttpResponse("/practice/queue/options", "auto=false").Code)
	assert.True(t, web.arena.EventSettings.QueueAutoLoad)
}

func TestLoadKeepsResultThatIsNotCommitted(t *testing.T) {
	web := setupTestWeb(t)
	match := model.Match{Type: model.Practice, ShortName: "P1", LongName: "Practice 1"}
	require.Nil(t, web.arena.Database.CreateMatch(&match))

	for _, matchId := range []int{0, match.Id} {
		web.arena.MatchState = field.PostMatch
		played := web.arena.CurrentMatch
		err := web.matchPlayCommand("loadMatch", map[string]any{"matchId": matchId})
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "has a result that is not committed")
		assert.Same(t, played, web.arena.CurrentMatch)
		assert.Equal(t, field.PostMatch, web.arena.MatchState)

		// A match that is not there does not cost the result either.
		err = web.matchPlayCommand("loadMatch", map[string]any{"matchId": 9999, "discardResult": true})
		assert.ErrorContains(t, err, "invalid match ID")
		assert.Equal(t, field.PostMatch, web.arena.MatchState)

		require.Nil(t, web.matchPlayCommand("loadMatch", map[string]any{"matchId": matchId, "discardResult": true}))
		assert.Equal(t, field.PreMatch, web.arena.MatchState)
		assert.Equal(t, matchId, web.arena.CurrentMatch.Id)
	}
}
