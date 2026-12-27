// Model and datastore methods for automation sets: what the field does by itself, for one game and one field profile.
// Like a binding set, it is stored as the YAML the Automation page exports; the automation package reads and checks it.
// It is kept by the id of its field profile, so that renaming a profile carries it along.

package model

import (
	"time"
)

type AutomationSet struct {
	Id        int `db:"id"`
	GameId    string
	ProfileId int
	Yaml      string
	UpdatedAt time.Time
}

// GetAutomationSet returns the automation set of a game in a field profile, or nil if none has been saved.
func (database *Database) GetAutomationSet(gameId string, profileId int) (*AutomationSet, error) {
	sets, err := database.automationSetTable.getAll()
	if err != nil {
		return nil, err
	}
	for i := range sets {
		if sets[i].GameId == gameId && sets[i].ProfileId == profileId {
			return &sets[i], nil
		}
	}
	return nil, nil
}

// GetAllAutomationSets returns the automation sets of every game and field profile.
func (database *Database) GetAllAutomationSets() ([]AutomationSet, error) {
	return database.automationSetTable.getAll()
}

// SaveAutomationSet stores the automation set of a game in a field profile, replacing the one there was.
func (database *Database) SaveAutomationSet(gameId string, profileId int, yaml string) error {
	existing, err := database.GetAutomationSet(gameId, profileId)
	if err != nil {
		return err
	}
	if existing != nil {
		existing.Yaml, existing.UpdatedAt = yaml, time.Now().UTC()
		return database.automationSetTable.update(existing)
	}
	return database.automationSetTable.create(
		&AutomationSet{GameId: gameId, ProfileId: profileId, Yaml: yaml, UpdatedAt: time.Now().UTC()},
	)
}

// DeleteAutomationsOfProfile removes the automation sets of a field profile, in every game.
func (database *Database) DeleteAutomationsOfProfile(profileId int) error {
	sets, err := database.automationSetTable.getAll()
	if err != nil {
		return err
	}
	for _, set := range sets {
		if set.ProfileId == profileId {
			if err = database.automationSetTable.delete(set.Id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (database *Database) TruncateAutomationSets() error {
	return database.automationSetTable.truncate()
}
