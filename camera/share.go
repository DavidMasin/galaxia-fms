package camera

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A clip to give to somebody: one MP4 in a folder that the person chose. One camera with nothing drawn on it is copied out
// of its film, as Cut does. Anything else, such as several cameras in one picture or the robot's values under it, is put
// together by ffmpeg, one at a time, and only while nothing more important needs this computer. Nothing is sent anywhere.

const (
	shareWork = "share-work" // The folder for what is not whole yet, in the recordings' folder: moving it is then quick.
	shareFile = "shares.json"
	// How many clips are remembered for the page, and how many may wait.
	mostShares       = 30
	mostShareWaiting = 20
	mostDrawn        = 4 // Values under the picture.
	mostTitle        = 80
	askFreeEvery     = 500 * time.Millisecond
	mostShareTry     = 3 // A clip during which this program ended so often is not tried again.
	togetherName     = "together"
	shareProgress    = "making"
)

// shareScript is the dialog in which a clip is chosen, for every page that shows recordings.
//
//go:embed share.js
var shareScript []byte

// shareWish is what somebody asked for.
type shareWish struct {
	Recording string   `json:"recording"`
	From      float64  `json:"from"`
	To        float64  `json:"to"`
	Title     string   `json:"title"`
	ShowTitle bool     `json:"show_title"` // In the picture too, not only as the file's name.
	Cameras   []string `json:"cameras"`    // In the order they are shown in; none is all.
	Layout    string   `json:"layout"`     // "big" for one large and the others beside it.
	Large     string   `json:"large"`
	Columns   int      `json:"columns"`
	Names     bool     `json:"names"` // The cameras' names, which people typed.
	Values    []string `json:"values"`
	Folder    string   `json:"folder"`
	DogLog    bool     `json:"doglog"`
}

// shareJob is a clip on its way.
type shareJob struct {
	Number int `json:"number"`
	shareWish
	State   string  `json:"state"` // waiting, making, saved, problem or ended.
	Done    float64 `json:"done"`
	Why     string  `json:"why,omitempty"` // What it waits for.
	Problem string  `json:"problem,omitempty"`
	Path    string  `json:"path,omitempty"` // The file in the person's folder.
	Clip    string  `json:"clip,omitempty"` // The recording that it is among the others.
	File    string  `json:"file,omitempty"` // The same film from the receiver.
	Tries   int     `json:"tries"`
	begun   bool
	end     context.CancelFunc
}

func (job *shareJob) open() bool { return job.State == "waiting" || job.State == shareProgress }

// sharing is what the recorder knows about clips to give away.
type sharing struct {
	mutex    sync.Mutex
	ffmpeg   string
	jobs     []*shareJob // The oldest first.
	last     int
	folder   string // The last one that somebody chose.
	problem  string
	news     chan struct{}
	turn     chan struct{} // Holds one while a clip is put together.
	asked    time.Time     // When the stream was asked last, and what it said.
	streams  bool
	askLive  func() bool // Whether a stream is live, but for tests.
	showFile func(path string) error
}

// ShareClips makes the clips that people ask for, until the context ends. ffmpeg is that program's path.
func (recorder *Recorder) ShareClips(ctx context.Context, ffmpeg string) {
	share := &recorder.share
	share.mutex.Lock()
	share.ffmpeg, share.news, share.turn = ffmpeg, make(chan struct{}, 1), make(chan struct{}, 1)
	recorder.loadShares()
	share.mutex.Unlock()
	_ = os.RemoveAll(filepath.Join(recorder.folder, shareWork)) // Of a run that was cut off.
	var working sync.WaitGroup
	defer working.Wait()
	for ctx.Err() == nil {
		// Each has its own goroutine, as one that is only copied need not wait behind one that waits for a stream. Those that
		// are put together take turns; see makeShare.
		for _, job := range share.begin() {
			working.Go(func() { recorder.runShare(ctx, job) })
		}
		select {
		case <-ctx.Done():
		case <-share.news:
		}
	}
}

// begin gives the clips that nobody works on yet.
func (share *sharing) begin() (jobs []*shareJob) {
	share.mutex.Lock()
	defer share.mutex.Unlock()
	for _, job := range share.jobs {
		if job.open() && !job.begun {
			job.begun = true
			jobs = append(jobs, job)
		}
	}
	return jobs
}

// keptShares is what stays when the program ends: what was not made yet, and the folder.
type keptShares struct {
	Folder string      `json:"folder"`
	Last   int         `json:"last"`
	Jobs   []*shareJob `json:"jobs"`
}

func (recorder *Recorder) loadShares() {
	share := &recorder.share
	data, err := os.ReadFile(filepath.Join(recorder.folder, shareFile))
	if err != nil {
		return
	}
	var kept keptShares
	if json.Unmarshal(data, &kept) != nil {
		log.Printf("The list of clips to make could not be read, so it begins anew")
		return
	}
	share.folder, share.last = kept.Folder, kept.Last
	for _, job := range kept.Jobs {
		if job == nil || !job.open() {
			continue
		}
		job.State, job.Done = "waiting", 0
		if job.Tries >= mostShareTry {
			job.State, job.Problem = "problem", "The camera program ended each time while it made this clip."
		}
		share.jobs = append(share.jobs, job)
	}
}

// keep writes the list down. The caller holds share.mutex.
func (recorder *Recorder) keepShares() {
	share := &recorder.share
	kept := keptShares{Folder: share.folder, Last: share.last, Jobs: []*shareJob{}}
	for _, job := range share.jobs {
		if job.open() {
			kept.Jobs = append(kept.Jobs, job)
		}
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return
	}
	recorder.disk.add(func() {
		if err := replaceFile(filepath.Join(recorder.folder, shareFile), data); err != nil {
			log.Printf("The list of clips to make could not be written: %s", plainDisk(err))
		}
	})
}

// change changes a job under the lock and writes the list down.
func (recorder *Recorder) changeShare(job *shareJob, change func()) {
	recorder.share.mutex.Lock()
	defer recorder.share.mutex.Unlock()
	change()
	recorder.keepShares()
}

var errShareEnded = errors.New("somebody ended it")

// Share takes a wish for a clip.
func (recorder *Recorder) Share(wish shareWish) (shareJob, error) {
	wish.Title = cleanShareTitle(wish.Title)
	wish.Folder = strings.TrimSpace(wish.Folder)
	if len(wish.Values) > mostDrawn {
		return shareJob{}, fmt.Errorf("at most %d values fit under the picture", mostDrawn)
	}
	if len(wish.Cameras) > 0 {
		seen := map[string]bool{}
		wish.Cameras = slices.DeleteFunc(slices.Clone(wish.Cameras), func(name string) bool {
			again := seen[name]
			seen[name] = true
			return again
		})
	}
	recorder.mutex.Lock()
	_, _, err := recorder.part(wish.Recording, &wish.From, &wish.To, wish.Cameras)
	recorder.mutex.Unlock()
	if err != nil {
		return shareJob{}, err
	}
	if wish.Folder == "" {
		wish.Folder = recorder.shareFolder()
	} else if err := checkShareFolder(wish.Folder); err != nil {
		return shareJob{}, err
	}
	share := &recorder.share
	share.mutex.Lock()
	defer share.mutex.Unlock()
	if share.news == nil {
		return shareJob{}, errors.New("this program cannot make clips to share")
	}
	waiting := 0
	for _, job := range share.jobs {
		if job.open() {
			waiting++
		}
	}
	if waiting >= mostShareWaiting {
		return shareJob{}, errors.New("so many clips are waiting already. Let some of them be made first")
	}
	share.last++
	job := &shareJob{Number: share.last, shareWish: wish, State: "waiting"}
	share.jobs, share.folder = append(share.jobs, job), wish.Folder
	for i := 0; len(share.jobs) > mostShares && i < len(share.jobs); {
		if share.jobs[i].open() {
			i++
		} else {
			share.jobs = slices.Delete(share.jobs, i, i+1)
		}
	}
	recorder.keepShares()
	select {
	case share.news <- struct{}{}:
	default:
	}
	return *job, nil
}

// shareFolder is where the last clip went, or a folder of their own beside the person's videos.
func (recorder *Recorder) shareFolder() string {
	recorder.share.mutex.Lock()
	defer recorder.share.mutex.Unlock()
	if recorder.share.folder != "" {
		return recorder.share.folder
	}
	return shareOwnFolder()
}

// asFilmed says whether a wish is a plain part of one film: nothing has to be drawn, and the camera has no gap in it.
func (wish *shareWish) asFilmed(films []*RecordedCamera) bool {
	return len(films) == 1 && !wish.Names && len(wish.Values) == 0 && !(wish.ShowTitle && wish.Title != "") &&
		(len(wish.Cameras) < 2)
}

func (recorder *Recorder) runShare(ctx context.Context, job *shareJob) {
	ctx, end := context.WithCancel(ctx)
	defer end()
	recorder.changeShare(job, func() {
		if job.end = end; !job.open() {
			end() // Somebody was quicker.
		}
	})
	clip, err := recorder.makeShare(ctx, job)
	if err != nil {
		recorder.changeShare(job, func() {
			switch {
			case job.State == "ended":
			case ctx.Err() != nil: // The program ends. It goes on with it the next time.
				job.State = "waiting"
			default:
				log.Printf("A clip could not be made: %v", err)
				job.State, job.Problem = "problem", shareSentence(err)
			}
			job.Why = ""
		})
		return
	}
	recorder.mutex.Lock()
	film := clip.Cameras[0]
	file, problem := film.File, film.Problem
	from := filepath.Join(recorder.folder, clip.Id, film.base+".mp4")
	recorder.mutex.Unlock()
	path := ""
	if file == "" {
		err = errors.New(problem)
	} else {
		path, err = saveShareCopy(from, job.Folder, shareName(job.Title, clip.Started))
	}
	recorder.changeShare(job, func() {
		job.Clip, job.File, job.Path, job.Why, job.Done = clip.Id, file, path, "", 1
		if job.State = "saved"; err != nil {
			job.State, job.Problem = "problem", shareSentence(err)
		}
	})
	if job.DogLog && recorder.ShareToDogLog != nil && file != "" {
		if err := recorder.ShareToDogLog(clip.Id); err != nil {
			recorder.changeShare(job, func() {
				job.Problem = "The file is saved, but the clip did not go to DogLog: " + err.Error()
			})
		}
	}
}

func shareSentence(err error) string {
	text := []rune(plainDisk(err))
	if len(text) > 0 {
		text[0] = []rune(strings.ToUpper(string(text[0])))[0]
	}
	return strings.TrimSuffix(string(text), ".") + "."
}

// makeShare makes the clip's film and puts it among the recordings.
func (recorder *Recorder) makeShare(ctx context.Context, job *shareJob) (Recording, error) {
	name := cmp.Or(job.Title, "Clip")
	from, to := job.From, job.To
	recorder.mutex.Lock()
	if recorder.freeBytes < leastFree { // Known before it is made, and not after.
		recorder.mutex.Unlock()
		return Recording{}, errors.New("the disk of the recordings has less than 5 GB free. Make room on it")
	}
	source, films, err := recorder.part(job.Recording, &from, &to, job.Cameras)
	recorder.mutex.Unlock()
	if errors.Is(err, os.ErrNotExist) {
		return Recording{}, errors.New("the recording was deleted before the clip was made")
	}
	if err != nil {
		return Recording{}, err
	}
	files, err := recorder.filmsToShare(ctx, job, source.Id, films)
	if err != nil {
		return Recording{}, err
	}
	if job.asFilmed(films) {
		recorder.changeShare(job, func() { job.State, job.Why = shareProgress, "" })
		// Two clips of one second would have the same folder.
		for {
			clip, done, err := recorder.cut(job.Recording, from, to, name, []string{films[0].Name}, files[films[0]])
			if errors.Is(err, os.ErrExist) && shareSleep(ctx, time.Second) {
				continue
			}
			if err != nil {
				return Recording{}, err
			}
			<-done
			return recorder.known(clip.Id)
		}
	}
	recorder.share.mutex.Lock()
	job.Why = "It waits for the clip before it."
	recorder.share.mutex.Unlock()
	select {
	case <-ctx.Done():
		return Recording{}, ctx.Err()
	case recorder.share.turn <- struct{}{}:
		defer func() { <-recorder.share.turn }()
	}
	work := filepath.Join(recorder.folder, shareWork)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(work)
	made := filepath.Join(work, "clip.mp4")
	for {
		if err := recorder.waitUntilFree(ctx, job); err != nil {
			return Recording{}, err
		}
		recorder.changeShare(job, func() { job.State, job.Why, job.Tries = shareProgress, "", job.Tries+1 })
		err := recorder.whileFree(ctx, func(ctx context.Context) error {
			return recorder.putTogether(ctx, job, source, films, files, from, to, made)
		})
		if errors.Is(err, errNotFree) {
			recorder.changeShare(job, func() { job.State, job.Done, job.Tries = "waiting", 0, job.Tries-1 })
			continue
		}
		if err != nil {
			return Recording{}, err
		}
		break
	}
	return recorder.keepTogether(ctx, source, from, to, name, made)
}

func shareSleep(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}

func (recorder *Recorder) known(id string) (Recording, error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if found := recorder.find(id); found != nil {
		return found.clone(), nil
	}
	return Recording{}, errors.New("the clip was deleted at once")
}

// keepTogether makes a recording of the finished film.
func (recorder *Recorder) keepTogether(ctx context.Context, source Recording, from, to float64, name, made string) (
	Recording, error) {
	info, err := os.Stat(made)
	if err != nil {
		return Recording{}, err
	}
	for {
		recorder.mutex.Lock()
		clip, err := recorder.newClip(source, from, to, name)
		if err != nil {
			recorder.mutex.Unlock()
			if errors.Is(err, os.ErrExist) && shareSleep(ctx, time.Second) {
				continue
			}
			return Recording{}, err
		}
		camera := &RecordedCamera{Name: togetherName, Problem: "It is still being saved"}
		camera.base = togetherName
		clip.Cameras = append(clip.Cameras, camera)
		recorder.save(clip)
		recorder.finishing.Add(1)
		defer recorder.finishing.Done()
		recorder.mutex.Unlock()
		err = os.Rename(made, filepath.Join(recorder.folder, clip.Id, camera.base+".mp4"))
		recorder.mutex.Lock()
		if err == nil {
			camera.File = "/recordings/" + url.PathEscape(clip.Id) + "/" + camera.base + ".mp4"
			camera.Bytes, camera.Seconds, camera.Problem = info.Size(), to-from, ""
		} else {
			camera.Problem = "It could not be saved: " + plainDisk(err)
		}
		recorder.mutex.Unlock()
		recorder.endClip(clip, source, from)
		return recorder.known(clip.Id)
	}
}

// ---- May this computer be used now

var errNotFree = errors.New("something more important began")

// free says whether a clip may be put together now, and if not, why. A film comes first, then the stream.
func (recorder *Recorder) free() (bool, string) {
	if recorder.MayMake != nil {
		if may, why := recorder.MayMake(); !may {
			return false, cmp.Or(why, "This computer is busy with something more important.")
		}
	}
	recorder.mutex.Lock()
	recording, finishing := len(recorder.sessions) > 0, false
	for _, one := range recorder.list {
		finishing = finishing || one.GoingOn
	}
	recorder.mutex.Unlock()
	switch {
	case recording:
		return false, "It waits until the recording that is going on has ended."
	case finishing:
		return false, "It waits until the last recording is finished."
	case recorder.MayMake == nil && recorder.share.live():
		return false, "It waits until the livestream has ended."
	}
	return true, ""
}

// live asks the stream program on this computer. Where there is none, nothing is live.
func (share *sharing) live() bool {
	share.mutex.Lock()
	defer share.mutex.Unlock()
	if now := time.Now(); now.Sub(share.asked) > time.Second {
		ask := share.askLive
		if ask == nil {
			ask = streamIsLive
		}
		share.streams = ask()
		share.asked = time.Now()
	}
	return share.streams
}

var shareStreamClient = &http.Client{Timeout: 700 * time.Millisecond, Transport: &http.Transport{}}

func streamIsLive() bool {
	response, err := shareStreamClient.Get("http://127.0.0.1:8792/state.json")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var state struct {
		Obs struct {
			Streaming bool `json:"streaming"`
		} `json:"obs"`
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&state) == nil && state.Obs.Streaming
}

func (recorder *Recorder) waitUntilFree(ctx context.Context, job *shareJob) error {
	for {
		may, why := recorder.free()
		if may {
			return nil
		}
		recorder.share.mutex.Lock()
		job.Why = why
		recorder.share.mutex.Unlock()
		if !shareSleep(ctx, askFreeEvery) {
			return ctx.Err()
		}
	}
}

// whileFree ends the work as soon as something more important begins, and gives errNotFree then.
func (recorder *Recorder) whileFree(ctx context.Context, work func(context.Context) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	watched := make(chan struct{})
	defer func() { stop(nil); <-watched }()
	go func() {
		defer close(watched)
		for shareSleep(ctx, askFreeEvery) {
			if may, _ := recorder.free(); !may {
				stop(errNotFree)
			}
		}
	}()
	err := work(ctx)
	if err != nil && errors.Is(context.Cause(ctx), errNotFree) {
		return errNotFree
	}
	return err
}

// ---- The page's side

// takeShare answers a POST that is about clips to share, and says whether it was one.
func (recorder *Recorder) takeShare(w http.ResponseWriter, r *http.Request, path string) bool {
	id, what, _ := strings.Cut(path, "/")
	number, order := 0, ""
	if id == "shares" {
		text, rest, _ := strings.Cut(what, "/")
		number, _ = strconv.Atoi(text)
		order = rest
	} else if what != "share" && path != "folders" {
		return false
	}
	var wish shareWish
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&wish)
	if err != nil && !errors.Is(err, io.EOF) {
		answerJson(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return true
	}
	var answer any = map[string]bool{"ok": true}
	switch {
	case path == "folders":
		answer, err = listFolders(cmp.Or(wish.Folder, recorder.shareFolder()))
	case what == "share":
		wish.Recording = id
		answer, err = recorder.Share(wish)
	case order == "end":
		err = recorder.endShare(number)
	case order == "show":
		err = recorder.revealShare(number)
	case order == "save":
		answer, err = recorder.saveShare(number, wish.Folder)
	default:
		err = os.ErrNotExist
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		answerJson(w, http.StatusNotFound, map[string]string{"error": "it is not there any more"})
	case err != nil:
		answerJson(w, http.StatusConflict, map[string]string{"error": plainDisk(err)})
	default:
		answerJson(w, http.StatusOK, answer)
	}
	return true
}

func (recorder *Recorder) shareJob(number int) *shareJob {
	for _, job := range recorder.share.jobs {
		if job.Number == number {
			return job
		}
	}
	return nil
}

func (recorder *Recorder) endShare(number int) error {
	recorder.share.mutex.Lock()
	defer recorder.share.mutex.Unlock()
	job := recorder.shareJob(number)
	if job == nil {
		return os.ErrNotExist
	}
	if !job.open() {
		return nil
	}
	job.State, job.Why = "ended", ""
	if job.end != nil {
		job.end()
	}
	recorder.keepShares()
	return nil
}

func (recorder *Recorder) revealShare(number int) error {
	recorder.share.mutex.Lock()
	job, show := recorder.shareJob(number), recorder.share.showFile
	path := ""
	if job != nil {
		path = job.Path
	}
	recorder.share.mutex.Unlock()
	if path == "" {
		return os.ErrNotExist
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New("the file is not in that folder any more")
	}
	if show == nil {
		show = showInFolder
	}
	return show(path)
}

// saveShare puts a finished clip into a folder once more, as when a thumb drive was pulled out the first time.
func (recorder *Recorder) saveShare(number int, folder string) (shareJob, error) {
	if err := checkShareFolder(folder); err != nil {
		return shareJob{}, err
	}
	recorder.share.mutex.Lock()
	job := recorder.shareJob(number)
	var clip, title string
	if job != nil {
		clip, title = job.Clip, job.Title
	}
	recorder.share.mutex.Unlock()
	if clip == "" {
		return shareJob{}, os.ErrNotExist
	}
	saved, err := recorder.known(clip)
	if err != nil || saved.Cameras[0].File == "" {
		return shareJob{}, os.ErrNotExist
	}
	path, err := saveShareCopy(filepath.Join(recorder.folder, clip, saved.Cameras[0].base+".mp4"), folder,
		shareName(title, saved.Started))
	if err != nil {
		return shareJob{}, err
	}
	var now shareJob
	recorder.changeShare(job, func() {
		job.State, job.Problem, job.Path, job.Folder = "saved", "", path, folder
		recorder.share.folder = folder
		now = *job
	})
	return now, nil
}

// showShares tells only this computer's own pages, as the answer has the names of folders here.
func (recorder *Recorder) showShares(w http.ResponseWriter, r *http.Request) {
	if host, _, _ := net.SplitHostPort(r.RemoteAddr); !net.ParseIP(host).IsLoopback() {
		http.Error(w, "clips can only be saved on the computer that has the recordings", http.StatusForbidden)
		return
	}
	folder := recorder.shareFolder()
	_, why := recorder.free()
	recorder.share.mutex.Lock()
	jobs := []shareJob{}
	for _, job := range slices.Backward(recorder.share.jobs) {
		jobs = append(jobs, *job)
	}
	ready := recorder.share.news != nil
	recorder.share.mutex.Unlock()
	answerJson(w, http.StatusOK, map[string]any{"ready": ready, "folder": folder, "why": why, "jobs": jobs,
		"doglog": recorder.ShareToDogLog != nil})
}

// ---- Files

// cleanTitle leaves out what cannot be seen, and what would turn the writing around.
func cleanShareTitle(title string) string {
	letters := []rune(strings.Join(strings.FieldsFunc(title, func(r rune) bool {
		return r < ' ' || r == ' ' || r >= 0x7f && r < 0xa0 || r >= 0x200b && r <= 0x200f || r >= 0x2028 && r <= 0x202e ||
			r >= 0x2066 && r <= 0x2069 || r == 0xfeff || r == 0xfffd
	}), " "))
	return strings.TrimSpace(string(letters[:min(len(letters), mostTitle)]))
}

// shareName is the file's name: what was typed for this clip, or else only when it was filmed. The recording's own name
// may have somebody's name in it.
func shareName(title string, started time.Time) string {
	name := strings.Trim(strings.Join(strings.Fields(notInFileName.ReplaceAllString(title, " ")), " "), " -_")
	if name == "" {
		return "Galaxia " + started.Local().Format("2006-01-02 15-04-05")
	}
	first, _, _ := strings.Cut(strings.ToUpper(name), " ")
	if slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, first) ||
		len(first) == 4 && (strings.HasPrefix(first, "COM") || strings.HasPrefix(first, "LPT")) {
		name = "Clip " + name // Windows keeps these names for itself.
	}
	return name
}

func checkShareFolder(folder string) error {
	if !filepath.IsAbs(folder) {
		return errors.New("choose a folder by its whole path")
	}
	info, err := os.Stat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist) && folder == shareOwnFolder():
		return nil // It is made when the first clip comes.
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("this folder is not there. If it is on a thumb drive, plug that in")
	case err != nil:
		return errors.New(plainDisk(err))
	case !info.IsDir():
		return errors.New("this is a file and not a folder")
	}
	return nil
}

// saveCopy copies a film into a folder under a name that nothing there has yet, and never leaves half of one.
func saveShareCopy(from, folder, name string) (string, error) {
	if folder == shareOwnFolder() {
		_ = os.MkdirAll(folder, 0o755)
	}
	if err := checkShareFolder(folder); err != nil {
		return "", err
	}
	source, err := os.Open(from)
	if err != nil {
		return "", err
	}
	defer source.Close()
	target, err := os.CreateTemp(folder, "galaxia-*.part")
	if err != nil {
		return "", fmt.Errorf("nothing could be written into that folder: %s", plainDisk(err))
	}
	defer os.Remove(target.Name())
	_, err = io.Copy(target, source)
	if err == nil {
		err = target.Sync() // It may be a thumb drive that is pulled out next.
	}
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("the clip did not fit or could not be written: %s", plainDisk(err))
	}
	_ = os.Chmod(target.Name(), 0o644)
	for number := 1; number < 1000; number++ {
		path := filepath.Join(folder, name+".mp4")
		if number > 1 {
			path = filepath.Join(folder, fmt.Sprintf("%s (%d).mp4", name, number))
		}
		// Taking the name first, so that nobody's file is replaced.
		taken, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_ = taken.Close()
		if err := os.Rename(target.Name(), path); err != nil {
			_ = os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", errors.New("there are too many clips of this name in that folder")
}

type folderList struct {
	Folder  string       `json:"folder"`
	Parent  string       `json:"parent"`  // "" at the top.
	Folders []string     `json:"folders"` // Names, to be put after Folder.
	Places  []sharePlace `json:"places"`  // Where to begin.
	Problem string       `json:"problem,omitempty"`
}

type sharePlace struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

const mostFolders = 500

func listFolders(folder string) (folderList, error) {
	if !filepath.IsAbs(folder) {
		return folderList{}, errors.New("choose a folder by its whole path")
	}
	folder = filepath.Clean(folder)
	list := folderList{Folder: folder, Folders: []string{}, Places: sharePlaces()}
	if parent := filepath.Dir(folder); parent != folder {
		list.Parent = parent
	}
	entries, err := os.ReadDir(folder)
	if err != nil && folder != shareOwnFolder() {
		list.Problem = shareSentence(shareFolderProblem(folder, err))
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") || name == "System Volume Information" {
			continue
		}
		isFolder := entry.IsDir()
		if entry.Type()&fs.ModeSymlink != 0 {
			info, err := os.Stat(filepath.Join(folder, name))
			isFolder = err == nil && info.IsDir()
		}
		if isFolder && len(list.Folders) < mostFolders {
			list.Folders = append(list.Folders, name)
		}
	}
	return list, nil
}

func shareFolderProblem(folder string, err error) error {
	return cmp.Or(checkShareFolder(folder), err)
}

func shareRound(value float64) float64 { return math.Round(value*1000) / 1000 }
