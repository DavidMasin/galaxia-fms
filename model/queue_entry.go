// Model and datastore CRUD methods for the self-serve practice queue: teams waiting for a practice match on the field.

package model

import (
	"sort"
	"time"
)

type QueueEntry struct {
	Id       int `db:"id"`
	TeamId   int
	Note     string // Who is driving or what they want to practise, as the team typed it.
	JoinedAt time.Time
	// Position in the queue: entries are played lowest first. Moving an entry swaps positions; joining takes one
	// past the last.
	Position int
}

func (database *Database) CreateQueueEntry(entry *QueueEntry) error {
	return database.queueEntryTable.create(entry)
}

func (database *Database) GetQueueEntryById(id int) (*QueueEntry, error) {
	return database.queueEntryTable.getById(id)
}

func (database *Database) UpdateQueueEntry(entry *QueueEntry) error {
	return database.queueEntryTable.update(entry)
}

func (database *Database) DeleteQueueEntry(id int) error {
	return database.queueEntryTable.delete(id)
}

func (database *Database) TruncateQueueEntries() error {
	return database.queueEntryTable.truncate()
}

// GetQueueEntries returns the queue in the order it will be played.
func (database *Database) GetQueueEntries() ([]QueueEntry, error) {
	entries, err := database.queueEntryTable.getAll()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Position != entries[j].Position {
			return entries[i].Position < entries[j].Position
		}
		return entries[i].Id < entries[j].Id
	})
	return entries, nil
}
