package camera

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What the robot told of itself while a film was made, beside that film. The FMS keeps a recording of every enable
// (its page Run, Robot). Some seconds after a recording this computer asks which of those fall into it, and keeps the
// battery, the values that somebody pinned, and what the field's sensors saw. Any other value is asked for when somebody
// chooses it on the replay page, and is kept from then on.

const (
	robotValuesFile = "robot.json"
	// Every value that the FMS gives at once, and how many are kept without being asked for, and in all.
	valuesAtOnce = 12
	valuesKept   = 36
	mostValues   = 120
	// Points of one value for a film, over all the robot's recordings in it.
	mostValuePoints  = 6000
	leastValuePoints = 200
	// A robot that was enabled more often than this in one film has only the first ones beside it.
	mostRobotRecordings = 40
	robotListPage       = 100
	mostRobotListPages  = 20
	runsAsked           = 200
	mostTextLetters     = 200
	fieldValues         = "/Field/"
	systemBattery       = "/sys/battery"
)

// RecordedRun is the practice run that a recording is of.
type RecordedRun struct {
	Id       int       `json:"id"`
	Driver   string    `json:"driver"`
	Part     string    `json:"part"`
	PartId   string    `json:"part_id,omitempty"` // Which part, as Part can be a drill's name that somebody typed.
	Note     string    `json:"note"`
	StartsAt float64   `json:"starts_at"` // Seconds since the recording's start.
	Marks    []float64 `json:"marks"`     // Presses of "mark", in seconds since the run's start.
}

// keptSeries is one value over time, in seconds since the start of the robot's recording.
type keptSeries struct {
	Name   string    `json:"name"`
	Kind   string    `json:"kind"` // number or flag.
	Times  []float64 `json:"times"`
	Values []any     `json:"values"`
	Cut    bool      `json:"cut,omitempty"` // It changed so often that only its start is here.
}

// valueName is a value that there is, whether it is kept or not.
type valueName struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// keptRobot is one recording of the robot.
type keptRobot struct {
	Id       string          `json:"id"`
	StartsAt float64         `json:"starts_at"` // In seconds since the film recording's start; can be less than zero.
	About    json.RawMessage `json:"about"`     // As the FMS tells it: modes, marks, alerts, code.
	Names    []valueName     `json:"names"`
	Series   []keptSeries    `json:"series"`
	Battery  string          `json:"battery,omitempty"` // The number on its label.
}

type robotValues struct {
	// ClockUnknown: the clocks were compared only after the recording, and one can have been set in between.
	ClockUnknown bool        `json:"clock_unknown"`
	Recordings   []keptRobot `json:"recordings"`
}

// robotRecording is what this has to know of a recording of the FMS.
type robotRecording struct {
	Id      string    `json:"id"`
	Started time.Time `json:"started"` // By the FMS's clock.
	Seconds float64   `json:"seconds"`
	GoingOn bool      `json:"goingOn"`
	Limits  []struct {
		Topic string `json:"topic"`
	} `json:"limits"`
	about json.RawMessage
}

var errStillGoingOn = errors.New("the robot's recording is still going on")

// collectRobotValues fills in one recording after another until the context ends, in a goroutine of its own like
// collectRobotLogs.
func (follower *FmsFollower) collectRobotValues(ctx context.Context) {
	empty := map[string]*emptyLog{}
	for {
		wait := askLogsEvery
		if err := follower.askRobotValues(ctx, empty); err != nil && ctx.Err() == nil {
			wait = askLogsLater
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// askRobotValues fills in the newest recording that has not been yet. Never during a match, as askRobotLog.
func (follower *FmsFollower) askRobotValues(ctx context.Context, empty map[string]*emptyLog) error {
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
		if !known.GoingOn && !known.RobotData && !known.Asked && (tried == nil || !now.Before(tried.again)) {
			recording = known.clone()
			break
		}
	}
	recorder.mutex.Unlock()
	if recording.Id == "" {
		return nil
	}
	tried := empty[recording.Id]
	if tried == nil {
		tried = &emptyLog{}
		empty[recording.Id] = tried
	}
	if recording.ClockAhead != nil {
		ahead = *recording.ClockAhead
	}
	// By the FMS's clock from here on.
	started := recording.Started.Add(time.Duration(ahead * float64(time.Second)))
	ended := started.Add(time.Duration(recording.Seconds * float64(time.Second)))

	if recording.Kind == KindMatch && recording.Run == nil {
		if err := follower.askRun(ctx, recording.Id, started, ended); err != nil && !isRefused(err) {
			return err // One from before it knew practice runs, or one that does not tell them, has none.
		}
	}
	found, err := follower.robotRecordings(ctx, started, ended)
	if errors.Is(err, errStillGoingOn) {
		tried.again = now.Add(askEmptyAgain)
		return nil
	}
	if err != nil {
		tried.again = now.Add(askLogsLater) // Others may be asked for meanwhile, but not this one again at once.
		if isRefused(err) {
			recorder.noValues(robotProblem(err))
		}
		return err
	}
	recorder.noValues("")
	if len(found) == 0 {
		tried.times++
		tried.again = now.Add(askEmptyAgain << (tried.times - 1))
		if tried.times >= mostEmptyAnswers {
			delete(empty, recording.Id)
			recorder.nothingMore(recording.Id)
		}
		return nil
	}
	values := robotValues{ClockUnknown: recording.ClockAhead == nil, Recordings: []keptRobot{}}
	pins := follower.askPins(ctx)
	points := max(mostValuePoints/len(found), leastValuePoints)
	batteries := follower.askBatteries(ctx, started.Add(-longestEnable))
	for _, robot := range found {
		kept, err := follower.askRobotRecording(ctx, robot, pins, points)
		if err != nil {
			tried.again = now.Add(askLogsLater)
			return err
		}
		kept.StartsAt = math.Round(robot.Started.Sub(started).Seconds()*1000) / 1000
		kept.Battery = batteries.of(robot)
		values.Recordings = append(values.Recordings, kept)
	}
	delete(empty, recording.Id)
	return recorder.keepRobotValues(recording.Id, values)
}

// robotProblem says in plain words why the FMS tells nothing about the robot.
func robotProblem(err error) string {
	var refusal fmsRefusal
	if errors.As(err, &refusal) && refusal.status == http.StatusNotFound {
		return "This FMS is from before it knew the robot. It needs version 1.3.0 or newer."
	}
	return "The FMS does not tell this program about the robot: its API token has to be of a role that may reach the robot."
}

func (recorder *Recorder) noValues(problem string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if problem != "" && problem != recorder.valuesProblem {
		log.Printf("The robot's values do not come beside the films. %s", problem)
	}
	recorder.valuesProblem = problem
}

// isRefused says whether the FMS answered, but not with what was asked for: it does not know the question, or this
// program may not ask it.
func isRefused(err error) bool {
	var refusal fmsRefusal
	return errors.As(err, &refusal) && refusal.status < http.StatusInternalServerError
}

// askRun finds the practice run that was recorded. What is written about it later stays in the FMS.
func (follower *FmsFollower) askRun(ctx context.Context, id string, started, ended time.Time) error {
	var answer struct {
		Runs []struct {
			Id        int       `json:"id"`
			StartedAt time.Time `json:"startedAt"`
			Driver    string    `json:"driver"`
			Part      string    `json:"part"`
			PartName  string    `json:"partName"`
			Note      string    `json:"note"`
			Marks     []float64 `json:"marks"`
		} `json:"runs"`
	}
	path := "/api/v1/practice/runs?limit=" + strconv.Itoa(runsAsked)
	if err := follower.requestWith(ctx, follower.patient, http.MethodGet, path, nil, &answer); err != nil {
		return err
	}
	for _, run := range answer.Runs {
		if run.StartedAt.Before(started) || run.StartedAt.After(ended) {
			continue
		}
		recorder := follower.recorder
		recorder.mutex.Lock()
		defer recorder.mutex.Unlock()
		if recording := recorder.find(id); recording != nil {
			recording.Run = &RecordedRun{
				Id: run.Id, Driver: cutText(run.Driver), Part: cutText(run.PartName), PartId: run.Part, Note: cutText(run.Note),
				StartsAt: math.Round(run.StartedAt.Sub(started).Seconds()*1000) / 1000,
				Marks:    append([]float64{}, run.Marks[:min(len(run.Marks), maxMarks)]...),
			}
			recorder.saveChange(recording)
		}
		return nil
	}
	return nil
}

func cutText(text string) string {
	if letters := []rune(text); len(letters) > mostTextLetters {
		return string(letters[:mostTextLetters])
	}
	return text
}

// robotRecordings lists the FMS's recordings of the robot that were made at a time, the oldest first.
func (follower *FmsFollower) robotRecordings(ctx context.Context, from, to time.Time) ([]robotRecording, error) {
	var found []robotRecording
	before := ""
	for range mostRobotListPages {
		var answer struct {
			Recordings []json.RawMessage `json:"recordings"`
		}
		path := fmt.Sprintf("/api/v1/robot/recordings?limit=%d&before=%s", robotListPage, url.QueryEscape(before))
		if err := follower.requestWith(ctx, follower.patient, http.MethodGet, path, nil, &answer); err != nil {
			return nil, err
		}
		earlier := false
		for _, about := range answer.Recordings {
			one := robotRecording{about: about}
			if err := json.Unmarshal(about, &one); err != nil {
				return nil, errors.New("the FMS's list of the robot's recordings could not be read")
			}
			before = one.Id
			ends := one.Started.Add(time.Duration(one.Seconds * float64(time.Second)))
			// They are listed by their start, and none is longer than this.
			earlier = one.Started.Before(from.Add(-24 * time.Hour))
			if !one.Started.Before(to) || !ends.After(from) {
				continue
			}
			if one.GoingOn {
				return nil, errStillGoingOn
			}
			found = append(found, one)
		}
		if earlier || len(answer.Recordings) < robotListPage {
			break
		}
	}
	slices.SortFunc(found, func(a, b robotRecording) int { return a.Started.Compare(b.Started) })
	return found[:min(len(found), mostRobotRecordings)], nil
}

// askPins gives the values that people want to see on the FMS's robot page. Without an answer there are none.
func (follower *FmsFollower) askPins(ctx context.Context) []string {
	var robot struct {
		Pins []string `json:"pins"`
	}
	_ = follower.request(ctx, http.MethodGet, "/api/v1/robot", nil, &robot)
	return robot.Pins
}

func (follower *FmsFollower) askRobotRecording(ctx context.Context, robot robotRecording, pins []string,
	points int) (keptRobot, error) {
	kept := keptRobot{Id: robot.Id, About: robot.about, Names: []valueName{}, Series: []keptSeries{}}
	var answer struct {
		Values []valueName `json:"values"`
	}
	err := follower.requestWith(ctx, follower.patient, http.MethodGet, robotPath(robot.Id)+"/values", nil, &answer)
	if err != nil {
		return kept, err
	}
	for _, value := range answer.Values {
		if value.Kind == "number" || value.Kind == "flag" {
			kept.Names = append(kept.Names, value)
		}
	}
	wanted := chooseValues(kept.Names, pins, robot)
	for start := 0; start < len(wanted); start += valuesAtOnce {
		names := wanted[start:min(start+valuesAtOnce, len(wanted))]
		series, err := follower.askSeries(ctx, robot.Id, names, points)
		if err != nil && ctx.Err() == nil && !isRefused(err) {
			// One that changes all the time can be too much for one answer. The others need not go with it.
			for _, name := range names {
				if one, err := follower.askSeries(ctx, robot.Id, []string{name}, points); err == nil {
					series = append(series, one...)
				}
			}
			if len(series) == 0 {
				return kept, err
			}
		} else if err != nil {
			return kept, err
		}
		kept.Series = append(kept.Series, series...)
	}
	return kept, nil
}

func robotPath(id string) string {
	return "/api/v1/robot/recordings/" + url.PathEscape(id)
}

// isBattery says whether a value is the battery's voltage, by the names that robot programs give it.
func isBattery(name string) bool {
	return name == systemBattery || strings.EqualFold(name[strings.LastIndex(name, "/")+1:], "batteryvoltage")
}

// chooseValues picks what is kept without being asked for: the battery, the pins, what has a limit that was broken, and
// then the field's sensors.
func chooseValues(names []valueName, pins []string, robot robotRecording) []string {
	rank := func(name string) int {
		switch {
		case isBattery(name):
			return 1
		case slices.Contains(pins, name):
			return 2
		}
		for _, limit := range robot.Limits {
			if limit.Topic == name {
				return 3
			}
		}
		if strings.HasPrefix(name, fieldValues) {
			return 4
		}
		return 0
	}
	var wanted []string
	for _, value := range names {
		if rank(value.Name) > 0 {
			wanted = append(wanted, value.Name)
		}
	}
	slices.SortStableFunc(wanted, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	return wanted[:min(len(wanted), valuesKept)]
}

func (follower *FmsFollower) askSeries(ctx context.Context, id string, names []string, points int) ([]keptSeries, error) {
	query := url.Values{"name": names, "points": {strconv.Itoa(min(points, 5000))}}
	var answer struct {
		Series []keptSeries `json:"series"`
	}
	path := robotPath(id) + "/series?" + query.Encode()
	if err := follower.requestWith(ctx, follower.patient, http.MethodGet, path, nil, &answer); err != nil {
		return nil, err
	}
	series := []keptSeries{}
	for _, one := range answer.Series {
		if one.Kind != "number" && one.Kind != "flag" || len(one.Times) != len(one.Values) {
			continue
		}
		one.shorten(points)
		series = append(series, one)
	}
	return series, nil
}

// shorten leaves out what says nothing new, and what would be too much. The FMS has thinned out numbers, but not flags.
func (series *keptSeries) shorten(points int) {
	times, values := []float64{}, []any{}
	for i, value := range series.Values {
		if series.Kind == "flag" && i > 0 && value == series.Values[i-1] {
			continue
		}
		if len(times) >= 2*points {
			series.Cut = true
			break
		}
		times, values = append(times, series.Times[i]), append(values, value)
	}
	series.Times, series.Values = times, values
}

// askValue gets one more value of a recording of the robot, for the replay page.
func (follower *FmsFollower) askValue(ctx context.Context, robot, name string) (keptSeries, error) {
	series, err := follower.askSeries(ctx, robot, []string{name}, mostValuePoints/2)
	switch {
	case isRefused(err):
		return keptSeries{}, errors.New("The FMS does not have this recording of the robot any more, or does not give it")
	case err != nil:
		return keptSeries{}, errors.New("The FMS does not answer. Only the values that are kept with the film can be shown")
	case len(series) == 0:
		return keptSeries{}, errors.New("The FMS has nothing under this name")
	}
	series[0].Name = name
	return series[0], nil
}

// nothingMore notes that a recording is as whole as it will be. One without a film and without anything about a robot is
// of no use to anybody, and goes.
func (recorder *Recorder) nothingMore(id string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return
	}
	if recording.automatic() && len(recording.Cameras) == 0 && !recording.RobotLog && !recording.RobotData &&
		recording.NoFilm == "" {
		if err := recorder.removeFiles(recording); err == nil {
			recorder.forget(recording)
			recorder.tellDeleted(recording, false)
			return
		}
	}
	recording.Asked = true
	recorder.saveChange(recording)
}

// keepRobotValues writes the values beside a recording's films.
func (recorder *Recorder) keepRobotValues(id string, values robotValues) error {
	recorder.values.Lock()
	defer recorder.values.Unlock()
	return recorder.writeRobotValues(id, values)
}

// writeRobotValues is for whoever holds recorder.values.
func (recorder *Recorder) writeRobotValues(id string, values robotValues) error {
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return recorder.keepBeside(id, robotValuesFile, data, func(recording *Recording) {
		recording.RobotData, recording.Robots = true, nil
		for _, robot := range values.Recordings {
			recording.Robots = append(recording.Robots, robot.Id)
		}
	})
}

// showValue answers with one value of a recording of the robot, from beside the film if it is there.
func (recorder *Recorder) showValue(w http.ResponseWriter, r *http.Request, id string) {
	robot, name := r.URL.Query().Get("robot"), r.URL.Query().Get("name")
	series, err := recorder.value(r.Context(), id, robot, name)
	switch {
	case errors.Is(err, os.ErrNotExist):
		answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such value"})
	case err != nil:
		answerJson(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
	default:
		answerJson(w, http.StatusOK, series)
	}
}

func (recorder *Recorder) value(ctx context.Context, id, robot, name string) (keptSeries, error) {
	recorder.mutex.Lock()
	recording := recorder.find(id)
	there := recording != nil && recording.RobotData
	recorder.mutex.Unlock()
	if !there {
		return keptSeries{}, os.ErrNotExist
	}
	read := func() (values robotValues, one *keptRobot, err error) {
		data, err := os.ReadFile(filepath.Join(recorder.folder, id, robotValuesFile))
		if err != nil {
			return values, nil, err
		}
		if err = json.Unmarshal(data, &values); err != nil {
			return values, nil, errors.New("The robot's values of this recording could not be read")
		}
		for i := range values.Recordings {
			if values.Recordings[i].Id == robot {
				return values, &values.Recordings[i], nil
			}
		}
		return values, nil, os.ErrNotExist
	}
	named := func(series keptSeries) bool { return series.Name == name }
	_, one, err := read()
	if err != nil {
		return keptSeries{}, err
	}
	if index := slices.IndexFunc(one.Series, named); index >= 0 {
		return one.Series[index], nil
	}
	// Only what the list has: nobody can make the FMS look for something else through here.
	if !slices.ContainsFunc(one.Names, func(value valueName) bool { return value.Name == name }) {
		return keptSeries{}, os.ErrNotExist
	}
	if recorder.askValue == nil {
		return keptSeries{}, errors.New("This program does not follow an FMS")
	}
	series, err := recorder.askValue(ctx, robot, name)
	if err != nil {
		return keptSeries{}, err
	}
	recorder.values.Lock()
	defer recorder.values.Unlock()
	// Read again: another one may have come in the meantime.
	values, one, err := read()
	if err == nil && !slices.ContainsFunc(one.Series, named) && len(one.Series) < mostValues {
		one.Series = append(one.Series, series)
		if err := recorder.writeRobotValues(id, values); err != nil {
			log.Printf("A value could not be kept with the film: %v", err)
		}
	}
	return series, nil
}
