// A short film of each match, from the camera receiver's recordings: the seconds around each score, foul and stop, from
// the camera that saw the most of it.

package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/load"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	filmLead, filmTail = 4.0, 3.0 // Seconds shown before and after a moment.
	filmLongest        = 90.0
	filmMostCuts       = 20              // Each is one more video that ffmpeg has open.
	filmPiece          = 8.0             // The longest time on one camera.
	filmPeaks          = 8               // Moments found by movement when a match has hardly any marks.
	filmPeakGap        = 12.0            // Seconds between those.
	filmMaxAge         = 24 * time.Hour  // Older matches are left alone when films are turned on.
	filmMakingTime     = 5 * time.Minute // Something is wrong after that.
	keepActivity       = 6 * time.Hour
)

// recording is one match in the receiver's /recordings.json.
type recording struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Match   string          `json:"match"`
	Started time.Time       `json:"started"`
	Seconds float64         `json:"seconds"`
	GoingOn bool            `json:"going_on"`
	Cameras []recordedVideo `json:"cameras"`
	Marks   []struct {
		At   float64 `json:"at"`
		Kind string  `json:"kind"`
	} `json:"marks"`
}

type recordedVideo struct {
	Name     string  `json:"name"`
	File     string  `json:"file"`
	StartsAt float64 `json:"starts_at"`
	Seconds  float64 `json:"seconds"`
	// Blur is there when somebody wants parts of this camera's picture blurred. Its file is blurred once that is ready.
	Blur *struct {
		State string `json:"state"`
	} `json:"blur"`
}

// blurred leaves out the videos that could not be blurred, and says whether others still wait for it.
func (recording *recording) blurred() (waits bool) {
	recording.Cameras = slices.Clone(recording.Cameras)
	for i, camera := range recording.Cameras {
		if camera.Blur == nil || camera.Blur.State == "ready" {
			continue
		}
		waits = waits || camera.Blur.State == "waiting"
		recording.Cameras[i].File = ""
	}
	return waits
}

// activityLog remembers how much moved in front of each camera, so that a film can be cut afterwards.
type activityLog map[string][]activityPoint

type activityPoint struct {
	at    time.Time
	level int
}

func (activity activityLog) add(camera string, at time.Time, level int) {
	points := append(activity[camera], activityPoint{at, level})
	if old := at.Add(-keepActivity); points[0].at.Before(old.Add(-time.Minute)) {
		first, _ := slices.BinarySearchFunc(points, old, func(point activityPoint, when time.Time) int {
			return point.at.Compare(when)
		})
		points = slices.Clone(points[first:])
	}
	activity[camera] = points
}

// between is the average movement of a camera in a time, or 0 when nothing is known of it.
func (activity activityLog) between(camera string, from, to time.Time) float64 {
	points := activity[camera]
	first, _ := slices.BinarySearchFunc(points, from, func(point activityPoint, when time.Time) int {
		return point.at.Compare(when)
	})
	sum, count := 0, 0
	for _, point := range points[first:] {
		if point.at.After(to) {
			break
		}
		sum += point.level
		count++
	}
	if count == 0 {
		return 0
	}
	return float64(sum) / float64(count)
}

// cut is a piece of a film: from one camera's video, in seconds of the recording.
type cut struct {
	camera   int
	from, to float64
}

// planFilm chooses what a film shows.
func planFilm(recording recording, activity activityLog) []cut {
	at := func(second float64) time.Time {
		return recording.Started.Add(time.Duration(second * float64(time.Second)))
	}
	moments := []float64{}
	for _, mark := range recording.Marks {
		// A mark that a person sets is put a little before their press, which can be before the recording.
		if mark.Kind != "phase" && mark.At > -filmLead && mark.At <= recording.Seconds {
			moments = append(moments, max(0, mark.At))
		}
	}
	if len(moments) < 3 {
		moments = append(moments, peaks(recording, activity, at)...)
	}
	slices.Sort(moments)
	type scene struct {
		from, to float64
		moments  int
	}
	scenes := []scene{}
	for _, moment := range moments {
		from, to := max(0, moment-filmLead), min(recording.Seconds, moment+filmTail)
		if last := len(scenes) - 1; last >= 0 && from <= scenes[last].to+1 {
			scenes[last].to = max(to, scenes[last].to)
			scenes[last].moments++
			continue
		}
		scenes = append(scenes, scene{from, to, 1})
	}
	// Too much for a short film: the scenes with the most in them stay.
	order := slices.Clone(scenes)
	slices.SortStableFunc(order, func(a, b scene) int { return b.moments - a.moments })
	chosen, total := []scene{}, 0.0
	for _, scene := range order {
		if left := filmLongest - total; scene.to-scene.from > left {
			if left < filmLead+filmTail {
				break
			}
			scene.to = scene.from + left
		}
		chosen = append(chosen, scene)
		total += scene.to - scene.from
	}
	slices.SortFunc(chosen, func(a, b scene) int {
		if a.from < b.from {
			return -1
		}
		return 1
	})
	cuts, last := []cut{}, -1
	for _, scene := range chosen {
		pieces := max(1, int((scene.to-scene.from)/filmPiece+0.5))
		length := (scene.to - scene.from) / float64(pieces)
		for i := range pieces {
			from := scene.from + float64(i)*length
			best, most := -1, -1.0
			for c, camera := range recording.Cameras {
				if camera.File == "" || camera.StartsAt > from || camera.StartsAt+camera.Seconds < from+length {
					continue
				}
				level := activity.between(camera.Name, at(from), at(from+length))
				if c == last {
					level *= muchMore // As live: no jumping between cameras that see the same.
				}
				if level > most {
					best, most = c, level
				}
			}
			if best < 0 {
				continue // No camera has all of it.
			}
			if len(cuts) > 0 && best == last && cuts[len(cuts)-1].to == from {
				cuts[len(cuts)-1].to = from + length
			} else {
				cuts = append(cuts, cut{best, from, from + length})
			}
			last = best
		}
	}
	return cuts[:min(len(cuts), filmMostCuts)]
}

// peaks finds the moments with the most movement, as a practice run without a score has no others.
func peaks(recording recording, activity activityLog, at func(float64) time.Time) []float64 {
	type moment struct{ second, level float64 }
	all := []moment{}
	for second := 2.0; second < recording.Seconds-2; second++ {
		level := 0.0
		for _, camera := range recording.Cameras {
			level = max(level, activity.between(camera.Name, at(second-2), at(second+2)))
		}
		if level >= quiet {
			all = append(all, moment{second, level})
		}
	}
	found := []float64{}
	for len(found) < filmPeaks {
		best, most, far := -1, 0.0, 0.0
		for i, one := range all {
			distance := recording.Seconds
			for _, other := range found {
				distance = min(distance, max(other-one.second, one.second-other))
			}
			// Among equally lively moments the one farthest from the others, so that a film shows the whole match.
			if distance >= filmPeakGap && (one.level > most || one.level == most && distance > far) {
				best, most, far = i, one.level, distance
			}
		}
		if best < 0 {
			break
		}
		found = append(found, all[best].second)
	}
	return found
}

// filmArguments tells ffmpeg to put the cuts one after the other. It reads the videos from the receiver.
func filmArguments(recording recording, cuts []cut, receiver, to string) []string {
	arguments := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	filter, names := "", ""
	number := func(value float64) string { return strconv.FormatFloat(value, 'f', 3, 64) }
	for i, cut := range cuts {
		camera := recording.Cameras[cut.camera]
		arguments = append(arguments, "-ss", number(cut.from-camera.StartsAt), "-t", number(cut.to-cut.from),
			"-i", receiver+"/"+strings.TrimPrefix(camera.File, "/"))
		filter += fmt.Sprintf("[%d:v]fps=30,scale=1280:720:force_original_aspect_ratio=decrease,"+
			"pad=1280:720:(ow-iw)/2:(oh-ih)/2,setsar=1[v%d];", i, i)
		names += fmt.Sprintf("[v%d]", i)
	}
	filter += names + fmt.Sprintf("concat=n=%d:v=1:a=0[film]", len(cuts))
	return append(arguments, "-filter_complex", filter, "-map", "[film]", "-c:v", "libx264", "-preset", "veryfast",
		"-crf", "23", "-pix_fmt", "yuv420p", "-threads", "2", "-movflags", "+faststart", "-f", "mp4", to)
}

func filmName(recording recording) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < ' ' {
			return '-'
		}
		return r
	}, short(recording.Match, 60))
	return strings.TrimSpace(name+" "+recording.Started.Local().Format("2006-01-02 15-04-05")) + ".mp4"
}

// findFfmpeg looks beside this program, where the camera program keeps one, and then where the system has it.
func findFfmpeg() (string, error) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), name)
		if _, err := os.Stat(beside); err == nil {
			return beside, nil
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", errors.New("films need ffmpeg.exe beside this program; the camera program has one")
	}
	return path, nil
}

// watchFilms makes the films that are missing, one at a time, while nothing else needs this computer.
func (studio *Studio) watchFilms(ctx context.Context) {
	if !studio.Config().Films || studio.busy() {
		return
	}
	studio.lock.Lock()
	receiver := studio.receiver
	studio.lock.Unlock()
	data, err := receiver.get(ctx, "/recordings.json", 16<<20)
	if err != nil {
		return // A receiver that is off, or from before there were recordings.
	}
	var list struct {
		Recordings []recording `json:"recordings"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return
	}
	done := studio.filmsDone()
	for _, one := range slices.Backward(list.Recordings) { // The oldest first.
		if one.Kind != "match" || one.GoingOn || studio.now().Sub(one.Started) > filmMaxAge || slices.Contains(done, one.ID) {
			continue
		}
		if one.blurred() {
			continue // A film is made to be given away.
		}
		path, err := studio.makeFilm(ctx, one, receiver.address)
		if errors.Is(err, errInterrupted) {
			return // Again later.
		}
		studio.lock.Lock()
		studio.filmProblem = ""
		if err != nil {
			studio.filmProblem = "No film of " + one.Match + ": " + err.Error() + "."
		} else if path != "" {
			studio.lastFilm = path
		}
		studio.lock.Unlock()
		// Also when it failed: trying the same again and again helps nobody.
		studio.saveFilmsDone(append(done, one.ID))
		return
	}
}

var errInterrupted = errors.New("a match or a stream has begun")

// busy says that this computer has something better to do. It can be the one a robot is driven from.
func (studio *Studio) busy() bool {
	status := studio.director.Status()
	studio.lock.Lock()
	defer studio.lock.Unlock()
	return status.Streaming || status.Recording || studio.replaying || studio.steers ||
		studio.match != nil && studio.match.Running
}

func (studio *Studio) makeFilm(ctx context.Context, recording recording, receiver string) (string, error) {
	studio.lock.Lock()
	cuts := planFilm(recording, studio.activity)
	studio.lock.Unlock()
	if len(cuts) == 0 {
		return "", nil // Nothing happened.
	}
	ffmpeg, err := findFfmpeg()
	if err != nil {
		return "", err
	}
	folder, err := studio.filmFolder()
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, filmName(recording))
	unfinished := path + ".unfinished"
	defer os.Remove(unfinished)
	making, cancel := context.WithTimeout(ctx, filmMakingTime)
	defer cancel()
	interrupted := make(chan bool, 1)
	go every(making, 500*time.Millisecond, func() {
		if studio.busy() {
			select {
			case interrupted <- true:
			default:
			}
			cancel()
		}
	})
	command := exec.CommandContext(making, ffmpeg, filmArguments(recording, cuts, receiver, unfinished)...)
	load.Background(command)
	output, err := command.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil || len(interrupted) > 0 {
			return "", errInterrupted
		}
		log.Printf("ffmpeg could not make the film of %s: %v %s", recording.Match, err, output)
		return "", errors.New("ffmpeg could not make it; the log says why")
	}
	if err := os.Rename(unfinished, path); err != nil {
		return "", err
	}
	log.Printf("Made a film of %s: %s", recording.Match, path)
	return path, nil
}

func (studio *Studio) filmFolder() (string, error) {
	folder := studio.films
	if folder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		folder = filepath.Join(home, "Videos", "Galaxia films")
	}
	return folder, os.MkdirAll(folder, 0o755)
}

// The recordings that have been dealt with are kept beside the settings: a film that somebody deletes does not come
// back.
func (studio *Studio) filmsFile() string {
	return filepath.Join(filepath.Dir(studio.path), "films.json")
}

func (studio *Studio) filmsDone() []string {
	done := []string{}
	if data, err := os.ReadFile(studio.filmsFile()); err == nil {
		_ = json.Unmarshal(data, &done)
	}
	return done
}

func (studio *Studio) saveFilmsDone(done []string) {
	if len(done) > 500 {
		done = done[len(done)-500:]
	}
	data, err := json.Marshal(done)
	if err == nil {
		err = keepFile(studio.filmsFile(), data)
	}
	if err != nil {
		log.Printf("Could not keep which films are made: %v", err)
	}
}
