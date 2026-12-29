// The recordings: one folder for each, with the log and what is known about it.

package robotdata

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	recordingsFolder = "recordings"
	aboutFile        = "about.json"
	notesEvery       = 2 * time.Second // How often the notes of a recording that goes on are written, if they changed.
	logFile          = "log.wpilog"
	namePrefix       = "NT:" // What WPILib's own logs put before the names of NetworkTables.

	longestRecording = 20 * time.Minute
	largestRecording = 200 << 20
	// More than this waiting for the disk is not kept.
	mostUnwritten = 32 << 20
	// What is shorter is no enable that anybody made, but a robot that changed its mind between two answers. A touch of the
	// button is kept: something can break in one, and the cameras film it too.
	shortestRecording = 100 * time.Millisecond
	mostNoted         = 100
	mostSeries        = 12
	mostPointsAsked   = 5000
	mostField         = 1000
)

// Why a recording ended.
const (
	EndDisabled    = "disabled"
	EndEStop       = "e_stop"
	EndLost        = "lost"
	EndRestarted   = "restarted"
	EndSplit       = "split"
	EndByHand      = "by_hand"
	EndInterrupted = "interrupted"
)

var (
	// ErrNoRecording means that there is none by that name.
	ErrNoRecording = errors.New("there is no such recording; it may have been deleted to make room")
	// ErrNothingRecorded means that there is no recording that a mark could go on.
	ErrNothingRecorded = errors.New("nothing is being recorded. Enable the robot, or press Record")
	ErrNotConnected    = errors.New("no robot is connected")
	ErrGoingOn         = errors.New("this recording is still going on")

	validId = regexp.MustCompile(`^\d{8}-\d{6}(-\d+)?$`)
)

// ModeChange is a mode that the robot went into, "disabled" among them, in seconds since the start.
type ModeChange struct {
	Mode string  `json:"mode"`
	At   float64 `json:"at"`
}

// AlertAt is an alert that came during a recording.
type AlertAt struct {
	Level string  `json:"level"`
	Text  string  `json:"text"`
	At    float64 `json:"at"`
}

// LimitAt is a limit that was broken during a recording: when first, how far, and for how long altogether.
type LimitAt struct {
	Name    string  `json:"name"`
	Topic   string  `json:"topic"`
	At      float64 `json:"at"`
	Worst   float64 `json:"worst"`
	Seconds float64 `json:"seconds"`
}

// Mark is a moment that somebody wanted to find again.
type Mark struct {
	At   float64 `json:"at"`
	Text string  `json:"text"`
	By   string  `json:"by"`
}

// FieldMark is something that the field saw happen, and how many milliseconds off its moment may be.
type FieldMark struct {
	At      float64 `json:"at"`
	Text    string  `json:"text"`
	Source  string  `json:"source"`
	ExactMs float64 `json:"exactMs"`
}

// Recording is what is known about one recording.
type Recording struct {
	Id           string       `json:"id"`
	Team         int          `json:"team"`
	Started      time.Time    `json:"started"`
	Seconds      float64      `json:"seconds"`
	GoingOn      bool         `json:"goingOn"`
	Run          string       `json:"run"`    // The first practice run that went on in it.
	Runs         []string     `json:"runs"`   // All of them: a robot may stay enabled from one to the next.
	Driver       string       `json:"driver"` // Who drove in the first practice run.
	Match        string       `json:"match"`  // The match that was loaded, when it was made in one.
	ByHand       bool         `json:"byHand"`
	Modes        []ModeChange `json:"modes"`
	End          string       `json:"end"`
	Title        string       `json:"title"`
	Note         string       `json:"note"`
	Result       string       `json:"result"` // good, bad, or empty.
	Starred      bool         `json:"starred"`
	Code         *Code        `json:"code"`
	BatteryStart *float64     `json:"batteryStart"`
	BatteryLow   *float64     `json:"batteryLow"`
	BatteryTopic string       `json:"batteryTopic"` // The value that says the voltage over time, if any did.
	Alerts       []AlertAt    `json:"alerts"`
	Limits       []LimitAt    `json:"limits"`
	Marks        []Mark       `json:"marks"`
	FieldMarks   []FieldMark  `json:"fieldMarks"`
	Incomplete   bool         `json:"incomplete"` // Some values are missing, as the disk was too slow.
	Bytes        int64        `json:"bytes"`
	StartUs      int64        `json:"startUs"`          // The start by the robot's clock, which the log's times are in.
	Timing       *Timing      `json:"timing"`           // Nil in recordings from before it was measured.
	OwnLog       *OwnLog      `json:"ownLog,omitempty"` // The log that the robot itself wrote, if it is fetched.

	unsaved bool
}

func (recording *Recording) clone() Recording {
	copied := *recording
	copied.Modes, copied.Alerts = append([]ModeChange{}, copied.Modes...), append([]AlertAt{}, copied.Alerts...)
	copied.Runs = append([]string{}, copied.Runs...)
	copied.FieldMarks = append([]FieldMark{}, copied.FieldMarks...)
	copied.Limits, copied.Marks = append([]LimitAt{}, copied.Limits...), append([]Mark{}, copied.Marks...)
	return copied
}

func (recording *Recording) endedAt() time.Time {
	return recording.Started.Add(time.Duration(recording.Seconds * float64(time.Second)))
}

// session is the recording that goes on, and its bytes that are not on the disk yet. The recorder's mutex guards it,
// except for file, which only the writer has.
type session struct {
	recording *Recording
	encoder   *logEncoder
	written   int64
	over      time.Time // When it ends unless the robot is enabled again, or zero.
	done      bool
	file      *os.File
	broken    bool // The file could not be written.
	// The notes as they were last written while it goes on, and when. Only the writer has them.
	noted   string
	notedAt time.Time
}

func (session *session) at(atUs int64) float64 {
	return round(max(float64(atUs-session.recording.StartUs)/1e6, 0), 100)
}

func (session *session) since(now time.Time) float64 {
	return round(max(now.Sub(session.recording.Started).Seconds(), 0), 100)
}

func (session *session) add(topic, kind string, atUs int64, value any) {
	if len(session.encoder.buffer) > mostUnwritten {
		session.recording.Incomplete = true
		return
	}
	session.encoder.add(namePrefix+topic, kind, max(atUs, session.recording.StartUs), value)
}

func (session *session) mode(mode string, atUs int64, event bus.Event) {
	session.over = time.Time{}
	session.recording.End = ""
	session.takeContext(event)
	if len(session.recording.Modes) < mostNoted {
		session.recording.Modes = append(session.recording.Modes, ModeChange{mode, session.at(atUs)})
	}
}

// takeRun notes that a practice run went on during the recording.
func (session *session) takeRun(run, driver string) {
	recording := session.recording
	if run != "" && run == recording.Run && recording.Driver == "" {
		recording.Driver = short(driver, 80) // An event brought the run before its start did.
	}
	if run == "" || slices.Contains(recording.Runs, run) || len(recording.Runs) >= mostNoted {
		return
	}
	if recording.Run == "" {
		// The match that is on the field for a practice run is no match to anybody.
		recording.Run, recording.Driver, recording.Match = run, short(driver, 80), ""
	}
	recording.Runs = append(recording.Runs, run)
	recording.unsaved = true
}

// takeContext notes the match and the practice run that the field was in, which every event carries.
func (session *session) takeContext(event bus.Event) {
	session.takeRun(event.Run, "")
	if event.Match != "" && session.recording.Run == "" {
		session.recording.Match = event.Match
	}
}

func (session *session) disabled(reason string, atUs int64, now time.Time, event bus.Event) {
	session.takeContext(event)
	if len(session.recording.Modes) < mostNoted {
		session.recording.Modes = append(session.recording.Modes, ModeChange{EndDisabled, session.at(atUs)})
	}
	if !session.recording.ByHand {
		session.recording.End = reason
		session.recording.Seconds = session.at(atUs)
		session.over = now.Add(afterDisabled)
	}
}

func (session *session) isOver(now time.Time) bool {
	return !session.over.IsZero() && now.After(session.over)
}

func (session *session) isLong() bool {
	size := session.written + int64(len(session.encoder.buffer))
	return time.Since(session.recording.Started) > longestRecording || size > largestRecording
}

func (session *session) battery(volts float64) {
	volts = round(volts, 100)
	if session.recording.BatteryStart == nil {
		session.recording.BatteryStart = &volts
	}
	if session.recording.BatteryLow == nil || volts < *session.recording.BatteryLow {
		session.recording.BatteryLow = &volts
	}
}

func (session *session) alert(alert Alert, now time.Time) {
	if len(session.recording.Alerts) < mostNoted {
		session.recording.Alerts = append(session.recording.Alerts, AlertAt{alert.Level, alert.Text, session.since(now)})
	}
}

func (session *session) overLimit(limit *limitState, now time.Time) {
	limits := session.recording.Limits
	i := slices.IndexFunc(limits, func(at LimitAt) bool { return at.Name == limit.Name && at.Topic == limit.Topic })
	if i < 0 {
		if len(limits) >= mostNoted {
			return
		}
		limits = append(limits, LimitAt{Name: limit.Name, Topic: limit.Topic, At: session.since(now), Worst: limit.worst})
		i = len(limits) - 1
	}
	if limit.worse(limit.worst, limits[i].Worst) {
		limits[i].Worst = limit.worst
	}
	from := limit.counted
	if from.Before(session.recording.Started) {
		from = session.recording.Started
	}
	limits[i].Seconds += max(now.Sub(from).Seconds(), 0)
	limit.counted = now
	session.recording.Limits = limits
}

// copy is the recording as it is now, for people to look at.
func (session *session) copy(now time.Time) Recording {
	recording := session.recording.clone()
	if recording.End == "" {
		recording.Seconds = session.since(now)
	}
	recording.Bytes = session.written + int64(len(session.encoder.buffer))
	for i := range recording.Limits {
		recording.Limits[i].Seconds = round(recording.Limits[i].Seconds, 10)
	}
	return recording
}

// startSession starts a recording with everything that is known, so that it is whole by itself. The mutex is held.
func (recorder *Recorder) startSession(atUs int64, now time.Time, byHand bool) {
	if recorder.fullDisk || recorder.client == nil {
		return
	}
	if started := recorder.client.LocalTime(atUs); now.Sub(started) > time.Second {
		atUs = recorder.client.ServerTimeUs() // Enabled long before this was heard of.
	}
	recording := &Recording{
		Team: recorder.team(), Started: now.UTC(), GoingOn: true, ByHand: byHand, StartUs: atUs, Code: recorder.codeOrNil(),
		Runs: []string{}, Modes: []ModeChange{}, Alerts: []AlertAt{}, Limits: []LimitAt{}, Marks: []Mark{}, FieldMarks: []FieldMark{},
	}
	base := now.Local().Format("20060102-150405")
	recording.Id = base
	for i := 2; recorder.find(recording.Id) != nil; i++ {
		recording.Id = fmt.Sprintf("%s-%d", base, i)
	}
	if recorder.timed(recording); recording.Timing.StartedAt.Before(now) {
		recording.Started = recording.Timing.StartedAt // And not when it was heard of.
	}
	current := &session{recording: recording, encoder: newLogEncoder()}
	recorder.session = current
	recorder.list = append(recorder.list, recording)
	// The wall clock, under the name that WPILib's logs have for it.
	current.encoder.add("systemTime", "int", atUs, recording.Started.UnixMicro())
	for _, name := range sortedKeys(recorder.topics) {
		topic := recorder.topics[name]
		current.add(name, topic.kind, atUs, topic.value)
	}
	for _, name := range sortedKeys(recorder.field) {
		current.add("/Field/"+name, recorder.field[name].kind, atUs, recorder.field[name].value)
	}
	current.takeRun(recorder.run, recorder.driver)
	if recorder.rank > 0 {
		current.battery(recorder.battery)
	}
	recording.BatteryTopic = recorder.batteryTopic
	for _, alert := range recorder.alerts.now {
		current.alert(alert, now)
	}
	for _, limit := range recorder.limits {
		if limit.over {
			current.overLimit(limit, now)
		}
	}
}

// stopSession ends the recording. The writer brings the rest to the disk. The mutex is held.
func (recorder *Recorder) stopSession(end string, now time.Time) {
	session := recorder.session
	if session == nil {
		return
	}
	recording := session.recording
	recorder.timed(recording)
	if recording.End == "" || recording.ByHand {
		recording.End, recording.Seconds = end, session.since(now)
	}
	if recording.Code == nil {
		recording.Code = recorder.codeOrNil()
	}
	for i := range recording.Limits {
		recording.Limits[i].Seconds = round(recording.Limits[i].Seconds, 10)
	}
	session.done = true
	recorder.session = nil
	recorder.ending = append(recorder.ending, session)
}

// Record starts or ends a recording by hand, which also goes on while the robot is disabled.
func (recorder *Recorder) Record(on bool) error {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now()
	if !on {
		if recorder.session != nil && recorder.session.recording.ByHand {
			recorder.stopSession(EndByHand, now)
			if recorder.control.enabled && recorder.settings.Record {
				// The robot is still being driven: that has a recording of its own.
				atUs := recorder.client.ServerTimeUs()
				if recorder.startSession(atUs, now, false); recorder.session != nil {
					recorder.session.mode(recorder.control.mode, atUs, bus.Event{})
				}
			}
		}
		return nil
	}
	if recorder.client == nil {
		return ErrNotConnected
	}
	if recorder.fullDisk {
		return errors.New("the disk of the field's computer is almost full")
	}
	if recorder.session == nil {
		recorder.startSession(recorder.client.ServerTimeUs(), now, true)
	} else {
		recorder.session.recording.ByHand, recorder.session.recording.End = true, ""
		recorder.session.over = time.Time{}
	}
	return nil
}

// AddMark marks a moment of the recording that goes on, or of one that just ended. The moment is some time ago, as the
// words for it take a while to type.
func (recorder *Recorder) AddMark(text, by string, ago time.Duration) (id string, at float64, err error) {
	mark := Mark{Text: short(strings.TrimSpace(text), 300), By: short(by, 80)}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now().Add(-min(max(ago, 0), 10*time.Minute))
	recording := (*Recording)(nil)
	if recorder.session != nil {
		recording = recorder.session.recording
		mark.At = max(recorder.session.since(now), 0)
	} else if len(recorder.list) > 0 {
		recording = recorder.list[len(recorder.list)-1]
		after := now.Sub(recording.endedAt())
		mark.At = round(min(max(recording.Seconds+after.Seconds(), 0), recording.Seconds), 1000)
		if after > markAfter {
			recording = nil
		}
	}
	if recording == nil {
		return "", 0, ErrNothingRecorded
	}
	if len(recording.Marks) >= mostNoted {
		return "", 0, errors.New("this recording has as many marks as it can hold")
	}
	recording.Marks = append(recording.Marks, mark)
	recording.unsaved = true
	return recording.Id, mark.At, nil
}

// find gives a recording by its id, or nil. The mutex is held.
func (recorder *Recorder) find(id string) *Recording {
	for _, recording := range slices.Backward(recorder.list) {
		if recording.Id == id {
			return recording
		}
	}
	return nil
}

func (recorder *Recorder) settingsPath() string {
	return filepath.Join(recorder.folder, settingsFile)
}

func (recorder *Recorder) path(id, file string) string {
	return filepath.Join(recorder.folder, recordingsFolder, id, file)
}

// loadRecordings reads what is on the disk. A recording that was going on when the program ended is whole up to there.
func (recorder *Recorder) loadRecordings() {
	folders, err := os.ReadDir(filepath.Join(recorder.folder, recordingsFolder))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("The robot's recordings cannot be listed: %v", err)
	}
	list := []*Recording{}
	for _, folder := range folders {
		if !folder.IsDir() || !validId.MatchString(folder.Name()) {
			continue
		}
		data, err := os.ReadFile(recorder.path(folder.Name(), aboutFile))
		unreadable := err != nil && !errors.Is(err, os.ErrNotExist)
		recording := &Recording{}
		if err == nil {
			err = json.Unmarshal(data, recording)
		}
		if err != nil {
			// The notes are the last thing written, so after a power cut they may be there and empty. What the robot said is
			// in the log: the recording is kept with what the log still tells.
			log.Printf("The recording %s of the robot cannot be read: %v", folder.Name(), err)
			if unreadable {
				continue // The disk or another program keeps it from being read now. Its notes may be well.
			}
			if recording = recorder.fromLog(folder.Name()); recording == nil {
				info, statErr := os.Stat(recorder.path(folder.Name(), logFile))
				if len(data) == 0 && (errors.Is(statErr, os.ErrNotExist) || statErr == nil && info.Size() == 0) {
					recorder.remove(folder.Name()) // It holds nothing.
				}
				continue
			}
		}
		recording.Id = folder.Name()
		if recording.GoingOn {
			recording.GoingOn, recording.End, recording.unsaved = false, EndInterrupted, true
			if info, err := os.Stat(recorder.path(recording.Id, logFile)); err == nil {
				recording.Bytes = info.Size()
			}
			last := recording.StartUs
			_ = recorder.read(recording.Id, func(logEntry) bool { return true }, func(_ logEntry, atUs int64, _ any) {
				last = max(last, atUs)
			})
			recording.Seconds = round(float64(last-recording.StartUs)/1e6, 100)
		}
		copied := recording.clone()
		list = append(list, &copied)
	}
	slices.SortFunc(list, func(a, b *Recording) int { return a.Started.Compare(b.Started) })
	recorder.mutex.Lock()
	recorder.list = list
	recorder.mutex.Unlock()
}

// fromLog makes the notes of a recording anew when only its log can be read, or nil if that cannot be read either. Whose
// robot it was is not in the log, so it is no team's: a team's account must not see another team's robot by a guess.
func (recorder *Recorder) fromLog(id string) *Recording {
	first := int64(-1)
	err := recorder.read(id, func(logEntry) bool { return true }, func(_ logEntry, atUs int64, _ any) {
		if first < 0 || atUs < first {
			first = atUs
		}
	})
	if err != nil || first < 0 {
		return nil
	}
	started, err := time.ParseInLocation("20060102-150405", id[:15], time.Local)
	if err != nil {
		return nil
	}
	return &Recording{
		Started: started.UTC(), GoingOn: true, StartUs: first, Incomplete: true,
		Runs: []string{}, Modes: []ModeChange{}, Alerts: []AlertAt{}, Limits: []LimitAt{}, Marks: []Mark{},
		FieldMarks: []FieldMark{},
	}
}

// write brings everything that waits to the disk. The mutex is held only to take it: a disk that is slow must not keep
// anybody waiting who wants to know how the robot is.
func (recorder *Recorder) write() {
	recorder.files.Lock()
	defer recorder.files.Unlock()
	type piece struct {
		session *session
		data    []byte
		done    bool
	}
	free, freeErr := recorder.free(recorder.existingFolder())

	recorder.mutex.Lock()
	recorder.fullDisk = freeErr == nil && free < leastFreeBytes
	sessions := recorder.ending
	recorder.ending = nil
	if recorder.session != nil {
		sessions = append(sessions, recorder.session)
	}
	pieces := []piece{}
	for _, session := range sessions {
		pieces = append(pieces, piece{session, session.encoder.buffer, session.done})
		session.encoder.buffer = nil
		session.written += int64(len(pieces[len(pieces)-1].data))
	}
	recorder.mutex.Unlock()

	for _, piece := range pieces {
		recorder.writePiece(piece.session, piece.data)
		if piece.done {
			recorder.finish(piece.session)
		} else {
			recorder.keepNotes(piece.session)
		}
	}
	recorder.saveChanged()
	recorder.makeRoom()
	recorder.writeConnection(false)
}

// existingFolder is the recorder's folder or, before anything was kept, the one it will be in.
func (recorder *Recorder) existingFolder() string {
	if _, err := os.Stat(recorder.folder); err != nil {
		return filepath.Dir(recorder.folder)
	}
	return recorder.folder
}

func (recorder *Recorder) writePiece(session *session, data []byte) {
	if session.broken {
		return
	}
	id := session.recording.Id
	var err error
	if session.file == nil {
		recorder.mutex.Lock()
		about := session.recording.clone()
		recorder.mutex.Unlock()
		if err = saveFile(recorder.path(id, aboutFile), about); err == nil {
			session.file, err = os.Create(recorder.path(id, logFile))
		}
	}
	if err == nil {
		_, err = session.file.Write(data)
	}
	if err != nil {
		log.Printf("The recording %s of the robot cannot be written: %v", id, err)
		session.broken = true
		recorder.mutex.Lock()
		session.recording.Incomplete = true
		recorder.mutex.Unlock()
	}
}

// keepNotes writes the notes of a recording that goes on when they changed, now and then: the marks, modes, alerts and
// the lowest battery of a recording that a power cut ends are those of a moment before, not of its first second.
func (recorder *Recorder) keepNotes(session *session) {
	if session.broken || session.file == nil || recorder.now().Sub(session.notedAt) < notesEvery {
		return
	}
	recorder.mutex.Lock()
	about := session.recording.clone()
	seconds := session.since(recorder.now())
	recorder.mutex.Unlock()
	about.Seconds, about.Bytes = 0, 0 // They always change, and are found anew after a power cut.
	data, err := json.Marshal(about)
	if err != nil || string(data) == session.noted {
		return
	}
	session.notedAt, about.Seconds = recorder.now(), seconds
	if err = saveFile(recorder.path(about.Id, aboutFile), about); err != nil {
		log.Printf("The notes on the recording %s cannot be saved: %v", about.Id, err)
		return
	}
	session.noted = string(data)
}

// finish closes a recording that ended, and forgets one that was only a touch of the button.
func (recorder *Recorder) finish(session *session) {
	if session.file != nil {
		if err := session.file.Close(); err != nil {
			log.Printf("The recording %s of the robot cannot be closed: %v", session.recording.Id, err)
		}
	}
	recorder.mutex.Lock()
	recording := session.recording
	recording.GoingOn, recording.Bytes, recording.unsaved = false, session.written, true
	touch := recording.Seconds < shortestRecording.Seconds() && len(recording.Marks) == 0 && !recording.Starred &&
		recording.Title == "" && recording.Note == ""
	if touch {
		recorder.drop(recording)
	} else {
		recorder.wantOwn(recording)
		recorder.tell("robot.recording_saved", map[string]any{"id": recording.Id, "seconds": recording.Seconds})
	}
	recorder.mutex.Unlock()
	if touch {
		recorder.remove(recording.Id)
	}
}

// drop takes a recording off the list. The mutex is held.
func (recorder *Recorder) drop(recording *Recording) {
	recorder.list = slices.DeleteFunc(recorder.list, func(one *Recording) bool { return one == recording })
}

func (recorder *Recorder) remove(id string) {
	if err := os.RemoveAll(filepath.Join(recorder.folder, recordingsFolder, id)); err != nil {
		log.Printf("The recording %s of the robot cannot be deleted: %v", id, err)
	}
}

func (recorder *Recorder) saveChanged() {
	recorder.mutex.Lock()
	changed := []Recording{}
	for _, recording := range recorder.list {
		if recording.unsaved && !recording.GoingOn {
			recording.unsaved = false
			changed = append(changed, recording.clone())
		}
	}
	recorder.mutex.Unlock()
	for _, recording := range changed {
		if err := saveFile(recorder.path(recording.Id, aboutFile), recording); err != nil {
			log.Printf("The notes on the recording %s cannot be saved: %v", recording.Id, err)
		}
	}
}

// makeRoom deletes the oldest recordings without a star until the others fit their share of the disk.
func (recorder *Recorder) makeRoom() {
	recorder.mutex.Lock()
	most, used := recorder.settings.MostBytes, recorder.used()
	gone := []string{}
	for _, recording := range slices.Clone(recorder.list) {
		if used <= most {
			break
		}
		if !recording.Starred && !recording.GoingOn {
			recorder.drop(recording)
			gone = append(gone, recording.Id)
			used -= recording.size()
		}
	}
	recorder.mutex.Unlock()
	for _, id := range gone {
		recorder.remove(id)
	}
}

// used is how many bytes the recordings have on the disk. The mutex is held.
func (recorder *Recorder) used() int64 {
	total := int64(0)
	for _, recording := range recorder.list {
		total += recording.size()
	}
	if recorder.session != nil {
		total += recorder.session.written
	}
	return total
}

// Query says which recordings are wanted; what is left out does not matter.
type Query struct {
	Team    int
	Before  string
	Starred bool
	Search  string
	Run     string
	Limit   int
}

// Recordings gives the newest recordings first, and how much of the disk all of them have.
func (recorder *Recorder) Recordings(query Query) (list []Recording, used int64) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	list = []Recording{}
	words := strings.Fields(strings.ToLower(query.Search))
	passed := query.Before == ""
	for _, recording := range slices.Backward(recorder.list) {
		if !passed {
			passed = recording.Id == query.Before
			continue
		}
		if len(list) == query.Limit {
			break
		}
		if query.Team != 0 && recording.Team != query.Team || query.Starred && !recording.Starred ||
			query.Run != "" && !slices.Contains(recording.Runs, query.Run) || !holdsAll(recording.text(), words) {
			continue
		}
		list = append(list, recorder.shown(recording))
	}
	return list, recorder.used()
}

func (recording *Recording) text() string {
	texts := []string{recording.Id, recording.Title, recording.Note, recording.Match, recording.Driver}
	if recording.Code != nil {
		texts = append(texts, recording.Code.Version, recording.Code.Branch)
	}
	for _, mark := range recording.Marks {
		texts = append(texts, mark.Text)
	}
	for _, limit := range recording.Limits {
		texts = append(texts, limit.Name)
	}
	for _, alert := range recording.Alerts {
		texts = append(texts, alert.Text)
	}
	return strings.ToLower(strings.Join(texts, "\n"))
}

func (recorder *Recorder) shown(recording *Recording) Recording {
	if recorder.session != nil && recorder.session.recording == recording {
		return recorder.session.copy(recorder.now())
	}
	return recording.clone()
}

// Recording gives one recording.
func (recorder *Recorder) Recording(id string) (Recording, error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return Recording{}, ErrNoRecording
	}
	return recorder.shown(recording), nil
}

// Notes are what people say about a recording. What is nil stays as it is.
type Notes struct {
	Title   *string `json:"title"`
	Note    *string `json:"note"`
	Result  *string `json:"result"`
	Starred *bool   `json:"starred"`
}

// Annotate changes the notes on a recording.
func (recorder *Recorder) Annotate(id string, notes Notes) (Recording, error) {
	if notes.Result != nil && !slices.Contains([]string{"", "good", "bad"}, *notes.Result) {
		return Recording{}, errors.New("the result is good, bad or empty")
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return Recording{}, ErrNoRecording
	}
	if notes.Title != nil {
		recording.Title = short(strings.TrimSpace(*notes.Title), 120)
	}
	if notes.Note != nil {
		recording.Note = short(strings.TrimSpace(*notes.Note), 5000)
	}
	if notes.Result != nil {
		recording.Result = *notes.Result
	}
	if notes.Starred != nil {
		recording.Starred = *notes.Starred
	}
	recording.unsaved = true
	return recorder.shown(recording), nil
}

// Delete deletes a recording that has ended.
func (recorder *Recorder) Delete(id string) error {
	recorder.files.Lock()
	defer recorder.files.Unlock()
	recorder.mutex.Lock()
	recording := recorder.find(id)
	if recording == nil {
		recorder.mutex.Unlock()
		return ErrNoRecording
	}
	if recording.GoingOn {
		recorder.mutex.Unlock()
		return ErrGoingOn
	}
	recorder.drop(recording)
	recorder.mutex.Unlock()
	recorder.remove(id)
	return nil
}

// LogPath is the file of a recording.
func (recorder *Recorder) LogPath(id string) (string, error) {
	if _, err := recorder.Recording(id); err != nil {
		return "", err
	}
	return recorder.path(id, logFile), nil
}

func (recorder *Recorder) read(id string, wanted func(logEntry) bool, handle func(logEntry, int64, any)) error {
	file, err := os.Open(recorder.path(id, logFile))
	if err != nil {
		return err
	}
	defer file.Close()
	return readLog(file, func(entry logEntry) bool {
		entry.name = strings.TrimPrefix(entry.name, namePrefix)
		return entry.name != "systemTime" && !hidden(entry.name) && wanted(entry)
	}, func(entry logEntry, atUs int64, value any) {
		entry.name = strings.TrimPrefix(entry.name, namePrefix)
		handle(entry, atUs, value)
	})
}

// ValueSummary is what a value did in a recording.
type ValueSummary struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Last    any      `json:"last"`
	Changes int      `json:"changes"`
}

// Summary lists the values of a recording.
func (recorder *Recorder) Summary(id string) ([]ValueSummary, error) {
	if _, err := recorder.Recording(id); err != nil {
		return nil, err
	}
	found := map[string]*ValueSummary{}
	err := recorder.read(id, func(logEntry) bool { return true }, func(entry logEntry, _ int64, value any) {
		for _, one := range partsOf(entry.name, entry.kind, value) {
			summary := found[one.name]
			if summary == nil {
				if len(found) >= mostParts4Robot {
					continue
				}
				summary = &ValueSummary{Name: one.name, Kind: one.kind}
				found[one.name] = summary
			} else if summary.Last != one.value {
				summary.Changes++
			}
			summary.Last = one.value
			if number, ok := one.value.(float64); ok && !math.IsNaN(number) && !math.IsInf(number, 0) {
				if summary.Min == nil || number < *summary.Min {
					summary.Min = &number
				}
				if summary.Max == nil || number > *summary.Max {
					summary.Max = &number
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	list := make([]ValueSummary, 0, len(found))
	for _, summary := range found {
		summary.Last = showable(summary.Last)
		if text, ok := summary.Last.(string); ok {
			summary.Last = short(text, longestLine)
		}
		list = append(list, *summary)
	}
	slices.SortFunc(list, func(a, b ValueSummary) int { return byTopic(a.Name, b.Name) })
	return list, nil
}

// SeriesOf gives named values of a recording by seconds since its start, thinned out to about the given number of
// points each. What a value reached stays: of each stretch its lowest and its highest are kept. Only what is between from
// and to is given, beginning with what held at from; a to of 0 is the end.
func (recorder *Recorder) SeriesOf(id string, names []string, points int, from, to float64) ([]Series, error) {
	recording, err := recorder.Recording(id)
	if err != nil {
		return nil, err
	}
	if len(names) > mostSeries {
		return nil, fmt.Errorf("at most %d values at once", mostSeries)
	}
	topics := map[string]bool{}
	found := map[string]*Series{}
	series := []*Series{}
	for _, name := range names {
		if found[name] == nil {
			topics[topicOf(name)] = true
			found[name] = &Series{Name: name, Times: []float64{}, Values: []any{}}
			series = append(series, found[name])
		}
	}
	err = recorder.read(id, func(entry logEntry) bool { return topics[entry.name] },
		func(entry logEntry, atUs int64, value any) {
			at := round(float64(atUs-recording.StartUs)/1e6, 1000)
			if to > 0 && at > to {
				return
			}
			for _, one := range partsOf(entry.name, entry.kind, value) {
				if series := found[one.name]; series != nil {
					series.Kind = one.kind
					if at < from {
						series.Times, series.Values = append(series.Times[:0], from), append(series.Values[:0], showable(one.value))
						continue
					}
					series.Times, series.Values = append(series.Times, at), append(series.Values, showable(one.value))
				}
			}
		})
	if err != nil {
		return nil, err
	}
	list := []Series{}
	for _, one := range series {
		one.thin(min(max(points, 10), mostPointsAsked))
		list = append(list, *one)
	}
	return list, nil
}

func (series *Series) thin(points int) {
	count := len(series.Times)
	if count <= points || series.Kind != "number" {
		return
	}
	stretches := points / 4
	from, to := series.Times[0], series.Times[count-1]
	times, values := []float64{}, []any{}
	for i := 0; i < count; {
		stretch := int(float64(stretches) * (series.Times[i] - from) / max(to-from, 1e-9))
		end, low, high := i, i, i
		for ; end < count; end++ {
			if int(float64(stretches)*(series.Times[end]-from)/max(to-from, 1e-9)) != stretch {
				break
			}
			number, ok := series.Values[end].(float64)
			if !ok {
				continue
			}
			if lowest, known := series.Values[low].(float64); !known || number < lowest {
				low = end
			}
			if highest, known := series.Values[high].(float64); !known || number > highest {
				high = end
			}
		}
		kept := []int{i, low, high, end - 1}
		slices.Sort(kept)
		for _, at := range slices.Compact(kept) {
			times, values = append(times, series.Times[at]), append(values, series.Values[at])
		}
		i = end
	}
	series.Times, series.Values = times, values
}

// WriteCsv writes named values of a recording, or all numbers and flags without names, as a table: a line for each time
// at which something changed.
func (recorder *Recorder) WriteCsv(id string, names []string, to io.Writer) error {
	recording, err := recorder.Recording(id)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		summary, err := recorder.Summary(id)
		if err != nil {
			return err
		}
		for _, one := range summary {
			if one.Kind != "text" {
				names = append(names, one.Name)
			}
		}
	}
	columns, topics := map[string]int{}, map[string]bool{}
	for i, name := range names {
		columns[name] = i + 1
		topics[topicOf(name)] = true
	}
	writer := csv.NewWriter(to)
	if err = writer.Write(append([]string{"seconds"}, names...)); err != nil {
		return err
	}
	row, rowUs, begun := make([]string, len(names)+1), int64(0), false
	write := func() {
		row[0] = strconv.FormatFloat(float64(rowUs-recording.StartUs)/1e6, 'f', 3, 64)
		_ = writer.Write(row) // An error stays in the writer.
	}
	err = recorder.read(id, func(entry logEntry) bool { return topics[entry.name] },
		func(entry logEntry, atUs int64, value any) {
			// The values of one pass of the robot's loop come a little apart.
			if begun && atUs-rowUs > 5000 {
				write()
			}
			if !begun || atUs-rowUs > 5000 {
				rowUs, begun = atUs, true
			}
			for _, one := range partsOf(entry.name, entry.kind, value) {
				if column := columns[one.name]; column > 0 {
					row[column] = safeCell(one.value)
				}
			}
		})
	if begun {
		write()
	}
	writer.Flush()
	return errors.Join(err, writer.Error())
}

// safeCell writes a value so that no spreadsheet takes a robot's text for a formula.
func safeCell(value any) string {
	text, isText := value.(string)
	if !isText {
		return fmt.Sprint(value)
	}
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

// SetPracticeRun says which practice run goes on in the field, or "" when it is over. The recording that goes on, and
// those that begin before the run is over, belong to it. In normal mode the run is only a clock, and the robot may be
// enabled long before it starts.
func (recorder *Recorder) SetPracticeRun(run, driver string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.run, recorder.driver = run, driver; recorder.session != nil {
		recorder.session.takeRun(run, driver)
	}
}
