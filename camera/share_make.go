package camera

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	shareRate = 30 // Pictures a second.
	stripRate = 10 // The line under them moves this often.
)

// putTogether makes one film of several, with what has to be drawn, at to.
func (recorder *Recorder) putTogether(ctx context.Context, job *shareJob, source Recording, films []*RecordedCamera,
	files map[*RecordedCamera]string, from, until float64, to string) error {
	cameras := slices.Clone(job.Cameras)
	for _, camera := range source.Cameras {
		if len(job.Cameras) == 0 && !slices.Contains(cameras, camera.Name) &&
			slices.ContainsFunc(films, func(film *RecordedCamera) bool { return film.Name == camera.Name }) {
			cameras = append(cameras, camera.Name)
		}
	}
	// One that somebody named and that has no film in this time keeps its place, as in the grid, if it is one at all.
	cameras = slices.DeleteFunc(cameras, func(name string) bool {
		return !slices.ContainsFunc(source.Cameras, func(camera *RecordedCamera) bool { return camera.Name == name })
	})
	large := ""
	if job.Layout == "big" {
		large = job.Large
		if !slices.Contains(cameras, large) {
			large = cameras[0]
		}
	}
	values, modes, err := recorder.shareValues(ctx, source, job.Values, from, until)
	if err != nil {
		return err
	}
	seconds := until - from
	layout := layShare(cameras, large, job.Columns, job.ShowTitle && job.Title != "", len(values))
	under, over := to+".under.png", to+".over.png"
	if err := writeSharePng(under, layout.under(job.Title)); err != nil {
		return err
	}
	inputs, count := []string{"-i", under}, 1
	filters := []string{fmt.Sprintf("[0:v]format=rgb24,loop=loop=-1:size=1,setpts=N/%d/TB,fps=%d,trim=duration=%s,"+
		"scale=out_color_matrix=bt709:out_range=tv,format=yuv420p[all0]", shareRate, shareRate, shareNumber(seconds))}
	drawn := 0
	put := func(input, where string) {
		filters = append(filters, fmt.Sprintf("[all%d]%soverlay=%s[all%d]", drawn, input, where, drawn+1))
		drawn++
	}
	for _, film := range films {
		index := slices.IndexFunc(layout.cells, func(cell shareCell) bool { return cell.name == film.Name })
		if index < 0 {
			continue
		}
		cell := layout.cells[index]
		// Where in the film the clip begins, and when in the clip the film begins.
		skipped, later := max(from-film.StartsAt, 0), max(film.StartsAt-from, 0)
		inputs = append(inputs, "-ss", shareNumber(skipped), "-t", shareNumber(seconds-later),
			"-i", files[film])
		// The first picture stands from the start on, and the last one until the next camera's: no flash of nothing.
		filters = append(filters, fmt.Sprintf("[%d:v:0]setpts=PTS+%s/TB,fps=%d:start_time=%s,scale=%d:%d:"+
			"force_original_aspect_ratio=decrease:force_divisible_by=2:out_color_matrix=bt709:out_range=tv,setsar=1,"+
			"tpad=stop_mode=clone:stop_duration=0.2,format=yuv420p[film%d]",
			count, shareNumber(later), shareRate, shareNumber(later), cell.Dx(), cell.Dy(), count))
		put(fmt.Sprintf("[film%d]", count), fmt.Sprintf("%d+(%d-overlay_w)/2:%d+(%d-overlay_h)/2:eof_action=pass",
			cell.Min.X, cell.Dx(), cell.Min.Y, cell.Dy()))
		count++
	}
	if job.Names {
		if err := writeSharePng(over, layout.over()); err != nil {
			return err
		}
		inputs = append(inputs, "-i", over)
		put(fmt.Sprintf("[%d:v]", count), "0:0:eof_action=repeat")
		count++
	}
	var graph *shareStrip
	if len(values) > 0 {
		graph = newShareStrip(layout, values, modes, seconds)
		inputs = append(inputs, "-f", "rawvideo", "-pix_fmt", "rgba", "-s",
			fmt.Sprintf("%dx%d", graph.size.X, graph.size.Y), "-r", strconv.Itoa(stripRate), "-i", "pipe:0")
		put(fmt.Sprintf("[%d:v]", count), fmt.Sprintf("0:%d:eof_action=repeat", layout.values.Min.Y))
	}
	arguments := append([]string{"-hide_banner", "-v", "error", "-nostats", "-y"}, inputs...)
	arguments = append(arguments, "-filter_complex", strings.Join(filters, ";"), "-map", fmt.Sprintf("[all%d]", drawn),
		"-t", shareNumber(seconds), "-an", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1",
		// What every phone plays, and what the apps to send films with take as it is.
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-maxrate", "8M", "-bufsize", "16M", "-profile:v", "high",
		"-pix_fmt", "yuv420p", "-g", "60", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-color_range", "tv", "-movflags", "+faststart", "-progress", "pipe:1", "-f", "mp4", to)
	return recorder.runShareFFmpeg(ctx, job, arguments, graph, seconds)
}

// filmsToShare gives the files to make a clip from, by their films, and waits for those that are still being blurred. The
// film itself is never taken in place of one that is not blurred yet.
func (recorder *Recorder) filmsToShare(ctx context.Context, job *shareJob, id string, films []*RecordedCamera) (
	map[*RecordedCamera]string, error) {
	files, give := map[*RecordedCamera]string{}, recorder.FilmToShare
	// Asked for by its name, so that a program that has blurring uses it here without anybody having to think of it.
	blurs, ok := any(recorder).(interface {
		ShareFile(id string, film *RecordedCamera) (path, version string, err error)
	})
	if give == nil && ok {
		give = func(id string, film *RecordedCamera) (string, string, error) {
			path, _, err := blurs.ShareFile(id, film)
			return shareBlurred(path, err)
		}
	}
	for _, film := range films {
		files[film] = filepath.Join(recorder.folder, id, film.base+".mp4")
		for give != nil {
			path, waits, err := give(id, film)
			if errors.Is(err, os.ErrNotExist) {
				return nil, errors.New("the recording was deleted before the clip was made")
			}
			if err != nil {
				return nil, fmt.Errorf("no clip was made, because the film of %s has to be blurred: %w", film.Name, err)
			}
			if waits == "" {
				files[film] = path
				break
			}
			recorder.share.mutex.Lock()
			job.Why = "It waits until the film is blurred. " + waits
			recorder.share.mutex.Unlock()
			if !shareSleep(ctx, askFreeEvery) {
				return nil, ctx.Err()
			}
		}
	}
	return files, nil
}

// shareBlurred tells the only answer of ShareFile that is worth waiting for from those that stay as they are: a film that
// could not be blurred, and one that was deleted. It goes by the words of ErrBlurWaits, as a program without blurring does
// not have it. With other words a clip would end with a problem, and never show what has to be blurred.
func shareBlurred(path string, err error) (string, string, error) {
	if err != nil && err.Error() == "waiting for blur" {
		return "", "That is done by itself.", nil
	}
	return path, "", err
}

func shareNumber(value float64) string { return strconv.FormatFloat(max(value, 0), 'f', 3, 64) }

func writeSharePng(path string, picture image.Image) error {
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		return err
	}
	return os.WriteFile(path, data.Bytes(), 0o644)
}

func (recorder *Recorder) runShareFFmpeg(ctx context.Context, job *shareJob, arguments []string, graph *shareStrip,
	seconds float64) error {
	command := exec.CommandContext(ctx, recorder.share.ffmpeg, arguments...)
	command.WaitDelay = 2 * time.Second
	var said bytes.Buffer
	command.Stderr = &said
	progress, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	var pictures io.WriteCloser
	if graph != nil {
		if pictures, err = command.StdinPipe(); err != nil {
			return err
		}
	}
	if err := startChild(command); err != nil {
		return fmt.Errorf("the program that puts films together did not start: %w", err)
	}
	lowestPriority(command.Process)
	drawn := make(chan struct{})
	go func() {
		defer close(drawn)
		if graph == nil {
			return
		}
		defer pictures.Close()
		frame := image.NewRGBA(image.Rectangle{Max: graph.size})
		for i := range int(seconds*stripRate) + 1 {
			graph.frame(frame, float64(i)/stripRate)
			if _, err := pictures.Write(frame.Pix); err != nil {
				return // It has all it needs, or it ended; what it says tells which.
			}
		}
	}()
	for lines := bufio.NewScanner(progress); lines.Scan(); {
		text, found := strings.CutPrefix(lines.Text(), "out_time_us=")
		if at, err := strconv.ParseFloat(text, 64); found && err == nil {
			recorder.share.mutex.Lock()
			job.Done = min(max(shareRound(at/1e6/seconds), job.Done), 0.99)
			recorder.share.mutex.Unlock()
		}
	}
	err = command.Wait()
	<-drawn
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		text := strings.TrimSpace(said.String())
		log.Printf("Putting a clip together: %v: %s", err, text[max(len(text)-2000, 0):])
		if strings.Contains(text, "No space left") {
			return errors.New("the disk of the recordings is full. Make room on it")
		}
		return errors.New("the films could not be put together. The reason is in the camera program's log")
	}
	return nil
}

// shareValues reads the values that somebody wants to see, in the clip's time.
func (recorder *Recorder) shareValues(ctx context.Context, source Recording, names []string, from, until float64) (
	values []shareValue, modes []shareMode, err error) {
	if len(names) == 0 || !source.RobotData {
		return nil, nil, nil
	}
	data, err := os.ReadFile(filepath.Join(recorder.folder, source.Id, robotValuesFile))
	if err != nil {
		return nil, nil, errors.New("the robot's values of this recording could not be read")
	}
	var kept robotValues
	if err := json.Unmarshal(data, &kept); err != nil {
		return nil, nil, errors.New("the robot's values of this recording could not be read")
	}
	type aboutRobot struct {
		Seconds float64 `json:"seconds"`
		Modes   []struct {
			Mode string  `json:"mode"`
			At   float64 `json:"at"`
		} `json:"modes"`
	}
	abouts := make([]aboutRobot, len(kept.Recordings))
	words := map[string]string{"auto": "Autonomous", "teleop": "Driving", "test": "Test"}
	for i, robot := range kept.Recordings {
		_ = json.Unmarshal(robot.About, &abouts[i])
		for n, mode := range abouts[i].Modes {
			ends := abouts[i].Seconds
			if n+1 < len(abouts[i].Modes) {
				ends = abouts[i].Modes[n+1].At
			}
			if word := words[mode.Mode]; word != "" {
				modes = append(modes, shareMode{robot.StartsAt + mode.At - from, robot.StartsAt + ends - from, word})
			}
		}
	}
	for _, name := range names {
		value := shareValue{name: name}
		for i, robot := range kept.Recordings {
			starts := robot.StartsAt - from
			if starts > until-from || starts+abouts[i].Seconds < 0 ||
				!slices.ContainsFunc(robot.Names, func(one valueName) bool { return one.Name == name }) {
				continue
			}
			series, err := recorder.value(ctx, source.Id, robot.Id, name)
			if err != nil {
				return nil, nil, fmt.Errorf("%s could not be drawn: %w", name, err)
			}
			if len(series.Times) != len(series.Values) {
				continue
			}
			part := shareValuePart{values: series.Values, until: starts + abouts[i].Seconds}
			for _, time := range series.Times {
				part.times = append(part.times, starts+time)
			}
			if series.Cut && len(part.times) > 0 {
				part.until = part.times[len(part.times)-1]
			}
			value.flag = value.flag || series.Kind == "flag"
			value.parts = append(value.parts, part)
		}
		values = append(values, value)
	}
	return values, modes, nil
}
