package camera

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"runtime"
	"time"
)

// Controls are what a camera sets by itself unless it is locked, by name and in the camera's own numbers. When it does,
// the picture changes by itself with the light and with who walks by, which looks to a program like a camera that moved or
// a robot of another colour.
type Controls map[string]int

const (
	controlExposure = "exposure"
	controlFocus    = "focus"
	controlGain     = "gain"
	controlWhite    = "white balance"
)

var errNoControls = errors.New("this camera does not let its exposure or focus be locked")

// lockable says whether the program can reach the settings of a camera of this kind.
func lockable(kind Kind) bool { return kind == KindUSB }

const (
	lockNow   = "lock"       // Keep what the camera chose by itself for the picture it gives now, and answer what that is.
	lockAgain = "lock again" // Set what lockNow gave: a camera that was without power has forgotten it.
	unlock    = "unlock"     // Let the camera choose by itself again.
)

type controlsTask struct {
	Do       string   `json:"do"`
	Camera   string   `json:"camera"` // Its ID.
	Controls Controls `json:"controls,omitempty"`
}

type controlsAnswer struct {
	Controls Controls `json:"controls,omitempty"`
	Problem  string   `json:"problem,omitempty"`
}

// do does the task in a program of its own: it goes through the driver of the camera's maker, and when that breaks or
// hangs, the pictures go on. program is galaxia-camera.
func (task controlsTask) do(program string) (Controls, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, program, "controls")
	HideWindow(command)
	command.WaitDelay = time.Second
	question, err := json.Marshal(task)
	if err != nil {
		return nil, err
	}
	command.Stdin = bytes.NewReader(question)
	said, err := command.Output()
	if ctx.Err() != nil {
		return nil, errors.New("the camera's driver does not answer")
	}
	var answer controlsAnswer
	if err != nil || json.Unmarshal(said, &answer) != nil {
		return nil, errors.New("the camera's driver broke down")
	}
	if answer.Problem != "" {
		return nil, errors.New(answer.Problem)
	}
	return answer.Controls, nil
}

// DoControls is the program that do starts.
func DoControls(input io.Reader, output io.Writer) error {
	runtime.LockOSThread() // Windows ties what it opens to the thread.
	defer runtime.UnlockOSThread()
	var task controlsTask
	if err := json.NewDecoder(input).Decode(&task); err != nil {
		return err
	}
	var answer controlsAnswer
	camera, err := openControls(task.Camera)
	if err == nil {
		answer.Controls, err = task.with(camera)
		camera.close()
	}
	if err != nil {
		answer.Problem = err.Error()
	}
	return json.NewEncoder(output).Encode(answer)
}

func (task controlsTask) with(camera cameraControls) (Controls, error) {
	switch now := camera.read(); {
	case len(now) == 0:
		return nil, errNoControls
	case task.Do == lockNow:
		kept := camera.lock(now)
		if len(kept) == 0 {
			_ = camera.unlock()
			return nil, errNoControls
		}
		return kept, nil
	case task.Do == lockAgain:
		if len(camera.lock(task.Controls)) < len(task.Controls) {
			return nil, errors.New("the camera did not take them")
		}
		return nil, nil
	case task.Do == unlock:
		return nil, camera.unlock()
	}
	return nil, errors.New("there is no such task")
}

// cameraControls is an open camera's settings, which can be reached while ffmpeg takes its pictures.
type cameraControls interface {
	read() Controls         // Those that it has.
	lock(Controls) Controls // Gives those that the camera took.
	unlock() error
	close()
}

// openControls is another one in tests.
var openControls = openCameraControls
