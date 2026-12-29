package camera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/DavidMasin/galaxia-fms/doglog/timing"
)

// Where a film lies beside what the robot logged. A recording's films have their start by this computer's clock, the
// robot's recordings by the FMS's and the robot's own. What nobody here can measure is how long a camera itself needs
// until its computer has a picture: a person sees that when the robot is enabled, and tells it to the replay page.

const (
	delaysFile = "camera-delays.json"
	// More than any camera needs. What is more is a mistake.
	longestDelay = 5.0
	// Of recordings from before it was noted how well the clocks were compared.
	clockNotedMs = 50

	clockAsks    = 5
	clockNear    = 10 * time.Millisecond // An answer that takes less than this needs no second one.
	timingFailed = "The camera's delay could not be kept: "
)

// LineUp says how a recording's films and the robot's logs lie beside each other. Until the robot's recordings are known
// it is about the films alone.
func (recorder *Recorder) LineUp(id string) (timing.Plan, error) {
	recorder.mutex.Lock()
	found := recorder.find(id)
	if found == nil {
		recorder.mutex.Unlock()
		return timing.Plan{}, os.ErrNotExist
	}
	recording := found.clone()
	recorder.mutex.Unlock()

	wanted := timing.Recording{Started: recording.Started, Seconds: recording.Seconds, Clip: recording.Kind == KindClip,
		ClockUnknown: recording.ClockAhead == nil, ClockMs: clockNotedMs}
	if recording.ClockWithinMs > 0 {
		wanted.ClockMs = recording.ClockWithinMs
	}
	for _, camera := range recording.Cameras {
		if camera.File != "" {
			wanted.Films = append(wanted.Films, timing.Film{File: camera.base + ".mp4", StartsAt: camera.StartsAt,
				Seconds: camera.Seconds, Checked: camera.Checked})
		}
	}
	if !recording.RobotData {
		return timing.LineUp(wanted), nil
	}
	recorder.values.Lock()
	data, err := os.ReadFile(filepath.Join(recorder.folder, id, robotValuesFile))
	recorder.values.Unlock()
	if err != nil {
		return timing.Plan{}, err
	}
	var values robotValues
	if err := json.Unmarshal(data, &values); err != nil {
		return timing.Plan{}, errors.New("The robot's values of this recording could not be read")
	}
	wanted.ClockUnknown = wanted.ClockUnknown || values.ClockUnknown
	for _, kept := range values.Recordings {
		var about struct {
			StartUs int64 `json:"startUs"`
			Timing  *struct {
				StartedAt time.Time `json:"startedAt"`
				WithinMs  float64   `json:"withinMs"`
			} `json:"timing"`
		}
		if err := json.Unmarshal(kept.About, &about); err != nil {
			return timing.Plan{}, errors.New("The FMS's words about the robot's recording could not be read")
		}
		robot := timing.Robot{Id: kept.Id, StartUs: about.StartUs,
			Started: recording.Started.Add(time.Duration(kept.StartsAt * float64(time.Second)))}
		if about.Timing != nil {
			robot.WithinMs = int(math.Ceil(max(about.Timing.WithinMs, 1)))
			if recording.ClockAhead != nil {
				robot.Started = about.Timing.StartedAt.Add(-time.Duration(*recording.ClockAhead * float64(time.Second)))
			}
		}
		wanted.Robots = append(wanted.Robots, robot)
	}
	return timing.LineUp(wanted), nil
}

// cameraDelays are how many seconds the pictures of the cameras are older than they seem, as people measured them. The
// caller holds the mutex.
func (recorder *Recorder) cameraDelays() map[string]float64 {
	if recorder.delays == nil {
		recorder.delays = map[string]float64{}
		data, err := os.ReadFile(filepath.Join(recorder.folder, delaysFile))
		if err == nil {
			err = json.Unmarshal(data, &recorder.delays)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("The delays of the cameras could not be read: %v", err)
			recorder.delays = map[string]float64{}
		}
	}
	return recorder.delays
}

// lineUp takes the known delay of its camera into account for a film that just began. The caller holds the mutex.
func (recorder *Recorder) lineUp(film *RecordedCamera) {
	if delay, known := recorder.cameraDelays()[film.Name]; known {
		film.Late, film.Checked = delay, true
		film.StartsAt -= delay
	}
}

// Correct sets how much older than they seem the pictures of one camera in a recording are, in seconds. With always it
// goes for what this camera films from now on too.
func (recorder *Recorder) Correct(id, camera string, late float64, always bool) error {
	if !(math.Abs(late) <= longestDelay) { // Written so that it also refuses what is no number.
		return fmt.Errorf("a camera is at most %.0f seconds late", longestDelay)
	}
	late = math.Round(late*1000) / 1000
	recorder.mutex.Lock()
	recording := recorder.find(id)
	if recording == nil {
		recorder.mutex.Unlock()
		return os.ErrNotExist
	}
	films := 0
	if !recording.GoingOn {
		for _, film := range recording.Cameras {
			if film.Name == camera {
				film.StartsAt += film.Late - late
				film.Late, film.Checked = late, true
				films++
			}
		}
	}
	if films == 0 {
		goingOn := recording.GoingOn
		recorder.mutex.Unlock()
		if goingOn {
			return errors.New("this recording is still going on")
		}
		return errors.New("this recording has no film of that camera")
	}
	recorder.save(recording)
	if always {
		delays := recorder.cameraDelays()
		delays[camera] = late
		data, _ := json.MarshalIndent(delays, "", "  ")
		path := filepath.Join(recorder.folder, delaysFile)
		recorder.disk.add(func() {
			if err := replaceFile(path, data); err != nil {
				recorder.mutex.Lock()
				recorder.fail(timingFailed + plainDisk(err))
				recorder.mutex.Unlock()
			}
		})
	}
	tell := recorder.OnTiming
	recorder.mutex.Unlock()
	if tell != nil {
		tell(id)
	}
	return nil
}

// askClock compares the FMS's clock with this computer's. A busy network or computer makes a single answer wrong by half
// of what it took, which is as much as a film may be off. So the fastest of a few counts, and an older one that was
// better stays, for as long as the clocks cannot have drifted further than that.
func (follower *FmsFollower) askClock(ctx context.Context) error {
	var ahead, within time.Duration
	for i := range clockAsks {
		var clock struct {
			Us int64 `json:"us"`
		}
		sent := follower.now()
		if err := follower.request(ctx, http.MethodGet, "/api/v1/time", nil, &clock); err != nil {
			return err
		}
		trip := max(follower.now().Sub(sent), 0)
		if i == 0 || trip/2 < within {
			ahead, within = time.UnixMicro(clock.Us).Sub(sent.Add(trip/2)), trip/2
		}
		if trip < clockNear {
			break
		}
	}
	now := follower.now()
	recorder := follower.recorder
	recorder.mutex.Lock()
	known := recorder.clockAhead != nil
	if known {
		before := time.Duration(*recorder.clockAhead * float64(time.Second))
		age := max(now.Sub(recorder.comparedAt), 0)
		was := recorder.clockWithin + time.Duration(age.Seconds()*float64(clocksDrift))
		// When they cannot both be right, one of the clocks was set.
		known = was < within && (ahead-before).Abs() <= was+within
	}
	if !known {
		seconds := ahead.Seconds()
		recorder.clockAhead, recorder.clockWithin, recorder.comparedAt = &seconds, within, now
	}
	ahead = time.Duration(*recorder.clockAhead * float64(time.Second))
	recorder.mutex.Unlock()
	follower.mutex.Lock()
	follower.clockAhead = ahead
	follower.mutex.Unlock()
	return nil
}

// clockWithinMs is how far off the comparison with the FMS's clock can be, at least 1; 0 when nobody compared them. The
// caller holds the mutex.
func (recorder *Recorder) clockWithinMs() int {
	if recorder.clockAhead == nil {
		return 0
	}
	age := max(recorder.now().Sub(recorder.comparedAt), 0)
	within := recorder.clockWithin + time.Duration(age.Seconds()*float64(clocksDrift))
	return int(within.Milliseconds()) + 1
}

// showTiming answers with how a recording's films and logs lie beside each other.
func (recorder *Recorder) showTiming(w http.ResponseWriter, id string) {
	plan, err := recorder.LineUp(id)
	switch {
	case errors.Is(err, os.ErrNotExist):
		answerJson(w, http.StatusNotFound, map[string]string{"error": "there is no such recording"})
	case err != nil:
		answerJson(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		answerJson(w, http.StatusOK, plan)
	}
}
