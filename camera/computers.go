package camera

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/guard"
	"io"
	"log"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// A computer that reports every two seconds is off after this long without a report.
const computerSilentAfter = 10 * time.Second

const maxComputers = 16

// computer is one computer with cameras, as its last Report told.
type computer struct {
	report   Report
	from     string
	lastSeen time.Time
	commands []Command
}

func (receiver *Receiver) isLive(computer *computer) bool {
	return receiver.now().Sub(computer.lastSeen) < computerSilentAfter
}

// takeReport learns from a computer how its cameras do, and answers with what people asked of it here.
func (receiver *Receiver) takeReport(w http.ResponseWriter, r *http.Request, from string) {
	// Browsers cannot send this type to another site without asking first, so a web page cannot report.
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "not a report", http.StatusUnsupportedMediaType)
		return
	}
	var report Report
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil || json.Unmarshal(body, &report) != nil || report.ID == "" ||
		len(report.ID) > 64 || len(report.Name) > 100 || len(report.Cameras) > maxCameras {
		http.Error(w, "not a report this can use", http.StatusBadRequest)
		return
	}
	names := []string{}
	for _, camera := range report.Cameras {
		names = append(names, camera.Name)
		if !ValidName(camera.Name) || len(camera.Problem) > 1000 || len(camera.Device) > 500 {
			http.Error(w, "not a report this can use", http.StatusBadRequest)
			return
		}
	}
	if !receiver.admit(w, r, from, body, &report, names...) {
		return
	}
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	_, hasKey := receiver.trusted[report.ID]
	open := !hasKey && !isThisComputer(from)
	known := receiver.computers[report.ID]
	if known == nil {
		if len(receiver.computers) >= maxComputers {
			http.Error(w, "too many computers", http.StatusConflict)
			return
		}
		known = &computer{}
		receiver.computers[report.ID] = known
		log.Printf("%s at %s reports its cameras", report.Name, from)
	}
	known.report, known.from, known.lastSeen = report, from, receiver.now()
	changed := false
	listed := map[string]bool{}
	for _, command := range known.commands {
		// It leaves with this answer, so it must not come back with this report.
		listed[command.Camera] = command.Remove
	}
	for _, camera := range report.Cameras {
		if listed[camera.Name] {
			continue
		}
		listed[camera.Name] = true
		one := receiver.feeds[camera.Name]
		if one == nil {
			if len(receiver.feeds) >= maxCameras {
				continue
			}
			one = &feed{Name: camera.Name, open: open}
			receiver.feeds[camera.Name] = one
		}
		// Without a key nobody gets the name of a camera that has one, nor of one on this computer.
		if open && !one.open {
			continue
		}
		// Another computer's camera of the same name keeps it while its computer is there.
		if other := receiver.computers[one.computerID]; other != nil && one.computerID != report.ID &&
			receiver.isLive(other) {
			continue
		}
		if one.computerID != "" && one.computerID != report.ID {
			one.Check = "It is on another computer now, " + report.Name + "."
			one.movedAt = time.Time{}
		}
		if camera.MovedAt.After(one.movedAt) {
			one.movedAt = camera.MovedAt
			one.Check = "It was plugged in at another place on " + report.Name + "."
			changed = true
		}
		changed = changed || one.computerID != report.ID || one.Kind != camera.Kind || one.Device != camera.Device ||
			(one.reported.State == StateOff) != (camera.State == StateOff) || one.open != open
		one.open = open
		one.computerID, one.Computer = report.ID, report.Name
		one.Kind, one.Device = camera.Kind, camera.Device
		one.reported = camera.SenderState
		one.Locked, one.CanLock = camera.Locked, camera.CanLock
		// What was still on its way when it was turned off can take a moment.
		if camera.State == StateOff && one.Live && known.lastSeen.Sub(one.LastSeen) > 2*time.Second {
			receiver.dark(one)
		}
	}
	// What the computer no longer has, such as a camera under its old name, is not missing but gone.
	for name, one := range receiver.feeds {
		if one.computerID == report.ID && !listed[name] && !one.Live {
			delete(receiver.feeds, name)
			changed = true
		}
	}
	if changed {
		receiver.saveKnown()
	}
	// Written out here, as the commands are gone from the list after this.
	commands := known.commands
	known.commands = nil
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"commands": commands})
}

// judge says what state a camera is in, from its pictures and its computer's reports. Call it with the lock.
func (receiver *Receiver) judge(one *feed) {
	state, problem := StateSilent, "Nothing is heard from this camera or its computer. Are they on, and on this network?"
	if one.Computer != "" {
		problem = "The computer " + one.Computer + " is not heard from. Is it on, and on this network?"
	}
	if one.Kind == KindPhone {
		problem = "The phone's page is closed, or the phone is asleep. Open the page on it again."
	}
	computer := receiver.computers[one.computerID]
	if computer != nil && receiver.isLive(computer) {
		state, problem = one.reported.State, one.reported.Problem
	} else if one.reported.State == StateOff {
		state, problem = StateOff, ""
	}
	switch {
	case one.Live && one.tooOld && state != StateOff:
		if state != StateStarting || problem == "" {
			problem = "Its newest picture is some seconds old. Its computer or the network has too much to do."
		}
		state = StateStarting
	case one.Live && state != StateOff:
		state, problem = StateLive, ""
	case !one.Live && state == StateLive:
		// It has begun, and its first picture is on the way.
		state = StateStarting
	}
	if one.State != state {
		one.State, one.Since = state, receiver.now()
	}
	one.Problem, one.Restarts = problem, one.reported.Restarts
}

type computerStatus struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	From        string    `json:"from"`
	LastSeen    time.Time `json:"last_seen"`
	Live        bool      `json:"live"`
	Problem     string    `json:"problem"`
	Version     string    `json:"version,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
}

func (receiver *Receiver) computerStatus() []computerStatus {
	result := []computerStatus{}
	for id, one := range receiver.computers {
		status := computerStatus{ID: id, Name: one.report.Name, From: one.from, LastSeen: one.lastSeen,
			Live: receiver.isLive(one), Problem: one.report.Health.Problem, Version: one.report.Version,
			Temperature: one.report.Health.Temperature}
		if !status.Live {
			status.Problem = "This computer is not heard from."
		} else if status.Problem == "" && receiver.version != "" && status.Version < receiver.version {
			status.Problem = "It runs an older camera program than the driver station PC. Put " +
				"the same on both."
		}
		result = append(result, status)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name+result[i].ID < result[j].Name+result[j].ID })
	return result
}

// known is what the receiver remembers when it is closed.
type known struct {
	ID      string        `json:"id"`
	Cameras []knownCamera `json:"cameras"`
	// Keys is true once there are keys. In a list from before, all cameras are open.
	Keys      bool      `json:"keys"`
	Computers []trusted `json:"computers"` // Those with a key.
}

type knownCamera struct {
	Name     string `json:"name"`
	Label    string `json:"label,omitempty"`
	Order    int    `json:"order,omitempty"`
	Kind     Kind   `json:"kind,omitempty"`
	Device   string `json:"device,omitempty"`
	Computer string `json:"computer,omitempty"`
	// ComputerID tells whose camera it is after a restart, before anything reported.
	ComputerID string `json:"computer_id,omitempty"`
	Off        bool   `json:"off,omitempty"`
	Open       bool   `json:"open,omitempty"` // Taken without a key.

	Check   string    `json:"check,omitempty"`
	Moved   bool      `json:"moved,omitempty"` // Check is from a comparison of pictures.
	MovedAt time.Time `json:"moved_at,omitzero"`
}

func (receiver *Receiver) knownPath() string {
	return filepath.Join(receiver.folder, "known-cameras.json")
}

func (receiver *Receiver) loadKnown() {
	var known known
	data, err := os.ReadFile(receiver.knownPath())
	if errors.Is(err, os.ErrNotExist) {
		known.Cameras = receiver.camerasFromBefore()
	} else if err == nil && json.Unmarshal(data, &known) != nil {
		log.Print("The list of known cameras could not be read, so a new one is begun.")
	}
	for _, one := range known.Computers {
		if len(one.Key) == ed25519.PublicKeySize {
			receiver.trusted[one.ID] = one
		}
	}
	if receiver.id = known.ID; receiver.id == "" {
		receiver.id = newID()
	}
	for _, one := range known.Cameras {
		if ValidName(one.Name) && len(receiver.feeds) < maxCameras {
			feed := &feed{Name: one.Name, Label: one.Label, Order: one.Order, Kind: one.Kind,
				Device: one.Device, Computer: one.Computer, computerID: one.ComputerID,
				Check: one.Check, movedAt: one.MovedAt, movedInPicture: one.Moved,
				open: one.Open || !known.Keys && one.Kind != KindPhone}
			if one.Off {
				feed.reported.State = StateOff
			}
			receiver.feeds[one.Name] = feed
		}
	}
	receiver.saveKnown()
}

// camerasFromBefore are those of the first camera program, which had no list of them but wrote its status. They are set
// up and have to go on working.
func (receiver *Receiver) camerasFromBefore() []knownCamera {
	var before struct {
		Cameras   []knownCamera   `json:"cameras"`
		Computers json.RawMessage `json:"computers"` // That program did not know any.
	}
	data, err := os.ReadFile(filepath.Join(receiver.folder, "status.json"))
	if err != nil || json.Unmarshal(data, &before) != nil || before.Computers != nil {
		return nil
	}
	cameras := []knownCamera{}
	for _, one := range before.Cameras {
		cameras = append(cameras, knownCamera{Name: one.Name})
	}
	return cameras
}

// saveKnown needs the lock.
func (receiver *Receiver) saveKnown() {
	known := known{ID: receiver.id, Keys: true, Computers: []trusted{}}
	for _, id := range slices.Sorted(maps.Keys(receiver.trusted)) {
		known.Computers = append(known.Computers, receiver.trusted[id])
	}
	for _, one := range receiver.sortedFeeds() {
		known.Cameras = append(known.Cameras, knownCamera{Name: one.Name, Label: one.Label, Order: one.Order,
			Kind: one.Kind, Device: one.Device, Computer: one.Computer, ComputerID: one.computerID,
			Off: one.reported.State == StateOff, Open: one.open, Check: one.Check, MovedAt: one.movedAt,
			Moved: one.movedInPicture})
	}
	data, err := json.MarshalIndent(known, "", "  ")
	if err == nil {
		err = keepFile(receiver.knownPath(), data)
	}
	if err != nil {
		log.Printf("Could not save the list of cameras: %v", err)
	}
}

func (receiver *Receiver) sortedFeeds() []*feed {
	feeds := []*feed{}
	for _, one := range receiver.feeds {
		feeds = append(feeds, one)
	}
	sort.Slice(feeds, func(i, j int) bool {
		// Those that nobody put in order come last, by name.
		a, b := feeds[i], feeds[j]
		if a.Order != b.Order {
			return a.Order != 0 && (b.Order == 0 || a.Order < b.Order)
		}
		return a.Name < b.Name
	})
	return feeds
}

// cameraList is /cameras.json, for other programs.
func (receiver *Receiver) cameraList() any {
	type listed struct {
		feed
		Picture  string `json:"picture"`
		VideoURL string `json:"video_url"`
		View     string `json:"view"`
	}
	status := receiver.status()
	cameras := []listed{}
	for _, one := range status.Cameras {
		cameras = append(cameras, listed{one, "/picture/" + one.Name, "/video/" + one.Name, "/view/" + one.Name})
	}
	return map[string]any{"version": 1, "time": status.Time, "cameras": cameras, "computers": status.Computers,
		"asking": status.Asking}
}

// change is what the page asks for.
type change struct {
	Label    *string `json:"label"`
	Order    *int    `json:"order"`
	On       *bool   `json:"on"`
	Restart  bool    `json:"restart"`
	Lock     *bool   `json:"lock"`     // Its exposure and focus.
	Checked  bool    `json:"checked"`  // A person looked: the camera sees what it should.
	Measured bool    `json:"measured"` // With Checked: its place has been measured anew, as it is now.
	URL      string  `json:"url"`
	Name     string  `json:"name"`
	Computer string  `json:"computer"` // The ID of the computer that should fetch a network camera.
}

var errNoComputer = errors.New("this camera's computer cannot be reached from here: it is off, or it runs an older " +
	"galaxia-camera")

// serveChanges is /api/cameras and /api/cameras/<name>, for this computer only.
func (receiver *Receiver) serveChanges(w http.ResponseWriter, r *http.Request) {
	// See takeReport. DELETE cannot come from another site either.
	var asked change
	if r.Method != http.MethodDelete {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "send JSON with POST", http.StatusUnsupportedMediaType)
			return
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&asked); err != nil {
			http.Error(w, "this is not JSON", http.StatusBadRequest)
			return
		}
	}
	name, _ := url.PathUnescape(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/cameras"), "/"))
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	var err error
	switch {
	case name == "" && r.Method == http.MethodPost:
		err = receiver.addNetworkCamera(asked)
	case receiver.feeds[name] == nil:
		http.Error(w, "there is no such camera", http.StatusNotFound)
		return
	case r.Method == http.MethodDelete:
		err = receiver.remove(name)
	default:
		err = receiver.change(receiver.feeds[name], asked)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeComputer lets a computer in that asks, POST with "let_in", or takes a computer's key back, DELETE. For this
// computer only.
func (receiver *Receiver) changeComputer(w http.ResponseWriter, r *http.Request, id string) {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	var err error
	if r.Method == http.MethodDelete {
		err = receiver.takeKeyBack(id)
	} else {
		var asked struct {
			LetIn *bool `json:"let_in"`
		}
		// See takeReport.
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "send JSON with POST", http.StatusUnsupportedMediaType)
			return
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&asked) != nil || asked.LetIn == nil {
			http.Error(w, "say whether to let it in", http.StatusBadRequest)
			return
		}
		err = receiver.answerAsking(id, *asked.LetIn)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (receiver *Receiver) tell(computerID string, command Command) error {
	computer := receiver.computers[computerID]
	if computer == nil || !receiver.isLive(computer) {
		return errNoComputer
	}
	computer.commands = append(computer.commands, command)
	return nil
}

func (receiver *Receiver) change(one *feed, asked change) error {
	if asked.On != nil || asked.Restart || asked.Lock != nil {
		if err := receiver.tell(one.computerID, Command{Camera: one.Name, On: asked.On, Restart: asked.Restart,
			Lock: asked.Lock}); err != nil {
			return err
		}
	}
	if asked.Label != nil {
		label := strings.TrimSpace(*asked.Label)
		if len([]rune(label)) > 60 {
			return errors.New("a label is at most 60 letters")
		}
		one.Label = label
	}
	if asked.Order != nil {
		one.Order = *asked.Order
	}
	if asked.Checked {
		if one.picture == nil {
			return errors.New("the camera gives no picture now, so nobody can see whether it is right")
		}
		if err := receiver.remember(one.Name, one.picture,
			asked.Measured || one.verdict == verdictMoved); err != nil {
			return err
		}
		one.Check, one.movedInPicture, one.verdicts = "", false, 0
	}
	receiver.saveKnown()
	return nil
}

// remove forgets a camera. One that still sends has to be taken away on its own computer too, or it would be back.
func (receiver *Receiver) remove(name string) error {
	one := receiver.feeds[name]
	if err := receiver.tell(one.computerID, Command{Camera: name, Remove: true}); err != nil && one.Live {
		return err
	}
	if one.video != nil {
		one.video.end()
	}
	_ = os.Remove(receiver.picturePath(name))
	_ = os.RemoveAll(filepath.Join(receiver.folder, "right-place", name))
	delete(receiver.feeds, name)
	receiver.saveKnown()
	return nil
}

func (receiver *Receiver) addNetworkCamera(asked change) error {
	if err := CheckNetworkAddress(asked.URL); err != nil {
		return err
	}
	if asked.Name != "" && !ValidName(asked.Name) {
		return errors.New("a name is 1-30 small letters, digits and dashes")
	}
	if asked.Name != "" && receiver.feeds[asked.Name] != nil {
		return errors.New("a camera is already called " + asked.Name)
	}
	id := asked.Computer
	if id == "" {
		// This computer itself, else any that is there.
		for _, own := range []bool{true, false} {
			for other, one := range receiver.computers {
				from, _ := netip.ParseAddr(one.from)
				if id == "" && receiver.isLive(one) && from.IsLoopback() == own {
					id = other
				}
			}
		}
	}
	if id == "" {
		return errors.New("no computer runs the camera program now, and one has to fetch the pictures")
	}
	return receiver.tell(id, Command{AddURL: asked.URL, Camera: asked.Name})
}

// viewerPaths are what other computers get when a person lets them look: what the cameras see now, and nothing that
// changes anything or shows what was before.
var viewerPaths = []string{"/cameras.json", "/status.json", "/picture/", "/video/", "/view/", "/live/", "/watch", "/static/",
	"/blur.json"}

// mayLook says whether a reader gets the pictures: this computer, and the computers that a person listed.
func (receiver *Receiver) mayLook(ip netip.Addr, host, path string) bool {
	if ip.IsLoopback() {
		return host == "localhost" || host == "127.0.0.1"
	}
	if !slices.ContainsFunc(viewerPaths, func(start string) bool { return strings.HasPrefix(path, start) }) {
		return false
	}
	// By its address and not by a name, which a page on the internet could point here.
	if _, err := netip.ParseAddr(host); err != nil {
		return false
	}
	for _, viewer := range receiver.Viewers {
		if viewer.Contains(ip) {
			return true
		}
	}
	// Those chosen on the field app's map, which galaxia-guard on this computer keeps in a file. It is short, and read each
	// time so that a change holds at once.
	return receiver.ViewersFile != "" && slices.Contains(guard.ReadViewers(receiver.ViewersFile), ip.String())
}

// ParseViewers reads addresses and networks with commas between, such as 10.0.100.5,10.0.100.128/25.
func ParseViewers(text string) ([]netip.Prefix, error) {
	viewers := []netip.Prefix{}
	for _, part := range strings.Split(text, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		if address, err := netip.ParseAddr(part); err == nil {
			viewers = append(viewers, netip.PrefixFrom(address, address.BitLen()))
			continue
		}
		network, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, errors.New(part + " is not an address such as 10.0.100.5")
		}
		viewers = append(viewers, network)
	}
	return viewers, nil
}
