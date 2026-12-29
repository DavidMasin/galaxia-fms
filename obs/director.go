// The Director: it follows the match on the event bus and tells OBS what to do about it.

package obs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"strings"
	"sync"
	"time"
)

const (
	requestTimeout = 5 * time.Second
	dialTimeout    = 5 * time.Second
	readyTimeout   = 5 * time.Second
	maxRetry       = 30 * time.Second
	logLength      = 30
	busBuffer      = 256
	// What OBS answers StartRecord with while the last recording is still being written out.
	codeOutputRunning = 500
)

// The commands the OBS page can give.
const (
	CommandConnect        = "connect"
	CommandStartStream    = "startStream"
	CommandStopStream     = "stopStream"
	CommandStartRecording = "startRecording"
	CommandStopRecording  = "stopRecording"
)

// Settings say how the FMS uses OBS. They are kept in the event settings.
type Settings struct {
	Enabled        bool
	Address        string // host or host:port of obs-websocket.
	Password       string
	RecordMatches  bool // Record each match to a file of its own.
	RecordAfterSec int  // How long recording goes on after the match ends, for the reactions and the score.
	PreMatchScene  string
	MatchScene     string
	ResultsScene   string
	EventName      string // Goes at the start of each file name.
}

// LogEntry is one line of what the Director did, for the OBS page.
type LogEntry struct {
	Time    time.Time `json:"time"`
	Text    string    `json:"text"`
	Problem bool      `json:"problem"`
}

// Status is what the OBS page shows.
type Status struct {
	Enabled    bool     `json:"enabled"`
	Connected  bool     `json:"connected"`
	Problem    string   `json:"problem,omitempty"` // Why the FMS is not connected, while it is not.
	ObsVersion string   `json:"obsVersion,omitempty"`
	Scene      string   `json:"scene,omitempty"`
	Scenes     []string `json:"scenes"`
	Recording  bool     `json:"recording"`
	// The match the FMS is recording. Empty while OBS records something the FMS did not start for a match.
	RecordingMatch string     `json:"recordingMatch,omitempty"`
	StopsAt        *time.Time `json:"stopsAt,omitempty"` // When the recording of the match that ended stops.
	LastFile       string     `json:"lastFile,omitempty"`
	Streaming      bool       `json:"streaming"`
	Log            []LogEntry `json:"log"`
}

type command struct {
	name  string
	call  func() error // Carried out instead of a named command.
	reply chan error
}

// Director keeps the connection to OBS and acts on the match. All its work happens on one goroutine, started by
// Start; the other methods only hand it something, so the arena can call them with its lock held.
type Director struct {
	bus             *bus.Bus
	settingsChanged chan struct{}
	audienceModes   chan string
	commands        chan command
	stop            chan struct{}
	stopped         chan struct{}
	onEvent         func(Event)

	lock            sync.Mutex
	pendingSettings *Settings
	status          Status
	running         bool

	// Owned by the run goroutine.
	settings    Settings
	client      *Client
	retry       time.Duration
	reconnect   *time.Timer
	stopRecord  *time.Timer
	recordOwned bool // The recording under way was started by the FMS for a match.
	stopping    bool // The FMS asked OBS to stop recording and has not yet heard that it stopped.
}

// NewDirector makes a Director that reads match events from the bus. It does nothing until Start.
func NewDirector(eventBus *bus.Bus) *Director {
	return &Director{
		bus:             eventBus,
		settingsChanged: make(chan struct{}, 1),
		audienceModes:   make(chan string, 16),
		commands:        make(chan command),
		stop:            make(chan struct{}),
		stopped:         make(chan struct{}),
		status:          Status{Scenes: []string{}, Log: []LogEntry{}},
	}
}

// Configure gives the Director new settings. It does not wait for them to be applied.
func (director *Director) Configure(settings Settings) {
	director.lock.Lock()
	director.pendingSettings = &settings
	director.status.Enabled = settings.Enabled
	director.lock.Unlock()
	select {
	case director.settingsChanged <- struct{}{}:
	default:
	}
}

// AudienceModeChanged tells the Director what the audience display now shows, for the results scene.
func (director *Director) AudienceModeChanged(mode string) {
	select {
	case director.audienceModes <- mode:
	default:
	}
}

// Status returns a copy of what the OBS page shows.
func (director *Director) Status() Status {
	director.lock.Lock()
	defer director.lock.Unlock()
	status := director.status
	status.Scenes = append([]string{}, status.Scenes...)
	status.Log = append([]LogEntry{}, status.Log...)
	if status.StopsAt != nil {
		stopsAt := *status.StopsAt
		status.StopsAt = &stopsAt
	}
	return status
}

// OnEvent has every event from OBS handed to handle too. It must be called before Start; handle must not block, and
// must not call back into the Director.
func (director *Director) OnEvent(handle func(Event)) {
	director.onEvent = handle
}

// Command carries out one of the page's commands and waits for OBS to answer.
func (director *Director) Command(ctx context.Context, name string) error {
	return director.hand(ctx, command{name: name})
}

// Call sends OBS a request of the caller's own, and puts the answer in into unless that is nil.
func (director *Director) Call(ctx context.Context, requestType string, data any, into any) error {
	// The answer may come after the caller has given up, so it must not be written where the caller reads.
	var answer json.RawMessage
	err := director.hand(ctx, command{call: func() error { return director.request(requestType, data, &answer) }})
	if err != nil || into == nil || len(answer) == 0 {
		return err
	}
	return json.Unmarshal(answer, into)
}

func (director *Director) hand(ctx context.Context, order command) error {
	director.lock.Lock()
	running := director.running
	director.lock.Unlock()
	if !running {
		return errors.New("the OBS connection is not running")
	}
	reply := make(chan error, 1)
	order.reply = reply
	select {
	case director.commands <- order:
	case <-ctx.Done():
		return errors.New("the OBS connection is busy; try again")
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return errors.New("OBS did not answer in time")
	}
}

// Start begins following the match. The settings given to Configure before it are applied first.
func (director *Director) Start() {
	director.lock.Lock()
	if director.running {
		director.lock.Unlock()
		return
	}
	director.running = true
	director.lock.Unlock()
	subscription := director.bus.Subscribe([]string{"match"}, busBuffer)
	go director.run(subscription)
}

// Stop ends the connection and waits for the Director to finish.
func (director *Director) Stop() {
	director.lock.Lock()
	running := director.running
	director.lock.Unlock()
	if !running {
		return
	}
	close(director.stop)
	<-director.stopped
}

func (director *Director) run(subscription *bus.Subscription) {
	defer close(director.stopped)
	defer subscription.Close()
	director.applySettings()
	for {
		var obsEvents <-chan Event
		var obsDone <-chan struct{}
		if director.client != nil {
			obsEvents, obsDone = director.client.Events(), director.client.Done()
		}
		select {
		case <-director.stop:
			director.disconnect()
			director.lock.Lock()
			director.running = false
			director.lock.Unlock()
			return
		case <-director.settingsChanged:
			director.applySettings()
		case event := <-subscription.C:
			director.onMatchEvent(event)
		case mode := <-director.audienceModes:
			if mode == "score" {
				director.setScene(director.settings.ResultsScene)
			}
		case command := <-director.commands:
			if command.call != nil {
				command.reply <- command.call()
			} else {
				command.reply <- director.onCommand(command.name)
			}
		case event, ok := <-obsEvents:
			if ok {
				director.onObsEvent(event)
				if director.onEvent != nil {
					director.onEvent(event)
				}
			}
		case <-obsDone:
			err := director.client.Err()
			director.client = nil
			director.recordOwned, director.stopping = false, false
			director.cancelStopTimer()
			director.update(func(status *Status) {
				status.Connected, status.Recording, status.Streaming, status.RecordingMatch = false, false, false, ""
			})
			director.failed(fmt.Errorf("the connection to OBS was lost: %v", err))
		case <-timerChannel(director.reconnect):
			director.reconnect = nil
			director.connect()
		case <-timerChannel(director.stopRecord):
			director.stopRecord = nil
			director.stopRecording("")
		}
	}
}

func timerChannel(timer *time.Timer) <-chan time.Time {
	if timer == nil {
		return nil
	}
	return timer.C
}

func (director *Director) applySettings() {
	director.lock.Lock()
	pending := director.pendingSettings
	director.pendingSettings = nil
	director.lock.Unlock()
	if pending == nil {
		return
	}
	previous := director.settings
	director.settings = *pending
	connectionChanged := previous.Enabled != pending.Enabled || previous.Address != pending.Address ||
		previous.Password != pending.Password
	if !pending.Enabled {
		if director.client != nil {
			director.logf(false, "OBS turned off on the FMS; disconnected.")
		}
		director.disconnect()
		director.update(func(status *Status) { status.Problem = "" })
		return
	}
	if connectionChanged || director.client == nil {
		director.disconnect()
		director.retry = 0
		director.connect()
	}
}

func (director *Director) disconnect() {
	director.cancelReconnect()
	director.cancelStopTimer()
	if director.client != nil {
		director.client.Close()
		director.client = nil
	}
	director.recordOwned = false
	director.update(func(status *Status) {
		status.Connected, status.Recording, status.Streaming = false, false, false
		status.RecordingMatch, status.Scene, status.ObsVersion = "", "", ""
		status.Scenes = []string{}
	})
}

func (director *Director) connect() {
	director.cancelReconnect()
	if !director.settings.Enabled || director.client != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	client, err := Dial(ctx, director.settings.Address, director.settings.Password)
	cancel()
	if err != nil {
		director.failed(err)
		return
	}
	director.client = client
	if err = director.waitUntilReady(); err != nil {
		client.Close()
		director.client = nil
		director.failed(err)
		return
	}
	director.retry = 0
	director.update(func(status *Status) { status.Connected, status.Problem = true, "" })
	director.refresh()
	director.logf(false, "Connected to OBS %s.", director.Status().ObsVersion)
}

// notReady is OBS's code for a request that came while it starts or changes its scene collection.
const notReady = 207

// waitUntilReady waits for an OBS that is still starting. It takes connections before that and refuses every request,
// so what is read then would stay empty.
func (director *Director) waitUntilReady() error {
	for end := time.Now().Add(readyTimeout); ; time.Sleep(50 * time.Millisecond) {
		var refused *RequestError
		if err := director.request("GetVersion", nil, nil); !errors.As(err, &refused) || refused.Code != notReady {
			return err
		}
		if time.Now().After(end) {
			return errors.New("OBS is still starting")
		}
	}
}

// failed records why there is no connection and tries again later, waiting longer each time up to maxRetry.
func (director *Director) failed(err error) {
	problem := err.Error()
	if errors.Is(err, ErrAuthentication) {
		problem += ". Check the password against OBS's Tools → WebSocket Server Settings."
	}
	if director.Status().Problem != problem {
		director.logf(true, "%s", problem)
	}
	director.update(func(status *Status) { status.Problem = problem })
	if director.retry == 0 {
		director.retry = 2 * time.Second
	} else if director.retry *= 2; director.retry > maxRetry {
		director.retry = maxRetry
	}
	director.reconnect = time.NewTimer(director.retry)
}

func (director *Director) cancelReconnect() {
	if director.reconnect != nil {
		director.reconnect.Stop()
		director.reconnect = nil
	}
}

func (director *Director) cancelStopTimer() {
	if director.stopRecord != nil {
		director.stopRecord.Stop()
		director.stopRecord = nil
	}
	director.update(func(status *Status) { status.StopsAt = nil })
}

// request sends one request to OBS, if connected.
func (director *Director) request(requestType string, data any, into any) error {
	if director.client == nil {
		return errors.New("not connected to OBS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	answer, err := director.client.Request(ctx, requestType, data)
	if err != nil {
		return err
	}
	if into != nil && len(answer) > 0 {
		return json.Unmarshal(answer, into)
	}
	return nil
}

// refresh asks OBS for everything the page shows.
func (director *Director) refresh() {
	var version struct {
		ObsVersion string `json:"obsVersion"`
	}
	var record, stream struct {
		OutputActive bool `json:"outputActive"`
	}
	director.request("GetVersion", nil, &version)
	director.request("GetRecordStatus", nil, &record)
	director.request("GetStreamStatus", nil, &stream)
	scene := director.currentScene()
	scenes := director.sceneList()
	director.update(func(status *Status) {
		status.ObsVersion, status.Recording, status.Streaming = version.ObsVersion, record.OutputActive, stream.OutputActive
		status.Scene, status.Scenes = scene, scenes
	})
}

func (director *Director) currentScene() string {
	var scene struct {
		SceneName               string `json:"sceneName"`
		CurrentProgramSceneName string `json:"currentProgramSceneName"`
	}
	director.request("GetCurrentProgramScene", nil, &scene)
	if scene.SceneName != "" {
		return scene.SceneName
	}
	return scene.CurrentProgramSceneName
}

func (director *Director) sceneList() []string {
	var list struct {
		Scenes []struct {
			SceneName  string `json:"sceneName"`
			SceneIndex int    `json:"sceneIndex"`
		} `json:"scenes"`
	}
	director.request("GetSceneList", nil, &list)
	// OBS lists the scenes bottom first; its own scene list shows them top first.
	names := make([]string, len(list.Scenes))
	for i, scene := range list.Scenes {
		names[len(list.Scenes)-1-i] = scene.SceneName
	}
	return names
}

func (director *Director) onObsEvent(event Event) {
	switch event.Type {
	case "RecordStateChanged":
		var data struct {
			OutputActive bool   `json:"outputActive"`
			OutputState  string `json:"outputState"`
			OutputPath   string `json:"outputPath"`
		}
		json.Unmarshal(event.Data, &data)
		switch data.OutputState {
		case "OBS_WEBSOCKET_OUTPUT_STARTED":
			// Before the end of a recording that has been stopped here, this can only be that one's own beginning,
			// heard late.
			if !director.stopping {
				director.update(func(status *Status) { status.Recording = true })
			}
		case "OBS_WEBSOCKET_OUTPUT_STOPPED":
			if director.stopping {
				// The stop the FMS asked for, which it has dealt with already; a recording it started since must
				// not be taken for stopped.
				director.stopping = false
				return
			}
			if data.OutputPath != "" {
				director.logf(false, "OBS stopped recording: %s", data.OutputPath)
			}
			director.recordOwned = false
			director.cancelStopTimer()
			director.update(func(status *Status) {
				status.Recording, status.RecordingMatch = false, ""
				if data.OutputPath != "" {
					status.LastFile = data.OutputPath
				}
			})
		}
	case "StreamStateChanged":
		var data struct {
			OutputActive bool   `json:"outputActive"`
			OutputState  string `json:"outputState"`
		}
		json.Unmarshal(event.Data, &data)
		switch data.OutputState {
		case "OBS_WEBSOCKET_OUTPUT_STARTED":
			director.update(func(status *Status) { status.Streaming = true })
			director.logf(false, "The stream is live.")
		case "OBS_WEBSOCKET_OUTPUT_STOPPED":
			director.update(func(status *Status) { status.Streaming = false })
			director.logf(false, "The stream stopped.")
		case "OBS_WEBSOCKET_OUTPUT_RECONNECTING":
			director.logf(true, "The stream lost its connection; OBS is reconnecting.")
		}
	case "CurrentProgramSceneChanged":
		var data struct {
			SceneName string `json:"sceneName"`
		}
		json.Unmarshal(event.Data, &data)
		director.update(func(status *Status) { status.Scene = data.SceneName })
	case "CurrentSceneCollectionChanged":
		// OBS does not say which scene of the other collection is on air.
		scene, scenes := director.currentScene(), director.sceneList()
		director.update(func(status *Status) { status.Scene, status.Scenes = scene, scenes })
	case "SceneCreated", "SceneRemoved", "SceneNameChanged", "SceneListChanged":
		scenes := director.sceneList()
		director.update(func(status *Status) { status.Scenes = scenes })
	}
}

func (director *Director) onMatchEvent(event bus.Event) {
	if director.client == nil {
		return
	}
	switch event.Type {
	case "match.loaded":
		director.setScene(director.settings.PreMatchScene)
	case "match.countdown", "match.started":
		director.setScene(director.settings.MatchScene)
		director.startMatchRecording(event.Match)
	case "match.countdown_cancelled":
		if director.recordOwned {
			director.stopRecording("The start was called off; ")
		}
		director.setScene(director.settings.PreMatchScene)
	case "match.ended", "match.aborted":
		if !director.recordOwned {
			return
		}
		after := time.Duration(director.settings.RecordAfterSec) * time.Second
		if after <= 0 {
			director.stopRecording("")
			return
		}
		director.cancelStopTimer()
		director.stopRecord = time.NewTimer(after)
		stopsAt := time.Now().Add(after)
		director.update(func(status *Status) { status.StopsAt = &stopsAt })
	}
}

func (director *Director) setScene(scene string) {
	if scene == "" || director.client == nil || director.Status().Scene == scene {
		return
	}
	if err := director.request("SetCurrentProgramScene", map[string]any{"sceneName": scene}, nil); err != nil {
		director.logf(true, "Could not switch to the scene %q: %v", scene, err)
		return
	}
	director.update(func(status *Status) { status.Scene = scene })
}

// MatchLabel is how a match is named in a file name: its short name, or "Test match" for the test match.
func MatchLabel(match string) string {
	switch match {
	case "", "T":
		return "Test match"
	}
	return match
}

// FileNameFormat is the OBS file name format for a match's recording: the event, the match, and OBS's own date and
// time, so that a replayed match does not overwrite the first recording.
func FileNameFormat(eventName, match string) string {
	name := strings.TrimSpace(eventName + " " + MatchLabel(match))
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|%`, r) || r < ' ' {
			return '-'
		}
		return r
	}, name)
	return name + " %CCYY-%MM-%DD %hh-%mm-%ss"
}

func (director *Director) startMatchRecording(match string) {
	if !director.settings.RecordMatches {
		return
	}
	status := director.Status()
	if director.recordOwned && status.RecordingMatch == match && director.stopRecord == nil {
		return // The countdown already started it.
	}
	if director.recordOwned {
		// The last match is still recording its end; it ends here so that each match has a file of its own.
		director.stopRecording("")
	} else if status.Recording {
		director.logf(false, "OBS is already recording, started outside the FMS; %s is left in that recording.",
			MatchLabel(match))
		return
	}

	// The file name format is the profile's; the FMS sets its own for the start of the recording and puts the
	// person's back, so recordings started by hand in OBS keep their names.
	const category, parameter = "Output", "FilenameFormatting"
	var original struct {
		ParameterValue *string `json:"parameterValue"`
	}
	director.request("GetProfileParameter",
		map[string]any{"parameterCategory": category, "parameterName": parameter}, &original)
	err := director.request("SetProfileParameter", map[string]any{
		"parameterCategory": category, "parameterName": parameter,
		"parameterValue": FileNameFormat(director.settings.EventName, match),
	}, nil)
	if err != nil {
		director.logf(true, "Could not set the file name for %s: %v", MatchLabel(match), err)
	}
	err = director.request("StartRecord", nil, nil)
	for attempt := 0; attempt < 6 && isOutputRunning(err); attempt++ {
		// The recording just stopped is still being written out.
		time.Sleep(500 * time.Millisecond)
		err = director.request("StartRecord", nil, nil)
	}
	if err == nil {
		director.waitForRecording()
	}
	if original.ParameterValue != nil {
		director.request("SetProfileParameter", map[string]any{
			"parameterCategory": category, "parameterName": parameter, "parameterValue": *original.ParameterValue,
		}, nil)
	}
	if err != nil {
		director.logf(true, "Could not start recording %s: %v", MatchLabel(match), err)
		return
	}
	director.recordOwned = true
	director.update(func(status *Status) { status.Recording, status.RecordingMatch = true, match })
	director.logf(false, "Recording %s.", MatchLabel(match))
}

// waitForRecording waits until OBS is really recording. OBS answers StartRecord before it has read the file name format,
// so putting the person's own format back at once would name the match's file with that one.
func (director *Director) waitForRecording() {
	for range 30 {
		var record struct {
			OutputActive bool `json:"outputActive"`
		}
		if director.request("GetRecordStatus", nil, &record) != nil || record.OutputActive {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func isOutputRunning(err error) bool {
	var requestError *RequestError
	return errors.As(err, &requestError) && requestError.Code == codeOutputRunning
}

// stopRecording stops the recording under way; why, if given, starts the log line.
func (director *Director) stopRecording(why string) error {
	director.cancelStopTimer()
	match := director.Status().RecordingMatch
	owned := director.recordOwned
	var stopped struct {
		OutputPath string `json:"outputPath"`
	}
	director.stopping = true
	if err := director.request("StopRecord", nil, &stopped); err != nil {
		director.stopping = false
		director.logf(true, "Could not stop recording: %v", err)
		return err
	}
	director.recordOwned = false
	director.update(func(status *Status) {
		status.Recording, status.RecordingMatch = false, ""
		if stopped.OutputPath != "" {
			status.LastFile = stopped.OutputPath
		}
	})
	what := "the recording"
	if owned {
		what = MatchLabel(match)
	}
	if stopped.OutputPath != "" {
		director.logf(false, "%sSaved %s: %s", why, what, stopped.OutputPath)
	} else {
		director.logf(false, "%sStopped %s.", why, what)
	}
	return nil
}

func (director *Director) onCommand(name string) error {
	if name == CommandConnect {
		if !director.settings.Enabled {
			return errors.New("OBS is turned off in the settings above")
		}
		director.disconnect()
		director.retry = 0
		director.connect()
		if problem := director.Status().Problem; problem != "" {
			return errors.New(problem)
		}
		return nil
	}
	if director.client == nil {
		return errors.New("not connected to OBS")
	}
	switch name {
	case CommandStartStream:
		if err := director.request("StartStream", nil, nil); err != nil {
			return err
		}
		director.logf(false, "Asked OBS to start the stream.")
	case CommandStopStream:
		if err := director.request("StopStream", nil, nil); err != nil {
			return err
		}
		director.logf(false, "Asked OBS to stop the stream.")
	case CommandStartRecording:
		if director.Status().Recording {
			return errors.New("OBS is already recording")
		}
		if err := director.request("StartRecord", nil, nil); err != nil {
			return err
		}
		director.update(func(status *Status) { status.Recording = true })
		director.logf(false, "Recording until stopped; matches are not split into files of their own meanwhile.")
	case CommandStopRecording:
		return director.stopRecording("")
	default:
		return fmt.Errorf("there is no command %q", name)
	}
	return nil
}

func (director *Director) update(change func(status *Status)) {
	director.lock.Lock()
	change(&director.status)
	director.lock.Unlock()
}

func (director *Director) logf(problem bool, format string, args ...any) {
	entry := LogEntry{Time: time.Now(), Text: fmt.Sprintf(format, args...), Problem: problem}
	director.update(func(status *Status) {
		status.Log = append(status.Log, entry)
		if len(status.Log) > logLength {
			status.Log = status.Log[len(status.Log)-logLength:]
		}
	})
}
