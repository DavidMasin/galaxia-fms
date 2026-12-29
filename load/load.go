// Package load says what may use this computer and its internet connection now. One computer receives the cameras,
// records them, and sometimes streams them; copying films, making them smaller and uploading them come after all that.
// Recording asks nobody and never waits. See docs/live-stream.md.
package load

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"
)

// State is what may run now, and why not more.
type State struct {
	Streaming bool `json:"streaming"` // Viewers watch now. Also true when OBS is open and nothing says what it does.
	Recording bool `json:"recording"` // A film is being recorded or finished.
	Enabled   bool `json:"enabled"`   // A robot may be moving: a match or an enable is being recorded.
	// MayCopy is for work that takes the processor or the disk, such as making a film smaller.
	MayCopy bool `json:"may_copy"`
	// BytesPerSecond is for all uploads together. 0: wait, and ask again.
	BytesPerSecond int64  `json:"bytes_per_second"`
	Why            string `json:"why"` // One sentence for a page about what waits; empty when nothing does.
}

// ErrInterrupted is what WhileFree gives when something more important began. The work can be done again later.
var ErrInterrupted = errors.New("something more important began on this computer")

const askEvery = time.Second

var current struct {
	sync.Mutex
	state     State
	known     bool // Somebody watches; without that nothing is held back.
	pretended *State
}

// Now is what may run at this moment. It only reads what Watch or Follow found out, at most a second or two ago.
func Now() State {
	current.Lock()
	defer current.Unlock()
	switch {
	case current.pretended != nil:
		return *current.pretended
	case current.known:
		return current.state
	}
	return State{MayCopy: true, BytesPerSecond: freeRate}
}

func set(state State) {
	current.Lock()
	defer current.Unlock()
	current.state, current.known = state, true
}

// Pretend is for tests: Now gives this state until the returned function is called.
func Pretend(state State) (end func()) {
	current.Lock()
	defer current.Unlock()
	current.pretended = &state
	return func() {
		current.Lock()
		defer current.Unlock()
		current.pretended = nil
	}
}

// Watch keeps Now right until ctx ends, in the program that records. The function says what that one does now.
func Watch(ctx context.Context, films func() (recording, enabled bool)) {
	watcher := newWatcher(streamPage)
	every(ctx, func() {
		recording, enabled := films()
		set(watcher.look(ctx, recording, enabled))
	})
}

// Follow keeps Now right in a program beside the one that records: it asks that one, and looks at the stream itself when
// that one does not run.
func Follow(ctx context.Context) {
	watcher := newWatcher(streamPage)
	every(ctx, func() {
		state := State{}
		if get(ctx, recorderPage, &state) != nil {
			set(watcher.look(ctx, false, false))
			return
		}
		// Both programs may be uploading, and neither knows what the other sends.
		state.BytesPerSecond /= 2
		set(state)
	})
}

func every(ctx context.Context, do func()) {
	ticker := time.NewTicker(askEvery)
	defer ticker.Stop()
	for {
		do()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// WaitToCopy returns when work for the processor or the disk may begin, or with an error when ctx ends.
func WaitToCopy(ctx context.Context) error {
	for !Now().MayCopy {
		if err := sleep(ctx, askEvery/4); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// WhileFree waits until work may begin, and does it. When something more important begins meanwhile, the work's context
// ends and the answer is ErrInterrupted.
func WhileFree(ctx context.Context, work func(context.Context) error) error {
	if err := WaitToCopy(ctx); err != nil {
		return err
	}
	working, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		for working.Err() == nil {
			if !Now().MayCopy {
				cancel(ErrInterrupted)
				return
			}
			_ = sleep(working, askEvery/4)
		}
	}()
	err := work(working)
	if err != nil && errors.Is(context.Cause(working), ErrInterrupted) {
		return ErrInterrupted
	}
	return err
}

func sleep(ctx context.Context, length time.Duration) error {
	timer := time.NewTimer(length)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// ServeHTTP answers with what may run now, for pages and programs of this computer.
func ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Now())
}
