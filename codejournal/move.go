// The journal in a field's backup, which people take to another computer. It goes there whole: the notes are people's work.

package codejournal

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"
)

var validId = regexp.MustCompile(`^\d{8}-\d{6}(-\d+)?$`)

// ErrDamaged refuses a journal that was not written by Export.
var ErrDamaged = errors.New("the journal of the robot's code in the backup is damaged: leave that part out")

// Export gives the journal as text, and how many starts are in it.
func (journal *Journal) Export() (data string, starts int, err error) {
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	text, err := json.Marshal(journal.kept)
	return string(text), len(journal.kept.Starts), err
}

// Exported reads what Export gave, and refuses what it cannot have given.
func Exported(data string) ([]Start, error) {
	read, err := readExported(data)
	if err != nil {
		return nil, err
	}
	starts := make([]Start, len(read.Starts))
	for i, start := range read.Starts {
		starts[i] = *start
	}
	return starts, nil
}

func readExported(data string) (kept, error) {
	read := kept{}
	if json.Unmarshal([]byte(data), &read) != nil || len(read.Starts) > mostStarts {
		return kept{}, ErrDamaged
	}
	seen := map[string]bool{}
	for _, start := range read.Starts {
		if start == nil || !validId.MatchString(start.Id) || seen[start.Id] || start.Team < 0 || start.At.IsZero() ||
			start.Connected.IsZero() || len([]rune(start.Note)) > longestNote {
			return kept{}, ErrDamaged
		}
		seen[start.Id] = true
	}
	slices.SortStableFunc(read.Starts, func(a, b *Start) int { return a.Connected.Compare(b.Connected) })
	if read.Heard == nil {
		read.Heard = map[int]time.Time{}
	}
	return read, nil
}

// Import puts a journal in place of the one that is here. If it cannot be written, the one that is here stays.
func (journal *Journal) Import(data string) error {
	read, err := readExported(data)
	if err != nil {
		return err
	}
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	before := journal.kept
	journal.kept = read
	if err = journal.write(); err != nil {
		journal.kept = before
		return errors.New("it could not be written to the disk of this computer")
	}
	// Whatever runs on the robot now is looked at anew.
	journal.connected, journal.running, journal.settled, journal.jumped = time.Time{}, nil, false, false
	return nil
}
