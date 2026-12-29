// "Reach the robot too": puts Galaxia Join on this computer and shows here how it stands, so that a driver station needs
// one press here, and is let in once, for the field, for its address on the robot's network and for the robot's list.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

const joinPage = "http://" + join.PageAddress

// reachView is how Galaxia Join stands on this computer, for the page.
type reachView struct {
	// The program came with this app, so that a press puts it on.
	Offered bool `json:"offered"`
	// What it says of itself; nil while it does not run here.
	Join *join.Status `json:"join"`
	// The code to compare with the field's screen, until this computer is let in and a person here said it is the same.
	Code string `json:"code"`
	// Whether this computer can ask for more time: moreCan, moreAsked, or "" when it cannot, as with a field or a
	// Galaxia Join that does not know this.
	More string `json:"more,omitempty"`
	// This computer's time ends within minutes, as the field says it; nil before that, and with a field that does not say.
	Ending *reachEnding `json:"ending,omitempty"`
}

type reachEnding struct {
	At time.Time `json:"at"`
	// When it ends whatever the robot does, and whether it goes on only because the robot may be driving.
	Latest time.Time `json:"latest"`
	Over   bool      `json:"over"`
	// The warning was on this computer's screen.
	Seen bool   `json:"seen"`
	Text string `json:"text"`
}

const (
	moreCan   = "can"
	moreAsked = "asked"
)

type robotReach struct {
	program string
	// Galaxia Join's page; the tests have their own.
	page   string
	client *http.Client
	mutex  sync.Mutex
	joined *join.Status
	more   string
	ending *reachEnding
	// The code the field shows for this computer and the key of the field it was made with, as last seen while it asked.
	code  string
	field []byte
}

// prepare finds the program that came with this app.
func (reach *robotReach) prepare() {
	reach.page = joinPage
	reach.client = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	if self, err := os.Executable(); err == nil && runtime.GOOS == "windows" {
		program := filepath.Join(filepath.Dir(self), "galaxia-join.exe")
		if _, err = os.Stat(program); err == nil {
			reach.program = program
		}
	}
}

func (a *app) runReach(ctx context.Context) {
	for {
		a.lookAtReach(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *app) lookAtReach(ctx context.Context) {
	reach := &a.reach
	var status *struct {
		join.Status
		More   string       `json:"more"`
		Ending *reachEnding `json:"ending"`
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, reach.page+"/api/status", nil)
	if err == nil {
		var response *http.Response
		if response, err = reach.client.Do(request); err == nil {
			defer response.Body.Close()
			err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&status)
		}
	}
	if err != nil {
		status = nil
	}
	key := a.keyState()
	reach.mutex.Lock()
	defer reach.mutex.Unlock()
	reach.joined, reach.more, reach.ending = nil, "", nil
	if status != nil {
		reach.joined, reach.more, reach.ending = &status.Status, status.More, status.Ending
	}
	switch {
	case status == nil || !status.Found || status.Replaced || status.Confirmed && status.State == join.In:
		reach.code, reach.field = "", nil
	case a.key.key != nil && status.Station == a.key.key.Id() && key.State == fieldctl.StationAsking &&
		status.State != join.In:
		// The two ask together, and the field shows this app's code for both.
		reach.code, reach.field = key.Code, key.field
	case status.State != join.In || reach.code == "" || !bytes.Equal(reach.field, status.Key):
		reach.code, reach.field = status.Code, status.Key
	}
	// Let in, and not confirmed here yet: the code stays the one that the field showed.
}

func (a *app) reachState() reachView {
	reach := &a.reach
	reach.mutex.Lock()
	defer reach.mutex.Unlock()
	return reachView{Offered: reach.program != "", Join: reach.joined, Code: reach.code, More: reach.more,
		Ending: reach.ending}
}

// joinId is this computer's key in Galaxia Join, with which the field finds that both are one computer.
func (a *app) joinId() string {
	a.reach.mutex.Lock()
	defer a.reach.mutex.Unlock()
	if a.reach.joined == nil {
		return ""
	}
	return a.reach.joined.Id
}

// putReachOn starts the setup of Galaxia Join, for which Windows asks.
func (a *app) putReachOn() error {
	if a.reach.program == "" {
		return errors.New("Galaxia Join did not come with this app: open the field computer's page, " +
			"http://10.0.100.5:8770/join, and download it there")
	}
	arguments := []string{"add"}
	if a.key.key != nil {
		arguments = append(arguments, "-station", a.key.key.Id())
	}
	if address := a.fieldAddress(); address != "" && address != defaultFieldAddress {
		arguments = append(arguments, "-field", address)
	}
	// It shows by itself what went wrong.
	if err := exec.Command(a.reach.program, arguments...).Run(); err != nil {
		return fmt.Errorf("Galaxia Join was not put on this computer (%w)", err)
	}
	return nil
}

// confirmReach passes on that a person at this computer saw the same code at the field: only then does Galaxia Join follow
// that field, which it knows by its key.
func (a *app) confirmReach(ctx context.Context, code string) error {
	reach := &a.reach
	reach.mutex.Lock()
	same := code != "" && code == reach.code && reach.joined != nil && bytes.Equal(reach.field, reach.joined.Key)
	field := reach.field
	reach.mutex.Unlock()
	if !same {
		return errors.New("the code changed a moment ago: compare it again")
	}
	body, _ := json.Marshal(map[string][]byte{"key": field})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, reach.page+"/api/confirm", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	return a.askJoin(request)
}

// askReachAgain asks the field once more, after it said no, or for more time.
func (a *app) askReachAgain(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.reach.page+"/api/ask", nil)
	if err != nil {
		return err
	}
	return a.askJoin(request)
}

// endSeen passes on that the warning before the end of this computer's time was on its screen.
func (a *app) endSeen(ctx context.Context) error {
	reach := &a.reach
	reach.mutex.Lock()
	ending := reach.ending
	reach.mutex.Unlock()
	if ending == nil {
		return nil
	}
	// Which end was seen: one that was moved since has a warning of its own.
	body, err := json.Marshal(map[string]time.Time{"at": ending.At})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, reach.page+"/api/end-seen", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	return a.askJoin(request)
}

func (a *app) askJoin(request *http.Request) error {
	response, err := a.reach.client.Do(request)
	if err != nil {
		return errors.New("Galaxia Join does not answer on this computer")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var problem struct{ Error string }
	_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&problem)
	return errors.New(nonEmpty(problem.Error, response.Status))
}

func (a *app) reachRoutes(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter, err error) {
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJson(w, http.StatusOK, map[string]bool{"ok": true})
	}
	mux.HandleFunc("POST /api/reach/add", func(w http.ResponseWriter, r *http.Request) {
		answer(w, a.putReachOn())
	})
	mux.HandleFunc("POST /api/reach/confirm", func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Code string }
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request); err != nil {
			writeError(w, http.StatusBadRequest, "send the code that was compared")
			return
		}
		answer(w, a.confirmReach(r.Context(), request.Code))
	})
	mux.HandleFunc("POST /api/reach/end-seen", func(w http.ResponseWriter, r *http.Request) {
		answer(w, a.endSeen(r.Context()))
	})
	mux.HandleFunc("POST /api/reach/ask", func(w http.ResponseWriter, r *http.Request) {
		answer(w, a.askReachAgain(r.Context()))
	})
}
