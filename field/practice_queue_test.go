package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func queueTeams(t *testing.T, arena *Arena) []int {
	entries, err := arena.QueueEntries()
	require.Nil(t, err)
	teams := []int{}
	for _, entry := range entries {
		teams = append(teams, entry.TeamId)
	}
	return teams
}

func TestJoinQueue(t *testing.T) {
	arena := setupTestArena(t)

	entry, err := arena.JoinQueue(254, "  Alice   on  sticks ")
	require.Nil(t, err)
	assert.Equal(t, "Alice on sticks", entry.Note)
	_, err = arena.JoinQueue(1114, strings.Repeat("x", 100))
	require.Nil(t, err)
	assert.Equal(t, []int{254, 1114}, queueTeams(t, arena))
	entries, _ := arena.QueueEntries()
	assert.Equal(t, MaxQueueNoteLength, len(entries[1].Note))

	_, err = arena.JoinQueue(254, "")
	assert.ErrorContains(t, err, "already in the queue, number 1 in line")
	for _, team := range []int{0, -3, 100000} {
		_, err = arena.JoinQueue(team, "")
		assert.ErrorContains(t, err, "is not a team number")
	}

	for team := 1; len(queueTeams(t, arena)) < MaxQueueEntries; team++ {
		_, err = arena.JoinQueue(team, "")
		require.Nil(t, err)
	}
	_, err = arena.JoinQueue(5987, "")
	assert.ErrorContains(t, err, "the queue is full")
}

func TestMoveAndLeaveQueue(t *testing.T) {
	arena := setupTestArena(t)
	var ids []int
	for _, team := range []int{1, 2, 3} {
		entry, err := arena.JoinQueue(team, "")
		require.Nil(t, err)
		ids = append(ids, entry.Id)
	}

	require.Nil(t, arena.MoveQueueEntry(ids[2], true))
	assert.Equal(t, []int{1, 3, 2}, queueTeams(t, arena))
	require.Nil(t, arena.MoveQueueEntry(ids[0], false))
	assert.Equal(t, []int{3, 1, 2}, queueTeams(t, arena))
	// Moving past either end changes nothing.
	require.Nil(t, arena.MoveQueueEntry(ids[2], true))
	require.Nil(t, arena.MoveQueueEntry(ids[1], false))
	assert.Equal(t, []int{3, 1, 2}, queueTeams(t, arena))

	require.Nil(t, arena.LeaveQueue(ids[0]))
	assert.Equal(t, []int{3, 2}, queueTeams(t, arena))
	assert.NotNil(t, arena.LeaveQueue(ids[0]))
	assert.NotNil(t, arena.MoveQueueEntry(ids[0], true))

	// A team that joins after a move goes to the back.
	_, err := arena.JoinQueue(4, "")
	require.Nil(t, err)
	assert.Equal(t, []int{3, 2, 4}, queueTeams(t, arena))
}

func TestMakeQueueMatch(t *testing.T) {
	arena := setupTestArena(t)
	require.Equal(t, 6, arena.QueueMatchSize())

	_, err := arena.MakeQueueMatch(0, false)
	assert.ErrorContains(t, err, "no teams are waiting")

	for _, team := range []int{11, 12, 13, 14, 15, 16, 17, 18} {
		_, err = arena.JoinQueue(team, "")
		require.Nil(t, err)
	}

	// A full match: teams alternate between the alliances, and the match is loaded since only the test match was on.
	match, err := arena.MakeQueueMatch(0, false)
	require.Nil(t, err)
	assert.Equal(t, model.Practice, match.Type)
	assert.Equal(t, "P1", match.ShortName)
	assert.Equal(t, [6]int{11, 13, 15, 12, 14, 16}, [6]int{match.Red1, match.Red2, match.Red3, match.Blue1,
		match.Blue2, match.Blue3})
	assert.Equal(t, []int{17, 18}, queueTeams(t, arena))
	assert.Equal(t, match.Id, arena.CurrentMatch.Id)
	assert.Equal(t, 11, arena.AllianceStations["R1"].Team.Id)
	assert.Equal(t, 12, arena.AllianceStations["B1"].Team.Id)

	// A smaller match, with the teams sent to the back of the line. P1 is still on the field, so P2 waits behind it.
	_, err = arena.JoinQueue(19, "")
	require.Nil(t, err)
	match, err = arena.MakeQueueMatch(2, true)
	require.Nil(t, err)
	assert.Equal(t, "P2", match.ShortName)
	assert.Equal(t, [6]int{17, 0, 0, 18, 0, 0}, [6]int{match.Red1, match.Red2, match.Red3, match.Blue1,
		match.Blue2, match.Blue3})
	assert.Equal(t, []int{19, 17, 18}, queueTeams(t, arena))
	assert.Equal(t, "P1", arena.CurrentMatch.ShortName)

	// Asking for more teams than are waiting makes a match of those there are.
	require.Nil(t, arena.Database.TruncateQueueEntries())
	_, err = arena.JoinQueue(20, "")
	require.Nil(t, err)
	match, err = arena.MakeQueueMatch(6, false)
	require.Nil(t, err)
	assert.Equal(t, "P3", match.ShortName)
	assert.Equal(t, 20, match.Red1)
	assert.Equal(t, 0, match.Blue1)
	assert.Empty(t, queueTeams(t, arena))
}

func TestMakeQueueMatchAfterSchedule(t *testing.T) {
	arena := setupTestArena(t)
	require.Nil(t, arena.Database.CreateMatch(&model.Match{Type: model.Practice, TypeOrder: 1, ShortName: "P1"}))
	require.Nil(t, arena.Database.CreateMatch(&model.Match{Type: model.Practice, TypeOrder: 2, ShortName: "P2"}))
	_, err := arena.JoinQueue(254, "")
	require.Nil(t, err)

	match, err := arena.MakeQueueMatch(0, false)
	require.Nil(t, err)
	assert.Equal(t, 3, match.TypeOrder)
	assert.Equal(t, "P3", match.ShortName)
	assert.Equal(t, 3, match.TbaMatchKey.MatchNumber)
}
