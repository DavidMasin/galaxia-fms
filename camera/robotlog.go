package camera

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// What the robots did in a match, beside its film. The FMS logs every robot twice a second; after the match this
// computer asks for those logs and keeps them with the recording, so that they can be looked at together later, with
// or without the FMS. The films stay where they are.

const (
	robotLogFile = "robots.json"
	// How long to wait after a round with nothing to ask for, and after one that the FMS refused, as one from before it
	// knew this question does.
	askLogsEvery  = 3 * time.Second
	askLogsLater  = time.Minute
	logsMayBeLate = time.Second
	// A recording without logs is asked for again after 10, 20, 40 and 80 seconds, and then at the next start.
	askEmptyAgain    = 10 * time.Second
	mostEmptyAnswers = 5
)

var (
	//go:embed replay.html
	replayPage []byte
	//go:embed replay.js
	replayScript []byte
)

// reviewPages are the replay page, with film and robots' data on one time line, under /recordings/ as others may not see it.
var reviewPages = map[string]struct {
	kind string
	data []byte
}{
	"review":    {"text/html; charset=utf-8", replayPage},
	"replay.js": {"text/javascript; charset=utf-8", replayScript},
	"share.js":  {"text/javascript; charset=utf-8", shareScript},
}

// robotLog is one robot in one match. What was measured is passed on as the FMS gave it.
type robotLog struct {
	Match    string          `json:"match"`
	Team     int             `json:"team"`
	Station  string          `json:"station"`
	StartsAt float64         `json:"starts_at"` // The start of the match's clock, in seconds since the recording's start.
	Samples  json.RawMessage `json:"samples"`
	Report   json.RawMessage `json:"report"`
}

type robotLogs struct {
	BrownoutRiskVolts float64 `json:"brownout_risk_volts"`
	// ClockUnknown: the clocks were compared only after the recording, and one can have been set in between.
	ClockUnknown bool       `json:"clock_unknown"`
	Robots       []robotLog `json:"robots"`
}

// emptyLog is a recording that the FMS had no logs of: practice by the timer never has any, but a match's can come late.
type emptyLog struct {
	times int
	again time.Time // Not to be asked for before.
}

// collectRobotLogs asks for the logs of one recording after another until the context ends. It has a goroutine of its
// own, as following the match must not wait for the FMS's disk.
func (follower *FmsFollower) collectRobotLogs(ctx context.Context) {
	empty := map[string]*emptyLog{}
	for {
		wait := askLogsEvery
		if err := follower.askRobotLog(ctx, empty); err != nil && ctx.Err() == nil {
			wait = askLogsLater
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// askRobotLog gets the logs of the newest recording that has none. Never during a match: the FMS has better things to
// do then, and the match's own log is not whole.
func (follower *FmsFollower) askRobotLog(ctx context.Context, empty map[string]*emptyLog) error {
	follower.mutex.Lock()
	ready := follower.match != nil && !follower.match.running()
	ahead := follower.clockAhead.Seconds()
	follower.mutex.Unlock()
	if !ready {
		return nil
	}
	recorder, now := follower.recorder, follower.now()
	recorder.mutex.Lock()
	var recording Recording
	for _, known := range slices.Backward(recorder.list) {
		tried := empty[known.Id]
		waits := tried != nil && (tried.times >= mostEmptyAnswers || now.Before(tried.again))
		// An enable outside of a match has none, and there are hundreds of them.
		if !known.GoingOn && !known.RobotLog && !waits && known.Kind != KindEnable {
			recording = known.clone()
			break
		}
	}
	recorder.mutex.Unlock()
	if recording.Id == "" {
		return nil
	}
	if recording.ClockAhead != nil {
		ahead = *recording.ClockAhead
	}
	// By the FMS's clock from here on.
	started := recording.Started.Add(time.Duration(ahead * float64(time.Second)))
	ended := started.Add(time.Duration(recording.Seconds * float64(time.Second))).Add(logsMayBeLate)
	query := url.Values{"from": {started.UTC().Format(time.RFC3339Nano)}, "to": {ended.UTC().Format(time.RFC3339Nano)}}
	var answer struct {
		BrownoutRiskVolts float64 `json:"brownoutRiskVolts"`
		Logs              []struct {
			robotLog
			Start time.Time `json:"start"`
		} `json:"logs"`
	}
	err := follower.requestWith(ctx, follower.patient, http.MethodGet, "/api/v1/match_logs?"+query.Encode(), nil, &answer)
	if err != nil {
		return err
	}
	if len(answer.Logs) == 0 {
		tried := empty[recording.Id]
		if tried == nil {
			tried = &emptyLog{}
			empty[recording.Id] = tried
		}
		tried.times++
		tried.again = now.Add(askEmptyAgain << (tried.times - 1))
		return nil
	}
	logs := robotLogs{BrownoutRiskVolts: answer.BrownoutRiskVolts, ClockUnknown: recording.ClockAhead == nil}
	for _, one := range answer.Logs {
		one.StartsAt = math.Round(one.Start.Sub(started).Seconds()*1000) / 1000
		logs.Robots = append(logs.Robots, one.robotLog)
	}
	data, err := json.Marshal(logs)
	if err != nil {
		return err
	}
	return recorder.keepRobotLog(recording.Id, data)
}

// keepRobotLog writes the logs beside a recording's films, and waits until that is done.
func (recorder *Recorder) keepRobotLog(id string, data []byte) error {
	return recorder.keepBeside(id, robotLogFile, data, func(recording *Recording) { recording.RobotLog = true })
}

// keepBeside writes a file into a recording's folder, waits until that is done, and notes in the recording that it is
// there.
func (recorder *Recorder) keepBeside(id, file string, data []byte, note func(*Recording)) error {
	path := filepath.Join(recorder.folder, id, file)
	var err error
	recorder.disk.add(func() { err = replaceFile(path, data) })
	recorder.disk.flush()
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		// Deleted in the meantime, and this must not be what is left of it.
		_ = os.Remove(path)
		_ = os.Remove(filepath.Dir(path))
		return nil
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("Could not keep the robots' data of %q: %v", id, err)
		}
		return err
	}
	note(recording)
	recorder.saveChange(recording)
	return nil
}
