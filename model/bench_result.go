// Model and datastore methods for the results of the Programming page's measurements, which are kept so that a change of
// the robot's code can be compared with how it was before.

package model

import (
	"sort"
	"time"
)

// BenchResult is one time that a measurement gave something.
type BenchResult struct {
	Id          int       `db:"id" json:"id"`
	Profile     string    `json:"profile"`     // By name, so that it outlives a restored backup.
	Measurement string    `json:"measurement"` // The id of the BenchStopwatch.
	At          time.Time `json:"at"`
	Value       float64   `json:"value"` // Seconds, times or metres a second.
	Exact       float64   `json:"exact"` // How far off the value may be, in the same unit.
	Missed      bool      `json:"missed"`
	LeftOut     bool      `json:"leftOut"` // A person says that it does not count.
	// What was on the robot, as its program says, and what the programmers said they were trying.
	Code      BenchCode `json:"code"`
	Trying    string    `json:"trying"`
	Recording string    `json:"recording"` // The id of the robot's recording it is in, or "".
}

// BenchCode is which program the robot ran.
type BenchCode struct {
	Version string `json:"version"` // Empty when the program does not say.
	Branch  string `json:"branch"`
	Changed bool   `json:"changed"` // With changes that were not committed.
	Built   string `json:"built"`
	// Started is when the program was first seen, for one that says no version; null without a robot.
	Started *time.Time `json:"started"`
}

// GetBenchResults returns the results of a field profile, oldest first.
func (database *Database) GetBenchResults(profile string) ([]BenchResult, error) {
	all, err := database.benchResultTable.getAll()
	if err != nil {
		return nil, err
	}
	results := []BenchResult{}
	for _, result := range all {
		if result.Profile == profile {
			results = append(results, result)
		}
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].At.Before(results[j].At) })
	return results, nil
}

func (database *Database) CreateBenchResult(result *BenchResult) error {
	return database.benchResultTable.create(result)
}

func (database *Database) UpdateBenchResult(result *BenchResult) error {
	return database.benchResultTable.update(result)
}

func (database *Database) DeleteBenchResult(id int) error {
	return database.benchResultTable.delete(id)
}

// DeleteBenchResults deletes the results of a measurement of a field profile, or with "" of all of them.
func (database *Database) DeleteBenchResults(profile string, measurement string) error {
	results, err := database.GetBenchResults(profile)
	if err != nil {
		return err
	}
	for _, result := range results {
		if measurement == "" || result.Measurement == measurement {
			if err = database.benchResultTable.delete(result.Id); err != nil {
				return err
			}
		}
	}
	return nil
}

// renameBenchResults follows a field profile to its new name.
func (database *Database) renameBenchResults(from, to string) error {
	results, err := database.GetBenchResults(from)
	if err != nil {
		return err
	}
	for i := range results {
		results[i].Profile = to
		if err = database.benchResultTable.update(&results[i]); err != nil {
			return err
		}
	}
	return nil
}
