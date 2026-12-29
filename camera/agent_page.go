package camera

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/look"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// AgentPort is where each computer with cameras has its setup page, for that computer only.
const AgentPort = 8793

//go:embed agent.html
var agentPage []byte

type agentCamera struct {
	CameraSettings
	SenderState
	Picture bool `json:"picture"`
	CanLock bool `json:"can_lock"`
	// LockProblem is why its exposure and focus are not locked, though they should be.
	LockProblem string `json:"lock_problem,omitempty"`
}

var isLaptop = sync.OnceValue(hasBattery)

type agentState struct {
	Program    bool          `json:"galaxia_camera"` // Tells this page from another program on the port.
	Name       string        `json:"name"`
	SetUp      bool          `json:"set_up"`
	AddPlugged bool          `json:"add_plugged"`
	Receive    bool          `json:"receive"`
	To         []string      `json:"to"`
	Receiver   Found         `json:"receiver"`
	ReceiverAt string        `json:"receiver_at"`
	Reached    bool          `json:"reached"`
	Waiting    bool          `json:"waiting"` // For a person to let this computer in, on the receiver's.
	Code       string        `json:"code"`    // Of this computer's key.
	Found      []foundOnPage `json:"found"`
	Cameras    []agentCamera `json:"cameras"`
	Health     Health        `json:"health"`
	// OffField is why this computer cannot reach the field's others.
	OffField string `json:"off_field,omitempty"`
	// Laptop: it has a battery, so one of its cameras can be its own, whatever that is called.
	Laptop       bool `json:"laptop,omitempty"`
	Autostart    bool `json:"autostart"`
	CanAutostart bool `json:"can_autostart"`
	CanMakeCards bool `json:"can_make_cards"`
}

type foundOnPage struct {
	Found
	Address string `json:"address"`
}

func (agent *Agent) pageState() agentState {
	autostart := agent.Autostart != nil && agent.Autostart()
	offField := OffField()
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	settings := agent.settings
	state := agentState{Program: true, Name: settings.Name, SetUp: settings.SetUp, AddPlugged: settings.AddPlugged,
		Receive: settings.Receive, To: settings.To, Receiver: settings.Receiver, ReceiverAt: settings.ReceiverAt,
		Reached: time.Since(agent.reached) < 10*time.Second, Health: agent.health, OffField: offField, Laptop: isLaptop(), Autostart: autostart,
		Waiting: time.Since(agent.waiting) < 5*time.Second, Code: agent.key.Code(),
		CanAutostart: agent.SetAutostart != nil, CanMakeCards: agent.PiFolder != "", Found: []foundOnPage{}, Cameras: []agentCamera{}}
	for _, one := range agent.found {
		state.Found = append(state.Found, foundOnPage{one, one.Address})
	}
	for _, camera := range settings.Cameras {
		shown := agentCamera{CameraSettings: camera, SenderState: agent.state(camera), CanLock: lockable(camera.Kind),
			LockProblem: agent.unlocked[camera.Name].problem}
		if !camera.On && !agent.pluggedIn(camera) {
			shown.State = StateUnplugged
		}
		if one := agent.running[camera.Name]; one != nil {
			shown.Picture = one.sender.Newest() != nil
		}
		// A network camera's address can hold its password.
		if shown.Kind == KindNetwork {
			shown.ID = withoutPassword(camera.ID)
		}
		state.Cameras = append(state.Cameras, shown)
	}
	return state
}

// asked is one thing done on the setup page.
type asked struct {
	Command
	SetUp      map[string]bool `json:"set_up"` // Which cameras to use, by name.
	Name       string          `json:"name"`
	Rename     string          `json:"rename"` // The new name for Command's camera.
	AddPlugged *bool           `json:"add_plugged"`
	Receive    *bool           `json:"receive"`
	To         *string         `json:"to"`   // Fixed addresses, with commas between; empty to find one.
	Pair       string          `json:"pair"` // The ID of a receiver in Found.
	Autostart  *bool           `json:"autostart"`
	Card       *Card           `json:"card"`
	Quit       bool            `json:"quit"`
	// Found is one of /network.json.
	Found *struct {
		Address  string `json:"address"`
		User     string `json:"user"`
		Password string `json:"password"`
	} `json:"found"`
}

// ServeHTTP is the setup page.
func (agent *Agent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	host, _, hostErr := net.SplitHostPort(r.Host)
	// See Receiver.ServeHTTP about the host.
	if err != nil || hostErr != nil || !address.Addr().Unmap().IsLoopback() || host != "localhost" && host != "127.0.0.1" {
		http.Error(w, "only on this computer itself", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(agentPage)
	case r.Method == http.MethodGet && look.Serve(w, strings.TrimPrefix(r.URL.Path, "/static/")):
	case r.Method == http.MethodGet && r.URL.Path == "/state.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(agent.pageState())
	case r.Method == http.MethodGet && r.URL.Path == "/cards.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(append([]string{}, FindCards()...))
	case r.Method == http.MethodGet && r.URL.Path == "/network.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(agent.LookForNetworkCameras(r.Context()))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/look/"):
		picture, err := agent.Look(r.Context(), strings.TrimPrefix(r.URL.Path, "/look/"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(picture)
	case r.Method == http.MethodPost && r.URL.Path == "/do":
		// Browsers cannot send this type to another site without asking first.
		var asked asked
		if r.Header.Get("Content-Type") != "application/json" ||
			json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&asked) != nil {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		if err := agent.do(r.Context(), asked); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (agent *Agent) do(ctx context.Context, asked asked) error {
	switch {
	case asked.Found != nil:
		return agent.AddFoundCamera(ctx, asked.Found.Address, asked.Found.User, asked.Found.Password)
	case asked.Quit:
		// After the answer has gone out.
		time.AfterFunc(200*time.Millisecond, agent.Quit)
		return nil
	case asked.Card != nil:
		return agent.MakeCard(*asked.Card)
	case asked.Autostart != nil:
		if agent.SetAutostart == nil {
			return errors.New("this computer starts the cameras in its own way")
		}
		return agent.SetAutostart(*asked.Autostart)
	case asked.Receive != nil:
		// Without the permission this computer's own cameras still work, and the page offers it again.
		if err := agent.Change(func(settings *Settings) error {
			settings.Receive = *asked.Receive
			return nil
		}); err != nil || !*asked.Receive || agent.OpenFirewall == nil {
			return err
		}
		if err := agent.OpenFirewall(); err != nil {
			return errors.New("Windows' firewall was not opened for the cameras of other computers: " + err.Error())
		}
		agent.mutex.Lock()
		defer agent.mutex.Unlock()
		if agent.health.FirewallClosed {
			agent.health = Health{}
		}
		return nil
	case asked.SetUp != nil:
		return agent.Change(func(settings *Settings) error {
			settings.SetUp = true
			for i := range settings.Cameras {
				if use, listed := asked.SetUp[settings.Cameras[i].Name]; listed {
					settings.Cameras[i].On = use
					settings.Cameras[i].Allowed = settings.Cameras[i].Allowed || use
				}
			}
			return nil
		})
	case asked.Name != "" || asked.Rename != "":
		return agent.Change(func(settings *Settings) error { return settings.rename(asked) })
	case asked.AddPlugged != nil:
		return agent.Change(func(settings *Settings) error {
			settings.AddPlugged = *asked.AddPlugged
			return nil
		})
	case asked.To != nil:
		return agent.Change(func(settings *Settings) error { return settings.sendTo(*asked.To) })
	case asked.Pair != "":
		agent.mutex.Lock()
		found := agent.found
		agent.mutex.Unlock()
		return agent.Change(func(settings *Settings) error {
			for _, one := range found {
				if one.ID == asked.Pair {
					settings.Receiver, settings.ReceiverAt, settings.To = one, one.Address, nil
					return nil
				}
			}
			return errors.New("that computer does not answer any more")
		})
	}
	return agent.Do(asked.Command)
}

// MakeCard makes a card for a Raspberry Pi.
func (agent *Agent) MakeCard(card Card) error {
	if agent.PiFolder == "" {
		return errors.New("the folder pi with the files for a Raspberry Pi is missing beside galaxia-camera")
	}
	if !slices.Contains(FindCards(), card.Drive) {
		return errors.New("the card is not there any more")
	}
	card.Country, card.Timezone = "IL", "Asia/Jerusalem"
	if agent.Keys != nil {
		card.Keys = agent.Keys()
	}
	return card.Write(agent.PiFolder)
}

func (settings *Settings) sendTo(text string) error {
	settings.To = nil
	for _, one := range strings.Split(text, ",") {
		if one = strings.TrimSpace(one); one == "" {
			continue
		}
		host, _, err := net.SplitHostPort(WithPort(one))
		if err != nil || strings.ContainsAny(host, " /@?#") {
			return errors.New(one + " is not an address such as 10.0.100.20")
		}
		settings.To = append(settings.To, one)
	}
	return nil
}

func (settings *Settings) rename(asked asked) error {
	if asked.Rename != "" {
		camera := settings.camera(asked.Camera)
		if camera == nil || !ValidName(asked.Rename) {
			return errors.New("a name is 1-30 small letters, digits and dashes")
		}
		if other := settings.camera(asked.Rename); other != nil && other != camera {
			return errors.New("another camera here is called " + asked.Rename)
		}
		camera.Name = asked.Rename
		return nil
	}
	if !ValidName(asked.Name) || len(asked.Name) > 26 {
		return errors.New("a name is 1-26 small letters, digits and dashes")
	}
	// Cameras that were never used take the new name along; the others keep theirs, which their places hang on.
	settings.Name = asked.Name
	for i := range settings.Cameras {
		if !settings.Cameras[i].Allowed {
			settings.Cameras[i].Name = ""
		}
	}
	for i := range settings.Cameras {
		if settings.Cameras[i].Name == "" {
			settings.Cameras[i].Name = settings.freeName(settings.Name)
		}
	}
	return nil
}

// ServeAgent opens the setup page's port. It also keeps a second copy from starting on this computer.
func ServeAgent(agent *Agent, port string) (net.Listener, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: agent, ReadTimeout: 10 * time.Second, WriteTimeout: 3 * time.Minute}
	go func() { _ = server.Serve(listener) }()
	return listener, nil
}

// RotateLog opens a log file and keeps the one before it once it has grown to a megabyte.
func RotateLog(path string) (*os.File, error) {
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		_ = os.Remove(path + ".old")
		_ = os.Rename(path, path+".old")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}

// Code is this computer's, which the receiver's page shows too when it asks whether to let it in.
func (agent *Agent) Code() string { return agent.key.Code() }
