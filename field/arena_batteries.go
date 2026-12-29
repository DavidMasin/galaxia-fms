// The arena's side of the batteries page. Package battery does the rest, from what package robotdata reads of the robot.
// Nothing of the arena goes by it.

package field

import (
	"github.com/DavidMasin/galaxia-fms/battery"
	"path/filepath"
)

// batteriesFile is where the batteries are kept, beside the database file.
const batteriesFile = "batteries.json"

func (arena *Arena) newBatteries() {
	arena.Batteries = battery.New(
		filepath.Join(filepath.Dir(arena.Database.Path), batteriesFile), arena.Robot, arena.Bus,
	)
}
