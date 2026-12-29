// Access for a time: accounts, invites and device rules that end by themselves, so that nobody has to remember to take
// back what was given for one evening.

package web

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"time"
)

// How soon after its end an account loses what it has open. What it asks for anew is refused at once.
const endsCheckPeriod = 10 * time.Second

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
