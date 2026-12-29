// Model and datastore methods for the drills of driver practice. The drills package reads, checks and plays them.

package model

// What a drill asks of the driver.
const (
	DrillCycles    = "cycles"    // As many cycles as fit in the time.
	DrillFastest   = "fastest"   // A number of cycles, as fast as possible.
	DrillTargets   = "targets"   // To each target as it is lit, as fast as possible.
	DrillEndurance = "endurance" // Cycles for a long time without a break: does the pace hold?
)

// Drill is a named exercise for a driver.
type Drill struct {
	Id      int    `db:"id" json:"record"`
	DrillId string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	// Seconds is how long it lasts, or for one that ends by itself, after how long it is given up.
	Seconds int `json:"seconds"`
	// Goal is how many cycles or targets end it; 0 for the kinds that end by the clock.
	Goal int `json:"goal"`
	// Counter is the sensor that counts a cycle; without a device a person counts with a press.
	Counter DrillInput `json:"counter"`
	// QuietSec is how long after a cycle the sensor counts nothing, so that several balls are one cycle.
	QuietSec float64       `json:"quietSec"`
	Targets  []DrillTarget `json:"targets"`
	// Version goes up when what the drill asks changes. Results are compared only within one version.
	Version int `json:"version"`
	// Removed keeps one that was taken off the list, so that it can be brought back and no other gets its id.
	Removed bool `json:"removed,omitempty"`
}

// DrillInput is an input of a field device that turns on, or off, or counts. An empty Device is none.
type DrillInput struct {
	Device  string `json:"device"`
	Channel string `json:"channel"`
	Off     bool   `json:"off"` // When it turns off, instead of on.
}

// DrillTarget is a place the driver is sent to.
type DrillTarget struct {
	Name   string     `json:"name"`
	Sensor DrillInput `json:"sensor"` // Tells that the robot is there; without a device a person presses.
	Lamp   DrillLamp  `json:"lamp"`
}

// DrillLamp is an output that shows that a target is lit. An empty Device is none.
type DrillLamp struct {
	Device  string `json:"device"`
	Channel string `json:"channel"`
}

// GetDrills returns what is stored: the drills that people made, changed or removed.
func (database *Database) GetDrills() ([]Drill, error) {
	return database.drillTable.getAll()
}

// SaveDrill stores a drill in place of the one with its DrillId, if there is one.
func (database *Database) SaveDrill(drill *Drill) error {
	stored, err := database.GetDrills()
	if err != nil {
		return err
	}
	drill.Id = 0
	for i := range stored {
		if stored[i].DrillId == drill.DrillId {
			drill.Id = stored[i].Id
		}
	}
	if drill.Id == 0 {
		return database.drillTable.create(drill)
	}
	return database.drillTable.update(drill)
}

// TruncateDrills forgets every stored drill.
func (database *Database) TruncateDrills() error {
	return database.drillTable.truncate()
}
