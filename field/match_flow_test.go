package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func addTeams(t *testing.T, arena *Arena, teams ...int) {
	for _, team := range teams {
		require.Nil(t, arena.Database.CreateTeam(&model.Team{Id: team}))
	}
}

func bypassed(arena *Arena) []string {
	stations := []string{}
	for _, id := range arena.activeStationIds() {
		if arena.AllianceStations[id].Bypass {
			stations = append(stations, id)
		}
	}
	return stations
}

func TestBypassEmptyStations(t *testing.T) {
	arena := setupTestArena(t)
	addTeams(t, arena, 254, 1114)
	require.Nil(t, arena.SubstituteTeams(254, 0, 0, 0, 0, 0))

	// The robot that is not there still holds up the match: only the stations nobody is in are left out.
	require.Nil(t, arena.BypassEmptyStations())
	assert.Equal(t, []string{"R2", "R3", "B1", "B2", "B3"}, bypassed(arena))
	assert.ErrorContains(t, arena.StartMatch(), "254 in R1: driver station not connected")

	// A team put into one of them plays, and its robot has to be there.
	arena.AllianceStations["R1"].Bypass = true
	require.Nil(t, arena.SubstituteTeams(254, 1114, 0, 0, 0, 0))
	assert.Equal(t, []string{"R1", "R3", "B1", "B2", "B3"}, bypassed(arena))
	assert.ErrorContains(t, arena.StartMatch(), "1114 in R2")

	arena.MatchState = InMatch
	assert.ErrorContains(t, arena.BypassEmptyStations(), "before a match")
}

func TestSubstituteNamesEveryTeamThatIsNotListed(t *testing.T) {
	arena := setupTestArena(t)
	addTeams(t, arena, 254)
	err := arena.SubstituteTeams(254, 1, 2, 1, 0, 0)
	var notListed *TeamsNotListedError
	require.ErrorAs(t, err, &notListed)
	assert.Equal(t, []int{1, 2}, notListed.Teams)
	assert.Equal(t, "Teams 1, 2 are not in the team list.", err.Error())
}

func TestLoadSameTeams(t *testing.T) {
	arena := setupTestArena(t)
	addTeams(t, arena, 254, 1114)
	assert.Empty(t, arena.SameTeams())
	assert.ErrorContains(t, arena.LoadSameTeams(), "no test or practice match")

	// A test match: the same teams, with only the empty stations bypassed, also when the robot was bypassed before.
	require.Nil(t, arena.SubstituteTeams(254, 0, 0, 1114, 0, 0))
	for _, id := range arena.activeStationIds() {
		arena.AllianceStations[id].Bypass = true
	}
	arena.rememberPlayedMatch()
	arena.MatchState = PostMatch
	assert.ErrorContains(t, arena.LoadSameTeams(), "results pending")
	require.Nil(t, arena.ResetMatch())
	require.Nil(t, arena.LoadTestMatch())
	assert.Nil(t, arena.AllianceStations["R1"].Team)
	require.Nil(t, arena.LoadSameTeams())
	assert.Equal(t, model.Test, arena.CurrentMatch.Type)
	assert.Equal(t, 254, arena.AllianceStations["R1"].Team.Id)
	assert.Equal(t, 1114, arena.AllianceStations["B1"].Team.Id)
	assert.Equal(t, []string{"R2", "R3", "B2", "B3"}, bypassed(arena))
	assert.Equal(t, PreMatch, arena.MatchState)

	// A practice match is repeated as a new one, so that the first result stays.
	played := &model.Match{Type: model.Practice, TypeOrder: 3, ShortName: "P3", LongName: "Practice 3", Red2: 254}
	require.Nil(t, arena.Database.CreateMatch(played))
	require.Nil(t, arena.LoadMatch(played))
	arena.rememberPlayedMatch()
	require.Nil(t, arena.ResetMatch())
	require.Nil(t, arena.LoadSameTeams())
	assert.Equal(t, "P4", arena.CurrentMatch.ShortName)
	assert.NotEqual(t, played.Id, arena.CurrentMatch.Id)
	assert.Equal(t, 254, arena.CurrentMatch.Red2)

	// A qualification match belongs to its schedule.
	arena.CurrentMatch = &model.Match{Type: model.Qualification, Red1: 254}
	arena.rememberPlayedMatch()
	assert.Empty(t, arena.SameTeams())
}

func TestQueueLoadsMatchesByItself(t *testing.T) {
	arena := setupTestArena(t)
	join := func(teams ...int) {
		for _, team := range teams {
			_, err := arena.JoinQueue(team, "")
			require.Nil(t, err)
		}
	}
	// Off, as it is until somebody turns it on.
	join(1, 2)
	require.Nil(t, arena.LoadNextMatch(false))
	assert.Equal(t, model.Test, arena.CurrentMatch.Type)

	// Turned on with two teams waiting for matches of two: they come on the field, and nothing starts.
	require.Nil(t, arena.SetQueueOptions(true, 2, true))
	assert.Equal(t, "P1", arena.CurrentMatch.ShortName)
	assert.Equal(t, [6]int{1, 0, 0, 2, 0, 0}, matchTeams(arena.CurrentMatch))
	assert.Equal(t, PreMatch, arena.MatchState)
	assert.Empty(t, bypassed(arena))
	assert.NotNil(t, arena.StartMatch())
	settings, err := arena.Database.GetEventSettings()
	require.Nil(t, err)
	assert.True(t, settings.QueueAutoLoad && settings.QueueRejoin && settings.QueueAutoTeams == 2)

	// While a practice match is to be played, that is the next one.
	join(3)
	assert.Equal(t, []int{1, 2, 3}, queueTeams(t, arena))
	require.Nil(t, arena.LoadNextMatch(false))
	assert.Equal(t, "P1", arena.CurrentMatch.ShortName)

	// Once it is played the front of the line follows, and lines up again.
	arena.CurrentMatch.Status = model.RedWonMatch
	require.Nil(t, arena.Database.UpdateMatch(arena.CurrentMatch))
	require.Nil(t, arena.LeaveQueue(1))
	require.Nil(t, arena.LoadNextMatch(true))
	assert.Equal(t, "P2", arena.CurrentMatch.ShortName)
	assert.Equal(t, [6]int{2, 0, 0, 3, 0, 0}, matchTeams(arena.CurrentMatch))
	assert.Equal(t, []int{2, 3}, queueTeams(t, arena))
}

func TestQueueLoadsOnEmptyFieldWhenEnoughTeamsCame(t *testing.T) {
	arena := setupTestArena(t)
	addTeams(t, arena, 254)
	require.Nil(t, arena.SetQueueOptions(true, 2, false))
	_, err := arena.JoinQueue(1, "")
	require.Nil(t, err)
	assert.Equal(t, model.Test, arena.CurrentMatch.Type)

	// Somebody is using the field with a test match: it is not taken from them.
	require.Nil(t, arena.SubstituteTeams(254, 0, 0, 0, 0, 0))
	_, err = arena.JoinQueue(2, "")
	require.Nil(t, err)
	assert.Equal(t, 254, arena.CurrentMatch.Red1)

	// The operator goes back to an empty test match with enough teams waiting: one more team does not end that.
	require.Nil(t, arena.LoadTestMatch())
	_, err = arena.JoinQueue(3, "")
	require.Nil(t, err)
	assert.Equal(t, model.Test, arena.CurrentMatch.Type)

	require.Nil(t, arena.Database.TruncateQueueEntries())
	for _, team := range []int{4, 5} {
		_, err = arena.JoinQueue(team, "")
		require.Nil(t, err)
	}
	assert.Equal(t, [6]int{4, 0, 0, 5, 0, 0}, matchTeams(arena.CurrentMatch))
}
