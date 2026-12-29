// Model and datastore CRUD methods for driver practice: a record of every run, so that a driver can see how it goes.

package model

import (
	"sort"
	"time"
)

// maxPracticeRuns is how many runs are kept; the oldest go first. Years of practice, and still a quick read.
const maxPracticeRuns = 5000

// PracticeRun is one run of driver practice: a whole match, a part of one, or a stretch of free driving.
type PracticeRun struct {
	Id             int                `db:"id" json:"id"`
	StartedAt      time.Time          `json:"startedAt"`
	Driver         string             `json:"driver"`
	Note           string             `json:"note"`
	Teams          map[string]int     `json:"teams"` // Team number by station, of the robots that took part.
	GameId         string             `json:"game"`
	Part           string             `json:"part"`
	PartName       string             `json:"partName"`
	Seconds        float64            `json:"seconds"`        // How long it ran.
	Running        bool               `json:"running"`        // It is going on; its figures are not final.
	RobotsHeld     bool               `json:"robotsHeld"`     // False when the driver stations enabled the robots.
	PlannedSeconds float64            `json:"plannedSeconds"` // How long it would have run.
	Stopped        bool               `json:"stopped"`        // It was ended before its time.
	Score          map[string]float64 `json:"score"`          // By alliance id.
	MinBattery     float64            `json:"minBattery"`     // Lowest voltage seen; 0 without a reading.
	LinkLostSec    float64            `json:"linkLostSec"`    // How long a robot was not connected.
	Marks          []float64          `json:"marks"`          // Seconds since the start, one for each press.
	// Of a drill only. The last three are worked out from all runs when they are read (drills.Compare), and never stored.
	Drill    *PracticeDrill    `json:"drill,omitempty"`
	Result   *PracticeResult   `json:"result,omitempty"`
	Best     *PracticeResult   `json:"best,omitempty"` // The driver's best before this run.
	Standing *PracticeStanding `json:"standing,omitempty"`
}

// PracticeDrill is the drill a run was, as it stood then.
type PracticeDrill struct {
	Id       string           `json:"id"`
	Version  int              `json:"version"`
	Kind     string           `json:"kind"`
	Name     string           `json:"name"`
	Goal     int              `json:"goal"`
	Finished bool             `json:"finished"` // Played to its end, so that it has a result.
	Targets  []PracticeTarget `json:"targets"`  // The ones that were reached, in order.
}

// PracticeTarget is a target that was lit and reached.
type PracticeTarget struct {
	Name    string  `json:"name"`
	Lit     float64 `json:"lit"`     // Seconds since the start.
	Seconds float64 `json:"seconds"` // From then until the robot was there.
}

// PracticeResult is what a drill came to.
type PracticeResult struct {
	Value  float64 `json:"value"`
	Unit   string  `json:"unit,omitempty"`   // cycles or seconds.
	Better string  `json:"better,omitempty"` // more or less.
	Text   string  `json:"text"`
	RunId  int     `json:"runId,omitempty"` // The run it is from, where that is another one.
}

// PracticeStanding is how a result compares with the driver's own before it, in words.
type PracticeStanding struct {
	Best  bool   `json:"best"`
	Words string `json:"words"`
}

// Nameless returns the run without the driver's name and the note, in which people write names too.
func (run PracticeRun) Nameless() PracticeRun {
	run.Driver, run.Note = "", ""
	return run
}

// CreatePracticeRun stores a run, and drops the oldest ones once there are too many.
func (database *Database) CreatePracticeRun(run *PracticeRun) error {
	if err := database.practiceRunTable.create(run); err != nil {
		return err
	}
	if run.Id%50 != 0 {
		return nil
	}
	runs, err := database.GetPracticeRuns(0, 0)
	if err != nil {
		return err
	}
	for _, old := range runs[min(len(runs), maxPracticeRuns):] {
		if err = database.practiceRunTable.delete(old.Id); err != nil {
			return err
		}
	}
	return nil
}

func (database *Database) GetPracticeRunById(id int) (*PracticeRun, error) {
	return database.practiceRunTable.getById(id)
}

func (database *Database) UpdatePracticeRun(run *PracticeRun) error {
	stored := *run
	stored.Result, stored.Best, stored.Standing = nil, nil, nil
	return database.practiceRunTable.update(&stored)
}

func (database *Database) DeletePracticeRun(id int) error {
	return database.practiceRunTable.delete(id)
}

// TruncatePracticeRuns deletes every run.
func (database *Database) TruncatePracticeRuns() error {
	return database.practiceRunTable.truncate()
}

// GetPracticeRuns returns the runs, newest first: those of one team unless it is zero, and at most limit unless that is
// zero.
func (database *Database) GetPracticeRuns(team, limit int) ([]PracticeRun, error) {
	all, err := database.practiceRunTable.getAll()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Id > all[j].Id })
	runs := []PracticeRun{}
	for _, run := range all {
		if limit > 0 && len(runs) == limit {
			break
		}
		if team == 0 || run.HasTeam(team) {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// HasTeam reports whether the team's robot took part.
func (run *PracticeRun) HasTeam(team int) bool {
	for _, other := range run.Teams {
		if other == team {
			return true
		}
	}
	return false
}
