package camera

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// The logs of a recording, from the FMS. It has one of every time that the robot was enabled: what it heard the robot
// say, and when somebody turned that on, the one that the robot's program wrote itself. A film can hold several of them,
// and becomes one run with one log of each kind.

// The names of a recording's two logs among its files.
const (
	fieldLog = "field"
	ownLog   = "own"
	// How long the FMS may say nothing while a log comes.
	fmsPatience = 20 * time.Second
)

var logClient = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: fmsPatience}}

// logs brings the logs of a recording into a folder, but for those that are in the storage already.
func (sender *DogLog) logs(ctx context.Context, id, folder string, sent map[string]string) (dogsync.Logs, error) {
	recording, err := sender.recording(id, nil)
	if err != nil {
		return dogsync.Logs{}, err
	}
	if len(recording.Robots) == 0 {
		return dogsync.Logs{Problem: "There is no log: the FMS heard no robot at that time"}, nil
	}
	if sender.follower == nil {
		return dogsync.Logs{Problem: "There is no log: this program does not follow an FMS"}, nil
	}
	if sender.follower.matchRuns() {
		return dogsync.Logs{}, fmt.Errorf("%w: The log comes from the FMS after the match", dogsync.ErrNotYet)
	}
	logs, version := dogsync.Logs{}, sender.parts.version(id)
	add := func(name, file string) error {
		local := dogsync.Local{Name: name, Kind: dogsync.KindLog, Version: version}
		if before, there := sent[name]; !there || before != version {
			local.Path = filepath.Join(folder, name+".wpilog")
			found, err := sender.fetchLogs(ctx, recording, file, folder, local.Path)
			if err != nil {
				return err
			}
			if !found && !there {
				return nil
			}
			if !found {
				local.Version, local.Path = before, "" // The FMS has deleted it, so what was sent stays as it is.
			}
		}
		logs.Files = append(logs.Files, local)
		return nil
	}
	if err := add(fieldLog, "log.wpilog"); err != nil {
		return logs, err
	}
	if len(logs.Files) == 0 {
		logs.Problem = "There is no log: the FMS has deleted it"
	}
	_, ready := sent[ownLog]
	if !ready {
		if ready, logs.More, err = sender.ownLogs(ctx, recording); err != nil {
			return logs, err
		}
	}
	if ready {
		if err := add(ownLog, "own.wpilog"); err != nil {
			return logs, err
		}
	}
	return logs, nil
}

// ownLogs asks the FMS for the logs that the robot's program wrote: whether there are any, and whether some may still
// come. Those of one film go together, so while some may come none is ready.
func (sender *DogLog) ownLogs(ctx context.Context, recording doglog.Recording) (ready, more bool, err error) {
	for _, robot := range recording.Robots {
		var about struct {
			OwnLog *struct {
				State string `json:"state"`
			} `json:"ownLog"` // Missing from an FMS that does not fetch them.
		}
		follower := sender.follower
		err := follower.requestWith(ctx, follower.patient, http.MethodGet, robotPath(robot.ID), nil, &about)
		if isRefused(err) {
			continue // It was deleted.
		}
		if err != nil {
			return false, false, fmsProblem(err)
		}
		if about.OwnLog != nil {
			ready = ready || about.OwnLog.State == "ready"
			more = more || about.OwnLog.State == "waiting" || about.OwnLog.State == "copying"
		}
	}
	return ready && !more, more, nil
}

func fmsProblem(err error) error {
	if isRefused(err) {
		return errors.New(robotProblem(err))
	}
	return fmt.Errorf("%w: The FMS does not answer, and it has the robot's log", dogsync.ErrNotYet)
}

// fetchLogs gets one kind of log for all of the robot's recordings in a film, and joins them into one file. It returns
// false when the FMS has none of them.
func (sender *DogLog) fetchLogs(ctx context.Context, recording doglog.Recording, name, folder, to string) (bool, error) {
	parts := map[string]string{}
	defer func() {
		for _, part := range parts {
			_ = os.Remove(part)
		}
	}()
	for _, robot := range recording.Robots {
		part := filepath.Join(folder, robot.ID+"-"+name)
		err := sender.follower.download(ctx, robotPath(robot.ID)+"/"+name, part)
		var refusal fmsRefusal
		if errors.As(err, &refusal) && refusal.status == http.StatusNotFound {
			continue
		}
		if err != nil {
			return false, err
		}
		parts[robot.ID] = part
	}
	if len(parts) == 0 {
		return false, nil
	}
	file, err := os.Create(to)
	if err != nil {
		return false, errors.New("The log could not be written: " + plainDisk(err))
	}
	err = sender.parts.join(recording, file, func(robot string) (io.ReadCloser, error) {
		if parts[robot] == "" {
			return nil, os.ErrNotExist
		}
		return os.Open(parts[robot])
	})
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return false, errors.New("The robot's logs could not be put together: " + plainDisk(err))
	}
	return true, nil
}

// download saves an answer of the FMS in a file. There is no limit for the whole, as a log can be large, but the FMS may
// not stop in the middle of it.
func (follower *FmsFollower) download(ctx context.Context, path, to string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stalled := time.AfterFunc(2*fmsPatience, cancel)
	defer stalled.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, follower.address+path, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "galaxia-camera")
	if follower.token != "" {
		request.Header.Set("Authorization", "Bearer "+follower.token)
	}
	response, err := logClient.Do(request)
	if err != nil {
		return fmsProblem(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		refusal := fmsRefusal{response.StatusCode, "The FMS answered " + response.Status}
		if response.StatusCode == http.StatusNotFound {
			return refusal
		}
		return fmsProblem(refusal)
	}
	file, err := os.Create(to)
	if err != nil {
		return errors.New("The log could not be written: " + plainDisk(err))
	}
	defer file.Close()
	for {
		stalled.Reset(fmsPatience)
		if _, err := io.CopyN(file, response.Body, 1<<20); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			_ = file.Close()
			_ = os.Remove(to)
			var broken *os.PathError
			if errors.As(err, &broken) {
				return errors.New("The log could not be written: " + plainDisk(err))
			}
			return fmsProblem(err)
		}
	}
}
