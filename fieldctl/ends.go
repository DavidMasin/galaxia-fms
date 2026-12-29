// Access for a time: what somebody or something is given that ends by itself. The FMS and the field app read the same
// words.

package fieldctl

import (
	"fmt"
	"strings"
	"time"
)

const (
	// EveningEnds is the hour at which an evening is over: late enough that no match is still being played.
	EveningEnds = 5
	// The longest time something may be given for; for longer, it is simply given.
	maxEndAhead = 366 * 24 * time.Hour
)

// EndTime reads when something ends: "" for never, "tonight" for the end of this evening, "week" for that a week
// later, or a time such as 2027-01-31T18:00:00Z. The words go by this computer's clock, as the end itself does, and not
// by that of the phone that asks.
func EndTime(words string, now time.Time) (time.Time, error) {
	evening := time.Date(now.Year(), now.Month(), now.Day(), EveningEnds, 0, 0, 0, now.Location())
	if !evening.After(now) {
		evening = evening.AddDate(0, 0, 1)
	}
	switch words = strings.TrimSpace(words); words {
	case "":
		return time.Time{}, nil
	case "tonight":
		return evening, nil
	case "week":
		return evening.AddDate(0, 0, 7), nil
	}
	at, err := time.Parse(time.RFC3339, words)
	switch {
	case err != nil:
		return time.Time{}, fmt.Errorf(`%q is no end: use "tonight", "week" or a time such as 2027-01-31T18:00:00Z`, words)
	case !at.After(now):
		return time.Time{}, fmt.Errorf("that time is over already")
	case at.Sub(now) > maxEndAhead:
		return time.Time{}, fmt.Errorf("that is more than a year from now")
	}
	return at, nil
}
