// The arena's side of the Programming page: what the field's devices do for the people who write robot code.

package field

import (
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/model"
)

// newBench builds the bench. LoadSettings gives it the database, and Run starts it.
func (arena *Arena) newBench() {
	arena.Bench = bench.New(bench.Options{
		Devices: arena.Devices, Database: arena.Database, Bus: arena.Bus,
		// Replace with arena.Robot when both are in.
		Robot: &bench.OnlyTeam{Teams: arena.teamNumbers},
	})
}

// updateBench tells the bench about the field. It runs on every pass of the arena loop.
func (arena *Arena) updateBench() {
	official := arena.CurrentMatch != nil &&
		(arena.CurrentMatch.Type == model.Qualification || arena.CurrentMatch.Type == model.Playoff)
	arena.Bench.SetField(arena.motionStopReason(), official)
}

// teamNumbers are the teams on the team list. It is called without the arena's lock.
func (arena *Arena) teamNumbers() []int {
	database := arena.sharedDatabase.Load()
	if database == nil {
		return nil
	}
	teams, err := database.GetAllTeams()
	if err != nil {
		return nil
	}
	numbers := make([]int, len(teams))
	for i, team := range teams {
		numbers[i] = team.Id
	}
	return numbers
}
