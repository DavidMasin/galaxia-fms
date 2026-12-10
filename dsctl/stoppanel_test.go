package dsctl

import (
	"context"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeFms is the FMS's device WebSocket: it welcomes the panel as approved, sends its clock as Galaxia does (until
// quiet is set), and hands over what the panel sends.
func fakeFms(t *testing.T, clockEvery time.Duration) (*httptest.Server, chan map[string]any, chan *websocket.Conn, *atomic.Bool) {
	received := make(chan map[string]any, 16)
	conns := make(chan *websocket.Conn, 4)
	quiet := &atomic.Bool{}
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		conns <- conn
		var writing sync.Mutex
		done := make(chan struct{})
		defer close(done)
		go func() {
			for {
				select {
				case <-done:
					return
				case <-time.After(clockEvery):
				}
				if !quiet.Load() {
					writing.Lock()
					_ = conn.WriteJSON(map[string]any{"type": "clock"})
					writing.Unlock()
				}
			}
		}()
		for {
			var message map[string]any
			if conn.ReadJSON(&message) != nil {
				return
			}
			if message["type"] == "hello" {
				writing.Lock()
				_ = conn.WriteJSON(map[string]any{"type": "welcome", "approved": true})
				writing.Unlock()
				continue
			}
			received <- message
		}
	}))
	t.Cleanup(server.Close)
	return server, received, conns, quiet
}

func nextInput(t *testing.T, received chan map[string]any) map[string]any {
	t.Helper()
	select {
	case message := <-received:
		return message
	case <-time.After(5 * time.Second):
		t.Fatal("nothing reached the FMS")
		return nil
	}
}

func TestStopPanelThroughFms(t *testing.T) {
	server, received, conns, _ := fakeFms(t, time.Second/2)
	panel := NewStopPanel("ds-test", NewToken())
	panel.SetFms(server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go panel.Run(ctx, nil)

	// The stops start released.
	assert.Equal(t, map[string]any{"type": "in", "ch": "estop", "v": 0.0}, nextInput(t, received))
	assert.Equal(t, map[string]any{"type": "in", "ch": "astop", "v": 0.0}, nextInput(t, received))
	// Approved but not yet bound to a station, a stop sent to Galaxia would reach no robot.
	assert.NotEqual(t, "fms", panel.State().Route)
	_, err := panel.Press("astop")
	assert.Error(t, err, "no A-stop without Galaxia")
	panel.SetBound(true)
	require.Equal(t, "fms", panel.State().Route)

	route, err := panel.Press("astop")
	require.Nil(t, err)
	assert.Equal(t, "fms", route)
	assert.Equal(t, map[string]any{"type": "in", "ch": "astop", "v": 1.0}, nextInput(t, received))
	assert.Equal(t, map[string]any{"type": "in", "ch": "astop", "v": 0.0}, nextInput(t, received))

	// Once the link drops, the panel lets go of it: a press is not written to a dead connection.
	server.Close()
	(<-conns).Close()
	deadline := time.Now().Add(5 * time.Second)
	for panel.State().Connected && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	panel.mutex.Lock()
	cleared := panel.conn == nil
	panel.mutex.Unlock()
	assert.True(t, cleared, "the panel kept the dropped connection")
	assert.NotNil(t, panel.send("astop", 1))
}

// An FMS that goes quiet without the link breaking (its computer asleep, a cable pulled somewhere along the way) is
// not trusted with a stop: within its quiet time the press goes to the Driver Station instead.
func TestStopPanelLetsGoOfAQuietFms(t *testing.T) {
	server, received, _, quiet := fakeFms(t, 50*time.Millisecond)
	panel := NewStopPanel("ds-test", NewToken())
	panel.quiet = 300 * time.Millisecond
	panel.SetFms(server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go panel.Run(ctx, nil)
	nextInput(t, received)
	nextInput(t, received)
	panel.SetBound(true)

	// Its clock keeps the link trusted well past its quiet time.
	time.Sleep(3 * panel.quiet)
	require.Equal(t, "fms", panel.State().Route)

	quiet.Store(true)
	deadline := time.Now().Add(3 * panel.quiet)
	for panel.State().Route == "fms" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.NotEqual(t, "fms", panel.State().Route, "a stop would be written to an FMS that no longer answers")
	route, _ := panel.Press("astop")
	assert.NotEqual(t, "fms", route)
}

// In FMS mode, an A-stop that cannot go through Galaxia says why, rather than asking for FMS mode.
func TestAnAStopSaysWhyGalaxiaIsNotLinked(t *testing.T) {
	panel := NewStopPanel("ds-test", NewToken())
	_, err := panel.Press("astop")
	assert.ErrorContains(t, err, "needs the field in FMS mode")
	panel.SetFms("http://127.0.0.1:1")
	panel.update(func(state *PanelState) { state.Error = "Galaxia FMS does not answer at http://127.0.0.1:1" })
	_, err = panel.Press("astop")
	assert.ErrorContains(t, err, "needs the link to Galaxia: Galaxia FMS does not answer")
	panel.update(func(state *PanelState) { state.Connected, state.Error = true, "" })
	_, err = panel.Press("astop")
	assert.ErrorContains(t, err, "approve this stop panel")
}

// Each stop shows as pressed until its own release: an A-stop let go does not hide an E-stop pressed just after.
func TestEachStopShowsUntilItsOwnRelease(t *testing.T) {
	server, received, _, _ := fakeFms(t, time.Second/2)
	panel := NewStopPanel("ds-test", NewToken())
	panel.SetFms(server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go panel.Run(ctx, nil)
	nextInput(t, received)
	nextInput(t, received)
	panel.SetBound(true)
	require.Equal(t, "fms", panel.State().Route)

	_, err := panel.Press("astop")
	require.Nil(t, err)
	time.Sleep(700 * time.Millisecond)
	_, err = panel.Press("estop")
	require.Nil(t, err)
	assert.Equal(t, map[string]any{"type": "in", "ch": "astop", "v": 1.0}, nextInput(t, received))
	assert.Equal(t, map[string]any{"type": "in", "ch": "estop", "v": 1.0}, nextInput(t, received))
	assert.Equal(t, map[string]any{"type": "in", "ch": "astop", "v": 0.0}, nextInput(t, received))
	time.Sleep(50 * time.Millisecond)
	state := panel.State()
	assert.False(t, state.AStop)
	assert.True(t, state.EStop, "the E-stop's release is still to come")
}

// Something that answers but will not take the panel (not Galaxia, or a Galaxia without devices) is not "does not
// answer", which would send David to check a server that is running.
func TestAServerThatRefusesThePanelIsNotCalledSilent(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	panel := NewStopPanel("ds-test", NewToken())
	err := panel.session(context.Background(), server.URL, nil)
	assert.ErrorContains(t, err, "would not take the stop panel")
	assert.ErrorContains(t, err, "404")
}
