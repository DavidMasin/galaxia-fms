package camera

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/blur"
	"github.com/DavidMasin/galaxia-fms/load"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Parts of a camera's picture, and people's faces, can be blurred in its films. A finished film gets a copy beside it
// with exactly the same picture times, and whatever leaves this computer is made of that copy: see ShareFile. The film as
// it was recorded stays, unless somebody chose otherwise. docs/blur.md is for people.

const (
	blurFile     = "blur.json" // In the recordings' folder, beside settings.json.
	blurredEnd   = ".blurred.mp4"
	blurWaits    = "waiting"
	blurReady    = "ready"
	blurFailed   = "problem"
	blurOlder    = "older" // Only told, never kept: recorded before there was blur, and not asked for since.
	blurTries    = 3
	olderBlur    = "It was recorded before blur was chosen for this camera. It is blurred when you ask for it, or before it leaves this computer."
	unreadBlur   = "What is to be blurred could not be read. Open the Blur page and save it again."
	blurWaitsFor = 2 * time.Second
)

// ErrBlurWaits is the answer for a film that has to be blurred before it may leave this computer, and is not yet.
var ErrBlurWaits = errors.New("waiting for blur")

// FilmBlur is what is blurred in one film. A film without it was recorded when there was nothing to blur.
type FilmBlur struct {
	State   string `json:"state"`
	Version string `json:"version"` // Of the settings that it is, or will be, blurred by.
	Why     string `json:"why,omitempty"`
	Found   int    `json:"found,omitempty"` // Faces that were found; one who left and came back counts twice.
	// Settings as they were when the film ended: a later change is for later films.
	Settings blur.Settings `json:"settings"`
	// Only: there is no other film any more, the one that was recorded is deleted.
	Only bool `json:"only,omitempty"`
}

// BlurWork is what a blurring needs; it is done in a program of its own, below everything else on this computer.
type BlurWork struct {
	FFmpeg   string        `json:"ffmpeg"`
	From     string        `json:"from"`
	To       string        `json:"to"`
	Settings blur.Settings `json:"settings"`
}

// shownFor gives the ticks that each picture of a film is shown for, in the order in which they are shown.
func shownFor(samples []sample) []uint32 {
	at, times := int64(0), make([]int64, len(samples))
	for i, picture := range samples {
		times[i] = at + int64(picture.shift)
		at += int64(picture.duration)
	}
	slices.Sort(times)
	result := make([]uint32, len(samples))
	total := int64(0)
	for i := range times {
		if i+1 < len(times) {
			result[i] = uint32(times[i+1] - times[i])
			total += int64(result[i])
		}
	}
	if len(result) > 0 { // The last one takes what is left, so that the film stays as long as it was.
		result[len(result)-1] = uint32(max(at-total, 0))
	}
	return result
}

// Do makes the blurred copy of a film.
func (work BlurWork) Do(ctx context.Context) (found int, err error) {
	source, err := os.Open(work.From)
	if err != nil {
		return 0, err
	}
	moov, samples, err := readFinished(source)
	_ = source.Close()
	if err != nil {
		return 0, err
	}
	scale := timescale(boxAt(moov, "trak", "mdia", "mdhd"))
	description := boxAt(moov, "trak", "mdia", "minf", "stbl", "stsd")
	if scale == 0 || len(samples) == 0 || len(description) < 44 || string(description[12:16]) != "avc1" {
		return 0, errNotVideo
	}
	film := blur.Film{From: work.From, To: work.To + ".making", TicksASecond: scale,
		Width:  int(binary.BigEndian.Uint16(description[40:])),
		Height: int(binary.BigEndian.Uint16(description[42:]))}
	durations := shownFor(samples)
	at := 0.0
	for _, ticks := range durations {
		film.Times = append(film.Times, at)
		at += float64(ticks) / float64(scale)
	}
	defer func() { _ = os.Remove(film.To) }()
	made, err := blur.Maker{FFmpeg: work.FFmpeg, Start: startChild}.Make(ctx, film, work.Settings)
	if err != nil {
		return 0, err
	}
	encoded, err := os.Open(film.To)
	if err != nil {
		return 0, err
	}
	defer encoded.Close()
	moov, pictures, err := readFragments(encoded)
	if err != nil {
		return 0, err
	}
	if len(pictures) != len(durations) || timescale(boxAt(moov, "trak", "mdia", "mdhd")) != scale {
		return 0, fmt.Errorf("the blurred film has %d pictures instead of %d", len(pictures), len(durations))
	}
	for i := range pictures {
		if pictures[i].shift != 0 {
			return 0, errors.New("the blurred film's pictures are not in their order")
		}
		pictures[i].duration = durations[i]
	}
	if _, err = writeVideo(encoded, moov, pictures, work.To); err != nil {
		return 0, err
	}
	return made.Faces, nil
}

type blurAnswer struct {
	Found   int    `json:"found"`
	Problem string `json:"problem"`
}

// DoBlur is the program that BlurIn starts: it reads a BlurWork and answers when it is done.
func DoBlur(ctx context.Context, input io.Reader, output io.Writer) error {
	stepBack()
	var work BlurWork
	if err := json.NewDecoder(input).Decode(&work); err != nil {
		return err
	}
	found, err := work.Do(ctx)
	answer := blurAnswer{Found: found}
	if err != nil {
		answer.Problem = err.Error()
	}
	return json.NewEncoder(output).Encode(answer)
}

// BlurIn does the work in another run of a program that answers to "blur-film" with DoBlur.
func BlurIn(program string) func(context.Context, BlurWork) (int, error) {
	return func(ctx context.Context, work BlurWork) (int, error) {
		task, err := json.Marshal(work)
		if err != nil {
			return 0, err
		}
		command := exec.CommandContext(ctx, program, "blur-film")
		command.Stdin = bytes.NewReader(task)
		var said, problem bytes.Buffer
		command.Stdout, command.Stderr = &said, &problem
		if err := startChild(command); err != nil {
			return 0, err
		}
		if err := command.Wait(); err != nil {
			return 0, fmt.Errorf("%w: %s", err, strings.TrimSpace(problem.String()))
		}
		var answer blurAnswer
		if err := json.Unmarshal(said.Bytes(), &answer); err != nil {
			return 0, err
		}
		if answer.Problem != "" {
			return 0, errors.New(answer.Problem)
		}
		return answer.Found, nil
	}
}

// blurring is the recorder's part of it.
type blurring struct {
	choices *blur.Choices
	ffmpeg  string
	again   chan struct{} // Something may be waiting.
	why     string        // Why nothing is blurred now, though something waits.
	doing   string        // The recording that is worked on,
	stop    func()        // and what ends that.
	leave   string        // The recording that is not to be touched, as it is being deleted.
}

func (recorder *Recorder) loadBlur() {
	recorder.blur = blurring{choices: blur.Load(filepath.Join(recorder.folder, blurFile)), again: make(chan struct{}, 1)}
	if _, err := recorder.blur.choices.All(); err != nil {
		log.Printf("%v. No film leaves this computer until somebody chooses again.", err)
	}
}

// wantBlur notes what is to be blurred in a film that has just been finished. The caller holds the mutex.
func (recorder *Recorder) wantBlur(film *RecordedCamera) {
	settings, err := recorder.blur.choices.For(film.Name)
	if err != nil {
		film.Blur = &FilmBlur{State: blurFailed, Why: unreadBlur}
		return
	}
	if film.Blur = nil; settings.Any() {
		film.Blur = &FilmBlur{State: blurWaits, Version: settings.Version, Settings: settings}
		recorder.lookForBlur()
	}
}

// blurAsIn gives a part of a film the blur of the whole one: the part is cut from what was recorded. The caller holds the
// mutex.
func (recorder *Recorder) blurAsIn(film, whole *RecordedCamera) {
	if whole.Blur == nil {
		recorder.wantBlur(film)
		return
	}
	copied := *whole.Blur
	if film.Blur = &copied; !copied.Only || copied.State != blurReady {
		copied.State, copied.Why = blurWaits, ""
		recorder.lookForBlur()
	}
}

func (recorder *Recorder) lookForBlur() {
	select {
	case recorder.blur.again <- struct{}{}:
	default:
	}
}

// ShareFile gives the file that may leave this computer for one film of a recording: the film itself where nothing is
// blurred in it, and otherwise the blurred copy. The version is "" for no blur. With an error nothing may leave: with
// ErrBlurWaits the copy is made by itself, so that one can ask again later.
func (recorder *Recorder) ShareFile(id string, film *RecordedCamera) (path, version string, err error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return "", "", os.ErrNotExist
	}
	index := slices.IndexFunc(recording.Cameras, func(one *RecordedCamera) bool { return one.base == film.base && one.File != "" })
	if index < 0 {
		return "", "", os.ErrNotExist
	}
	found := recording.Cameras[index]
	if found.Blur == nil || found.Blur.State == blurFailed && found.Blur.Version == "" {
		if recorder.wantBlur(found); found.Blur != nil {
			recorder.save(recording)
		}
	}
	switch {
	case found.Blur == nil:
		return filepath.Join(recorder.folder, id, found.base+".mp4"), "", nil
	case found.Blur.State == blurReady:
		return recorder.blurredPath(recording, found), found.Blur.Version, nil
	case found.Blur.State == blurFailed:
		return "", "", fmt.Errorf("it could not be blurred, so it stays on this computer: %s", found.Blur.Why)
	}
	return "", "", ErrBlurWaits
}

func (recorder *Recorder) blurredPath(recording *Recording, film *RecordedCamera) string {
	end := blurredEnd
	if film.Blur.Only {
		end = ".mp4"
	}
	return filepath.Join(recorder.folder, recording.Id, film.base+end)
}

// tellBlur says in a copy of a recording what a page should show for each film. The caller holds the mutex.
func (recorder *Recorder) tellBlur(copied *Recording) {
	for _, film := range copied.Cameras {
		if film.File == "" {
			continue
		}
		if film.Blur == nil {
			if settings, err := recorder.blur.choices.For(film.Name); err != nil {
				film.Blur = &FilmBlur{State: blurFailed, Why: unreadBlur}
			} else if settings.Any() {
				film.Blur = &FilmBlur{State: blurOlder, Version: settings.Version, Why: olderBlur, Settings: settings}
			}
			continue
		}
		told := *film.Blur
		if film.Blur = &told; told.State == blurReady {
			film.File += "?blur=" + url.QueryEscape(told.Version)
		} else if told.State == blurWaits && told.Why == "" {
			told.Why = recorder.blur.why
		}
	}
}

// blurredFile gives what to show for a film's file: the blurred one when it is there, but not to who asks for the whole
// one. The caller holds the mutex.
func (film *RecordedCamera) blurredFile(r *http.Request) string {
	if film.Blur != nil && film.Blur.State == blurReady && !film.Blur.Only && r.URL.Query().Get("whole") != "1" {
		return film.base + blurredEnd
	}
	return film.base + ".mp4"
}

// BlurAgain blurs a recording's films by what is chosen today, or takes the blur off where nothing is.
func (recorder *Recorder) BlurAgain(id string) error {
	return recorder.blurAnew(id, false)
}

// BlurMore does the same, but a film stays blurred as it is where nothing is chosen for its camera today.
func (recorder *Recorder) BlurMore(id string) error {
	return recorder.blurAnew(id, true)
}

func (recorder *Recorder) blurAnew(id string, onlyMore bool) error {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return os.ErrNotExist
	}
	if recording.GoingOn {
		return errors.New("this recording is still going on")
	}
	if _, err := recorder.blur.choices.All(); err != nil {
		return errors.New(unreadBlur)
	}
	if recorder.blur.doing == id {
		return errors.New("it is being blurred now. Try again when that is done")
	}
	for _, film := range recording.Cameras {
		if film.File == "" {
			continue
		}
		before := film.Blur
		recorder.wantBlur(film)
		if onlyMore && film.Blur == nil {
			film.Blur = before
			continue
		}
		if before == nil {
			continue
		}
		if film.Blur != nil && film.Blur.Version == before.Version && before.State == blurReady {
			film.Blur = before
			continue
		}
		if before.Only {
			if film.Blur == nil {
				film.Blur = before // What was deleted does not come back.
			} else {
				film.Blur.Only = true
			}
			continue
		}
		// The old copy must not be taken for the new one, nor stay behind.
		path := filepath.Join(recorder.folder, id, film.base+blurredEnd)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			film.Blur = before
			return errors.New("The blurred film could not be replaced: " + plainDisk(err))
		}
	}
	recorder.save(recording)
	return nil
}

// Blur makes the blurred films one after the other, the newest first, until ctx ends. do is how; mayBlur says whether the
// computer has the time now, and why not. nil: when nothing is recorded, and no livestream is on.
func (recorder *Recorder) Blur(ctx context.Context, ffmpeg string, do func(context.Context, BlurWork) (int, error),
	mayBlur func() (bool, string)) {
	recorder.mutex.Lock()
	recorder.blur.ffmpeg = ffmpeg
	recorder.mutex.Unlock()
	if mayBlur == nil {
		mayBlur = recorder.quiet
	}
	recorder.lookForBlur()
	tries := map[*FilmBlur]int{}
	for ctx.Err() == nil {
		recording, film, wanted, work := recorder.nextBlur()
		if film == nil {
			select {
			case <-ctx.Done():
			case <-recorder.blur.again:
			}
			continue
		}
		may, why := mayBlur()
		working, cancel := context.WithCancel(ctx)
		recorder.mutex.Lock()
		recorder.blur.why = why
		// Somebody may have chosen something else, or be deleting it, since it was picked.
		same := film.Blur == wanted && recorder.blur.leave != recording.Id
		if may && same {
			recorder.blur.why, recorder.blur.doing, recorder.blur.stop = "It is being made.", recording.Id, cancel
		}
		recorder.mutex.Unlock()
		if !may || !same {
			cancel()
			rest(ctx, blurWaitsFor)
			continue
		}
		interrupted := make(chan bool, 1)
		go func() {
			for {
				select {
				case <-working.Done():
					interrupted <- false
					return
				case <-time.After(500 * time.Millisecond):
					if may, _ := mayBlur(); !may {
						interrupted <- true
						cancel()
						return
					}
				}
			}
		}()
		work.FFmpeg = ffmpeg
		began := time.Now()
		found, err := do(working, work)
		stopped := working.Err() != nil
		cancel()
		if (<-interrupted || stopped) && err != nil || ctx.Err() != nil {
			recorder.blurDone()
			continue // It is still waiting, and begins again later.
		}
		if err == nil {
			err = recorder.tookBlur(recording, film, work, found)
		}
		if err == nil {
			log.Printf("Blurred %s, %s in %.0f s", recording.Id, film.base, time.Since(began).Seconds())
		} else if tries[wanted]++; tries[wanted] >= blurTries || errors.Is(err, errNotVideo) {
			recorder.mutex.Lock()
			film.Blur.State, film.Blur.Why = blurFailed, plainDisk(err)
			recorder.save(recording)
			recorder.mutex.Unlock()
			log.Printf("Could not blur %s, %s: %v", recording.Id, film.base, err)
		} else {
			rest(ctx, blurWaitsFor)
		}
		recorder.blurDone()
	}
}

func rest(ctx context.Context, long time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(long):
	}
}

func (recorder *Recorder) blurDone() {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.blur.doing, recorder.blur.why, recorder.blur.stop = "", "", nil
}

// withoutBlur ends the blurring of a recording and keeps it from beginning, until the function it gives is called: Windows
// does not delete a film that ffmpeg reads. The caller does not hold the mutex.
func (recorder *Recorder) withoutBlur(id string) func() {
	busy := func() bool {
		recorder.mutex.Lock()
		defer recorder.mutex.Unlock()
		if recorder.blur.leave = id; recorder.blur.doing != id {
			return false
		}
		recorder.blur.stop()
		return true
	}
	for range 100 {
		if !busy() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return func() {
		recorder.mutex.Lock()
		recorder.blur.leave = ""
		recorder.mutex.Unlock()
		recorder.lookForBlur()
	}
}

func (recorder *Recorder) nextBlur() (*Recording, *RecordedCamera, *FilmBlur, BlurWork) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	for _, recording := range slices.Backward(recorder.list) {
		if recording.GoingOn || recording.Id == recorder.blur.leave {
			continue
		}
		for _, film := range recording.Cameras {
			if film.File != "" && film.Blur != nil && film.Blur.State == blurWaits {
				folder := filepath.Join(recorder.folder, recording.Id)
				return recording, film, film.Blur, BlurWork{From: filepath.Join(folder, film.base+".mp4"),
					To: filepath.Join(folder, film.base+blurredEnd), Settings: film.Blur.Settings}
			}
		}
	}
	return nil, nil, nil, BlurWork{}
}

// tookBlur writes down that a blurred film is there, and deletes the whole one where that was chosen.
func (recorder *Recorder) tookBlur(recording *Recording, film *RecordedCamera, work BlurWork, found int) error {
	deleteWhole := recorder.blur.choices.DeleteWhole()
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.find(recording.Id) != recording { // Deleted in the meantime.
		_ = os.Remove(work.To)
		_ = os.Remove(filepath.Dir(work.To))
		return nil
	}
	if deleteWhole || film.Blur.Only {
		if err := os.Rename(work.To, work.From); err != nil {
			return err
		}
		film.Blur.Only = true
		if info, err := os.Stat(work.From); err == nil {
			film.Bytes = info.Size()
		}
	}
	film.Blur.State, film.Blur.Why, film.Blur.Found = blurReady, "", found
	recorder.save(recording)
	recorder.disk.add(recorder.checkDisk)
	return nil
}

var blurStreamClient = &http.Client{Timeout: time.Second}

// quiet says whether the computer has time for something heavy.
func (recorder *Recorder) quiet() (bool, string) {
	if now := load.Now(); !now.MayCopy {
		return false, now.Why
	}
	recorder.mutex.Lock()
	busy := slices.ContainsFunc(recorder.list, func(recording *Recording) bool { return recording.GoingOn })
	recorder.mutex.Unlock()
	if busy {
		return false, "It waits until the recording that goes on now is finished."
	}
	response, err := blurStreamClient.Get(streamState)
	if err != nil {
		return true, "" // No stream program runs.
	}
	defer response.Body.Close()
	var state struct {
		Obs struct {
			Connected bool `json:"connected"`
			Open      bool `json:"open"`
			Streaming bool `json:"streaming"`
		} `json:"obs"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&state)
	switch obs := state.Obs; {
	case err == nil && obs.Streaming:
		return false, "It waits until the livestream is over."
	case err == nil && obs.Open && !obs.Connected:
		return false, "It waits, as OBS is open and does not say whether it is live."
	}
	return true, ""
}

// Where the livestream's program tells about itself; a test asks elsewhere.
var streamState = "http://localhost:8792/state.json"

// lookBlurred gives a camera's picture as its films would have it.
func lookBlurred(picture []byte, settings blur.Settings) ([]byte, int, error) {
	from, err := jpeg.Decode(bytes.NewReader(picture))
	if err != nil {
		return nil, 0, err
	}
	size := from.Bounds().Size()
	width, height := size.X, size.Y
	// As large as the films at most, or faces would be found here that are not found there.
	if width > 1280 {
		width, height = 1280, height*1280/width
	}
	width, height = width&^1, height&^1
	if width < 16 || height < 16 {
		return nil, 0, errors.New("the camera's picture is too small")
	}
	raw := make([]byte, width*height*3/2)
	bright, blue, red := raw[:width*height], raw[width*height:width*height*5/4], raw[width*height*5/4:]
	for y := range height {
		for x := range width {
			colour := color.YCbCrModel.Convert(from.At(x*size.X/width, y*size.Y/height)).(color.YCbCr)
			// The films count brightness from 16 to 235, and a JPEG from 0 to 255.
			bright[y*width+x] = byte(16 + int(colour.Y)*219/255)
			if x%2 == 0 && y%2 == 0 {
				blue[y/2*(width/2)+x/2], red[y/2*(width/2)+x/2] = colour.Cb, colour.Cr
			}
		}
	}
	found, err := blur.Picture(raw, width, height, settings)
	if err != nil {
		return nil, 0, err
	}
	for i, value := range bright {
		bright[i] = byte(min(max(int(value)-16, 0)*255/219, 255))
	}
	var output bytes.Buffer
	err = jpeg.Encode(&output, &image.YCbCr{Y: bright, Cb: blue, Cr: red, YStride: width, CStride: width / 2,
		SubsampleRatio: image.YCbCrSubsampleRatio420, Rect: image.Rect(0, 0, width, height)}, &jpeg.Options{Quality: 85})
	return output.Bytes(), found, err
}
