package camera

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Small pictures of finished films, so that a moment is found without playing: one of each recording for the list, and
// a sheet of them over the length of each film. They are made in the background from the whole pictures that a film has
// every second. Only those are read and decoded, so it costs little; still, it waits for everything that matters more.
//
//	preview.json         what there is, written last
//	preview.jpg          the one for the list
//	preview-field-pc.jpg the sheet of the film field-pc.mp4
//
// They stay on this computer, and go when the recording goes.

const (
	previewFile    = "preview.json"
	previewPicture = "preview.jpg"
	// A new number makes all of them again.
	previewVersion = 1
	previewWide    = 320 // A small picture on a sheet is half of that.
	previewColumns = 10
	mostPreviews   = 100 // On one sheet.
	previewTime    = time.Minute
	// Between two recordings that nobody waits for.
	previewPause = time.Second
	// How often to look whether a film that waited for its blur has it.
	previewBlurEvery = time.Minute
	// How often to look for new work, and whether it may be done now.
	previewEvery  = 2 * time.Second
	previewStream = "http://127.0.0.1:8792/state.json"
	// More changes of the time between pictures than this are not listed.
	mostPictureRuns = 20000
)

var (
	errPreviewLater = errors.New("something more important began")
	errPreviewBlur  = errors.New("a film waits for its blur")

	//go:embed preview.js
	previewScript []byte
)

// previewSheet is what preview.json says about one film's sheet.
type previewSheet struct {
	Width   int       `json:"width"` // Of one small picture.
	Height  int       `json:"height"`
	Columns int       `json:"columns"`
	Times   []float64 `json:"times"` // Which second of the film each one shows.
}

type previewIndex struct {
	Version int                      `json:"version"`
	Camera  string                   `json:"camera"` // Of the picture for the list, and its second since the recording's start.
	At      float64                  `json:"at"`
	Films   map[string]*previewSheet `json:"films"` // By file name without its ending.
	Blur    map[string]string        `json:"blur"`  // Which blur each film had, see filmsToPreview.
}

// previewWork is which recordings still need their small pictures.
type previewWork struct {
	mutex   sync.Mutex
	why     string // Why none are made at all.
	running bool
	asked   []string // Somebody looks at these now; the last one first.
	done    map[string]bool
	failed  map[string]string
	later   map[string]time.Time // Films of these wait for their blur; not to be looked at before.
}

// MakePreviews makes the small pictures of all recordings, the newest first, until the context ends. ffmpegErr is why
// there is no ffmpeg.
func (recorder *Recorder) MakePreviews(ctx context.Context, ffmpeg string, ffmpegErr error) {
	work := &recorder.previews
	work.mutex.Lock()
	work.done, work.failed, work.later = map[string]bool{}, map[string]string{}, map[string]time.Time{}
	work.running = ffmpegErr == nil
	if ffmpegErr != nil {
		work.why = ffmpegErr.Error()
	}
	work.mutex.Unlock()
	if ffmpegErr != nil {
		log.Printf("No small pictures of the films: %v", ffmpegErr)
		return
	}
	for {
		wait := previewEvery
		if recording, asked := recorder.nextPreview(); recording != nil && recorder.mayPreview(ctx) {
			err := recorder.makePreview(ctx, ffmpeg, recording)
			switch {
			case errors.Is(err, errPreviewLater) || ctx.Err() != nil:
			case errors.Is(err, errPreviewBlur):
				work.wait(recording.Id)
				wait = 0
			case err != nil:
				if recorder.isThere(recording.Id) {
					log.Printf("No small pictures of %q: %v", recording.Id, err)
				}
				work.finish(recording.Id, err.Error())
			default:
				work.finish(recording.Id, "")
				if wait = previewPause; asked {
					wait = 0
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// ask puts a recording first in the queue, and says whether it can be hoped for.
func (work *previewWork) ask(id string) (state, why string) {
	work.mutex.Lock()
	defer work.mutex.Unlock()
	if !work.running {
		return "none", cmp.Or(work.why, "this program makes none")
	}
	if why := work.failed[id]; why != "" {
		return "none", why
	}
	delete(work.done, id) // Somebody may have deleted them.
	work.asked = append(slices.DeleteFunc(work.asked, func(other string) bool { return other == id }), id)
	return "waiting", ""
}

// wait puts a recording off until its films may be blurred.
func (work *previewWork) wait(id string) {
	work.mutex.Lock()
	defer work.mutex.Unlock()
	work.asked = slices.DeleteFunc(work.asked, func(other string) bool { return other == id })
	work.later[id] = time.Now().Add(previewBlurEvery)
}

func (work *previewWork) finish(id, problem string) {
	work.mutex.Lock()
	defer work.mutex.Unlock()
	work.asked = slices.DeleteFunc(work.asked, func(other string) bool { return other == id })
	if work.done[id] = true; problem != "" {
		work.failed[id] = problem
	}
}

// nextPreview is the recording that needs small pictures most, if any does.
func (recorder *Recorder) nextPreview() (next *Recording, asked bool) {
	work := &recorder.previews
	for {
		work.mutex.Lock()
		recorder.mutex.Lock()
		wanted := func(recording *Recording) bool {
			return !recording.GoingOn && !work.done[recording.Id] && !time.Now().Before(work.later[recording.Id]) &&
				slices.ContainsFunc(recording.Cameras, func(camera *RecordedCamera) bool { return camera.File != "" })
		}
		for len(work.asked) > 0 && next == nil {
			id := work.asked[len(work.asked)-1]
			if found := recorder.find(id); found != nil && wanted(found) {
				copied := found.clone()
				next, asked = &copied, true
			} else {
				work.asked = work.asked[:len(work.asked)-1]
			}
		}
		for i := len(recorder.list) - 1; i >= 0 && next == nil; i-- {
			if wanted(recorder.list[i]) {
				copied := recorder.list[i].clone()
				next = &copied
			}
		}
		recorder.mutex.Unlock()
		work.mutex.Unlock()
		if next == nil {
			return nil, false
		}
		index := recorder.readPreview(next.Id)
		if index == nil {
			return next, asked
		}
		if index.waits() {
			work.wait(next.Id)
		} else {
			work.finish(next.Id, "") // From an earlier run of the program.
		}
		next, asked = nil, false
	}
}

func (recorder *Recorder) isThere(id string) bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return recorder.find(id) != nil
}

const previewWaits = "waits" // In place of the version of a blur that is not there yet.

func (index *previewIndex) waits() bool {
	for _, version := range index.Blur {
		if version == previewWaits {
			return true
		}
	}
	return false
}

// filmsToPreview gives a recording as the pages see it, and for each film by its file's name which blur it has: "" when
// nothing is to be blurred in it, the version of the blur, or previewWaits. Of a film that waits no picture is made or shown,
// and asking here does not make anybody blur it: that would take hours for all the films from before.
// It is a variable for the tests.
var filmsToPreview = func(recorder *Recorder, id string) (*Recording, map[string]string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	found := recorder.find(id)
	if found == nil {
		return nil, nil
	}
	recording, blurs := found.clone(), map[string]string{}
	// By their names, so that this also works in a program without blurring.
	teller, tells := any(recorder).(interface{ tellBlur(*Recording) })
	_, shares := any(recorder).(filmSharer)
	if tells {
		teller.tellBlur(&recording)
	}
	for _, film := range recording.Cameras {
		if film.File == "" {
			continue
		}
		var told struct {
			Blur *struct{ State, Version string }
		}
		data, err := json.Marshal(film)
		if err == nil {
			err = json.Unmarshal(data, &told)
		}
		switch {
		case err != nil || shares != tells:
			blurs[film.base] = previewWaits // Rather no picture than one that shows too much.
		case told.Blur == nil:
			blurs[film.base] = ""
		case told.Blur.State == "ready":
			blurs[film.base] = "blur " + told.Blur.Version
		default:
			blurs[film.base] = previewWaits
		}
	}
	return &recording, blurs
}

// filmSharer gives the file of a film that may be shown to others: the blurred one, where there is something to blur.
type filmSharer interface {
	ShareFile(id string, film *RecordedCamera) (path, version string, err error)
}

// blurredFilm gives the file that has the blur that filmsToPreview told of.
var blurredFilm = func(recorder *Recorder, id string, film *RecordedCamera, blur string) (string, error) {
	if blur == "" {
		return filepath.Join(recorder.folder, id, film.base+".mp4"), nil
	}
	if sharer, ok := any(recorder).(filmSharer); ok {
		path, version, err := sharer.ShareFile(id, film)
		if err == nil && "blur "+version == blur {
			return path, nil
		}
	}
	return "", errPreviewBlur
}

// readPreview gives nil when the small pictures are not all there, were made by another version of this, or before a film
// was blurred as it is now.
func (recorder *Recorder) readPreview(id string) *previewIndex {
	folder := filepath.Join(recorder.folder, id)
	data, err := os.ReadFile(filepath.Join(folder, previewFile))
	index := &previewIndex{}
	if err != nil || json.Unmarshal(data, index) != nil || index.Version != previewVersion {
		return nil
	}
	if _, blurs := filmsToPreview(recorder, id); !maps.Equal(blurs, index.Blur) {
		return nil
	}
	files := []string{previewPicture}
	for base, sheet := range index.Films {
		if sheet == nil {
			return nil
		}
		files = append(files, previewSheetFile(base))
	}
	for _, file := range files {
		if _, err := os.Stat(filepath.Join(folder, file)); err != nil {
			return nil
		}
	}
	return index
}

func previewSheetFile(base string) string { return "preview-" + base + ".jpg" }

// previewFiles are all that this may have put into a recording's folder.
func previewFiles(folder string, recording *Recording) []string {
	names := []string{previewFile, previewPicture}
	for _, camera := range recording.Cameras {
		names = append(names, previewSheetFile(camera.base))
	}
	var paths []string
	for _, name := range names {
		paths = append(paths, filepath.Join(folder, name), filepath.Join(folder, name+".new"))
	}
	return paths
}

// recordingNow says whether films are recorded or finished, or the disk is nearly full.
func (recorder *Recorder) recordingNow() bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return len(recorder.sessions) > 0 || recorder.freeBytes < leastFree ||
		slices.ContainsFunc(recorder.list, func(recording *Recording) bool { return recording.GoingOn })
}

func (recorder *Recorder) mayPreview(ctx context.Context) bool {
	return !recorder.recordingNow() && !recorder.disk.stuck() && !streamsNow(ctx, previewStream)
}

// streamsNow asks the stream program on this computer. OBS that is open where nobody can say what it does counts as
// streaming. Without a stream program there is nothing to wait for.
func streamsNow(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return false
	}
	response, err := followClient.Do(request)
	if err != nil {
		return ctx.Err() != nil // It is there, and too busy to answer.
	}
	defer response.Body.Close()
	var state struct {
		Obs struct{ Streaming, Recording, Open bool }
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&state)
	return state.Obs.Streaming || state.Obs.Recording || state.Obs.Open
}

// makePreview makes the small pictures of one recording. A film that cannot be read is left out.
func (recorder *Recorder) makePreview(ctx context.Context, ffmpeg string, recording *Recording) error {
	_, blurs := filmsToPreview(recorder, recording.Id)
	index := previewIndex{Version: previewVersion, Films: map[string]*previewSheet{}, Blur: blurs}
	var best *filmPreview
	var problem error
	for _, camera := range recording.Cameras {
		if camera.File == "" || blurs[camera.base] == previewWaits {
			continue
		}
		path, err := blurredFilm(recorder, recording.Id, camera, blurs[camera.base])
		if err != nil {
			return err
		}
		film, err := recorder.previewFilm(ctx, ffmpeg, path)
		if errors.Is(err, errPreviewLater) || ctx.Err() != nil {
			return errPreviewLater
		}
		if err != nil {
			problem = fmt.Errorf("%s: %w", camera.Name, err)
			continue
		}
		if err := recorder.keepPreview(recording.Id, previewSheetFile(camera.base), film.sheet, 70); err != nil {
			return err
		}
		index.Films[camera.base] = &film.about
		if best == nil || film.moves > best.moves {
			best, index.Camera, index.At = film, camera.Name, camera.StartsAt+film.at
		}
	}
	if best == nil && problem == nil {
		return errPreviewBlur
	}
	if best == nil {
		return problem
	}
	if problem != nil {
		log.Printf("Small pictures of %q are not whole: %v", recording.Id, problem)
	}
	if err := recorder.keepPreview(recording.Id, previewPicture, best.picture, 80); err != nil {
		return err
	}
	data, err := json.Marshal(index)
	if err != nil {
		return err
	}
	return recorder.keepPreviewData(recording.Id, previewFile, data)
}

func (recorder *Recorder) keepPreview(id, name string, picture image.Image, quality int) error {
	var data bytes.Buffer
	if err := jpeg.Encode(&data, picture, &jpeg.Options{Quality: quality}); err != nil {
		return err
	}
	return recorder.keepPreviewData(id, name, data.Bytes())
}

func (recorder *Recorder) keepPreviewData(id, name string, data []byte) error {
	path := filepath.Join(recorder.folder, id, name)
	err := replaceFile(path, data)
	if !recorder.isThere(id) {
		// Deleted in the meantime, and this must not be what is left of it.
		_ = os.Remove(path)
		_ = os.Remove(path + ".new")
		_ = os.Remove(filepath.Dir(path))
		return os.ErrNotExist
	}
	return err
}

// filmPreview is one film's sheet, and its picture where most moves.
type filmPreview struct {
	about   previewSheet
	sheet   *image.RGBA
	picture *image.RGBA
	at      float64 // Which second of the film the picture shows.
	moves   float64 // The part of the picture that moves there.
}

// previewSamples chooses the whole pictures for a sheet, evenly over the film.
func previewSamples(samples []sample, scale float64) (chosen []sample, times []float64) {
	var whole []sample
	var at []float64
	now := 0.0
	for _, picture := range samples {
		if picture.sync {
			whole, at = append(whole, picture), append(at, now+float64(picture.shift)/scale)
		}
		now += float64(picture.duration) / scale
	}
	count := min(len(whole), mostPreviews)
	for i := range count {
		// The first and the last are always among them.
		k := i
		if count > 1 {
			k = int(math.Round(float64(i) * float64(len(whole)-1) / float64(count-1)))
		}
		picture := whole[k]
		// A second each: every picture comes out of ffmpeg exactly once.
		picture.duration, picture.shift = uint32(scale), 0
		chosen, times = append(chosen, picture), append(times, math.Round(at[k]*1000)/1000)
	}
	return chosen, times
}

// previewFilm makes one film's small pictures. ffmpeg gets a film of only the pictures that are needed, so it neither reads
// nor decodes the others, and the film itself is open for a moment only: Windows deletes no file that is open.
func (recorder *Recorder) previewFilm(ctx context.Context, ffmpeg, path string) (*filmPreview, error) {
	short := filepath.Join(recorder.folder, "preview.part")
	defer os.Remove(short)
	times, err := shortenFilm(path, short)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, previewTime)
	defer cancel()
	var interrupted bool
	watched := make(chan struct{})
	stopWatching := make(chan struct{})
	go func() {
		defer close(watched)
		for {
			select {
			case <-stopWatching:
				return
			case <-time.After(100 * time.Millisecond):
				if recorder.recordingNow() {
					interrupted = true
					cancel()
					return
				}
			}
		}
	}()
	film, err := decodePreviews(ctx, ffmpeg, short, times)
	close(stopWatching)
	<-watched
	if interrupted {
		return nil, errPreviewLater
	}
	return film, err
}

func shortenFilm(path, short string) (times []float64, err error) {
	source, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	moov, samples, err := readFinished(source)
	if err != nil {
		return nil, err
	}
	scale := float64(timescale(boxAt(moov, "trak", "mdia", "mdhd")))
	if scale == 0 {
		return nil, errNotVideo
	}
	samples, times = previewSamples(samples, scale)
	_, err = writeVideo(source, moov, samples, short)
	return times, err
}

func decodePreviews(ctx context.Context, ffmpeg, path string, times []float64) (*filmPreview, error) {
	filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=4:flags=area", previewWide, previewWide)
	command := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-threads", "1",
		"-i", path, "-map", "0:v:0", "-vf", filter, "-c:v", "ppm", "-threads", "1", "-f", "image2pipe", "pipe:1")
	var said tail
	command.Stderr = &said
	command.WaitDelay = 2 * time.Second
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := startChild(command); err != nil {
		return nil, err
	}
	runLast(command.Process)
	film, readErr := layOut(bufio.NewReaderSize(output, 1<<18), times)
	if readErr != nil {
		_ = command.Process.Kill()
	}
	err = command.Wait()
	if text := strings.TrimSpace(string(said)); readErr != nil && text != "" {
		readErr = errors.New(text)
	}
	if readErr != nil {
		return nil, readErr
	}
	if err != nil && len(film.about.Times) < len(times) {
		return nil, err
	}
	return film, nil
}

// layOut puts the pictures that ffmpeg writes on one sheet, and finds the one where most moves.
func layOut(source *bufio.Reader, times []float64) (*filmPreview, error) {
	film := &filmPreview{moves: -1}
	var last, middle *image.RGBA
	var lastCells []float64
	lastMoved := 0.0
	for i := range times {
		picture, err := readPpm(source)
		if errors.Is(err, io.EOF) && i > 0 {
			break // The end of the film could not be decoded.
		}
		if err != nil {
			return nil, err
		}
		wide, high := picture.Rect.Dx()/2, picture.Rect.Dy()/2
		if film.sheet == nil {
			rows := (len(times) + previewColumns - 1) / previewColumns
			film.about = previewSheet{Width: wide, Height: high, Columns: previewColumns}
			film.sheet = image.NewRGBA(image.Rect(0, 0, wide*min(previewColumns, len(times)), high*rows))
			film.about.Columns = min(previewColumns, len(times))
		} else if wide != film.about.Width || high != film.about.Height {
			return nil, errNotVideo
		}
		halve(film.sheet, picture, i%film.about.Columns*wide, i/film.about.Columns*high)
		film.about.Times = append(film.about.Times, times[i])
		cells := brightness(picture)
		if i > 0 {
			// What differs from the picture before and from the one after moved here; what differs from only one of them
			// may as well have moved there.
			moved := changed(lastCells, cells)
			if here := min(lastMoved, moved); i > 1 && here > film.moves {
				film.moves, film.picture, film.at = here, last, times[i-1]
			}
			lastMoved = moved
		}
		last, lastCells = picture, cells
		if i <= len(times)/2 {
			middle = picture
		}
	}
	if film.moves <= 0 {
		// Nothing moves, so its middle is as good as any.
		k := min(len(times)/2, len(film.about.Times)-1)
		film.moves, film.picture, film.at = 0, middle, film.about.Times[k]
	}
	return film, nil
}

// readPpm reads one picture in ffmpeg's simplest form: "P6", its size, 255, and the colours.
func readPpm(source *bufio.Reader) (*image.RGBA, error) {
	if _, err := source.Peek(1); err != nil {
		return nil, err
	}
	var wide, high, most int
	if _, err := fmt.Fscanf(source, "P6\n%d %d\n%d\n", &wide, &high, &most); err != nil {
		return nil, fmt.Errorf("ffmpeg sent something other than pictures: %w", err)
	}
	if wide < 4 || high < 4 || wide > previewWide || high > previewWide || most != 255 {
		return nil, errNotVideo
	}
	data := make([]byte, wide*high*3)
	if _, err := io.ReadFull(source, data); err != nil {
		return nil, err
	}
	picture := image.NewRGBA(image.Rect(0, 0, wide, high))
	for i := range wide * high {
		copy(picture.Pix[i*4:], data[i*3:i*3+3])
		picture.Pix[i*4+3] = 255
	}
	return picture, nil
}

// halve draws a picture at half its size.
func halve(target, picture *image.RGBA, left, top int) {
	for y := range picture.Rect.Dy() / 2 {
		for x := range picture.Rect.Dx() / 2 {
			from, to := picture.PixOffset(2*x, 2*y), target.PixOffset(left+x, top+y)
			for c := range 3 {
				sum := int(picture.Pix[from+c]) + int(picture.Pix[from+4+c]) + int(picture.Pix[from+picture.Stride+c]) +
					int(picture.Pix[from+picture.Stride+4+c])
				target.Pix[to+c] = byte(sum / 4)
			}
			target.Pix[to+3] = 255
		}
	}
}

const previewCell = 8 // Pixels of a picture that are looked at together, so that noise is not movement.

// brightness is how bright each part of a picture is.
func brightness(picture *image.RGBA) []float64 {
	wide, high := picture.Rect.Dx()/previewCell, picture.Rect.Dy()/previewCell
	cells := make([]float64, 0, wide*high)
	for row := range high {
		for column := range wide {
			sum := 0
			for y := range previewCell {
				line := picture.Pix[picture.PixOffset(column*previewCell, row*previewCell+y):]
				for x := range previewCell {
					sum += 2*int(line[x*4]) + 5*int(line[x*4+1]) + int(line[x*4+2])
				}
			}
			cells = append(cells, float64(sum)/(8*previewCell*previewCell))
		}
	}
	return cells
}

// changed is the part of the picture that is different between two of them. A camera that sets its exposure anew changes all
// of it alike, which is taken out; when still more than half is different, the light went on or the camera was moved.
func changed(before, after []float64) float64 {
	if len(before) != len(after) || len(after) == 0 {
		return 0
	}
	differences := make([]float64, len(after))
	for i := range after {
		differences[i] = after[i] - before[i]
	}
	sorted := slices.Clone(differences)
	slices.Sort(sorted)
	usual, count := sorted[len(sorted)/2], 0
	for _, difference := range differences {
		if math.Abs(difference-usual) > 12 {
			count++
		}
	}
	if part := float64(count) / float64(len(after)); part <= 0.5 {
		return part
	}
	return 0
}
