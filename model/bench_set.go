// Model and datastore methods for the Programming page: what a field profile's electronics do for the people who write
// robot code. The bench package reads and checks it.

package model

// BenchSet is the setup of one field profile.
type BenchSet struct {
	Id        int `db:"id"`
	ProfileId int
	// RobotLink connects the FMS to the robot's NetworkTables, to share the field's sensors with its program.
	RobotLink bool
	// RobotOutputs are the outputs ("device/channel") that the robot's program may switch.
	RobotOutputs []string
	Stopwatches  []BenchStopwatch
}

// BenchStopwatch measures the time from one thing to another.
type BenchStopwatch struct {
	Id    string       `json:"id"`
	Name  string       `json:"name"`
	Start BenchTrigger `json:"start"`
	Stop  BenchTrigger `json:"stop"`
	// LongestSec ends a run that nothing stopped, without counting it.
	LongestSec float64 `json:"longestSec"`
}

// BenchTrigger is one moment: an input of a device that turns on or off or counts, something the robot does
// ("robot" and "enabled", "auto", "teleop" or "disabled"), or a mark the robot's program sets ("mark" and its name).
type BenchTrigger struct {
	Device  string `json:"device"`
	Channel string `json:"channel"`
	Off     bool   `json:"off"` // When it turns off, instead of on. A counter only counts.
}

// GetBenchSet returns the setup of a field profile, or an empty one if none has been saved.
func (database *Database) GetBenchSet(profileId int) (*BenchSet, error) {
	sets, err := database.benchSetTable.getAll()
	if err != nil {
		return nil, err
	}
	for i := range sets {
		if sets[i].ProfileId == profileId {
			return &sets[i], nil
		}
	}
	return &BenchSet{ProfileId: profileId}, nil
}

// GetAllBenchSets returns the setup of every field profile that has one.
func (database *Database) GetAllBenchSets() ([]BenchSet, error) {
	return database.benchSetTable.getAll()
}

// SaveBenchSet stores the setup of a field profile, replacing the one there was.
func (database *Database) SaveBenchSet(set *BenchSet) error {
	existing, err := database.GetBenchSet(set.ProfileId)
	if err != nil {
		return err
	}
	set.Id = existing.Id
	if set.Id == 0 {
		return database.benchSetTable.create(set)
	}
	return database.benchSetTable.update(set)
}

// DeleteBenchSet removes the setup of a field profile.
func (database *Database) DeleteBenchSet(profileId int) error {
	set, err := database.GetBenchSet(profileId)
	if err != nil || set.Id == 0 {
		return err
	}
	return database.benchSetTable.delete(set.Id)
}

// TruncateBenchSets removes the setup of every field profile.
func (database *Database) TruncateBenchSets() error {
	return database.benchSetTable.truncate()
}
