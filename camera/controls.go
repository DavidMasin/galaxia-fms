package camera

import (
	"errors"
	"fmt"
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

// lockNow keeps what the camera chose by itself for the picture it gives now.
func lockNow(id string) (Controls, error) {
	return withControls(id, func(camera cameraControls) (Controls, error) {
		now := camera.read()
		if len(now) == 0 {
			return nil, errNoControls
		}
		return now, camera.lock(now)
	})
}

// lockAgain sets what lockNow gave, after the camera was unplugged or its computer was off: it has forgotten by then.
func lockAgain(id string, locked Controls) error {
	_, err := withControls(id, func(camera cameraControls) (Controls, error) { return nil, camera.lock(locked) })
	return err
}

// unlock lets the camera choose by itself again.
func unlock(id string) error {
	_, err := withControls(id, func(camera cameraControls) (Controls, error) { return nil, camera.unlock() })
	return err
}

// cameraControls is an open camera's settings, which can be reached while ffmpeg takes its pictures.
type cameraControls interface {
	read() Controls // Those that it has.
	lock(Controls) error
	unlock() error
	close()
}

// openControls is another one in tests.
var openControls = openCameraControls

func withControls(id string, use func(cameraControls) (Controls, error)) (Controls, error) {
	type result struct {
		controls Controls
		err      error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread() // Windows ties what it opens to the thread.
		defer runtime.UnlockOSThread()
		camera, err := openControls(id)
		if err != nil {
			done <- result{nil, err}
			return
		}
		defer camera.close()
		controls, err := use(camera)
		done <- result{controls, err}
	}()
	select {
	case result := <-done:
		return result.controls, result.err
	case <-time.After(8 * time.Second):
		return nil, fmt.Errorf("the camera's driver does not answer")
	}
}
