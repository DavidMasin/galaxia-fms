// Package camera carries still pictures from USB cameras around the field to one computer, which keeps the newest
// ones in a folder. Each camera's computer sends (Sender), so only the receiving computer needs an address the others
// know and a port let through its firewall.
package camera

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/load"
	"image/jpeg"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultPort is the receiver's port.
	DefaultPort = 8791

	maxPictureBytes = 4 << 20
	maxPictureSide  = 4096
	maxCameras      = 16
	// A camera silent for this long is off: its newest picture is deleted so nobody takes it for the field now. One
	// that works sends every second.
	staleAfter = 6 * time.Second
	// Pictures of the last two minutes are kept, to look back at what just happened.
	keepHistory = 2 * time.Minute
	// One picture a second goes to the folder, however many come. A little under a second, so that a camera that
	// sends one a second does not miss every other one.
	saveEvery = 900 * time.Millisecond

	nameTaken = "another camera already has this name"
	// These too are known to the computers with cameras, by their words.
	tooManyCameras   = "too many cameras"
	notSaved         = "could not save the picture"
	onlyFromTheField = "only from the field's own network"
)

//go:embed page.html
var page []byte

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,29}$`)

type feed struct {
	Name     string    `json:"name"`
	Label    string    `json:"label"` // What people call it; its name stays, as its measured place hangs on it.
	Order    int       `json:"order"` // Among the others, from 1; 0 where nobody chose.
	From     string    `json:"from"`
	LastSeen time.Time `json:"last_seen"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Live     bool      `json:"live"`
	Video    bool      `json:"video"`
	State    string    `json:"state"`
	Problem  string    `json:"problem"` // One sentence that a person can act on.
	Since    time.Time `json:"since"`   // When State last changed.
	Restarts int       `json:"restarts"`
	Kbps     int       `json:"kbps"` // What it takes of the network, evened out over a few seconds.
	// LateMS is how long after it was taken a picture of the video comes here, in milliseconds, without what the camera
	// itself needs before its computer has the picture. While no video comes it is how old the newest single picture is,
	// at least. 0 for a camera that is not live. See lateness.
	LateMS int `json:"late_ms"`
	// VideoZero is when the picture with the time 0 in the video was taken, by this computer's clock and with the same
	// exception: for each picture, VideoZero and its time in the video give when it was taken.
	VideoZero time.Time `json:"video_zero,omitzero"`
	// Warning is one sentence about a live camera that does not work as well as it should.
	Warning  string `json:"warning"`
	Kind     Kind   `json:"kind"`     // Empty for a camera that sends without reporting.
	Device   string `json:"device"`   // The camera's model.
	Computer string `json:"computer"` // The name of the computer it is on.
	Locked   bool   `json:"locked"`   // Its exposure and focus stay as they were chosen.
	CanLock  bool   `json:"can_lock"`
	// Check is why a person should look whether the camera still sees what it saw when its place was measured. Empty when
	// there is no reason, or once a person has looked.
	Check string `json:"check"`

	// Key is how its pictures are known to be its own, see keyOf.
	Key        string `json:"key"`
	ComputerID string `json:"computer_id"`

	open       bool // Taken without a key, as it was there before there were keys.
	computerID string
	movedAt    time.Time // When its computer last found it on another port, as far as it is known here.
	reported   SenderState

	verdict        verdict // What the last comparison said (see moved.go), and how many in a row said so.
	verdicts       int
	movedInPicture bool // Check is from a comparison.

	video   *videoStream
	clock   lateness
	lateFor int  // Seconds that its video has been late, or the other way round while there is a warning.
	tooOld  bool // Its newest picture is so late that it does not show the field now. It is not said to be live then.
	bytes   int  // That came since the last tidy.
	picture []byte
	saved   time.Time
}

// Receiver takes in the cameras' pictures over HTTP and keeps them in a folder:
//
//	camera-<name>.jpg             the newest picture, only while the camera is live
//	history/camera-<name>/        the last two minutes
//	status.json                   each camera, and when its last picture came
//	known-cameras.json            the cameras there were, so that a missing one is noticed after a restart too
//	right-place/<name>/*.png      small grey pictures of what the camera should see, in several lights, to notice when it moves
//	aim/                          where the cameras are, and how they were turned (see aim.go)
type Receiver struct {
	Recorder *Recorder         // nil: nothing is recorded.
	Fms      *FmsFollower      // nil: no FMS is followed.
	Practice *PracticeFollower // nil: the practice timer is not followed.
	Tracker  *Tracker          // nil: there is no field in 3D.
	Watch    *Watch            // Says whether all of it works; see watch.go.

	Viewers     []netip.Prefix // Who may look besides this computer.
	ViewersFile string         // More of them, from the field app; see guard.ViewersPath. "" for none.
	phones      *Phones        // Nil where no phone can be a camera.

	folder    string
	id        string
	version   string
	now       func() time.Time
	mutex     sync.Mutex
	feeds     map[string]*feed
	computers map[string]*computer

	trusted    map[string]trusted // By the computer's ID.
	asking     map[string]*asking
	notNow     map[string]bool // Those in asking that a person did not want.
	challenges challenges

	followAddress string
	doglog        doglogPage

	aimMutex sync.Mutex       // Around what follows, and never held while waiting for mutex.
	places   map[string]place // Nil until it is read.
	aims     map[string]*aimed
	aimAsked time.Time // When a page last asked.
}

// ID tells this receiver apart from others, whatever its address is.
func (receiver *Receiver) ID() string { return receiver.id }

// NewReceiver empties what an earlier run left in the folder, so old pictures are never taken for new ones.
func NewReceiver(folder string) (*Receiver, error) {
	receiver := &Receiver{folder: folder, version: Version(), now: time.Now, feeds: map[string]*feed{},
		computers: map[string]*computer{}, aims: map[string]*aimed{}, followAddress: DefaultFollowAddress,
		trusted: map[string]trusted{}, asking: map[string]*asking{}, notNow: map[string]bool{}}
	if err := os.MkdirAll(filepath.Join(folder, "history"), 0o755); err != nil {
		return nil, err
	}
	receiver.Watch = newWatch(receiver)
	receiver.Clear()
	receiver.loadKnown()
	return receiver, receiver.writeStatus()
}

// Clear deletes the pictures in the folder. It touches only files named as the receiver names them.
func (receiver *Receiver) Clear() {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	pictures, _ := filepath.Glob(filepath.Join(receiver.folder, "camera-*.jpg"))
	history, _ := filepath.Glob(filepath.Join(receiver.folder, "history", "camera-*", "*.jpg"))
	for _, path := range append(pictures, history...) {
		_ = os.Remove(path)
	}
}

// Run marks silent cameras as off and deletes old pictures until stop is closed.
func (receiver *Receiver) Run(stop <-chan struct{}) {
	go receiver.watchPlaces(stop)
	go receiver.watchAims(stop)
	go receiver.Watch.run(stop)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			receiver.tidy()
		}
	}
}

// tidy is called once a second.
func (receiver *Receiver) tidy() {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	now := receiver.now()
	for _, feed := range receiver.feeds {
		feed.Kbps = (feed.Kbps*3 + feed.bytes*8/1000) / 4
		feed.bytes = 0
		feed.LateMS, feed.VideoZero = int(feed.late(now).Milliseconds()), time.Time{}
		if feed.Video && !feed.clock.zero.IsZero() {
			// This way it is right also after this computer's clock was set.
			feed.VideoZero = now.Add(-now.Sub(feed.clock.zero) - leastLate)
		}
		feed.tooOld = feed.LateMS > int(tooFarBehind.Milliseconds()) || feed.tooOld && feed.LateMS > 1500
		feed.warnWhenLate()
		if feed.Live && now.Sub(feed.LastSeen) > staleAfter {
			receiver.dark(feed)
			log.Printf("%s: no pictures any more", feed.Name)
		}
	}
	history, _ := filepath.Glob(filepath.Join(receiver.folder, "history", "camera-*", "*.jpg"))
	for _, path := range history {
		if info, err := os.Stat(path); err == nil && now.Sub(info.ModTime()) > keepHistory {
			_ = os.Remove(path)
		}
	}
	if err := receiver.writeStatus(); err != nil {
		log.Printf("Could not write the status: %v", err)
	}
}

// late is how old the newest picture is, whichever way it came.
func (feed *feed) late(now time.Time) time.Duration {
	if !feed.Live {
		return 0
	}
	clock := &feed.clock
	if feed.Video && !clock.zero.IsZero() {
		// When nothing comes, what comes next is late by at least that.
		return leastLate + max(clock.late, now.Sub(clock.zero)-clock.newest-time.Second/10)
	}
	late := leastLate + now.Sub(feed.LastSeen)
	if feed.LastSeen.Sub(clock.at) < 10*time.Second {
		// The video just broke off. The single pictures come from the same program, so they were as late.
		late += max(clock.late, clock.at.Sub(clock.zero)-clock.newest)
	}
	return late
}

// warnWhenLate says it when a video is late for some seconds, and stops saying it when it has been well for as long.
// Nothing gets another quality because of it: the follow program measures in these pictures.
func (feed *feed) warnWhenLate() {
	const tooLate, wellAgain, seconds = 700, 400, 5
	if feed.LateMS == 0 {
		feed.Warning, feed.lateFor = "", 0
		return
	}
	late := feed.LateMS
	if !feed.Video {
		late -= 1000 // The single pictures come once a second.
	}
	if (feed.Warning == "") == (late > tooLate) && (feed.Warning == "" || late < wellAgain) {
		feed.lateFor++
	} else {
		feed.lateFor = 0
	}
	if feed.lateFor < seconds {
		if feed.Warning != "" {
			feed.Warning = lateWarning(feed.LateMS)
		}
		return
	}
	if feed.lateFor = 0; feed.Warning == "" {
		feed.Warning = lateWarning(feed.LateMS)
		log.Printf("%s: %s", feed.Name, feed.Warning)
	} else {
		feed.Warning = ""
	}
}

func lateWarning(milliseconds int) string {
	return fmt.Sprintf("Its video comes %.1f seconds late. The network is full, or its computer has too much to do.",
		float64(milliseconds)/1000)
}

// dark takes away the newest picture of a camera that gives none now.
func (receiver *Receiver) dark(feed *feed) {
	feed.Live = false
	feed.picture = nil
	_ = os.Remove(receiver.picturePath(feed.Name))
}

func (receiver *Receiver) picturePath(name string) string {
	return filepath.Join(receiver.folder, "camera-"+name+".jpg")
}

// ServeHTTP takes pictures from the field's computers. Only this computer can look at them.
func (receiver *Receiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		http.Error(w, "unknown sender", http.StatusForbidden)
		return
	}
	ip := address.Addr().Unmap()
	takes := map[string]func(http.ResponseWriter, *http.Request, string){"/picture": receiver.takeOwnPicture,
		"/video": receiver.takeVideo, "/computer": receiver.takeReport}
	if take := takes[r.URL.Path]; take != nil && r.Method == http.MethodPost {
		if !ip.IsLoopback() && !ip.IsPrivate() {
			http.Error(w, onlyFromTheField, http.StatusForbidden)
			return
		}
		take(w, r, ip.String())
		return
	}
	// A page on the internet that points its own name at 127.0.0.1 must not get the pictures either.
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil || !receiver.mayLook(ip, host, r.URL.Path) {
		http.Error(w, "the pictures can only be seen on the computer that receives them", http.StatusForbidden)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		if !ip.IsLoopback() {
			http.Error(w, "the cameras can only be changed on the computer that receives them", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/api/aim" {
			receiver.takePlaces(w, r)
			return
		}
		if id, ok := strings.CutPrefix(r.URL.Path, "/api/computers/"); ok {
			receiver.changeComputer(w, r, id)
			return
		}
		receiver.serveChanges(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if receiver.serveView(w, r) || receiver.serveBlur(w, r) {
		return
	}
	switch {
	case r.URL.Path == "/fms.json" && receiver.Fms != nil:
		state := receiver.Fms.State()
		if receiver.Practice != nil {
			receiver.Practice.show(&state)
		}
		answerJson(w, http.StatusOK, state)
	case r.URL.Path == "/rec-light.json" && ip.IsLoopback():
		receiver.Watch.serve(w)
	case r.URL.Path == "/fms/events" && receiver.Fms != nil && ip.IsLoopback():
		receiver.Fms.passEvents(w, r)
	case receiver.Recorder != nil && strings.HasPrefix(r.URL.Path, "/doglog"):
		receiver.doglog.serve(w, r, receiver.Recorder.folder)
	case receiver.Recorder != nil && (r.URL.Path == "/recordings.json" || strings.HasPrefix(r.URL.Path, "/recordings/")):
		receiver.Recorder.ServeHTTP(w, r)
	case r.URL.Path == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	case r.URL.Path == "/load.json" && ip.IsLoopback():
		load.ServeHTTP(w, r)
	case r.URL.Path == "/phone" && ip.IsLoopback():
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(phoneCodePage)
	case r.URL.Path == "/qrcode.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(qrCode)
	case r.URL.Path == "/phone.json" && ip.IsLoopback():
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(receiver.phoneAddresses())
	case r.URL.Path == "/aim.json" && ip.IsLoopback():
		receiver.showAims(w)
	case r.URL.Path == "/status.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(receiver.status())
	case r.URL.Path == "/cameras.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(receiver.cameraList())
	case strings.HasPrefix(r.URL.Path, "/picture/"):
		receiver.mutex.Lock()
		var picture []byte
		if feed := receiver.feeds[strings.TrimPrefix(r.URL.Path, "/picture/")]; feed != nil {
			picture = feed.picture
		}
		receiver.mutex.Unlock()
		if picture == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(picture)
	case strings.HasPrefix(r.URL.Path, "/video/"):
		receiver.showVideo(w, strings.TrimPrefix(r.URL.Path, "/video/"))
	default:
		http.NotFound(w, r)
	}
}

// deadlineReader gives up on a sender that has gone quiet, where the server's own time limit is for whole requests.
type deadlineReader struct {
	io.Reader
	control *http.ResponseController
}

func (reader deadlineReader) Read(data []byte) (int, error) {
	_ = reader.control.SetReadDeadline(time.Now().Add(staleAfter))
	return reader.Reader.Read(data)
}

// takeVideo passes on a camera's live video for as long as it comes. The camera's pictures come first: they are what
// says that the camera is there, and from which computer.
func (receiver *Receiver) takeVideo(w http.ResponseWriter, r *http.Request, from string) {
	if r.Header.Get("Content-Type") != "video/mp4" {
		http.Error(w, "not a video", http.StatusUnsupportedMediaType)
		return
	}
	if !receiver.admit(w, r, from, nil, nil, r.URL.Query().Get("name")) {
		return
	}
	err := receiver.passVideo(r.URL.Query().Get("name"), from, deadlineReader{r.Body, http.NewResponseController(w)})
	switch {
	case errors.Is(err, errPicturesFirst):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, "the video stopped", http.StatusBadRequest)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

var errPicturesFirst = errors.New("this camera's pictures come first")

type countingReader struct {
	io.Reader
	count func(int)
}

func (reader countingReader) Read(data []byte) (int, error) {
	count, err := reader.Reader.Read(data)
	reader.count(count)
	return count, err
}

func (receiver *Receiver) passVideo(name, from string, source io.Reader) error {
	stream := newVideoStream()
	times := pictureTimes{}
	receiver.mutex.Lock()
	current := receiver.feeds[name]
	if current == nil || !current.Live || current.From != from {
		receiver.mutex.Unlock()
		return errPicturesFirst
	}
	if current.video != nil {
		current.video.end()
	}
	current.video, current.Video = stream, true
	receiver.mutex.Unlock()
	stream.each = func(piece []byte) {
		if picture, ok := times.newest(piece); ok {
			receiver.mutex.Lock()
			current.clock.came(receiver.now(), picture)
			receiver.mutex.Unlock()
		}
	}
	if receiver.Recorder != nil {
		go receiver.Recorder.follow(current.Name, stream)
	}

	err := stream.readFrom(countingReader{source, func(count int) {
		receiver.mutex.Lock()
		current.bytes += count
		receiver.mutex.Unlock()
	}})
	stream.end()
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	if current.video == stream {
		current.video, current.Video = nil, false
	}
	return err
}

func (receiver *Receiver) showVideo(w http.ResponseWriter, name string) {
	stream := receiver.videoOf(name)
	if stream == nil {
		http.Error(w, "no video from this camera", http.StatusNotFound)
		return
	}
	pieces := stream.watch()
	defer stream.leave(pieces)
	control := http.NewResponseController(w)
	w.Header().Set("Content-Type", "video/mp4")
	for piece := range pieces {
		_ = control.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := w.Write(piece); err != nil {
			return
		}
		if err := control.Flush(); err != nil {
			return
		}
	}
}

// takeOwnPicture takes one from a computer with cameras. A phone has the key from its QR code instead.
func (receiver *Receiver) takeOwnPicture(w http.ResponseWriter, r *http.Request, from string) {
	receiver.takePictureIf(w, r, from, func(picture []byte) bool {
		return receiver.admit(w, r, from, picture, nil, r.URL.Query().Get("name"))
	})
}

func (receiver *Receiver) takePicture(w http.ResponseWriter, r *http.Request, from string) {
	receiver.takePictureIf(w, r, from, func([]byte) bool { return true })
}

func (receiver *Receiver) takePictureIf(w http.ResponseWriter, r *http.Request, from string, admit func([]byte) bool) {
	name := r.URL.Query().Get("name")
	if !validName.MatchString(name) {
		http.Error(w, "a camera's name is 1-30 small letters, digits and dashes", http.StatusBadRequest)
		return
	}
	// Browsers cannot send this type to another site without asking first, so a web page cannot post pictures.
	if r.Header.Get("Content-Type") != "image/jpeg" {
		http.Error(w, "not a JPEG", http.StatusUnsupportedMediaType)
		return
	}
	picture, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPictureBytes))
	if err != nil {
		http.Error(w, "the picture did not arrive whole", http.StatusBadRequest)
		return
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(picture))
	if err != nil || size.Width > maxPictureSide || size.Height > maxPictureSide {
		http.Error(w, "not a picture this can use", http.StatusBadRequest)
		return
	}
	if !admit(picture) {
		return
	}

	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	now := receiver.now()
	current := receiver.feeds[name]
	if current == nil {
		if len(receiver.feeds) >= maxCameras {
			http.Error(w, tooManyCameras, http.StatusConflict)
			return
		}
		current = &feed{Name: name}
		receiver.feeds[name] = current
		receiver.saveKnown()
	}
	if receiver.isTaken(current, from) {
		http.Error(w, nameTaken, http.StatusConflict)
		return
	}
	if !current.Live || now.Sub(current.saved) >= saveEvery {
		if err := receiver.save(name, now, picture); err != nil {
			log.Printf("%s: could not save the picture: %v", name, err)
			http.Error(w, notSaved, http.StatusInternalServerError)
			return
		}
		current.saved = now
	}
	if !current.Live {
		log.Printf("%s: pictures are coming in from %s (%d x %d)", name, from, size.Width, size.Height)
	}
	current.From, current.LastSeen, current.Live = from, now, true
	current.bytes += len(picture)
	current.Width, current.Height, current.picture = size.Width, size.Height, picture
	w.WriteHeader(http.StatusNoContent)
}

func (receiver *Receiver) save(name string, now time.Time, picture []byte) error {
	history := filepath.Join(receiver.folder, "history", "camera-"+name)
	if err := os.MkdirAll(history, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(history, now.Format("150405.000")+".jpg"), picture, 0o644); err != nil {
		return err
	}
	return replaceFile(receiver.picturePath(name), picture)
}

// replaceFile swaps the file in one step, so a reader never gets half a picture.
func replaceFile(path string, data []byte) error {
	if err := os.WriteFile(path+".new", data, 0o644); err != nil {
		return err
	}
	return moveOver(path)
}

// keepFile is replaceFile for what has to be there after a power cut: the old file goes only when the disk has the new one.
func keepFile(path string, data []byte) error {
	if err := writeThrough(path+".new", data); err != nil {
		return err
	}
	return moveOver(path)
}

func moveOver(path string) error {
	var err error
	// Windows refuses while someone is reading the old one.
	for range 5 {
		if err = os.Rename(path+".new", path); err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("replacing %s: %w", filepath.Base(path), err)
}

type status struct {
	Time      time.Time        `json:"time"`
	Cameras   []feed           `json:"cameras"`
	Computers []computerStatus `json:"computers"`
	Asking    []asking         `json:"asking"` // Computers that a person can let in.
}

func (receiver *Receiver) status() status {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	return receiver.statusLocked()
}

func (receiver *Receiver) statusLocked() status {
	result := status{Time: receiver.now(), Cameras: []feed{}, Computers: receiver.computerStatus(),
		Asking: receiver.askingList()}
	for _, feed := range receiver.sortedFeeds() {
		receiver.judge(feed)
		seen := *feed
		seen.Live = feed.Live && !feed.tooOld
		seen.Key, seen.ComputerID = receiver.keyOf(feed), feed.computerID
		result.Cameras = append(result.Cameras, seen)
	}
	return result
}

func (receiver *Receiver) writeStatus() error {
	data, err := json.MarshalIndent(receiver.statusLocked(), "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(receiver.folder, "status.json"), data)
}
