// The field's cameras. The computer that collects their pictures (galaxia-camera, field-devices/camera) follows the
// match over the read API and reports here which cameras there are and what it recorded. The pictures stay on it; the
// newest one of a camera is passed on to the field's crew if somebody at that computer let the FMS look.

package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxCameraReportBytes = 1 << 20
	maxCameraReceivers   = 4
	maxReportedCameras   = 32
	maxReportedVideos    = 200
	maxReportedText      = 300
	maxReportedRobots    = 100
	cameraUserAgent      = "galaxia-camera"
	// A computer that has not reported for this long has its cameras shown as off.
	cameraReceiverSilent = 10 * time.Second
	// And after this long it is forgotten.
	cameraReceiverForgotten = 12 * time.Hour
	maxCameraPicture        = 8 << 20
	cameraOff               = "off" // The state of a camera that somebody turned off, which is not missed.
	cameraStarting          = "starting"
)

// What the cameras' computer reads all the time to follow the match, and where it reports.
var cameraPaths = []string{"/api/v1/cameras", "/api/v1/events", "/api/v1/game", "/api/v1/match",
	"/api/v1/match_logs", "/api/v1/time", "/api/v1/practice/runs", "/api/v1/robot",
	"/api/v1/robot/code/journal"}

var validCameraName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,29}$`)

// reportedCamera is one camera as its receiver knows it.
type reportedCamera struct {
	Name     string    `json:"name"`
	Label    string    `json:"label,omitempty"` // What people call it, when that is not its name.
	From     string    `json:"from"`            // The address of the computer it is plugged into.
	Computer string    `json:"computer,omitempty"`
	LastSeen time.Time `json:"last_seen"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Live     bool      `json:"live"`
	Video    bool      `json:"video"`
	State    string    `json:"state,omitempty"`
	Problem  string    `json:"problem,omitempty"`
	Warning  string    `json:"warning,omitempty"` // What does not go well though it is live, such as a late video.
	Check    string    `json:"check,omitempty"`   // Why somebody should look whether it still sees what it should.
}

func (camera *reportedCamera) missing() bool {
	return !camera.Live && camera.State != cameraOff
}

// title is what to call the camera to people.
func (camera *reportedCamera) title() string {
	if camera.Label != "" {
		return camera.Label
	}
	return camera.Name
}

// reportedRecording is one recording that is kept on the receiver.
type reportedRecording struct {
	Id      string    `json:"id"`
	Kind    string    `json:"kind"`
	Match   string    `json:"match"`
	MatchId int       `json:"matchId"`
	Started time.Time `json:"started"`
	Seconds float64   `json:"seconds"`
	GoingOn bool      `json:"goingOn"`
	Cameras []string  `json:"cameras"`
	Fouls   int       `json:"fouls"`
	// RobotLog says that the robots' match logs are kept beside the film, to be looked at together.
	RobotLog bool `json:"robotLog"`
	// RobotData says so of the values that the robot told of itself, and Robots are the ids of its recordings here.
	RobotData bool         `json:"robotData"`
	Robots    []string     `json:"robots,omitempty"`
	Run       int          `json:"run,omitempty"` // The practice run it is of.
	Kept      bool         `json:"kept"`          // Somebody marked it, so that it is never deleted by itself.
	Doglog    *reportedRun `json:"doglog,omitempty"`
}

// cameraReport is what a receiver sends every few seconds.
type cameraReport struct {
	Computer   string              `json:"computer"`
	Recorder   bool                `json:"recorder"` // It records matches.
	Recording  bool                `json:"recording"`
	Problem    string              `json:"problem"`
	UsedBytes  int64               `json:"usedBytes"`
	FreeBytes  int64               `json:"freeBytes"`
	ClockAhead float64             `json:"clockAhead"` // Seconds that this FMS's clock is ahead of the receiver's.
	Cameras    []reportedCamera    `json:"cameras"`
	Recordings []reportedRecording `json:"recordings"`
	Doglog     *reportedDoglog     `json:"doglog,omitempty"`
	Light      *cameraLight        `json:"light,omitempty"` // Nil from a camera program that has none.
}

// cameraReceiver is a receiver as the API shows it.
type cameraReceiver struct {
	cameraReport
	Address  string    `json:"address"`
	LastSeen time.Time `json:"lastSeen"`
	Live     bool      `json:"live"`
	silent   bool      // Its cameras were told to be gone since it reports no more.
	Here     bool      `json:"here"` // Whoever asks is on this computer, the only one that can show the pictures.
}

// camerasView is everything about the cameras, for pages and programs.
type camerasView struct {
	Receivers []cameraReceiver `json:"receivers"`
	Total     int              `json:"total"` // Cameras that should be there.
	Live      int              `json:"live"`
	Recording bool             `json:"recording"`
	Problems  []string         `json:"problems"` // What is wrong, in sentences.
}

// cameraReports holds the last report of each receiver, by its address.
type cameraReports struct {
	mutex     sync.Mutex
	receivers map[string]*cameraReceiver
	now       func() time.Time
}

func (reports *cameraReports) time() time.Time {
	if reports.now != nil {
		return reports.now()
	}
	return time.Now()
}

func shorten(text *string) {
	if letters := []rune(*text); len(letters) > maxReportedText {
		*text = string(letters[:maxReportedText])
	}
}

// check refuses a report that no receiver would send, and cuts texts that are too long.
func (report *cameraReport) check() error {
	if len(report.Cameras) > maxReportedCameras || len(report.Recordings) > maxReportedVideos {
		return fmt.Errorf("at most %d cameras and %d recordings", maxReportedCameras, maxReportedVideos)
	}
	shorten(&report.Computer)
	shorten(&report.Problem)
	report.checkDoglog()
	for i := range report.Cameras {
		camera := &report.Cameras[i]
		if !validCameraName.MatchString(camera.Name) {
			return fmt.Errorf("a camera's name is 1-30 small letters, digits and dashes")
		}
		if net.ParseIP(camera.From) == nil {
			camera.From = ""
		}
		for _, text := range []*string{&camera.Label, &camera.Computer, &camera.State, &camera.Problem, &camera.Warning,
			&camera.Check} {
			shorten(text)
		}
	}
	for i := range report.Recordings {
		recording := &report.Recordings[i]
		if len(recording.Cameras) > maxReportedCameras {
			return fmt.Errorf("at most %d cameras in a recording", maxReportedCameras)
		}
		for _, name := range recording.Cameras {
			if !validCameraName.MatchString(name) {
				return fmt.Errorf("a camera's name is 1-30 small letters, digits and dashes")
			}
		}
		if len(recording.Robots) > maxReportedRobots {
			return fmt.Errorf("at most %d recordings of the robot in one of the cameras", maxReportedRobots)
		}
		for j := range recording.Robots {
			shorten(&recording.Robots[j])
		}
		if recording.Cameras == nil {
			recording.Cameras = []string{}
		}
		for _, text := range []*string{&recording.Id, &recording.Kind, &recording.Match} {
			shorten(text)
		}
	}
	report.Light.check()
	if report.Cameras == nil {
		report.Cameras = []reportedCamera{}
	}
	if report.Recordings == nil {
		report.Recordings = []reportedRecording{}
	}
	return nil
}

// cameraEvent is a camera that went away or came back, for the event bus.
type cameraEvent struct {
	Camera  string `json:"camera"`
	Label   string `json:"label"`
	Live    bool   `json:"live"`
	Problem string `json:"problem"`
}

// take keeps a report, and returns which cameras went away or came back since the last one.
func (reports *cameraReports) take(address string, report cameraReport) ([]cameraEvent, error) {
	if err := report.check(); err != nil {
		return nil, err
	}
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	now := reports.time()
	for other, receiver := range reports.receivers {
		if now.Sub(receiver.LastSeen) > cameraReceiverForgotten {
			delete(reports.receivers, other)
		}
	}
	previous := reports.receivers[address]
	if previous == nil && len(reports.receivers) >= maxCameraReceivers {
		return nil, fmt.Errorf("at most %d computers can report cameras", maxCameraReceivers)
	}
	var events []cameraEvent
	if previous != nil {
		was := map[string]reportedCamera{}
		for _, camera := range previous.Cameras {
			was[camera.Name] = camera
		}
		for _, camera := range report.Cameras {
			before, known := was[camera.Name]
			gone := before.missing() || previous.silent && before.State != cameraOff
			if known && gone != camera.missing() {
				events = append(events, cameraEvent{
					Camera: camera.Name, Label: camera.title(), Live: camera.Live, Problem: camera.Problem,
				})
			}
		}
	}
	if reports.receivers == nil {
		reports.receivers = map[string]*cameraReceiver{}
	}
	reports.receivers[address] = &cameraReceiver{cameraReport: report, Address: address, LastSeen: now}
	return events, nil
}

// fallSilent gives the cameras that went away because the computer at the address has not reported for too long, once.
func (reports *cameraReports) fallSilent(address string) []cameraEvent {
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	receiver := reports.receivers[address]
	if receiver == nil || receiver.silent || reports.time().Sub(receiver.LastSeen) < cameraReceiverSilent {
		return nil
	}
	receiver.silent = true
	var events []cameraEvent
	for _, camera := range receiver.Cameras {
		// One that was missing before has been told.
		if camera.State != cameraOff && !camera.missing() {
			events = append(events, cameraEvent{
				Camera: camera.Name, Label: camera.title(), Problem: receiver.silence(),
			})
		}
	}
	return events
}

// view is the cameras as somebody at the address sees them.
func (reports *cameraReports) view(viewer string) camerasView {
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	now := reports.time()
	view := camerasView{Receivers: []cameraReceiver{}, Problems: []string{}}
	for _, known := range reports.receivers {
		receiver := *known
		receiver.Live = now.Sub(receiver.LastSeen) <= cameraReceiverSilent
		receiver.Here = receiver.Address == viewer || isLoopback(receiver.Address) && isLoopback(viewer)
		receiver.Cameras = append([]reportedCamera{}, receiver.Cameras...)
		receiver.Recording = receiver.Recording && receiver.Live
		view.Recording = view.Recording || receiver.Recording
		if !receiver.Live {
			view.Problems = append(view.Problems, receiver.silence())
		} else if receiver.Problem != "" {
			view.Problems = append(view.Problems, receiver.Problem)
		}
		for i := range receiver.Cameras {
			camera := &receiver.Cameras[i]
			if !receiver.Live {
				camera.Live, camera.Video = false, false
			}
			if camera.State == cameraOff && !camera.Live {
				continue
			}
			view.Total++
			if camera.Live {
				view.Live++
				if camera.Check != "" {
					view.Problems = append(view.Problems,
						fmt.Sprintf("Check what the camera %s sees: %s", camera.title(), camera.Check))
				}
				if camera.Warning != "" {
					view.Problems = append(view.Problems, fmt.Sprintf("The camera %s: %s", camera.title(), camera.Warning))
				}
			} else if receiver.Live {
				problem := fmt.Sprintf("The camera %s is off.", camera.title())
				if camera.State == cameraStarting {
					// It is there, but what it shows is not now, such as while it falls behind or is started again.
					problem = fmt.Sprintf("The camera %s is not live now.", camera.title())
				}
				if camera.Problem != "" {
					problem = strings.TrimSuffix(problem, ".") + ": " + camera.Problem
				}
				view.Problems = append(view.Problems, problem)
			}
		}
		view.Receivers = append(view.Receivers, receiver)
	}
	sort.Slice(view.Receivers, func(i, j int) bool { return view.Receivers[i].Address < view.Receivers[j].Address })
	sort.Strings(view.Problems)
	return view
}

// record says whether a computer that records matches has its cameras here now.
func (reports *cameraReports) record() bool {
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	for _, receiver := range reports.receivers {
		if receiver.Recorder && reports.time().Sub(receiver.LastSeen) <= cameraReceiverSilent {
			return true
		}
	}
	return false
}

// asksForCameras says whether a request is one of those that the cameras' computer makes all the time.
func asksForCameras(r *http.Request) bool {
	return r.UserAgent() == cameraUserAgent &&
		(slices.Contains(cameraPaths, r.URL.Path) || strings.HasPrefix(r.URL.Path, "/api/v1/robot/recordings"))
}

// recordingOf finds the recording of the match that ran at a time.
func (reports *cameraReports) recordingOf(started time.Time) (reportedRecording, bool) {
	reports.mutex.Lock()
	defer reports.mutex.Unlock()
	for _, receiver := range reports.receivers {
		for _, recording := range receiver.Recordings {
			// The time in a log's name has no parts of a second.
			end := recording.Started.Add(time.Duration(recording.Seconds * float64(time.Second)))
			if recording.Kind == "match" && !started.Before(recording.Started.Add(-time.Second)) && started.Before(end) {
				return recording, true
			}
		}
	}
	return reportedRecording{}, false
}

func (receiver *cameraReceiver) name() string {
	if receiver.Computer != "" {
		return receiver.Computer
	}
	return receiver.Address
}

// silence is what to say when the computer reports no more.
func (receiver *cameraReceiver) silence() string {
	return fmt.Sprintf("The camera program on %s does not report any more.", receiver.name())
}

// addCameraRoutes registers the page of the cameras.
func (web *Web) addCameraRoutes(mux *routeMux) {
	mux.HandleFunc("GET /cameras", web.camerasPageHandler)
}

func (web *Web) apiCamerasHandler(w http.ResponseWriter, r *http.Request) {
	w = streamResponse(w) // The arena loop need not wait: nothing here is the arena's.
	writeJson(w, http.StatusOK, web.cameras.view(clientAddress(r)))
}

// apiCameraReportHandler takes a receiver's report. It needs no more than the right to read: a report changes nothing
// but what is shown about the cameras, and the receiver reads the match with the same token.
func (web *Web) apiCameraReportHandler(w http.ResponseWriter, r *http.Request) {
	// It comes all the time, also during a match, and must not keep the arena loop waiting. Only the reports, which have
	// a lock of their own, and the event bus are used here.
	w = streamResponse(w)
	// A page of another site cannot send this type without being allowed to first.
	if r.Header.Get("Content-Type") != "application/json" {
		writeJsonError(w, http.StatusUnsupportedMediaType, "send application/json")
		return
	}
	var report cameraReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCameraReportBytes)).Decode(&report); err != nil {
		writeJsonError(w, http.StatusBadRequest, "the report could not be read: "+err.Error())
		return
	}
	address := clientAddress(r)
	events, err := web.cameras.take(address, report)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	web.publishCameras(events)
	// Nobody may be looking when the reports end, so each one makes sure that this is noticed.
	time.AfterFunc(cameraReceiverSilent, func() { web.publishCameras(web.cameras.fallSilent(address)) })
	w.WriteHeader(http.StatusNoContent)
}

func (web *Web) publishCameras(events []cameraEvent) {
	for _, event := range events {
		kind := "camera.offline"
		if event.Live {
			kind = "camera.online"
		}
		web.arena.Bus.Publish(kind, event)
	}
}

func (web *Web) camerasPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userCanRead(w, r) {
		return
	}
	template, err := web.parseFiles("templates/cameras.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct{ *model.EventSettings }{web.arena.EventSettings}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// cameraPort is where a receiver shows its pictures (camera.DefaultPort); tests put their own here.
var cameraPort = "8791"

var cameraClient = &http.Client{
	Timeout: 4 * time.Second,
	// Never through a proxy set for the internet, and only to the receiver itself.
	Transport:     &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var errCameraRefused = errors.New("the camera computer does not let the FMS look at its pictures: add the address of " +
	"the FMS's computer to its viewers (see field-devices/camera/README.md)")

// has says whether the receiver at the address reported the camera as live.
func (reports *cameraReports) has(address, name string) bool {
	for _, receiver := range reports.view("").Receivers {
		if receiver.Address == address {
			return slices.ContainsFunc(receiver.Cameras, func(one reportedCamera) bool {
				return one.Name == name && one.Live
			})
		}
	}
	return false
}

// cameraPictureHandler passes on the newest picture of one camera. It asks only computers that reported that camera,
// so that nobody can make the FMS fetch something else.
func (web *Web) cameraPictureHandler(w http.ResponseWriter, r *http.Request) {
	// Also while no logins are needed: whoever sees people has to be somebody known.
	if who := web.requestIdentity(r); who == nil || who.byAddress {
		writeJsonError(w, http.StatusUnauthorized, "sign in first")
		return
	}
	w = streamResponse(w)
	address, name := r.PathValue("address"), r.PathValue("name")
	if !validCameraName.MatchString(name) || !web.cameras.has(address, name) {
		writeJsonError(w, http.StatusNotFound, "no such camera is live")
		return
	}
	picture, err := fetchCameraPicture(r, address, name)
	if err != nil {
		writeJsonError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(picture)
}

func fetchCameraPicture(r *http.Request, address, name string) ([]byte, error) {
	if isLoopback(address) {
		address = "127.0.0.1" // The only way that a receiver takes its own computer's requests.
	}
	request, err := http.NewRequestWithContext(
		r.Context(), http.MethodGet, "http://"+net.JoinHostPort(address, cameraPort)+"/picture/"+name, nil,
	)
	if err != nil {
		return nil, err
	}
	response, err := cameraClient.Do(request)
	if err != nil {
		return nil, errors.New("the camera computer does not answer")
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusForbidden:
		return nil, errCameraRefused
	case response.StatusCode != http.StatusOK:
		return nil, errors.New("the camera has no picture now")
	}
	picture, err := io.ReadAll(io.LimitReader(response.Body, maxCameraPicture))
	if err != nil || http.DetectContentType(picture) != "image/jpeg" {
		return nil, errors.New("the camera computer did not send a picture")
	}
	return picture, nil
}
