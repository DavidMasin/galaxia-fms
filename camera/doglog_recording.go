package camera

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"log"
	"os"
	"path/filepath"
	"slices"
)

// dogLogRecording is a recording as the packages under doglog/ take it. What a person wrote about it is left out, but for
// the name.
func (recorder *Recorder) dogLogRecording(id string) (doglog.Recording, error) {
	recorder.mutex.Lock()
	found := recorder.find(id)
	if found == nil {
		recorder.mutex.Unlock()
		return doglog.Recording{}, os.ErrNotExist
	}
	recording := found.clone()
	recorder.mutex.Unlock()

	result := doglog.Recording{
		ID: recording.Id, Kind: recording.Kind, Title: recording.Match, Started: recording.Started, Seconds: recording.Seconds,
		TitleTyped: recording.Kind == KindHand || recording.Kind == KindClip, ClockAhead: recording.ClockAhead,
		Kept: !recording.automatic(),
	}
	if recording.Run != nil {
		result.Run = &doglog.PracticeRun{ID: recording.Run.Id, Part: recording.Run.Part, StartsAt: recording.Run.StartsAt}
	} else if recording.MatchId > 0 {
		result.Match = &doglog.Match{ID: recording.MatchId, Name: recording.Match}
		for _, alliance := range recording.Alliances {
			result.Match.Teams = append(result.Match.Teams, alliance.Teams...)
		}
	}
	for _, camera := range recording.Cameras {
		if camera.File != "" { // Without one it could not be finished.
			result.Films = append(result.Films, doglog.Film{
				Name: camera.base, Camera: camera.Name, File: filepath.Join(recorder.folder, id, camera.base+".mp4"),
				Bytes: camera.Bytes, StartsAt: camera.StartsAt, Seconds: camera.Seconds,
			})
		}
	}
	if recording.RobotData {
		var err error
		if result.Robots, err = recorder.dogLogRobots(id); err != nil {
			// Its films are worth sending all the same.
			log.Printf("The robot's values beside a film could not be read, so it goes to DogLog without a log: %v", err)
		}
	}
	return result, nil
}

func (recorder *Recorder) dogLogRobots(id string) ([]doglog.Robot, error) {
	recorder.values.Lock()
	data, err := os.ReadFile(filepath.Join(recorder.folder, id, robotValuesFile))
	recorder.values.Unlock()
	var values robotValues
	if err == nil {
		err = json.Unmarshal(data, &values)
	}
	if err != nil {
		return nil, err
	}
	robots := []doglog.Robot{}
	for _, one := range values.Recordings {
		var about struct {
			Team    int     `json:"team"`
			Seconds float64 `json:"seconds"`
			StartUs int64   `json:"startUs"`
			Modes   []struct {
				Mode string  `json:"mode"`
				At   float64 `json:"at"`
			} `json:"modes"`
		}
		if err := json.Unmarshal(one.About, &about); err != nil {
			return nil, err
		}
		robot := doglog.Robot{ID: one.Id, StartsAt: one.StartsAt, Seconds: about.Seconds, StartUs: about.StartUs, Team: about.Team}
		for _, mode := range about.Modes {
			robot.Modes = append(robot.Modes, doglog.Mode{Mode: mode.Mode, At: mode.At})
		}
		robots = append(robots, robot)
	}
	slices.SortStableFunc(robots, func(a, b doglog.Robot) int { return cmp.Compare(a.StartsAt, b.StartsAt) })
	return robots, nil
}

func (sender *DogLog) plan(ctx context.Context, id string, asked bool) (dogsync.Plan, error) {
	recording, err := sender.recording(id, nil)
	if err != nil {
		return dogsync.Plan{}, err
	}
	return sender.parts.plan(ctx, recording, asked)
}

func (sender *DogLog) describe(_ context.Context, id string, files []dogsync.Local) (dogsync.Description, error) {
	recording, err := sender.recording(id, files)
	if err != nil {
		return dogsync.Description{}, err
	}
	return sender.parts.describe(recording, files)
}

func (sender *DogLog) recording(id string, files []dogsync.Local) (doglog.Recording, error) {
	recording, err := sender.recorder.dogLogRecording(id)
	if errors.Is(err, os.ErrNotExist) {
		return recording, fmt.Errorf("%w: The recording was deleted just now", dogsync.ErrNotYet)
	}
	robots := []string{}
	for _, robot := range recording.Robots {
		robots = append(robots, robot.ID)
	}
	for _, file := range files {
		if file.Kind == dogsync.KindLog {
			recording.Logs = append(recording.Logs, doglog.LogFile{Name: file.Name, Own: file.Name == ownLog, File: file.Path,
				Robots: robots})
		}
	}
	return recording, err
}
