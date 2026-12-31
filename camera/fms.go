package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultFms is where the FMS is on the field's network.
	DefaultFms = "10.0.100.5:8080"

	askFmsEvery    = 500 * time.Millisecond
	askLostEvery   = 3 * time.Second
	reportEvery    = 2 * time.Second
	askClockEvery  = 30 * time.Second
	fmsLostAfter   = 3 * time.Second
	recordAfterEnd = 10 * time.Second
	// With the FMS gone during a match there is nobody to say that it is over.
	recordWithoutFms = 3 * time.Minute
	// Somebody who marks a moment has seen it before pressing the button.
	markedLate = 3 * time.Second
	// Counts that come one after another are one mark.
	joinMarks = 3 * time.Second
	// How many recordings the FMS is told of, and how many of enables among them while there are others: a week of
	// enables must not push the matches out.
	reportRecordings = 200
	reportEnables    = 100
	maxFmsAnswer     = 8 << 20
)

// FmsRobot is what the FMS knows of one robot of the match.
type FmsRobot struct {
	Station   string  `json:"station"`
	Team      int     `json:"team"`
	Connected bool    `json:"connected"`
	Enabled   bool    `json:"enabled"`
	Battery   float64 `json:"battery"`
	Bypassed  bool    `json:"bypassed"`
	Stopped   bool    `json:"stopped"`
}

// FmsState is the match on the field, for pages and programs on this computer.
type FmsState struct {
	Connected   bool               `json:"connected"`
	Problem     string             `json:"problem"` // Why it is not.
	Address     string             `json:"address"`
	Match       string             `json:"match"`
	State       string             `json:"state"` // For people: the phase, or what there is instead.
	Running     bool               `json:"running"`
	SecondsLeft int                `json:"seconds_left"` // Of the phase, or until the start.
	Alliances   []RecordedAlliance `json:"alliances"`
	Robots      []FmsRobot         `json:"robots"`
	DrivesObs   bool               `json:"drives_obs"`
	Recording   bool               `json:"recording"`
	Practice    bool               `json:"practice"` // This is the field app's practice timer, and no match of the FMS.
}

// fmsMatch is the FMS's answer about the current match.
type fmsMatch struct {
	State             string `json:"state"`
	PhaseId           string `json:"phaseId"`
	PhaseRemainingSec int    `json:"phaseRemainingSec"`
	DrivesObs         bool   `json:"drivesObs"`
	Countdown         *struct {
		T0 int64 `json:"t0"`
	} `json:"countdown"`
	Match *struct {
		Id       int              `json:"id"`
		LongName string           `json:"longName"`
		Teams    map[string][]int `json:"teams"`
	} `json:"match"`
	Score struct {
		GameHash  string `json:"gameHash"`
		Alliances map[string]struct {
			Score float64 `json:"score"`
		} `json:"alliances"`
	} `json:"score"`
	Robots []FmsRobot `json:"robots"`
}

type fmsNamed struct {
	Id    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type fmsGame struct {
	Hash      string     `json:"hash"`
	Alliances []fmsNamed `json:"alliances"`
	Phases    []fmsNamed `json:"phases"`
	FoulTypes []fmsNamed `json:"foulTypes"`
	Cards     []fmsNamed `json:"cards"`
	Elements  []struct {
		fmsNamed
		Type    string     `json:"type"`
		Options []fmsNamed `json:"options"`
	} `json:"elements"`
}

func nameOf(list []fmsNamed, id string) string {
	for _, named := range list {
		if named.Id == id && named.Name != "" {
			return named.Name
		}
	}
	return id
}

type fmsEvent struct {
	Seq  uint64          `json:"seq"`
	Time time.Time       `json:"time"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// FmsFollower asks the FMS about the match, has it recorded, and tells the FMS about the cameras. It is this side that
// asks, so the FMS needs to know nothing about the cameras' computer, and no picture leaves it.
type FmsFollower struct {
	address  string // http://host:port
	token    string
	receiver *Receiver
	recorder *Recorder
	records  bool // Matches are recorded.
	client   *http.Client
	patient  *http.Client // For the match logs, which the FMS first has to read from its disk.
	events   *http.Client // For the events, which come for as long as somebody listens.
	now      func() time.Time
	// DoglogStates gives what the FMS is told of DogLog, by the recordings' ids; nil where there is no DogLog. It is
	// called every few seconds and only reads memory.
	DoglogStates func() (DoglogSummary, map[string]DoglogState)

	mutex    sync.Mutex
	match    *fmsMatch
	game     *fmsGame
	answered time.Time
	problem  string
	refused  int // The status of the FMS's answer, when it did answer, but not with the match.

	// Only for the goroutine that asks.
	clockAhead time.Duration // The FMS's clock, compared to this computer's.
	clockAsked time.Time
	reported   time.Time
	lastSeq    uint64
	knowsSeq   bool
	session    *session
	began      bool // The recorded match got past its countdown.
	ended      bool
	lastCount  countedMark
	robots     []FmsRobot // As they were the last time, during the match.
}

// countedMark is the last mark of something that is counted, which more of the same can still join.
type countedMark struct {
	what  string
	index int
	at    time.Time
	count float64
}

// NewFmsFollower makes a follower of the FMS at the address: host, host:port or a whole http address. The token is an
// API token of the FMS, needed only when it wants logins.
func NewFmsFollower(address, token string, receiver *Receiver, recorder *Recorder,
	recordMatches bool) (*FmsFollower, error) {
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%q is not an address of the FMS, such as %s", address, DefaultFms)
	}
	host := parsed.Host
	if parsed.Port() == "" && parsed.Scheme == "http" {
		host += ":8080"
	}
	follower := &FmsFollower{
		address: parsed.Scheme + "://" + host, token: token, receiver: receiver, recorder: recorder,
		records: recordMatches, now: time.Now,
		// Never through a proxy: the FMS is on the field's network.
		client:  &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}},
		patient: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{}},
		events:  &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 3 * time.Second}},
		problem: "The FMS has not answered yet",
	}
	recorder.askValue = follower.askValue
	recorder.logFiles.ask = follower.askLogFile
	recorder.timeline.fms = follower
	recorder.autos.askJournal = follower.askCodeJournal
	recorder.opener.askLog = follower.askLog
	return follower, nil
}

// State is the match as of now.
func (follower *FmsFollower) State() FmsState {
	recording := follower.recorder.Recording()
	follower.mutex.Lock()
	defer follower.mutex.Unlock()
	state := FmsState{
		Address: follower.address, Problem: follower.problem, Recording: recording,
		Alliances: []RecordedAlliance{}, Robots: []FmsRobot{},
	}
	match := follower.match
	if match == nil {
		return state
	}
	state.Connected, state.Problem = true, ""
	state.DrivesObs, state.Running = match.DrivesObs, match.running()
	state.Alliances = alliancesOf(match, follower.game)
	state.Robots = append(state.Robots, match.Robots...)
	if match.Match != nil {
		state.Match = match.Match.LongName
	}
	switch match.State {
	case "pre_match":
		state.State = "Before the match"
	case "countdown":
		state.State = "Countdown"
		if match.Countdown != nil {
			left := time.UnixMilli(match.Countdown.T0).Sub(follower.now().Add(follower.clockAhead))
			state.SecondsLeft = max(0, int(math.Ceil(left.Seconds())))
		}
	case "in_match":
		state.State, state.SecondsLeft = nameOf(follower.game.Phases, match.PhaseId), match.PhaseRemainingSec
	case "post_match":
		state.State = "After the match"
	case "timeout", "post_timeout":
		state.State = "Timeout"
	default:
		state.State = match.State
	}
	return state
}

// matchRuns says whether the FMS has a match going on.
func (follower *FmsFollower) matchRuns() bool {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()
	return follower.match != nil && follower.match.running()
}

// ahead is how far the FMS's clock is ahead of this computer's.
func (follower *FmsFollower) ahead() time.Duration {
	follower.mutex.Lock()
	defer follower.mutex.Unlock()
	return follower.clockAhead
}

func (match *fmsMatch) running() bool {
	return match.State == "countdown" || match.State == "in_match"
}

func alliancesOf(match *fmsMatch, game *fmsGame) []RecordedAlliance {
	alliances := []RecordedAlliance{}
	for _, alliance := range game.Alliances {
		result := RecordedAlliance{
			Id: alliance.Id, Name: alliance.Name, Color: alliance.Color, Teams: []int{},
			Score: match.Score.Alliances[alliance.Id].Score,
		}
		if match.Match != nil {
			for _, team := range match.Match.Teams[alliance.Id] {
				if team > 0 {
					result.Teams = append(result.Teams, team)
				}
			}
		}
		alliances = append(alliances, result)
	}
	return alliances
}

// Run follows the FMS until the context ends.
func (follower *FmsFollower) Run(ctx context.Context) {
	go follower.collectRobotLogs(ctx)
	go follower.collectRobotValues(ctx)
	go follower.collectAutos(ctx)
	for {
		started := time.Now()
		wait := askFmsEvery
		if err := follower.ask(ctx); err != nil && ctx.Err() == nil {
			if follower.lost(err) {
				wait = askLostEvery
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(max(0, wait-time.Since(started))):
		}
	}
}

// lost notes that the FMS did not answer, and says whether it has been gone for a while.
func (follower *FmsFollower) lost(err error) bool {
	problem := err.Error()
	var network *url.Error
	if errors.As(err, &network) {
		problem = "The FMS does not answer at " + follower.address
	}
	follower.mutex.Lock()
	gone := follower.now().Sub(follower.answered) > fmsLostAfter
	if gone {
		if follower.problem != problem {
			log.Printf("Not following the FMS: %s", problem)
		}
		follower.match, follower.problem, follower.refused = nil, problem, refusedWith(err)
	}
	follower.mutex.Unlock()
	return gone
}

// ask does one round: the match, what happened in it, and the report about the cameras.
func (follower *FmsFollower) ask(ctx context.Context) error {
	// What happened is asked before how things are: then the match is never behind the events.
	var events []fmsEvent
	if follower.records {
		var err error
		if events, err = follower.askEvents(ctx); err != nil {
			return err
		}
	}
	match := &fmsMatch{}
	if err := follower.request(ctx, http.MethodGet, "/api/v1/match", nil, match); err != nil {
		return err
	}
	game := follower.game
	if game == nil || game.Hash != match.Score.GameHash {
		game = &fmsGame{}
		if err := follower.request(ctx, http.MethodGet, "/api/v1/game", nil, game); err != nil {
			return err
		}
	}
	now := follower.now()
	if now.Sub(follower.clockAsked) > askClockEvery {
		if err := follower.askClock(ctx); err != nil {
			return err
		}
		follower.clockAsked = now
	}
	follower.mutex.Lock()
	if follower.match == nil {
		log.Printf("Following the FMS at %s", follower.address)
	}
	follower.match, follower.game, follower.answered, follower.problem = match, game, now, ""
	follower.mutex.Unlock()

	if follower.records {
		follower.record(match, game)
		for _, event := range events {
			follower.mark(event, game)
		}
	}
	if now.Sub(follower.reported) >= reportEvery {
		follower.reported = now
		return follower.report(ctx)
	}
	return nil
}

// fmsRefusal is an answer of the FMS that is not what was asked for.
type fmsRefusal struct {
	status int
	text   string
}

func (refusal fmsRefusal) Error() string { return refusal.text }

// refusedWith is the status of an answer that was not what was asked for, or 0 when there was no answer.
func refusedWith(err error) int {
	var refusal fmsRefusal
	if errors.As(err, &refusal) {
		return refusal.status
	}
	return 0
}

func (follower *FmsFollower) request(ctx context.Context, method, path string, body, answer any) error {
	return follower.requestWith(ctx, follower.client, method, path, body, answer)
}

func (follower *FmsFollower) requestWith(ctx context.Context, client *http.Client, method, path string,
	body, answer any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, follower.address+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "galaxia-camera")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if follower.token != "" {
		request.Header.Set("Authorization", "Bearer "+follower.token)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized && follower.token == "":
		return fmsRefusal{response.StatusCode,
			"The FMS wants a login. Make an API token in it (Setup, Accounts), run galaxia-cameras-setup.exe again and give it there"}
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return fmsRefusal{response.StatusCode, "The FMS does not let this computer in: check its API token"}
	case path == "/api/v1/cameras" &&
		(response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusMethodNotAllowed):
		return nil // An FMS from before it knew cameras. Following the match works all the same.
	case response.StatusCode >= 300:
		return fmsRefusal{response.StatusCode, fmt.Sprintf("The FMS answered %s to %s", response.Status, path)}
	}
	if answer == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxFmsAnswer)).Decode(answer); err != nil {
		return fmt.Errorf("The FMS's answer to %s could not be read", path)
	}
	return nil
}

// passEvents gives a program of this computer the FMS's match events as they come. The FMS may want a sign-in for them;
// this program has the token for it, which the others never see.
func (follower *FmsFollower) passEvents(w http.ResponseWriter, r *http.Request) {
	control := http.NewResponseController(w)
	_ = control.SetReadDeadline(time.Time{}) // The server's limits are for short answers.
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
		follower.address+"/api/v1/events/stream?types=match", nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	request.Header.Set("User-Agent", "galaxia-camera")
	if follower.token != "" {
		request.Header.Set("Authorization", "Bearer "+follower.token)
	}
	response, err := follower.events.Do(request)
	if err != nil {
		http.Error(w, "the FMS does not answer", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		http.Error(w, "the FMS answered "+response.Status, http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if control.Flush() != nil {
		return
	}
	buffer := make([]byte, 32<<10)
	for {
		count, err := response.Body.Read(buffer)
		_ = control.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if count > 0 {
			if _, err := w.Write(buffer[:count]); err != nil || control.Flush() != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// record starts and ends the recording of a match by the state that the FMS is in, and not by the events, so that it
// also works when the FMS or this program was away for a while.
func (follower *FmsFollower) record(match *fmsMatch, game *fmsGame) {
	recorder := follower.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if follower.session != nil && !slices.Contains(recorder.sessions, follower.session) {
		follower.session = nil // It has ended by itself.
	}
	current := follower.session
	if match.running() && (current == nil || follower.ended) {
		if current != nil {
			recorder.stop(current)
		}
		follower.session = nil
		name, id := "Match", 0
		if match.Match != nil {
			name, id = match.Match.LongName, match.Match.Id
		}
		// Also without a camera: the robots' data comes afterwards, and can be looked at without a film.
		session, err := recorder.startNow(KindMatch, name)
		if err != nil {
			return
		}
		session.MatchId = id
		follower.session, follower.began, follower.ended, follower.lastCount = session, false, false, countedMark{}
		follower.robots = nil
		current = session
	}
	if current == nil {
		return
	}
	now := recorder.now()
	switch {
	case match.running():
		follower.began = follower.began || match.State == "in_match"
		current.stopAt = now.Add(recordWithoutFms)
	case !follower.began:
		// The start was called off. There is no match to keep.
		current.discard = true
		recorder.stop(current)
		follower.session = nil
		return
	case !follower.ended:
		follower.ended = true
		current.stopAt = now.Add(recordAfterEnd)
	}
	if match.State == "in_match" {
		follower.markRobots(current, now, match.Robots)
		follower.robots = match.Robots
	}
	// While the next match is not loaded, the score is still this one's, and can still change.
	if match.Match != nil && match.Match.Id == current.MatchId && match.State != "pre_match" {
		alliances := alliancesOf(match, game)
		if !slices.EqualFunc(alliances, current.Alliances, func(a, b RecordedAlliance) bool {
			return a.Id == b.Id && a.Score == b.Score && slices.Equal(a.Teams, b.Teams)
		}) {
			current.Alliances, current.changed = alliances, true
		}
	}
}

// markRobots notes when a robot lost its connection, came back or was stopped: what a team looks for afterwards.
func (follower *FmsFollower) markRobots(session *session, now time.Time, robots []FmsRobot) {
	for _, robot := range robots {
		index := slices.IndexFunc(follower.robots, func(before FmsRobot) bool {
			return before.Station == robot.Station && before.Team == robot.Team
		})
		if index < 0 || robot.Team == 0 || len(session.Marks) >= maxMarks {
			continue
		}
		before, text := follower.robots[index], ""
		switch {
		case robot.Stopped && !before.Stopped:
			text = "stopped"
		case !robot.Connected && before.Connected:
			text = "lost its connection"
		case robot.Connected && !before.Connected:
			text = "is connected again"
		default:
			continue
		}
		session.Marks = append(session.Marks, Mark{
			At: math.Round(now.Sub(session.Started).Seconds()*100) / 100, Kind: "robot",
			Text: fmt.Sprintf("%d %s", robot.Team, text),
		})
		session.changed = true
	}
}

// askEvents gives what happened in the match since the last time.
func (follower *FmsFollower) askEvents(ctx context.Context) ([]fmsEvent, error) {
	path := "/api/v1/events?types=match,score&since=" + strconv.FormatUint(follower.lastSeq, 10)
	if !follower.knowsSeq {
		path += "&limit=1"
	}
	var answer struct {
		Events  []fmsEvent `json:"events"`
		LastSeq uint64     `json:"lastSeq"`
	}
	if err := follower.request(ctx, http.MethodGet, path, nil, &answer); err != nil {
		return nil, err
	}
	if !follower.knowsSeq || answer.LastSeq < follower.lastSeq {
		// The first time, or the FMS has started again and counts from the beginning.
		follower.lastSeq, follower.knowsSeq = answer.LastSeq, true
		return nil, nil
	}
	if count := len(answer.Events); count > 0 {
		follower.lastSeq = answer.Events[count-1].Seq
	}
	return answer.Events, nil
}

// mark notes an event of the FMS in the recording that is going on.
func (follower *FmsFollower) mark(event fmsEvent, game *fmsGame) {
	recorder := follower.recorder
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if event.Type == "match.committed" || event.Type == "match.result_edited" {
		recorder.setResult(event.Data)
		return
	}
	session := follower.session
	if session == nil || !slices.Contains(recorder.sessions, session) || len(session.Marks) >= maxMarks {
		return
	}
	at := event.Time.Add(-follower.clockAhead)
	if event.Type == "match.marked" {
		at = at.Add(-markedLate)
	}
	mark := Mark{At: math.Round(at.Sub(session.Started).Seconds()*100) / 100}
	if mark.At < 0 {
		return
	}
	var data struct {
		Phase    string `json:"phase"`
		Alliance string `json:"alliance"`
		Element  string `json:"element"`
		Op       string `json:"op"`
		Value    any    `json:"value"`
		By       string `json:"by"`
	}
	_ = json.Unmarshal(event.Data, &data)
	switch event.Type {
	case "match.phase_changed":
		mark.Kind, mark.Text = "phase", nameOf(game.Phases, data.Phase)
	case "match.ended":
		mark.Kind, mark.Text = "end", "End"
	case "match.aborted":
		mark.Kind, mark.Text = "end", "Stopped by the FMS"
	case "match.marked":
		mark.Kind, mark.Text = "marked", "Marked by "+data.By
	case "score.changed":
		count := 0.0
		mark.Kind, mark.Text, count = describeChange(game, data.Element, data.Op, data.Value)
		if mark.Text == "" {
			return
		}
		if data.Alliance != "" {
			mark.Text = nameOf(game.Alliances, data.Alliance) + ": " + mark.Text
		}
		if count != 0 {
			last := &follower.lastCount
			if last.what == mark.Text && at.Sub(last.at) < joinMarks && last.index < len(session.Marks) {
				last.at, last.count = at, last.count+count
				session.Marks[last.index].Text = fmt.Sprintf("%s %+g", last.what, last.count)
				session.changed = true
				return
			}
			*last = countedMark{what: mark.Text, index: len(session.Marks), at: at, count: count}
			mark.Text = fmt.Sprintf("%s %+g", mark.Text, count)
		}
	default:
		return
	}
	session.Marks = append(session.Marks, mark)
	session.changed = true
}

// describeChange says what a change to the score was, in the game's own words. A change of a count gives how much. The
// text is empty for what nobody would look for in a video.
func describeChange(game *fmsGame, element, op string, value any) (kind, text string, count float64) {
	option, _ := value.(string)
	switch element {
	case "foul":
		if op != "add" {
			return "", "", 0
		}
		if option == "" {
			return "foul", "Foul", 0
		}
		return "foul", nameOf(game.FoulTypes, option), 0
	case "card":
		if option == "" {
			return "", "", 0
		}
		return "foul", nameOf(game.Cards, option), 0
	}
	for _, known := range game.Elements {
		if known.Id != element {
			continue
		}
		number, isNumber := value.(float64)
		switch op {
		case "increment", "decrement":
			if !isNumber {
				number = 1
			}
			if op == "decrement" {
				number = -number
			}
			return "score", known.Name, number
		case "timer_start":
			return "score", known.Name + " starts", 0
		case "timer_stop":
			return "score", known.Name + " stops", 0
		}
		switch value := value.(type) {
		case string:
			return "score", known.Name + ": " + nameOf(known.Options, value), 0
		case float64:
			return "score", fmt.Sprintf("%s: %g", known.Name, value), 0
		case bool:
			if !value {
				return "score", known.Name + ": no", 0
			}
		}
		return "score", known.Name, 0
	}
	return "", "", 0
}

// setResult puts a match's final score on its newest recording.
func (recorder *Recorder) setResult(data []byte) {
	var result struct {
		Id     int                `json:"id"`
		Scores map[string]float64 `json:"scores"`
	}
	if json.Unmarshal(data, &result) != nil || result.Id == 0 {
		return
	}
	for _, recording := range slices.Backward(recorder.list) {
		if recording.Kind != KindMatch || recording.MatchId != result.Id {
			continue
		}
		for i, alliance := range recording.Alliances {
			if score, ok := result.Scores[alliance.Id]; ok {
				recording.Alliances[i].Score = score
			}
		}
		recorder.saveChange(recording)
		return
	}
}

// Recording says whether anything is being recorded.
func (recorder *Recorder) Recording() bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return len(recorder.sessions) > 0
}

// cameraReport is what the FMS is told: everything but the pictures.
type cameraReport struct {
	Computer   string            `json:"computer"`
	Cameras    json.RawMessage   `json:"cameras"`
	Recorder   bool              `json:"recorder"` // Matches are recorded.
	Recording  bool              `json:"recording"`
	Problem    string            `json:"problem"`
	UsedBytes  int64             `json:"usedBytes"`
	FreeBytes  uint64            `json:"freeBytes"`
	ClockAhead float64           `json:"clockAhead"` // Seconds that the FMS's clock is ahead of this one.
	Recordings []recordingReport `json:"recordings"`
	Doglog     *DoglogSummary    `json:"doglog,omitempty"`
	// Light is what the recording light says here. An FMS from before it does not read it.
	Light Light `json:"light"`
}

type recordingReport struct {
	Id      string    `json:"id"`
	Kind    string    `json:"kind"`
	Match   string    `json:"match"`
	MatchId int       `json:"matchId"`
	Started time.Time `json:"started"` // By the FMS's clock.
	Seconds float64   `json:"seconds"`
	GoingOn bool      `json:"goingOn"`
	Cameras []string  `json:"cameras"`
	Fouls   int       `json:"fouls"`
	// RobotLog: there is a page on this computer with the film and the robots' data.
	RobotLog bool `json:"robotLog"`
	// RobotData: so are the values that the robot told of itself.
	RobotData bool `json:"robotData"`
	// Run is the practice run that it is of. Who drove is not told: whoever may look at the cameras would see it.
	Run    int          `json:"run,omitempty"`
	Kept   bool         `json:"kept"`
	Robots []string     `json:"robots,omitempty"` // The FMS's own recordings of the robot that fall into it.
	Doglog *DoglogState `json:"doglog,omitempty"`
}

func (follower *FmsFollower) report(ctx context.Context) error {
	computer, _ := os.Hostname()
	report := cameraReport{Computer: computer, Recorder: follower.records, Recordings: []recordingReport{},
		ClockAhead: math.Round(follower.clockAhead.Seconds()*10) / 10, Light: follower.receiver.Watch.Light()}
	// As the receiver's own status has them, so that what is new there is told too.
	cameras, err := json.Marshal(follower.receiver.status().Cameras)
	if err != nil {
		return err
	}
	report.Cameras = cameras
	list := follower.recorder.List()
	report.Recording, report.Problem = list.Recording, list.Problem
	report.UsedBytes, report.FreeBytes = list.UsedBytes, list.FreeBytes
	for _, recording := range worthReporting(list.Recordings) {
		entry := recordingReport{
			Id: recording.Id, Kind: recording.Kind, Match: recording.Match, MatchId: recording.MatchId,
			Started: recording.Started.Add(follower.clockAhead), Seconds: recording.Seconds,
			GoingOn: recording.GoingOn, Cameras: []string{}, RobotLog: recording.RobotLog, RobotData: recording.RobotData,
			Kept: recording.Kept, Robots: recording.Robots,
		}
		if recording.Run != nil {
			entry.Run = recording.Run.Id
		}
		for _, camera := range recording.Cameras {
			if !slices.Contains(entry.Cameras, camera.Name) {
				entry.Cameras = append(entry.Cameras, camera.Name)
			}
		}
		for _, mark := range recording.Marks {
			if mark.Kind == "foul" {
				entry.Fouls++
			}
		}
		report.Recordings = append(report.Recordings, entry)
	}
	follower.addDoglog(&report)
	return follower.request(ctx, http.MethodPost, "/api/v1/cameras", report, nil)
}

// worthReporting picks those that the FMS is told of, the newest first.
func worthReporting(recordings []Recording) []Recording {
	others := 0
	for _, recording := range recordings {
		if recording.Kind != KindEnable {
			others++
		}
	}
	enables := max(reportEnables, reportRecordings-others)
	var picked []Recording
	for _, recording := range recordings {
		if recording.Kind == KindEnable {
			if enables--; enables < 0 {
				continue
			}
		}
		if len(picked) == reportRecordings {
			break
		}
		picked = append(picked, recording)
	}
	return picked
}
