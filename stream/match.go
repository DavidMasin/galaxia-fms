// The match: what the camera receiver knows of it for the strip, and the FMS's own events for what follows from them.

package stream

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/bus"
	"net/http"
	"strings"
	"sync"
	"time"
)

const defaultFms = "http://10.0.100.5:8080"

// matchState is the receiver's /fms.json: the match as the FMS has it, in words for people.
type matchState struct {
	Connected   bool       `json:"connected"`
	Match       string     `json:"match"`
	State       string     `json:"state"`
	Running     bool       `json:"running"`
	SecondsLeft *float64   `json:"seconds_left"`
	Alliances   []alliance `json:"alliances"`
	Address     string     `json:"address,omitempty"`
	DrivesObs   bool       `json:"drives_obs"`
	Practice    bool       `json:"practice"` // The field app's practice timer, while the FMS runs no match.
}

type alliance struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Color string            `json:"color"`
	Teams []json.RawMessage `json:"teams"`
	Score json.Number       `json:"score"`
}

func readMatch(data []byte) *matchState {
	var match matchState
	if json.Unmarshal(data, &match) != nil {
		return nil
	}
	return &match
}

// practiceEvent is what happened to the practice timer since the last look, as the FMS would call it, or nothing. A
// timer that only pauses has not ended.
func practiceEvent(started bool, match *matchState) string {
	switch {
	case match == nil:
		return "" // The receiver is away for a moment; the timer goes on without it.
	case !started && match.Practice && match.Running:
		return "match.started"
	case started && !match.Practice, started && !match.Running && match.SecondsLeft != nil && *match.SecondsLeft < 1:
		return "match.ended"
	}
	return ""
}

// fmsLink follows the FMS and passes its match events on to a bus of this program's own, which the Director reads as
// it does in the FMS.
type fmsLink struct {
	bus     *bus.Bus
	changed chan struct{}
	onEvent func(string)

	lock      sync.Mutex
	address   string
	relay     string // Where the camera program passes on the same events, or empty.
	connected bool
	refused   bool // The FMS wants a sign-in, which only the camera program has.
	match     string
}

func newFmsLink(onEvent func(string)) *fmsLink {
	link := &fmsLink{bus: bus.New(16), changed: make(chan struct{}, 1), onEvent: onEvent, address: defaultFms}
	link.bus.SetContext(func() (string, string) {
		link.lock.Lock()
		defer link.lock.Unlock()
		return link.match, ""
	})
	return link
}

func (link *fmsLink) setAddress(address, relay string) {
	if address == "" {
		address = defaultFms
	}
	link.lock.Lock()
	same := link.address == address
	link.address, link.relay = address, relay
	link.lock.Unlock()
	if !same {
		select {
		case link.changed <- struct{}{}:
		default:
		}
	}
}

// now names the match that the last event was about.
func (link *fmsLink) now() string {
	link.lock.Lock()
	defer link.lock.Unlock()
	return link.match
}

func (link *fmsLink) state() (address string, connected bool) {
	link.lock.Lock()
	defer link.lock.Unlock()
	return link.address, link.connected
}

// wantsSignIn says that the FMS shows nothing to somebody who has not signed in, so neither its display.
func (link *fmsLink) wantsSignIn() bool {
	link.lock.Lock()
	defer link.lock.Unlock()
	return link.refused
}

func (link *fmsLink) run(ctx context.Context) {
	for ctx.Err() == nil {
		link.lock.Lock()
		address, relay := link.address, link.relay
		link.lock.Unlock()
		status := link.follow(ctx, address+"/api/v1/events/stream?types=match", false)
		refused := status == http.StatusUnauthorized || status == http.StatusForbidden
		link.lock.Lock()
		link.refused = refused
		link.lock.Unlock()
		if refused && relay != "" {
			link.follow(ctx, relay, true)
		}
		link.lock.Lock()
		link.connected = false
		link.lock.Unlock()
		select {
		case <-ctx.Done():
		case <-link.changed:
		case <-time.After(3 * time.Second):
		}
	}
}

// follow reads the FMS's event stream until it breaks, and gives the status it was answered with, 0 for no answer. The
// FMS sends something every 15 seconds at least, so a longer silence means that it is gone.
func (link *fmsLink) follow(ctx context.Context, address string, relayed bool) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	silence := time.AfterFunc(5*time.Second, cancel)
	defer silence.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0
	}
	client := &http.Client{Transport: &http.Transport{}}
	response, err := client.Do(request)
	if err != nil {
		return 0
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return response.StatusCode
	}
	link.lock.Lock()
	link.connected, link.refused = true, relayed
	link.lock.Unlock()
	go func() {
		select {
		case <-ctx.Done():
		case <-link.changed:
			cancel()
			link.changed <- struct{}{}
		}
	}()
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		silence.Reset(40 * time.Second)
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var event bus.Event
		if json.Unmarshal([]byte(data), &event) != nil {
			continue
		}
		link.tell(event.Type, event.Match, event.Data)
	}
	return response.StatusCode
}

func (link *fmsLink) tell(kind, match string, data any) {
	link.lock.Lock()
	link.match = match
	link.lock.Unlock()
	link.bus.Publish(kind, data)
	link.onEvent(kind)
}
