// Access for a time: accounts, invites and device rules that end by themselves, so that nobody has to remember to take
// back what was given for one evening.

package web

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"strings"
	"time"
)

const (
	// The hour at which an evening is over: late enough that no match is still being played.
	eveningEnds = 5
	// How soon after its end an account loses what it has open. What it asks for anew is refused at once.
	endsCheckPeriod = 10 * time.Second
	// The longest time something may be given for; for longer, it is simply given.
	maxEndAhead = 366 * 24 * time.Hour
)

// endTime reads when something ends: "" for never, "tonight" for the end of this evening, "week" for that a week
// later, or a time such as 2027-01-31T18:00:00Z. The words go by this computer's clock, as the end itself does, and not
// by that of the phone that asks.
func endTime(words string, now time.Time) (time.Time, error) {
	evening := time.Date(now.Year(), now.Month(), now.Day(), eveningEnds, 0, 0, 0, now.Location())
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

// describeEnd says for the activity log when something ends.
func describeEnd(at time.Time) string {
	if at.IsZero() {
		return "without an end"
	}
	return "until " + at.Local().Format("January 2, 15:04")
}

// watchEnds closes what somebody still has open when their account ends.
func (web *Web) watchEnds(ctx context.Context) {
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(endsCheckPeriod):
		}
		web.arena.Do(func() { last = web.endAccounts(last, time.Now()) })
	}
}

// endAccounts writes down which accounts ended since the last look, and closes what they have open. The arena's lock is
// held.
func (web *Web) endAccounts(last, now time.Time) time.Time {
	users, err := web.arena.Database.GetAllUsers()
	if err != nil {
		log.Printf("Failed to look for accounts that end: %v", err)
		return last
	}
	ended := false
	for i := range users {
		if users[i].Ended(now) && !users[i].Ended(last) {
			ended = true
			web.noteEnd(&users[i], now)
		}
	}
	if ended {
		web.recheckConnections()
	}
	return now
}

func (web *Web) noteEnd(user *model.User, now time.Time) {
	entry := model.AuditEntry{At: now, Who: "Galaxia", Action: "accounts.end", Detail: user.Username, Ok: true}
	if err := web.arena.Database.AddAuditEntry(&entry); err != nil {
		log.Printf("Failed to write down that the account %s ended: %v", user.Username, err)
	}
}
