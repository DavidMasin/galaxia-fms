// What ends soon, and one press for more: the computers that work on the robot and the accounts whose time is nearly over.
// Everybody is told of what is theirs, and whoever may give more also of the others. When a computer's time ends the field
// app looks after it (fieldctl/computerends.go). This also ends the time of somebody's own laptop once their account may no
// longer have it: with the warning, since somebody may be driving from it.

package web

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	// How long before its end an account is warned of; a computer is as long before, see endWarning in fieldctl.
	accountEndWarning = 15 * time.Minute
	// How often the field app is asked what ends, for everybody who looks.
	endingCheckPeriod = 10 * time.Second
	// How often the owners of computers are looked at.
	ownersCheckPeriod = 30 * time.Second
)

// apiEnding is something that ends soon, or is over and goes on because the robot may be driving.
type apiEnding struct {
	Kind string `json:"kind"` // "computer" or "account".
	// The computer's key or the account's id, for the routes that give more time.
	Id     string    `json:"id"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
	Latest time.Time `json:"latest"` // When it ends whatever the robot does.
	Over   bool      `json:"over"`
	Mine   bool      `json:"mine"`
	Asked  bool      `json:"asked"` // Somebody at the computer asked for more time.
	// Whether the person who asks may give more time.
	MayExtend bool   `json:"mayExtend"`
	Text      string `json:"text"`
}

func (web *Web) addEndingRoutes(mux *routeMux) {
	mux.HandleUnlocked("GET /api/v1/access/ending", web.apiEndingHandler)
	mux.HandleUnlocked("POST /api/v1/computers/{key}/extend", web.apiComputerExtendHandler)
	mux.HandleFunc("POST /api/v1/accounts/{id}/extend", web.apiAccountExtendHandler)
}

// endingComputers are the field app's computers, asked once for everybody who looks.
type endingComputers struct {
	mutex sync.Mutex
	at    time.Time
	list  []fieldctl.ComputerAtRobot
}

func (ending *endingComputers) now(ctx context.Context) []fieldctl.ComputerAtRobot {
	ending.mutex.Lock()
	defer ending.mutex.Unlock()
	if time.Since(ending.at) < endingCheckPeriod {
		return ending.list
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var computers fieldctl.RobotComputers
	// Without a field app, or with an older one, no computer is known to end.
	_ = askFieldApp(ctx, http.MethodGet, "/api/robot-computers", nil, &computers)
	ending.at, ending.list = time.Now(), computers.Computers
	return ending.list
}

// forget has the field app asked anew, after a change.
func (ending *endingComputers) forget() {
	ending.mutex.Lock()
	defer ending.mutex.Unlock()
	ending.at = time.Time{}
}

func (web *Web) apiEndingHandler(w http.ResponseWriter, r *http.Request) {
	if !web.lockedPart(w, func(w http.ResponseWriter) bool { return web.userMay(w, r, model.PermView) }) {
		return
	}
	computers := web.endingComputers.now(r.Context())
	web.lockedPart(w, func(w http.ResponseWriter) bool {
		now := time.Now()
		answer, err := web.endingFor(r, computers, now)
		if err != nil {
			writeAccountError(w, err)
			return true
		}
		writeJson(w, http.StatusOK, map[string]any{"now": now.UTC(), "ending": answer})
		return true
	})
}

// endingFor is what ends soon and concerns whoever asks. The arena's lock is held.
func (web *Web) endingFor(r *http.Request, computers []fieldctl.ComputerAtRobot, now time.Time) ([]apiEnding, error) {
	who, list := web.requestIdentity(r), []apiEnding{}
	var user *model.User
	if who != nil {
		user = who.user
	}
	gives := web.mayGive(r, who, fieldctl.WantsRobot)
	for _, computer := range computers {
		mine := user != nil && computer.Owner != "" && computer.Owner == user.Username
		if ending := computer.Ending; ending != nil && (mine || gives) {
			list = append(list, apiEnding{
				Kind: "computer", Id: computer.Key, Name: computer.Name, At: ending.At, Latest: ending.Latest, Over: ending.Over,
				Asked: ending.Asked, Mine: mine, MayExtend: gives, Text: ending.Text,
			})
		}
	}
	manages := web.mayManageAccounts(r)
	users := []model.User{}
	if manages {
		var err error
		if users, err = web.arena.Database.GetAllUsers(); err != nil {
			return nil, err
		}
	} else if user != nil {
		users = append(users, *user)
	}
	for i := range users {
		account := &users[i]
		if account.EndsAt.IsZero() || !account.Active() || now.Add(accountEndWarning).Before(account.EndsAt) {
			continue
		}
		list = append(list, apiEnding{
			Kind: "account", Id: strconv.Itoa(account.Id), Name: account.DisplayName(), At: account.EndsAt.UTC(),
			Latest: account.EndsAt.UTC(), Mine: user != nil && user.Id == account.Id, MayExtend: manages,
			Text: "This account stops at " + account.EndsAt.Local().Format("15:04") +
				". Somebody who manages the accounts can give it one more hour.",
		})
	}
	slices.SortStableFunc(list, func(a, b apiEnding) int { return a.At.Compare(b.At) })
	return list, nil
}

type extendRequest struct {
	Hours int `json:"hours"`
}

// apiComputerExtendHandler gives a computer that was let in more time: {"hours": 1}.
func (web *Web) apiComputerExtendHandler(w http.ResponseWriter, r *http.Request) {
	var request extendRequest
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		return web.userMayGive(w, r, fieldctl.WantsRobot) && readApiJson(w, r, &request)
	}) {
		return
	}
	web.changeComputer(w, r, r.PathValue("key"), "/extend", request)
}

// apiAccountExtendHandler gives an account whose time ends more of it, from its end or from now: {"hours": 1}.
func (web *Web) apiAccountExtendHandler(w http.ResponseWriter, r *http.Request) {
	user := web.accountFromPath(w, r)
	if user == nil {
		return
	}
	var request extendRequest
	if !readApiJson(w, r, &request) {
		return
	}
	changed, now := *user, time.Now()
	switch {
	case request.Hours < 1 || request.Hours > fieldctl.MaxExtendHours:
		writeJsonError(w, http.StatusBadRequest, fmt.Sprintf("give it 1 to %d hours", fieldctl.MaxExtendHours))
		return
	case user.EndsAt.IsZero():
		writeJsonError(w, http.StatusBadRequest, "this account does not end")
		return
	case changed.EndsAt.Before(now):
		changed.EndsAt = now
	}
	changed.EndsAt = changed.EndsAt.Add(time.Duration(request.Hours) * time.Hour)
	who := web.requestIdentity(r)
	err := web.changeUser(user, &changed)
	web.auditFrom(r, who, "accounts.change", describeAccountChange(user, &changed), err)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"account": describeAccount(&changed)})
}

// --- Somebody's own laptop ---

// mayOwnComputer says whether the account may have a computer of its own at the robot.
func mayOwnComputer(user *model.User) bool {
	if user == nil || !user.Active() || user.Role == model.RoleTeam {
		return false
	}
	may := user.Permissions()
	return slices.Contains(may, model.PermRobot) && slices.Contains(may, model.PermRobotCode)
}

// watchOwners ends the time of laptops whose owner may no longer have one.
func (web *Web) watchOwners(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(ownersCheckPeriod):
		}
		web.endOwnComputers(ctx)
	}
}

func (web *Web) endOwnComputers(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var computers fieldctl.RobotComputers
	if askFieldApp(ctx, http.MethodGet, "/api/robot-computers", nil, &computers) != nil {
		return // The field app keeps the times it has; the next look finds the rest.
	}
	for _, computer := range computers.Computers {
		if computer.Owner == "" {
			continue
		}
		var user *model.User
		var err error
		web.arena.Do(func() { user, err = web.arena.Database.GetUserByUsername(computer.Owner) })
		if err != nil {
			log.Printf("Failed to look for whose computer %s is: %v", computer.Name, err)
			continue
		}
		if mayOwnComputer(user) {
			continue
		}
		var result struct {
			Said string `json:"said"`
		}
		err = askFieldApp(ctx, http.MethodPost, computerPath(computer.Key)+"/end-soon", struct{}{}, &result)
		if err != nil {
			result.Said = computer.Name + ", was the own computer of " + computer.Owner
		}
		web.arena.Do(func() {
			entry := model.AuditEntry{At: time.Now(), Who: "Galaxia", Action: "access.computer", Detail: result.Said, Ok: err == nil}
			if err := web.arena.Database.AddAuditEntry(&entry); err != nil {
				log.Printf("Failed to write down that a computer's time ends: %v", err)
			}
		})
	}
}

func computerPath(key string) string { return "/api/robot-computers/" + url.PathEscape(key) }

// ownLaptopEnd is until when somebody's own laptop is remembered if it is let in now, "" for no end.
func ownLaptopEnd(setting model.OwnLaptops, now time.Time) (string, error) {
	if setting == model.OwnLaptopsAlways {
		return "", nil
	}
	evening, err := fieldctl.EndTime("tonight", now)
	if err != nil {
		return "", err
	}
	return evening.AddDate(0, 0, setting.Days()).Format(time.RFC3339), nil
}
