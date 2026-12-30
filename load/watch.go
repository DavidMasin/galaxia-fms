package load

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

const (
	streamPage   = "http://localhost:8792/state.json"
	recorderPage = "http://localhost:8791/load.json"
	// The stream program answers within milliseconds, unless the computer has far too much to do.
	patience = 900 * time.Millisecond
	// How often to look whether OBS runs while no program says so.
	lookForObsEvery = 5 * time.Second

	// The part of OBS's buffer that is full. OBS throws pictures away when it is all full, so this comes before.
	congested = 0.2
	// Of the last seconds. The numbers are evened out, and fall slowly.
	dropping, missing = 0.3, 1.0
)

// streamState is the part of the livestream program's state that matters here. Older ones say less.
type streamState struct {
	Obs struct {
		Connected bool `json:"connected"`
		Open      bool `json:"open"`
		Streaming bool `json:"streaming"`
		Recording bool `json:"recording"`
	} `json:"obs"`
	Health struct {
		Dropped      float64 `json:"dropped_percent"`
		Slow         float64 `json:"slow_percent"`
		Congestion   float64 `json:"congestion"`
		WantedKbps   float64 `json:"wanted_kbps"`
		Reconnecting bool    `json:"reconnecting"`
	} `json:"health"`
	Test struct {
		Running string `json:"running"`
	} `json:"test"`
	Upload *struct {
		Mbps float64 `json:"mbps"`
	} `json:"upload"`
	TestingUpload bool `json:"testing_upload"`
}

func (state *streamState) facts() facts {
	health := state.Health
	result := facts{live: state.Obs.Streaming, unknown: !state.Obs.Connected && state.Obs.Open,
		obsRecords: state.Obs.Recording, testing: state.Test.Running != "" || state.TestingUpload,
		wantedBits: 1000 * health.WantedKbps}
	if state.Upload != nil {
		result.lineBits = 1e6 * state.Upload.Mbps
	}
	switch {
	case health.Reconnecting:
		result.trouble = "its connection is lost."
	case health.Congestion > congested || health.Dropped > dropping:
		result.trouble = "the internet does not take all of it."
	case health.Slow > missing:
		result.trouble = "this computer is too busy for it."
	}
	return result
}

type watcher struct {
	page      string
	rules     rules
	obsRuns   func() (bool, error)
	lookedAt  time.Time
	obsIsOpen bool // Or could be.
}

func newWatcher(page string) *watcher { return &watcher{page: page, obsRuns: ObsRuns} }

func (watcher *watcher) look(ctx context.Context, recording, enabled bool) State {
	state, found := streamState{}, facts{}
	if err := get(ctx, watcher.page, &state); err == nil {
		found, watcher.lookedAt = state.facts(), time.Time{}
	} else if ctx.Err() == nil {
		if time.Since(watcher.lookedAt) >= lookForObsEvery {
			runs, err := watcher.obsRuns()
			// When the system does not say, nobody knows whether viewers watch.
			watcher.obsIsOpen, watcher.lookedAt = runs || err != nil, time.Now()
		}
		found.unknown = watcher.obsIsOpen
	}
	found.recording, found.enabled = recording, enabled
	return watcher.rules.next(time.Now(), found)
}

// No proxy: these are programs on this computer.
var client = &http.Client{Timeout: patience, Transport: &http.Transport{}}

func get(ctx context.Context, address string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(into)
}
