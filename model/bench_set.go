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
	// Trying is what the programmers say they are trying now. Results are put together by it.
	Trying string
}

// What a measurement gives.
const (
	BenchTime  = ""      // The time from Start to Stop: a stopwatch.
	BenchCount = "count" // How often Stop happens within WindowSec after Start.
	BenchSpeed = "speed" // How fast something goes from Start to Stop, which are DistanceM apart.
	BenchTest  = "test"  // The time from when Lamp goes on to Stop, Times times.
)

// BenchStopwatch is a measurement. At first there were only stopwatches.
type BenchStopwatch struct {
	Id        string       `json:"id"`
	Name      string       `json:"name"`
	Kind      string       `json:"kind,omitempty"`
	Start     BenchTrigger `json:"start"` // Not used by a test.
	Stop      BenchTrigger `json:"stop"`
	WindowSec float64      `json:"windowSec,omitempty"`
	DistanceM float64      `json:"distanceM,omitempty"`
	// Of a test: the output ("device/channel"), what it shows (as robot code says it), how often, and the pause before
	// each time, which is a third longer or shorter by chance.
	Lamp     string  `json:"lamp,omitempty"`
	Show     string  `json:"show,omitempty"`
	Times    int     `json:"times,omitempty"`
	PauseSec float64 `json:"pauseSec,omitempty"`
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
