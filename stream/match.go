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

// fmsLink follows the FMS and passes its match events on to a bus of this program's own, which the Director reads as
// it does in the FMS.
type fmsLink struct {
	bus     *bus.Bus
	changed chan struct{}
	onEvent func(string)

	lock      sync.Mutex
	address   string
	connected bool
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

func (link *fmsLink) setAddress(address string) {
	if address == "" {
		address = defaultFms
	}
	link.lock.Lock()
	same := link.address == address
	link.address = address
	link.lock.Unlock()
	if !same {
		select {
		case link.changed <- struct{}{}:
		default:
		}
	}
}

func (link *fmsLink) state() (address string, connected bool) {
	link.lock.Lock()
	defer link.lock.Unlock()
	return link.address, link.connected
}

func (link *fmsLink) run(ctx context.Context) {
	for ctx.Err() == nil {
		address, _ := link.state()
		link.follow(ctx, address)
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

// follow reads the FMS's event stream until it breaks. The FMS sends something every 15 seconds at least, so a longer
// silence means that it is gone.
func (link *fmsLink) follow(ctx context.Context, address string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	silence := time.AfterFunc(5*time.Second, cancel)
	defer silence.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/api/v1/events/stream?types=match", nil)
	if err != nil {
		return
	}
	client := &http.Client{Transport: &http.Transport{}}
	response, err := client.Do(request)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return
	}
	link.lock.Lock()
	link.connected = true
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
		link.lock.Lock()
		link.match = event.Match
		link.lock.Unlock()
		link.bus.Publish(event.Type, event.Data)
		link.onEvent(event.Type)
	}
}
