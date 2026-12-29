// Taking the batteries to another computer, in the field's backup file.

package battery

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

var errDamaged = errors.New("the batteries in the backup are damaged")

// Export gives all that is kept, for a backup, and how many batteries that is.
func (keeper *Keeper) Export() (data string, batteries int, err error) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	encoded, err := json.Marshal(keeper.kept)
	return string(encoded), len(keeper.kept.Batteries), err
}

// Exported gives the names of the batteries in what Export gave, or says why it cannot be used. A file may have been
// changed by anybody, so all that the rest of the package takes for granted is looked at.
func Exported(data string) ([]string, error) {
	kept, err := readExport(data)
	names := []string{}
	for _, battery := range kept.Batteries {
		names = append(names, battery.Name)
	}
	return names, err
}

func readExport(data string) (kept, error) {
	read := kept{}
	if err := json.Unmarshal([]byte(data), &read); err != nil {
		return kept{}, fmt.Errorf("%w: %v", errDamaged, err)
	}
	if len(read.Batteries) > mostBatteries || len(read.Uses) > mostUses || len(read.Stints) > mostStints ||
		slices.Contains(read.Batteries, nil) || slices.Contains(read.Uses, nil) || slices.Contains(read.Stints, nil) {
		return kept{}, errDamaged
	}
	read.Next = max(read.Next, 1)
	known := map[string]bool{}
	for _, battery := range read.Batteries {
		number, err := strconv.Atoi(battery.Id)
		if err != nil || number < 1 || strconv.Itoa(number) != battery.Id || known[battery.Id] || battery.Name == "" ||
			len([]rune(battery.Name)) > 30 || len([]rune(battery.Note)) > 500 {
			return kept{}, errDamaged
		}
		known[battery.Id] = true
		read.Next = max(read.Next, number+1)
	}
	for _, use := range read.Uses {
		if use.Battery != "" && !known[use.Battery] {
			return kept{}, errDamaged
		}
	}
	for _, stint := range read.Stints {
		if !known[stint.Battery] {
			return kept{}, errDamaged
		}
	}
	slices.SortStableFunc(read.Uses, func(a, b *Use) int { return a.Started.Compare(b.Started) })
	slices.SortStableFunc(read.Stints, func(a, b *stint) int {
		return cmp.Or(a.From.Compare(b.From), cmp.Compare(a.Team, b.Team))
	})
	if read.Rest == nil {
		read.Rest = map[int]rest{}
	}
	return read, nil
}

// Import puts what Export gave in place of all that is kept here.
func (keeper *Keeper) Import(data string) error {
	read, err := readExport(data)
	if err != nil {
		return err
	}
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	before := keeper.kept
	keeper.kept = read
	if err = keeper.save(); err != nil {
		keeper.kept = before
		return err
	}
	keeper.newest = "" // Recordings of this computer that were not in the backup are looked at again.
	keeper.settle()
	return nil
}
