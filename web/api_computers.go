// Computers that ask to work on the robot, for whoever may let them in: the field app on the same computer has them
// (fieldctl/joining.go), and this passes on what a person says. Letting one in gives it the robot, also to drive, so it takes
// somebody who signed in and may do all of that themselves: never a team account, a program's token, or a computer that is
// let in by its address.

package web

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
)

// How often the field app is asked who waits, while somebody who may let them in is looking.
const computersCheckPeriod = 3 * time.Second

// What somebody has to be allowed themselves to give it to a computer.
var givenWith = map[string][]model.Permission{
	fieldctl.WantsRobot:     {model.PermRobot, model.PermRobotCode},
	fieldctl.WantsFieldMode: {model.PermFieldMode},
}

type apiWaitingComputer struct {
	fieldctl.WaitingComputer
	// Whether the person who asks may let it in, and why not.
	MayLetIn bool   `json:"mayLetIn"`
	Why      string `json:"why"`
}

type apiComputers struct {
	fieldctl.RobotComputers
	Waiting []apiWaitingComputer `json:"waiting"`
}

func (web *Web) addComputerRoutes(mux *routeMux) {
	// The page for a new computer is the field app's, on the same computer. People know Galaxia's own address.
	mux.HandleFunc("GET /join", func(w http.ResponseWriter, r *http.Request) {
		host := (&url.URL{Host: r.Host}).Hostname()
		http.Redirect(w, r, "http://"+net.JoinHostPort(host, strconv.Itoa(fieldctl.FieldAppPort))+"/join", http.StatusFound)
	})
	mux.HandleFunc("GET /join/sign", func(w http.ResponseWriter, r *http.Request) {
		host := (&url.URL{Host: r.Host}).Hostname()
		http.Redirect(w, r, "http://"+net.JoinHostPort(host, strconv.Itoa(fieldctl.FieldAppPort))+"/join/sign", http.StatusFound)
	})
	mux.HandleUnlocked("GET /api/v1/join", web.apiJoinStartHandler)
	mux.HandleUnlocked("GET /api/v1/computers", web.apiComputersHandler)
	mux.HandleUnlocked("POST /api/v1/computers/{key}", web.apiComputerHandler)
}

// mayGive says whether the request comes from somebody who may let a computer in to all it asks for. While the FMS's pages
// ask nobody to sign in, only whoever sits at the field's own computer may, as with accounts.
func (web *Web) mayGive(r *http.Request, who *identity, wants ...string) bool {
	if who == nil || who.session == nil {
		return (who == nil || who.byAddress) && !isAppRequest(r) && !web.authEnabled() && isFieldComputer(r)
	}
	if who.Role == model.RoleTeam || !who.can(model.PermLetIn) {
		return false
	}
	for _, want := range wants {
		needed, known := givenWith[want]
		if !known || slices.ContainsFunc(needed, func(permission model.Permission) bool { return !who.can(permission) }) {
			return false
		}
	}
	return true
}

// userMayGive lets the request through if mayGive, and otherwise answers it.
func (web *Web) userMayGive(w http.ResponseWriter, r *http.Request, wants ...string) bool {
	who := web.requestIdentity(r)
	if web.mayGive(r, who, wants...) {
		return true
	}
	switch {
	case who == nil && !web.hasLogin():
		writeJsonError(w, http.StatusForbidden, "only the field's own computer can do this until the field has an account")
	case who != nil && !who.byAddress && who.session != nil && who.can(model.PermLetIn) && who.Role != model.RoleTeam:
		writeJsonError(w, http.StatusForbidden, whyNotGive)
	case who == nil || who.byAddress:
		web.refuse(w, r, nil, model.PermLetIn) // An address is not enough here; a login would be.
	case who.session == nil:
		writeJsonError(w, http.StatusForbidden, "a person has to do this: sign in with an account")
	default:
		web.refuse(w, r, who, model.PermLetIn)
	}
	return false
}

const whySameCode = "Two computers show this same code, which does not happen by itself: let neither in. Take Galaxia Join off the " +
	"one you know, put it on again, and compare its new code."

const whyNotGive = "This computer would get more than your account may do itself. Ask an admin."

// apiJoinStartHandler says where a new computer starts, for a QR code on a wall screen or a phone. Everybody on the network may
// know that, and it says nothing of who is here.
func (web *Web) apiJoinStartHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), computersCheckPeriod)
	defer cancel()
	var start fieldctl.JoinStart
	if err := askFieldApp(ctx, "GET", "/api/join", nil, &start); err != nil {
		writeFieldAppError(w, err)
		return
	}
	writeJson(w, http.StatusOK, start)
}

func (web *Web) apiComputersHandler(w http.ResponseWriter, r *http.Request) {
	if !web.lockedPart(w, func(w http.ResponseWriter) bool { return web.userMayGive(w, r) }) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), accessChangeLimit)
	defer cancel()
	var computers fieldctl.RobotComputers
	path := "/api/robot-computers"
	if code := r.URL.Query().Get("code"); code != "" {
		path += "?code=" + url.QueryEscape(code) // The one whose screen shows it, however many wait.
	}
	if err := askFieldApp(ctx, "GET", path, nil, &computers); err != nil {
		writeFieldAppError(w, err)
		return
	}
	web.answerComputers(w, r, computers)
}

func (web *Web) answerComputers(w http.ResponseWriter, r *http.Request, computers fieldctl.RobotComputers) {
	web.lockedPart(w, func(w http.ResponseWriter) bool {
		who := web.requestIdentity(r)
		if computers.Programs == nil {
			computers.Programs = []fieldctl.JoinProgram{} // An older field app.
		}
		answer := apiComputers{RobotComputers: computers, Waiting: []apiWaitingComputer{}}
		for _, waiting := range computers.Waiting {
			row := apiWaitingComputer{WaitingComputer: waiting, MayLetIn: web.mayGive(r, who, waiting.Wants...)}
			if !row.MayLetIn {
				row.Why = whyNotGive
			}
			if waiting.SameCode {
				row.MayLetIn, row.Why = false, whySameCode
			}
			answer.Waiting = append(answer.Waiting, row)
		}
		writeJson(w, http.StatusOK, answer)
		return true
	})
}

// apiComputerHandler lets a computer in that waits, {"letIn": true, "code": "ABCD-EFGH", "wants": ["robot"], "ends": "tonight"},
// refuses it, {"letIn": false}, or takes one off that was let in, {"letIn": false, "confirm": true}.
func (web *Web) apiComputerHandler(w http.ResponseWriter, r *http.Request) {
	var answer fieldctl.ComputerAnswer
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		if !web.userMayGive(w, r) || !readApiJson(w, r, &answer) {
			return false
		}
		return !answer.LetIn || web.userMayGive(w, r, answer.Given()...)
	}) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), accessChangeLimit)
	defer cancel()
	key := r.PathValue("key")
	var result struct {
		Computers fieldctl.RobotComputers `json:"computers"`
		Said      string                  `json:"said"`
	}
	err := askFieldApp(ctx, "POST", "/api/robot-computers/"+url.PathEscape(key), answer, &result)
	if err != nil {
		result.Said = key
	}
	web.arena.Do(func() { web.audit(r, "access.computer", result.Said, err) })
	if err != nil {
		writeFieldAppError(w, err)
		return
	}
	web.answerComputers(w, r, result.Computers)
}

// waitingComputers is how many computers wait to be let in, asked of the field app once for everybody who looks.
type waitingComputers struct {
	mutex sync.Mutex
	at    time.Time
	count int
}

func (waiting *waitingComputers) now(ctx context.Context) int {
	waiting.mutex.Lock()
	defer waiting.mutex.Unlock()
	if time.Since(waiting.at) < computersCheckPeriod*9/10 {
		return waiting.count
	}
	ctx, cancel := context.WithTimeout(ctx, computersCheckPeriod)
	defer cancel()
	var computers fieldctl.RobotComputers
	// Without a field app, or with an older one, nobody waits.
	_ = askFieldApp(ctx, "GET", "/api/robot-computers", nil, &computers)
	waiting.at, waiting.count = time.Now(), len(computers.Waiting)+computers.More
	return waiting.count
}

// sendWaitingComputers tells somebody who may let computers in how many wait, at once and whenever that changes, until done
// closes.
func (web *Web) sendWaitingComputers(ws *websocket.Websocket, done <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for told := -1; ; {
		if count := web.waitingComputers.now(ctx); count != told {
			if ws.Write("computers", map[string]int{"waiting": count}) != nil {
				return
			}
			told = count
		}
		select {
		case <-done:
			return
		case <-time.After(computersCheckPeriod):
		}
	}
}
