package dsctl

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/gorilla/websocket"
	"net/url"
	"strings"
	"sync"
	"time"
)

// StopPanel is the driver station app's E-stop and A-stop, joined to Galaxia FMS as a field device over the
// device WebSocket. The FMS latches a stop as it does a driver station's own. It is never the only stop path: the
// Driver Station's space bar stays the primary E-stop outside a match.
type StopPanel struct {
	DeviceId string
	Token    string

	mutex     sync.Mutex
	fmsUrl    string
	conn      *websocket.Conn
	state     PanelState
	listeners map[chan PanelState]struct{}
	wake      chan struct{}
	// When the FMS last sent anything: it sends its clock every second, so a link quiet for longer than linkQuiet
	// is gone even if no error says so yet (a cable pulled, the FMS computer asleep).
	heard time.Time
	// How long the FMS may say nothing before the panel stops trusting the link; tests shorten it.
	quiet time.Duration
}

const linkQuiet = 3 * time.Second

// PanelState is what the panel page shows about the link to the FMS.
type PanelState struct {
	FmsUrl    string `json:"fmsUrl"`
	Connected bool   `json:"connected"`
	Approved  bool   `json:"approved"`
	// Galaxia has bound the panel's stops to this driver station's station; until then a stop sent to Galaxia
	// would reach no robot.
	Bound bool   `json:"bound"`
	Error string `json:"error"`
	EStop bool   `json:"estop"`
	AStop bool   `json:"astop"`
	// What a press does now: "fms" (through the FMS), "driver-station" (the space bar) or "none".
	Route string `json:"route"`
}

// NewToken makes a device token, kept in the app's settings so the FMS's approval holds across restarts.
func NewToken() string {
	data := make([]byte, 32)
	_, _ = rand.Read(data)
	return base64.RawURLEncoding.EncodeToString(data)
}

func NewStopPanel(deviceId, token string) *StopPanel {
	return &StopPanel{DeviceId: deviceId, Token: token, listeners: map[chan PanelState]struct{}{},
		wake: make(chan struct{}, 1), quiet: linkQuiet}
}

// SetFms points the panel at an FMS ("http://10.0.100.5:8080"), or at none with "".
func (panel *StopPanel) SetFms(fmsUrl string) {
	panel.mutex.Lock()
	changed := panel.fmsUrl != fmsUrl
	panel.fmsUrl = fmsUrl
	if changed && panel.conn != nil {
		panel.conn.Close()
	}
	if changed {
		panel.state.Bound = false // another FMS, or none, has no binding for this panel yet
	}
	panel.mutex.Unlock()
	if changed {
		select {
		case panel.wake <- struct{}{}:
		default:
		}
	}
}

// SetBound says whether Galaxia has the panel's stops bound to this driver station's station. Stops go through
// Galaxia only once they are; until then the E-stop is the Driver Station's space bar.
func (panel *StopPanel) SetBound(bound bool) {
	panel.update(func(state *PanelState) { state.Bound = bound })
}

func (panel *StopPanel) Subscribe() (<-chan PanelState, func()) {
	channel := make(chan PanelState, 4)
	panel.mutex.Lock()
	panel.listeners[channel] = struct{}{}
	channel <- panel.snapshotLocked()
	panel.mutex.Unlock()
	return channel, func() {
		panel.mutex.Lock()
		delete(panel.listeners, channel)
		panel.mutex.Unlock()
	}
}

func (panel *StopPanel) snapshotLocked() PanelState {
	state := panel.state
	state.FmsUrl = panel.fmsUrl
	switch {
	case state.Connected && state.Approved && state.Bound && time.Since(panel.heard) < panel.quiet:
		state.Route = "fms"
	case Supported:
		state.Route = "driver-station"
	default:
		state.Route = "none"
	}
	return state
}

func (panel *StopPanel) State() PanelState {
	panel.mutex.Lock()
	defer panel.mutex.Unlock()
	return panel.snapshotLocked()
}

func (panel *StopPanel) update(change func(*PanelState)) {
	panel.mutex.Lock()
	change(&panel.state)
	state := panel.snapshotLocked()
	for channel := range panel.listeners {
		select {
		case channel <- state:
		default:
		}
	}
	panel.mutex.Unlock()
}

var manifest = map[string]any{
	"proto": 1, "name": "Driver station stop panel", "fw": device.DriverStationPanelFirmware,
	"channels": []map[string]any{
		{"id": "estop", "dir": "in", "type": "digital", "name": "E-stop"},
		{"id": "astop", "dir": "in", "type": "digital", "name": "A-stop"},
	},
}

// Run keeps the panel connected to the FMS until ctx ends, trying again every few seconds.
func (panel *StopPanel) Run(ctx context.Context, joined func()) {
	for ctx.Err() == nil {
		panel.mutex.Lock()
		fmsUrl := panel.fmsUrl
		panel.mutex.Unlock()
		if fmsUrl != "" {
			err := panel.session(ctx, fmsUrl, joined)
			panel.update(func(state *PanelState) {
				state.Connected, state.Approved = false, false
				if err != nil {
					state.Error = err.Error()
				}
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-panel.wake:
		case <-time.After(3 * time.Second):
		}
	}
}

func (panel *StopPanel) session(ctx context.Context, fmsUrl string, joined func()) error {
	address, err := url.Parse(fmsUrl)
	if err != nil {
		return err
	}
	address.Scheme = strings.Replace(strings.Replace(address.Scheme, "https", "wss", 1), "http", "ws", 1)
	address.Path = "/api/v1/devices/ws"
	dialer := websocket.Dialer{HandshakeTimeout: 4 * time.Second}
	conn, response, err := dialer.DialContext(ctx, address.String(), nil)
	if err != nil {
		if response != nil {
			// Something answered, but would not take the panel: an old Galaxia without devices, or not Galaxia.
			return fmt.Errorf("Galaxia FMS at %s would not take the stop panel (it answered %s); is it Galaxia, "+
				"the same version as this app?", fmsUrl, response.Status)
		}
		return fmt.Errorf("Galaxia FMS does not answer at %s", fmsUrl)
	}
	defer func() {
		conn.Close()
		panel.mutex.Lock()
		if panel.conn == conn {
			panel.conn = nil
		}
		panel.mutex.Unlock()
	}()
	// Written under the lock, as every write is: a stop released late from the last link may be sent at the same
	// moment, and the connection takes one writer at a time.
	hello := map[string]any{"type": "hello", "id": panel.DeviceId, "token": panel.Token, "manifest": withId(panel.DeviceId)}
	panel.mutex.Lock()
	panel.conn = conn
	panel.heard = time.Now()
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	err = conn.WriteJSON(hello)
	panel.mutex.Unlock()
	if err != nil {
		return err
	}
	panel.update(func(state *PanelState) { state.Connected, state.Error = true, "" })
	for {
		_ = conn.SetReadDeadline(time.Now().Add(panel.quiet))
		_, data, err := conn.ReadMessage()
		if err == nil {
			panel.mutex.Lock()
			panel.heard = time.Now()
			panel.mutex.Unlock()
		}
		if err != nil {
			if closeErr, ok := err.(*websocket.CloseError); ok && closeErr.Code == 1012 {
				return nil // Approved or given a new token: connect again at once.
			}
			if closeErr, ok := err.(*websocket.CloseError); ok && closeErr.Text != "" {
				return fmt.Errorf("Galaxia closed the link: %s", closeErr.Text)
			}
			if netErr, ok := err.(interface{ Timeout() bool }); ok && netErr.Timeout() {
				return fmt.Errorf("Galaxia stopped answering")
			}
			return fmt.Errorf("the link to Galaxia dropped")
		}
		var message struct {
			Type     string `json:"type"`
			Approved bool   `json:"approved"`
			Error    string `json:"error"`
		}
		if json.Unmarshal(data, &message) != nil || message.Type != "welcome" {
			continue
		}
		panel.update(func(state *PanelState) { state.Approved, state.Error = message.Approved, message.Error })
		if message.Approved {
			// The stops start released, as the FMS reads a first 0 as no edge.
			panel.send("estop", 0)
			panel.send("astop", 0)
		}
		if joined != nil {
			go joined()
		}
	}
}

func withId(id string) map[string]any {
	copied := map[string]any{"id": id}
	for key, value := range manifest {
		copied[key] = value
	}
	return copied
}

func (panel *StopPanel) send(channel string, value int) error {
	panel.mutex.Lock()
	defer panel.mutex.Unlock()
	if panel.conn == nil {
		return fmt.Errorf("not linked to Galaxia")
	}
	_ = panel.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	return panel.conn.WriteJSON(map[string]any{"type": "in", "ch": channel, "v": value})
}

// Press stops the robot: through the FMS when the panel is linked and approved, otherwise by the Driver Station's
// own space bar (an E-stop only; there is no A-stop without the FMS).
func (panel *StopPanel) Press(kind string) (string, error) {
	state := panel.State()
	if kind != "estop" && kind != "astop" {
		return "", fmt.Errorf("unknown stop %q", kind)
	}
	if state.Route == "fms" {
		if err := panel.send(kind, 1); err == nil {
			panel.update(func(state *PanelState) {
				if kind == "estop" {
					state.EStop = true
				} else {
					state.AStop = true
				}
			})
			// Released after a moment: the FMS has latched it by then, as a driver station stop latches.
			go func() {
				time.Sleep(1500 * time.Millisecond)
				_ = panel.send(kind, 0)
				// Only this stop: the other may have been pressed since, and shows until its own release.
				panel.update(func(state *PanelState) {
					if kind == "estop" {
						state.EStop = false
					} else {
						state.AStop = false
					}
				})
			}()
			return "fms", nil
		}
	}
	if kind == "estop" && Supported {
		if FindWindow(DriverStationNames("")...) != nil {
			// The Driver Station is left behind the other windows: it hears the key there too, and in front it would lie
			// over the stops, and take the key for whichever of its own buttons was used last.
			PressSpace()
			return "driver-station", nil
		}
		return "", fmt.Errorf("the Driver Station is not running")
	}
	if state.Connected && state.Approved && !state.Bound {
		return "", fmt.Errorf("an A-stop needs Galaxia to bind this panel to its station first")
	}
	if state.FmsUrl != "" {
		// The field is in FMS mode, but the panel is not linked to Galaxia (yet, or any more).
		switch {
		case state.Connected && !state.Approved:
			return "", fmt.Errorf("an A-stop needs Galaxia to approve this stop panel (Setup → Devices)")
		case state.Error != "":
			return "", fmt.Errorf("an A-stop needs the link to Galaxia: %s", state.Error)
		}
		return "", fmt.Errorf("an A-stop needs the link to Galaxia, which is not up yet")
	}
	return "", fmt.Errorf("an A-stop needs the field in FMS mode")
}
