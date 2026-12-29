// This computer's key: the field app lets it in once, and then takes what it signs (fieldctl/driverstations.go).
//
// Nothing else waits for it. The stops go to Galaxia with the stop panel's own token, and joining the field is sent
// without a signature when there is none yet.

package main

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	helloEvery = 10 * time.Second
	// Somebody may be at the field computer to let this one in, and looks here for the result.
	helloAskingEvery = 3 * time.Second
	// A field app from before the keys is asked again now and then, since it may be updated meanwhile.
	helloOldEvery = time.Minute
)

// keyView is how things stand with the key, for the page.
type keyView struct {
	// "" while the field has not said, "old" for a field app that does not know keys, "asking", or "in".
	State string `json:"state"`
	Code  string `json:"code"`
	// It was let in, and was taken off the list since.
	Again bool `json:"again"`
	// This computer may change the field by its address, too.
	ByAddress bool `json:"byAddress"`
	// Why this computer has no key.
	Problem string `json:"problem"`
	// The key of the field that the code was made with.
	field []byte
}

type stationKey struct {
	key *fieldctl.StationKey
	// One hello at a time.
	hello sync.Mutex
	mutex sync.Mutex
	view  keyView
}

func (a *app) loadKey() {
	key, err := fieldctl.LoadStationKey()
	if err != nil {
		// Everything works as it did before the keys.
		log.Printf("This computer's key: %v", err)
		a.key.view.Problem = err.Error()
		return
	}
	a.key.key = key
}

// sign adds this computer's signature to a request for the field app, when there is one to add.
func (a *app) sign(request *http.Request, address, path string, body []byte) {
	if a.key.key == nil {
		return
	}
	if signature := a.key.key.Sign(address, request.Method, path, body); signature != "" {
		request.Header.Set(fieldctl.StationHeader, signature)
	}
}

func (a *app) keyState() keyView {
	a.key.mutex.Lock()
	defer a.key.mutex.Unlock()
	return a.key.view
}

// runKey says hello until ctx ends.
func (a *app) runKey(ctx context.Context) {
	if a.key.key == nil {
		return
	}
	for {
		wait := 2 * time.Second
		a.mutex.Lock()
		found := a.field.Found
		a.mutex.Unlock()
		if found {
			a.sayHello(ctx)
			switch a.keyState().State {
			case "old":
				wait = helloOldEvery
			case fieldctl.StationAsking:
				wait = helloAskingEvery
			case fieldctl.StationIn:
				wait = helloEvery
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// sayHello tells the field app about this computer, and says whether it was let in.
func (a *app) sayHello(ctx context.Context) bool {
	if a.key.key == nil {
		return false
	}
	a.key.hello.Lock()
	defer a.key.hello.Unlock()
	address := a.fieldAddress()
	name, _ := os.Hostname()
	var answer fieldctl.StationAnswer
	code := ""
	// Twice, when the first only fetched the word to sign with.
	for i := 0; i < 2 && answer.State == ""; i++ {
		answer = fieldctl.StationAnswer{}
		err := a.fieldRequestAt(ctx, address, http.MethodPost, fieldctl.StationHelloPath,
			fieldctl.StationHello{Name: name, Join: a.joinId()}, &answer)
		if err != nil {
			var refused *refusal
			state := ""
			if errors.As(err, &refused) &&
				(refused.status == http.StatusNotFound || refused.status == http.StatusMethodNotAllowed) {
				state = "old"
			}
			a.key.mutex.Lock()
			a.key.view = keyView{State: state, Again: a.key.view.Again || a.key.view.State == fieldctl.StationIn}
			a.key.mutex.Unlock()
			return false
		}
		code = a.key.key.Take(address, answer)
	}
	a.key.mutex.Lock()
	defer a.key.mutex.Unlock()
	last := a.key.view
	in := answer.State == fieldctl.StationIn
	a.key.view = keyView{State: answer.State, Code: code, ByAddress: answer.ByAddress, field: answer.Field,
		Again: !in && (last.Again || last.State == fieldctl.StationIn)}
	return in
}

// changeField asks the field app for a change. When it is refused, the signature may have been an old one, such as
// after the field app started again: the hello gets a new word, and what was refused is asked once more.
func (a *app) changeField(ctx context.Context, path string, body, result any) error {
	err := a.fieldRequest(ctx, http.MethodPost, path, body, result)
	var refused *refusal
	if errors.As(err, &refused) && refused.status == http.StatusForbidden && a.sayHello(ctx) {
		err = a.fieldRequest(ctx, http.MethodPost, path, body, result)
	}
	return err
}
