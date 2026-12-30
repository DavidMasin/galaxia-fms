// The log that the robot's program itself writes on the robot. It has everything the program logged, also what it does not
// publish, so for a recording it is the better one. It is fetched while the robot is disabled, and the part of the
// recording is cut out of it. Package robotlog reads the robot's files; when that may be is decided here.

package robotdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/robotlog"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"hash/fnv"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OwnLogWait is how long after its end a recording is worth waiting for the robot's own log. It can also come much later.
const OwnLogWait = 2 * time.Minute

const (
	ownFile         = "own.wpilog"
	ownSettingsFile = "own_log.json"
	copiesFolder    = "own_logs"
	sshPort         = 22

	// Slow enough that the robots that drive on the same radio do not notice.
	ownRate          = 500_000
	defaultOwnBytes  = 300_000_000
	mostOwnBytes     = 2_000_000_000 // WPILib begins a new file before that.
	copiesKept       = 2
	ownFilesTried    = 4
	ownTimesTried    = 3
	ownTryAgain      = 10 * time.Second
	ownAfterTrouble  = time.Minute
	disabledFor      = 5 * time.Second // A robot between two modes is about to be enabled again.
	ownAfterEnd      = 3 * time.Second
	ownGivenUp       = 72 * time.Hour
	watchRobotEvery  = 20 * time.Millisecond
	enabledWithin    = 150_000 // Microseconds between two libraries' word for the same enabling.
	robotClockOff    = 10 * time.Minute
	robotClockWrong  = 12 * time.Hour
	mostRobotKeys    = 10
	mostLoginLetters = 100
	mostFilesShown   = 20
)

// How far the robot's own log of a recording is.
const (
	OwnWaiting = "waiting" // For the robot to be there and disabled.
	OwnCopying = "copying"
	OwnReady   = "ready"
	OwnNone    = "none" // And there will be none.
)

// ErrNoOwnLog means that a recording has no log of the robot's own.
var ErrNoOwnLog = errors.New("the robot's own log of this recording is not here")

// OwnLog is what is known about the robot's own log of a recording.
type OwnLog struct {
	State   string `json:"state"`
	Bytes   int64  `json:"bytes"`
	Problem string `json:"problem"` // Why there is none, or what it waits for.
	// Sure means that the log has the robot enabled at the very moment of the recording. Otherwise only the clocks agree.
	Sure bool `json:"sure"`
}

// OwnLogSettings are what people choose about the robot's own logs. The password is not among them.
type OwnLogSettings struct {
	On bool `json:"on"`
	// User signs in on the robot, or is empty for the logins that robot controllers come with.
	User      string `json:"user"`
	Port      int    `json:"port"` // 0 for the usual one.
	MostBytes int64  `json:"mostBytes"`
	// Keys are the fingerprints of the robot controllers that were accepted, by address.
	Keys map[string][]string `json:"keys"`
}

// OwnLogFile is a log on the robot, as people are shown it.
type OwnLogFile struct {
	Folder   string    `json:"folder"`
	Name     string    `json:"name"`
	Bytes    int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
}

// OwnLogStatus is what people see of all this.
type OwnLogStatus struct {
	On          bool         `json:"on"`
	User        string       `json:"user"`
	HasPassword bool         `json:"hasPassword"`
	Port        int          `json:"port"`
	MostBytes   int64        `json:"mostBytes"`
	Waiting     int          `json:"waiting"` // Recordings.
	Copying     string       `json:"copying"` // The recording whose log is being fetched, or empty.
	Done        int64        `json:"done"`    // Bytes of
	Of          int64        `json:"of"`      // so many.
	Holds       string       `json:"holds"`   // Why nothing is fetched now, or empty.
	Problem     string       `json:"problem"` // What went wrong the last time, or empty.
	CheckedAt   *time.Time   `json:"checkedAt"`
	SignedInAs  string       `json:"signedInAs"`
	Files       []OwnLogFile `json:"files"`
}

// OwnLogChange has what is to change; what is nil stays.
type OwnLogChange struct {
	On        *bool   `json:"on"`
	User      *string `json:"user"`
	Password  *string `json:"password"`
	Port      *int    `json:"port"`
	MostBytes *int64  `json:"mostBytes"`
}

// ownLogs is the part of the recorder that fetches the robot's own logs. Its mutex may be taken while the recorder's is
// held, and not the other way round.
type ownLogs struct {
	transfer sync.Mutex // One connection to the robot at a time.

	mutex     sync.Mutex
	settings  OwnLogSettings
	scheduled bool // A match of the schedule is on the field.
	copying   string
	done, of  int64
	problem   string
	checkedAt time.Time
	user      string
	files     []OwnLogFile
	tried     map[string]int // How often the robot had no log for a recording.
}

func (recorder *Recorder) loadOwnLogs() {
	settings := OwnLogSettings{MostBytes: defaultOwnBytes}
	data, err := os.ReadFile(filepath.Join(recorder.folder, ownSettingsFile))
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}
	if err == nil {
		err = settings.check()
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("The settings for the robot's own logs cannot be read, so they are not fetched: %v", err)
		}
		settings = OwnLogSettings{MostBytes: defaultOwnBytes}
	}
	if settings.Keys == nil {
		settings.Keys = map[string][]string{}
	}
	recorder.own.settings, recorder.own.tried = settings, map[string]int{}
	recorder.own.files = []OwnLogFile{}
}

func (settings *OwnLogSettings) check() error {
	settings.User = strings.TrimSpace(settings.User)
	if len(settings.User) > mostLoginLetters {
		return errors.New("the user's name is too long")
	}
	if settings.Port < 0 || settings.Port > 65535 {
		return errors.New("a port is from 1 to 65535, or 0 for the usual one")
	}
	if settings.MostBytes < 1_000_000 || settings.MostBytes > mostOwnBytes {
		return errors.New("between 1 MB and 2 GB of a log can be fetched")
	}
	return nil
}

// passwordPath is where the password for the robot is kept: with this computer's user and not in Galaxia's folder, which
// may be shared and is in backups. Each field on a computer has its own.
func (recorder *Recorder) passwordPath() (string, error) {
	folder, err := secrets.Folder()
	if err != nil {
		return "", err
	}
	absolute, err := filepath.Abs(recorder.folder)
	if err != nil {
		return "", err
	}
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(absolute))
	return filepath.Join(folder, fmt.Sprintf("robot-%016x.password", hash.Sum64())), nil
}

func (recorder *Recorder) password() string {
	path, err := recorder.passwordPath()
	if err != nil {
		return ""
	}
	data, _ := os.ReadFile(path)
	return string(data)
}

// SetScheduled says whether a match of the schedule is on the field, from when it is loaded until the next one is. The
// arena's loop calls it all the time.
func (recorder *Recorder) SetScheduled(scheduled bool) {
	recorder.own.mutex.Lock()
	recorder.own.scheduled = scheduled
	recorder.own.mutex.Unlock()
}

// mayFetch says in words why nothing may be fetched from the robot now, or nil. What is not known counts as enabled.
func (recorder *Recorder) mayFetch() error {
	recorder.own.mutex.Lock()
	on, scheduled := recorder.own.settings.On, recorder.own.scheduled
	recorder.own.mutex.Unlock()
	if !on {
		return errors.New("fetching the robot's own logs is off")
	}
	if scheduled || recorder.resting.Load() {
		return errors.New("a qualification or playoff match is on the field")
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now()
	switch {
	case recorder.client == nil:
		return errors.New("the robot is not connected")
	case !recorder.control.known || now.Sub(recorder.client.HeardAt()) > Stale:
		return errors.New("it is not known whether the robot is enabled")
	case recorder.control.enabled:
		return errors.New("the robot is enabled")
	case recorder.vitals.disabledAt.IsZero() || now.Sub(recorder.vitals.disabledAt) < disabledFor:
		return errors.New("the robot was enabled a moment ago")
	}
	return nil
}

// wantOwn asks for the robot's own log of a recording that has just ended. The mutex is held.
func (recorder *Recorder) wantOwn(recording *Recording) {
	recorder.own.mutex.Lock()
	defer recorder.own.mutex.Unlock()
	if recorder.own.settings.On {
		recording.OwnLog, recording.unsaved = &OwnLog{State: OwnWaiting}, true
	}
}

// size is what a recording takes of the disk.
func (recording *Recording) size() int64 {
	if recording.OwnLog != nil {
		return recording.Bytes + recording.OwnLog.Bytes
	}
	return recording.Bytes
}

func (recorder *Recorder) setOwn(id string, own OwnLog) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil || recording.OwnLog != nil && *recording.OwnLog == own {
		return
	}
	recording.OwnLog, recording.unsaved = &own, true
}

// collectOwn fetches the robot's own logs as they are wanted, until the context ends.
func (recorder *Recorder) collectOwn(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	next := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		waiting := recorder.waitingForOwn()
		if len(waiting) == 0 || time.Now().Before(next) || recorder.mayFetch() != nil {
			continue
		}
		again, err := recorder.fetchOwn(ctx, waiting)
		recorder.own.mutex.Lock()
		if recorder.own.problem = ""; err != nil {
			recorder.own.problem = err.Error()
		}
		recorder.own.mutex.Unlock()
		next = time.Now().Add(again)
	}
}

// waitingForOwn are the recordings of the robot that is read now whose log is still to come, the newest first.
func (recorder *Recorder) waitingForOwn() []Recording {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	list := []Recording{}
	for _, recording := range slices.Backward(recorder.list) {
		own := recording.OwnLog
		if own == nil || recording.GoingOn || own.State != OwnWaiting && own.State != OwnCopying {
			continue
		}
		if recorder.now().Sub(recording.endedAt()) > ownGivenUp {
			recording.OwnLog, recording.unsaved = &OwnLog{State: OwnNone, Problem: "The robot was not there for three days."}, true
			continue
		}
		if recording.Team == recorder.team() {
			list = append(list, recording.clone())
		}
	}
	return list
}

var errOwnLoginWaits = errors.New("your own login is not sent by itself to a robot that was never looked at: " +
	"press \"Save this and look at the robot\" in the settings")

// dialRobot signs in to the robot that is connected now. trust accepts its key even if another was accepted before.
func (recorder *Recorder) dialRobot(ctx context.Context, trust bool) (*robotlog.Robot, error) {
	recorder.mutex.Lock()
	// Only the computer that talks as the robot at this moment is given a login.
	host, connected := recorder.host, recorder.client != nil
	recorder.mutex.Unlock()
	if !connected {
		return nil, errors.New("the robot is not connected")
	}
	recorder.own.mutex.Lock()
	settings := recorder.own.settings
	keys := slices.Clone(settings.Keys[host])
	recorder.own.mutex.Unlock()
	port := settings.Port
	if port == 0 {
		port = sshPort
	}
	logins := robotlog.UsualLogins()
	if settings.User != "" {
		if !trust && len(keys) == 0 {
			// The logins that robots come with are printed in WPILib's manual. One of the team's own goes to nobody before a
			// person said that this is the robot.
			return nil, errOwnLoginWaits
		}
		logins = []robotlog.Login{{User: settings.User, Password: recorder.password()}}
	}
	seen := ""
	robot, err := robotlog.Dial(ctx, net.JoinHostPort(host, strconv.Itoa(port)), logins, func(key string) bool {
		seen = key
		return trust || len(keys) == 0 || slices.Contains(keys, key)
	})
	if err != nil {
		return nil, err
	}
	if !slices.Contains(keys, seen) {
		recorder.own.mutex.Lock()
		keys = append(recorder.own.settings.Keys[host], seen)
		recorder.own.settings.Keys[host] = keys[max(0, len(keys)-mostRobotKeys):]
		err = recorder.saveOwnSettings()
		recorder.own.mutex.Unlock()
		if err != nil {
			log.Printf("The robot's key cannot be saved: %v", err)
		}
	}
	return robot, nil
}

// saveOwnSettings needs the mutex of the own logs.
func (recorder *Recorder) saveOwnSettings() error {
	return saveFile(filepath.Join(recorder.folder, ownSettingsFile), recorder.own.settings)
}

// withRobot signs in, lists the logs on the robot and hands both on. The connection breaks off as soon as the robot may
// not be read any more, whatever is being read then.
func (recorder *Recorder) withRobot(
	ctx context.Context, trust bool, use func(ctx context.Context, robot *robotlog.Robot, files []robotlog.File) error,
) error {
	recorder.own.transfer.Lock()
	defer recorder.own.transfer.Unlock()
	if err := recorder.mayFetch(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		for ctx.Err() == nil {
			if err := recorder.mayFetch(); err != nil {
				cancel(err)
			}
			time.Sleep(watchRobotEvery)
		}
	}()
	robot, err := recorder.dialRobot(ctx, trust)
	if err == nil {
		defer robot.Close()
		stop := context.AfterFunc(ctx, robot.Close)
		defer stop()
		var files []robotlog.File
		if files, err = robot.Files(); err == nil {
			recorder.sawFiles(robot.User(), files)
			err = use(ctx, robot, files)
		}
	}
	if err != nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if broken := (net.Error)(nil); errors.As(err, &broken) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("the connection to the robot's files broke off")
	}
	return err
}

func (recorder *Recorder) sawFiles(user string, files []robotlog.File) {
	recorder.own.mutex.Lock()
	defer recorder.own.mutex.Unlock()
	recorder.own.user, recorder.own.checkedAt, recorder.own.files = user, recorder.now(), []OwnLogFile{}
	for _, file := range files[:min(len(files), mostFilesShown)] {
		recorder.own.files = append(recorder.own.files,
			OwnLogFile{file.Folder, file.Name, file.Bytes, file.Modified.UTC()})
	}
}

// fetchOwn gets the logs for the recordings that wait for one. It returns how long to wait before the next time.
func (recorder *Recorder) fetchOwn(ctx context.Context, waiting []Recording) (time.Duration, error) {
	copies := robotlog.Copies{Folder: filepath.Join(recorder.folder, copiesFolder)}
	again := time.Duration(0)
	err := recorder.withRobot(ctx, false, func(ctx context.Context, robot *robotlog.Robot, files []robotlog.File) error {
		for _, recording := range waiting {
			recorder.setOwn(recording.Id, OwnLog{State: OwnCopying})
			own, err := recorder.fetchOne(ctx, copies, robot, files, recording)
			if err != nil {
				recorder.setOwn(recording.Id, OwnLog{State: OwnWaiting})
				return err
			}
			if own.State == OwnNone && own.Problem == "" {
				recorder.own.mutex.Lock()
				recorder.own.tried[recording.Id]++
				tried := recorder.own.tried[recording.Id]
				recorder.own.mutex.Unlock()
				if own.Problem = "None of the robot's logs has this recording in it."; tried < ownTimesTried {
					own.State, again = OwnWaiting, ownTryAgain
				}
			}
			recorder.setOwn(recording.Id, own)
		}
		return nil
	})
	recorder.own.mutex.Lock()
	recorder.own.copying, recorder.own.done, recorder.own.of = "", 0, 0
	recorder.own.mutex.Unlock()
	copies.Tidy(copiesKept)
	if err != nil && recorder.mayFetch() == nil {
		again = ownAfterTrouble // It is not that the robot was enabled.
	}
	return again, err
}

// fetchOne looks for a recording in the logs that are on the robot. No state of its own and no problem means that it is in
// none of them; an error, that the robot could not be asked to the end.
func (recorder *Recorder) fetchOne(
	ctx context.Context, copies robotlog.Copies, robot *robotlog.Robot, files []robotlog.File, recording Recording,
) (OwnLog, error) {
	free, err := recorder.free(recorder.existingFolder())
	recorder.own.mutex.Lock()
	most := recorder.own.settings.MostBytes
	recorder.own.copying, recorder.own.done, recorder.own.of = recording.Id, 0, 0
	recorder.own.mutex.Unlock()
	if err == nil && free < leastFreeBytes+2*uint64(most) {
		return OwnLog{}, errors.New("the disk of the field's computer is almost full")
	}
	limits := robotlog.Limits{MostBytes: most, Rate: ownRate, May: recorder.mayFetch, Progress: func(done, of int64) {
		recorder.own.mutex.Lock()
		recorder.own.done, recorder.own.of = done, of
		recorder.own.mutex.Unlock()
	}}
	problem := ""
	for _, file := range likely(files, recording) {
		copied, err := copies.Fetch(ctx, robot, file, recording.StartUs+enabledWithin, limits)
		switch {
		case errors.Is(err, robotlog.ErrLater), errors.Is(err, robotlog.ErrEmpty), errors.Is(err, robotlog.ErrNotALog):
			continue
		case errors.Is(err, robotlog.ErrTooLarge):
			problem = sentence(err) + " Start the robot's program again to begin a new log."
			continue
		case err != nil:
			return OwnLog{}, err
		}
		own, found, err := recorder.cutOwn(copied, recording)
		if found || err != nil {
			return own, err
		}
	}
	return OwnLog{State: OwnNone, Problem: problem}, nil
}

func sentence(err error) string {
	text := err.Error()
	return strings.ToUpper(text[:1]) + text[1:] + "."
}

// likely are the logs that a recording may be in, the likeliest first: those that were written to after it ended, the
// earliest of them before the others. The robot's clock may be wrong, so none is left out for its time alone.
func likely(files []robotlog.File, recording Recording) []robotlog.File {
	end := recording.endedAt().Add(-robotClockOff)
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b robotlog.File) int {
		aAfter, bAfter := a.Modified.After(end), b.Modified.After(end)
		switch {
		case aAfter && bAfter:
			return a.Modified.Compare(b.Modified)
		case aAfter:
			return -1
		case bAfter:
			return 1
		}
		return b.Modified.Compare(a.Modified)
	})
	return files[:min(len(files), ownFilesTried)]
}

// cutOwn cuts a recording out of a log, if it is in it.
func (recorder *Recorder) cutOwn(copied string, recording Recording) (OwnLog, bool, error) {
	from, err := os.Open(copied)
	if err != nil {
		return OwnLog{}, false, err
	}
	defer from.Close()
	path := recorder.path(recording.Id, ownFile)
	to, err := os.Create(path + ".new")
	if errors.Is(err, os.ErrNotExist) {
		return OwnLog{State: OwnNone, Problem: "The recording was deleted."}, true, nil
	}
	if err != nil {
		return OwnLog{}, false, err
	}
	defer os.Remove(path + ".new") // Unless it has its name by then.
	endUs := recording.StartUs + int64(recording.Seconds*1e6)
	enables := enableWatch{fromUs: recording.StartUs}
	part, err := robotlog.Cut(from, to, recording.StartUs, endUs+ownAfterEnd.Microseconds(),
		robotlog.Watch{Wants: enables.wants, Value: enables.value})
	err = errors.Join(err, to.Close())
	if errors.Is(err, robotlog.ErrNotALog) {
		return OwnLog{}, false, nil
	}
	if err != nil {
		return OwnLog{}, false, err
	}
	sure, found := isIn(part, recording, endUs, enables.found)
	if !found {
		return OwnLog{}, false, nil
	}
	recorder.files.Lock() // Deleting takes it too, so the file does not come back into a folder that goes.
	defer recorder.files.Unlock()
	if _, err = recorder.Recording(recording.Id); err != nil {
		return OwnLog{State: OwnNone, Problem: "The recording was deleted."}, true, nil
	}
	if err = os.Rename(path+".new", path); err != nil {
		return OwnLog{}, false, err
	}
	return OwnLog{State: OwnReady, Bytes: part.Bytes, Sure: sure}, true, nil
}

// isIn decides whether a recording is in a log. The clock of a robot begins anew with each start, so that a time is in a
// log proves little by itself: the robot has to be enabled at that very moment, or the wall clocks have to agree.
func isIn(part robotlog.Part, recording Recording, endUs int64, enabled bool) (sure, found bool) {
	if part.Values == 0 || part.BeginUs > recording.StartUs+enabledWithin {
		return false, false
	}
	off := time.Duration(0)
	if part.WallUs > 0 {
		off = time.UnixMicro(part.WallUs).Sub(recording.Started).Abs()
	}
	if enabled {
		return part.WallUs > 0 && off < robotClockOff, off < robotClockWrong
	}
	// A recording that somebody started, or that went on in the next, does not begin with the robot being enabled.
	return false, part.WallUs > 0 && off < OwnLogWait && part.EndUs >= endUs-time.Second.Microseconds()
}

// enableWatch looks in a log for the robot being enabled at one moment, as WPILib or a logging library says it.
type enableWatch struct {
	fromUs int64
	before map[string]bool
	found  bool
}

// driverStationFlag is what WPILib's own copy of the driver station's state is called up to 2026.
const driverStationFlag = "ds:enabled"

func (watch *enableWatch) wants(name, kind string) bool {
	name = strings.TrimPrefix(name, namePrefix)
	return slices.Contains(controlNames, name) || kind == "boolean" &&
		(strings.EqualFold(name, driverStationFlag) || strings.HasSuffix(strings.ToLower(name), loggedFolder+"enabled"))
}

func (watch *enableWatch) value(name, kind string, atUs int64, payload []byte) {
	value, ok := logValue(kind, payload)
	if !ok {
		return
	}
	enabled := false
	switch value := value.(type) {
	case bool:
		enabled = value
	case []byte:
		enabled = newControl(value).enabled
	case int64:
		enabled = oldControl(value).enabled
	}
	if watch.before == nil {
		watch.before = map[string]bool{}
	}
	if enabled && !watch.before[name] && max(atUs-watch.fromUs, watch.fromUs-atUs) <= enabledWithin {
		watch.found = true
	}
	watch.before[name] = enabled
}

// OwnLogPath is the robot's own log of a recording.
func (recorder *Recorder) OwnLogPath(id string) (string, error) {
	recording, err := recorder.Recording(id)
	if err != nil {
		return "", err
	}
	if own := recording.OwnLog; own == nil || own.State != OwnReady {
		if own != nil && own.Problem != "" {
			return "", fmt.Errorf("%w: %s", ErrNoOwnLog, own.Problem)
		}
		return "", ErrNoOwnLog
	}
	return recorder.path(id, ownFile), nil
}

// FetchOwnLog asks once more, or for the first time, for the robot's own log of a recording.
func (recorder *Recorder) FetchOwnLog(id string) (Recording, error) {
	recorder.own.mutex.Lock()
	on := recorder.own.settings.On
	delete(recorder.own.tried, id)
	recorder.own.mutex.Unlock()
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	switch {
	case recording == nil:
		return Recording{}, ErrNoRecording
	case recording.GoingOn:
		return Recording{}, ErrGoingOn
	case !on:
		return Recording{}, errors.New("fetching the robot's own logs is off. Turn it on in the settings of the robot page")
	}
	if own := recording.OwnLog; own == nil || own.State == OwnNone {
		recording.OwnLog, recording.unsaved = &OwnLog{State: OwnWaiting}, true
	}
	return recorder.shown(recording), nil
}

// OwnLogStatus says how the fetching goes.
func (recorder *Recorder) OwnLogStatus() OwnLogStatus {
	holds := recorder.mayFetch()
	waiting := 0
	recorder.mutex.Lock()
	for _, recording := range recorder.list {
		if own := recording.OwnLog; own != nil && (own.State == OwnWaiting || own.State == OwnCopying) {
			waiting++
		}
	}
	recorder.mutex.Unlock()
	hasPassword := recorder.password() != ""
	recorder.own.mutex.Lock()
	defer recorder.own.mutex.Unlock()
	own := &recorder.own
	status := OwnLogStatus{
		On: own.settings.On, User: own.settings.User, HasPassword: own.settings.User != "" && hasPassword,
		Port: own.settings.Port, MostBytes: own.settings.MostBytes, Waiting: waiting, Copying: own.copying,
		Done: own.done, Of: own.of, Problem: own.problem, SignedInAs: own.user, Files: slices.Clone(own.files),
	}
	if own.settings.On && holds != nil {
		status.Holds = holds.Error()
	}
	if !own.checkedAt.IsZero() {
		at := own.checkedAt.UTC()
		status.CheckedAt = &at
	}
	return status
}

// ChangeOwnLogs changes the settings.
func (recorder *Recorder) ChangeOwnLogs(change OwnLogChange) error {
	recorder.own.mutex.Lock()
	defer recorder.own.mutex.Unlock()
	before := recorder.own.settings
	settings := before
	if change.On != nil {
		settings.On = *change.On
	}
	if change.User != nil {
		settings.User = *change.User
	}
	if change.Port != nil {
		settings.Port = *change.Port
	}
	if change.MostBytes != nil {
		settings.MostBytes = *change.MostBytes
	}
	if err := settings.check(); err != nil {
		return err
	}
	if change.Password != nil && len(*change.Password) > mostLoginLetters {
		return errors.New("the password is too long")
	}
	path, err := recorder.passwordPath()
	if err != nil {
		return errors.New("the folder for passwords on this computer cannot be opened")
	}
	switch {
	case settings.User == "" || change.Password == nil && settings.User != before.User:
		// The password is that user's and no other's.
		if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	case change.Password != nil:
		// A key may have been accepted by itself, with a login that robots come with. That is not enough for this one.
		settings.Keys = map[string][]string{}
		err = secrets.Write(path, []byte(*change.Password))
	}
	if err != nil {
		return errors.New("the password cannot be saved on this computer")
	}
	recorder.own.settings, recorder.own.problem = settings, ""
	if err = recorder.saveOwnSettings(); err != nil {
		recorder.own.settings = before
	}
	return err
}

// CheckOwnLogs signs in to the robot and lists its logs. Somebody asked for it at the robot that is there now, so that one
// is accepted from here on.
func (recorder *Recorder) CheckOwnLogs(ctx context.Context) error {
	err := recorder.withRobot(ctx, true, func(context.Context, *robotlog.Robot, []robotlog.File) error { return nil })
	recorder.own.mutex.Lock()
	defer recorder.own.mutex.Unlock()
	if recorder.own.problem = ""; err != nil {
		recorder.own.problem = err.Error()
	}
	return err
}
