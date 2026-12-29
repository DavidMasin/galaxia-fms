package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// What must be blurred before it leaves the driver station PC. A film that went as it is would look like any other in the
// cloud and make no other check fail, so the pictures themselves are compared here.

const (
	blurredCamera = "demo-2"
	// blurredCrop is blurredArea for ffmpeg.
	blurredCrop = "crop=iw*0.3:ih*0.3:iw*0.6:ih*0.1,scale=64:64,format=gray"
	// Long enough for a film to be sent, had nobody stopped it.
	wouldBeSent = 20 * time.Second
)

var blurredArea = object{"x": 0.6, "y": 0.1, "width": 0.3, "height": 0.3}

func (e *logsEvening) blurred() {
	if e.cloud == nil {
		return
	}
	e.check("of the camera with a blurred part, no film went to the cloud as it was recorded", func() error {
		films, err := e.sentFilms()
		if err != nil {
			return err
		}
		runs, err := e.cloud.runs()
		if err != nil {
			return err
		}
		compared := 0
		for _, one := range films {
			run := runs[one.DogLog.Run]
			if run == nil {
				return fmt.Errorf("DogLog has no run of %s", one.Id)
			}
			for _, file := range run.files {
				name := path.Base(file.Path)
				if file.Kind != "video" || !strings.HasPrefix(name, blurredCamera) {
					continue
				}
				data, _ := e.cloud.object(file.Path)
				sent := filepath.Join(e.station.folder, "sent.mp4")
				if err = os.WriteFile(sent, data, 0o644); err != nil {
					return err
				}
				recorded := filepath.Join(e.filmsFolder(), "recordings", one.Id, name)
				detail, err := differs(recorded, strings.TrimSuffix(recorded, ".mp4")+".blurred.mp4")
				if err != nil {
					return err
				}
				if detail < 5 {
					return fmt.Errorf("%s: the blurred film shows the same as the one without, %.1f", name, detail)
				}
				if left, err := differs(recorded, sent); err != nil || left < detail/2 {
					return fmt.Errorf("%s of %s went without its blur: %.1f and not %.1f, %w", name, one.Id, left, detail, err)
				}
				compared++
			}
		}
		if compared < len(films) {
			return fmt.Errorf("only %d films were found for %d recordings", compared, len(films))
		}
		return nil
	})
}

// withoutBlur is a computer that cannot read any more what has to be blurred.
func (e *logsEvening) withoutBlur() {
	if e.cloud == nil {
		return
	}
	e.check("when nobody can read what has to be blurred, no film leaves the computer, and the recording says why", func() error {
		e.camera.kill()
		if err := os.WriteFile(filepath.Join(e.filmsFolder(), "recordings", "blur.json"), []byte("{broken"), 0o644); err != nil {
			return err
		}
		if err := errors.Join(e.startCameras(), e.camerasLive()); err != nil {
			return err
		}
		time.Sleep(4 * time.Second)
		before := e.cloud.objects()
		if err := e.enable("the blur could not be read", nil); err != nil {
			return err
		}
		time.Sleep(wouldBeSent)
		for file := range e.cloud.objects() {
			if _, there := before[file]; !there && path.Ext(file) == ".mp4" {
				return fmt.Errorf("%s was sent", file)
			}
		}
		films, err := e.films()
		if err != nil {
			return err
		}
		if newest := films[len(films)-1]; newest.DogLog.Problem == "" {
			return fmt.Errorf("the recording is %q and says nothing", newest.DogLog.State)
		}
		return nil
	})
}

// differs says by how much the part that is to be blurred is another one in two films, in steps of 255.
func differs(one, other string) (float64, error) {
	pictures := [2][]byte{}
	for i, film := range []string{one, other} {
		data, err := exec.Command("ffmpeg", "-v", "error", "-ss", "2", "-i", film, "-frames:v", "1", "-vf", blurredCrop,
			"-f", "rawvideo", "-").Output()
		if err != nil || len(data) != 64*64 {
			return 0, fmt.Errorf("%s has no picture: %w", filepath.Base(film), err)
		}
		pictures[i] = data
	}
	all := 0.0
	for i, value := range pictures[0] {
		all += math.Abs(float64(value) - float64(pictures[1][i]))
	}
	return all / float64(len(pictures[0])), nil
}
