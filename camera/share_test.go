package camera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"image"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A film in these tests tells its own time: a white bar goes from its left to its right edge in this many seconds of the
// recording.
const barSeconds = 12.0

// shareBench has one recording of 12 seconds, from three cameras: "a" from the start on, "b" from 1.5 s on, and "c" that
// was gone from 4 s to 8 s; and what a robot told, which was enabled from 2 s to 11 s.
type shareBench struct {
	*replayBench
	ffmpeg string
	source Recording
	out    string
}

type shareFilm struct {
	name, file, size string
	starts, seconds  float64
	data             []byte
}

// shareFilms makes the films once for all tests, as cameras make them.
var shareFilms = sync.OnceValues(func() ([]shareFilm, error) {
	films := []shareFilm{{"a", "a", "640x360", 0, 12, nil}, {"b", "b", "640x480", 1.5, 10.5, nil}, {"c", "c", "320x180", 0, 4, nil},
		{"c", "c_2", "320x180", 8, 4, nil}}
	folder, err := os.MkdirTemp("", "galaxia-share-test")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	problems := make([]error, len(films))
	var making sync.WaitGroup
	for i := range films {
		making.Go(func() {
			film, path := &films[i], filepath.Join(folder, films[i].file)
			out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", fmt.Sprintf(
				"color=c=black:s=%s:r=30:d=%g,format=yuv420p,geq=lum='if(lt(abs(X/W*%g-T-%g),0.05),235,60)':cb=128:cr=128",
				film.size, film.seconds, barSeconds, film.starts),
				"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-profile:v", "baseline", "-qp", "4", "-g", "30",
				"-f", "mp4", "-movflags", "empty_moov+default_base_moof", "-frag_duration", "60000", path+unfinished).CombinedOutput()
			if err != nil {
				problems[i] = fmt.Errorf("%w: %s", err, out)
				return
			}
			saved, err := finishVideo(path+unfinished, path+".mp4")
			if err == nil {
				film.seconds = saved.seconds
				film.data, err = os.ReadFile(path + ".mp4")
			}
			problems[i] = err
		})
	}
	making.Wait()
	return films, errors.Join(problems...)
})

func newShareBench(t *testing.T) *shareBench {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not on this computer")
	}
	bench := &shareBench{ffmpeg: ffmpeg, out: t.TempDir()}
	folder := t.TempDir()
	source := Recording{Id: "2026-12-25 18-00-00 Noa drives", Kind: KindEnable, Match: "Noa drives", Seconds: 12,
		Started: time.Date(2026, 12, 25, 18, 0, 0, 0, time.Local), RobotData: true, Alliances: []RecordedAlliance{},
		Run:   &RecordedRun{Id: 1, Driver: "Noa", Note: "Tired"},
		Marks: []Mark{{At: 3, Kind: "marked", Text: "Marked by Noa"}}}
	require.NoError(t, os.Mkdir(filepath.Join(folder, source.Id), 0o755))
	films, err := shareFilms()
	require.NoError(t, err)
	for _, film := range films {
		require.NoError(t, os.WriteFile(filepath.Join(folder, source.Id, film.file+".mp4"), film.data, 0o644))
		source.Cameras = append(source.Cameras, &RecordedCamera{Name: film.name, StartsAt: film.starts, Seconds: film.seconds,
			Bytes: int64(len(film.data)), File: "/recordings/" + url.PathEscape(source.Id) + "/" + film.file + ".mp4"})
	}
	values := robotValues{Recordings: []keptRobot{{Id: "r", StartsAt: 2,
		About: json.RawMessage(`{"seconds":9,"modes":[{"mode":"auto","at":0},{"mode":"teleop","at":4}]}`),
		Names: []valueName{{"/Telemetry/Arm/Angle", "number"}, {"/Field/gate", "flag"}},
		Series: []keptSeries{
			{Name: "/Telemetry/Arm/Angle", Kind: "number", Times: []float64{0, 3, 6}, Values: []any{10, 20.5, nil}},
			{Name: "/Field/gate", Kind: "flag", Times: []float64{0, 5}, Values: []any{false, true}}}}}}
	for name, what := range map[string]any{recordingFile: source, robotValuesFile: values} {
		data, err := json.Marshal(what)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(folder, source.Id, name), data, 0o644))
	}
	bench.replayBench = &replayBench{t: t, folder: folder}
	bench.recorder, bench.clock = newTestRecorder(t, folder, 0)
	bench.recorder.now = time.Now
	bench.recorder.share.askLive = func() bool { return false }
	receiver, err := NewReceiver(t.TempDir())
	require.NoError(t, err)
	receiver.Recorder, bench.receiver = bench.recorder, receiver
	require.Len(t, bench.recorder.list, 1)
	bench.source = bench.recorder.list[0].clone()
	return bench
}

// start lets clips be made, and gives a function that ends that as the program's end does.
func (bench *shareBench) start() (end func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { bench.recorder.ShareClips(ctx, bench.ffmpeg); close(done) }()
	end = func() { cancel(); <-done }
	bench.t.Cleanup(end)
	require.Eventually(bench.t, func() bool {
		bench.recorder.share.mutex.Lock()
		defer bench.recorder.share.mutex.Unlock()
		return bench.recorder.share.news != nil
	}, 5*time.Second, 5*time.Millisecond)
	return end
}

func (bench *shareBench) job(number int) shareJob {
	var answer struct{ Jobs []shareJob }
	require.NoError(bench.t, json.Unmarshal(bench.ask("GET", "/recordings/shares.json", "127.0.0.1", "").Body.Bytes(), &answer))
	index := slices.IndexFunc(answer.Jobs, func(job shareJob) bool { return job.Number == number })
	require.GreaterOrEqual(bench.t, index, 0)
	return answer.Jobs[index]
}

func (bench *shareBench) becomes(number int, state string) shareJob {
	var job shareJob
	require.Eventually(bench.t, func() bool {
		job = bench.job(number)
		return job.State == state || job.State == "problem"
	}, 60*time.Second, 20*time.Millisecond, state)
	require.Equal(bench.t, state, job.State, job.Problem)
	return job
}

func (bench *shareBench) wish(wish string) int {
	answer := bench.ask("POST", "/recordings/"+url.PathEscape(bench.source.Id)+"/share", "127.0.0.1", wish)
	require.Equal(bench.t, 200, answer.Code, answer.Body.String())
	var job shareJob
	require.NoError(bench.t, json.Unmarshal(answer.Body.Bytes(), &job))
	return job.Number
}

// pictures reads a film as gray pictures, 30 a second.
func (bench *shareBench) pictures(path string) (size image.Point, pictures [][]byte) {
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=width,height", "-of",
		"csv=p=0:s=x", path).Output()
	require.NoError(bench.t, err)
	_, err = fmt.Sscanf(string(out), "%dx%d", &size.X, &size.Y)
	require.NoError(bench.t, err)
	data, err := exec.Command(bench.ffmpeg, "-v", "error", "-i", path, "-vf", "fps=30,format=yuv420p,extractplanes=y", "-f", "rawvideo",
		"-pix_fmt", "gray", "pipe:1").Output()
	require.NoError(bench.t, err)
	for picture := range slices.Chunk(data, size.X*size.Y) {
		pictures = append(pictures, picture)
	}
	return size, pictures
}

// tells is the moment of the recording that a film shows in a place, and -1 where there is no film. aspect is the film's
// width by its height.
func tells(picture []byte, size image.Point, place image.Rectangle, aspect float64) float64 {
	wide := min(float64(place.Dx()), float64(place.Dy())*aspect)
	left := float64(place.Min.X) + (float64(place.Dx())-wide)/2
	row := (place.Min.Y + place.Dy()/3) * size.X
	sum, weight, film := 0.0, 0.0, false
	for x := int(left) + 1; x < int(left+wide)-1; x++ {
		bright := float64(picture[row+x])
		film = film || bright > 45
		if bright > 140 {
			sum, weight = sum+(float64(x)+0.5-left)*bright, weight+bright
		}
	}
	if !film || weight == 0 {
		return -1
	}
	return sum / weight / wide * barSeconds
}

func TestAClipOfAllCamerasWithTheRobotsValues(t *testing.T) {
	bench := newShareBench(t)
	bench.start()
	before, err := os.ReadFile(filepath.Join(bench.folder, bench.source.Id, recordingFile))
	require.NoError(t, err)
	folder, _ := json.Marshal(bench.out)
	number := bench.wish(`{"from":1,"to":10,"title":"Arm\u202e: \"up\"","show_title":true,"names":true,
		"values":["/Telemetry/Arm/Angle","/Field/gate"],"folder":` + string(folder) + `}`)
	job := bench.becomes(number, "saved")
	assert.Equal(t, filepath.Join(bench.out, "Arm up.mp4"), job.Path)
	size, pictures := bench.pictures(job.Path)
	assert.LessOrEqual(t, size.X, 1920)
	assert.LessOrEqual(t, size.Y, 1080)
	assert.Zero(t, size.X%2+size.Y%2)
	require.InDelta(t, 9*30, len(pictures), 1)

	layout := layShare([]string{"a", "b", "c"}, "", 0, true, 2)
	require.Equal(t, layout.size, size)
	worst := 0.0
	for i := 0; i < len(pictures); i += 5 {
		at := 1 + float64(i)/30
		for _, cell := range layout.cells {
			there := cell.name == "a" || cell.name == "b" && at > 1.5 || cell.name == "c" && (at < 4 || at > 8)
			edge := cell.name == "b" && math.Abs(at-1.5) < 0.1 || cell.name == "c" && (at > 3.9 && at < 4.35 || math.Abs(at-8) < 0.1)
			if edge {
				continue
			}
			told := tells(pictures[i], size, cell.Rectangle, map[bool]float64{true: 4.0 / 3, false: 16.0 / 9}[cell.name == "b"])
			if there {
				worst = max(worst, math.Abs(told-at))
				assert.InDelta(t, at, told, 0.05, "camera %s at %.2f", cell.name, at)
			} else {
				assert.Equal(t, -1.0, told, "camera %s at %.2f has no film", cell.name, at)
			}
		}
		// The line under the pictures is the brightest thing in a row between two graphs.
		y, best := layout.values.Min.Y+3, 0
		row := pictures[i][y*size.X : (y+1)*size.X]
		for x := range row {
			if row[x] > row[best] {
				best = x
			}
		}
		graph := newShareStrip(layout, nil, nil, 9)
		assert.InDelta(t, at-1, float64(best-graph.left)/float64(size.X-graph.left)*9, 0.13)
	}

	t.Logf("the films are at most %.0f ms from the clip's time", worst*1000)

	// Nobody's name is in the file, and what was filmed is as it was.
	data, err := os.ReadFile(job.Path)
	require.NoError(t, err)
	for _, name := range []string{"Noa", "Tired", "Arm"} {
		assert.NotContains(t, string(data), name)
	}
	assert.Less(t, strings.Index(string(data), "moov"), strings.Index(string(data), "mdat"))
	after, err := os.ReadFile(filepath.Join(bench.folder, bench.source.Id, recordingFile))
	require.NoError(t, err)
	assert.Equal(t, before, after)
	clip, err := bench.recorder.known(job.Clip)
	require.NoError(t, err)
	assert.Equal(t, KindClip, clip.Kind)
	assert.Equal(t, togetherName, clip.Cameras[0].Name)
	assert.True(t, clip.RobotData)
	assert.False(t, clip.GoingOn)
	assert.NoDirExists(t, filepath.Join(bench.folder, shareWork))
	assert.Equal(t, 200, bench.ask("GET", clip.Cameras[0].File, "127.0.0.1", "").Code)
	require.NoError(t, bench.recorder.Delete(job.Clip))
	assert.NoDirExists(t, filepath.Join(bench.folder, job.Clip))
	assert.FileExists(t, job.Path)
}

func TestAClipOfOneCameraIsCopied(t *testing.T) {
	bench := newShareBench(t)
	bench.recorder.share.askLive = func() bool { return true } // A stream does not matter to it.
	bench.start()
	folder, _ := json.Marshal(bench.out)
	require.NoError(t, os.WriteFile(filepath.Join(bench.out, "Galaxia 2026-12-25 18-00-05.mp4"), []byte("mine"), 0o644))
	wish := `{"from":5,"to":7,"cameras":["a"],"folder":` + string(folder) + `}`
	job := bench.becomes(bench.wish(wish), "saved")
	assert.Equal(t, filepath.Join(bench.out, "Galaxia 2026-12-25 18-00-05 (2).mp4"), job.Path, "without a title only the time")
	mine, _ := os.ReadFile(filepath.Join(bench.out, "Galaxia 2026-12-25 18-00-05.mp4"))
	assert.Equal(t, "mine", string(mine))
	size, pictures := bench.pictures(job.Path)
	assert.Equal(t, image.Pt(640, 360), size)
	assert.InDelta(t, 5, tells(pictures[0], size, image.Rectangle{Max: size}, 16.0/9), 0.05)
	assert.InDelta(t, 60, len(pictures), 2)

	// Once more, in another folder.
	other := t.TempDir()
	again, _ := json.Marshal(other)
	answer := bench.ask("POST", fmt.Sprintf("/recordings/shares/%d/save", job.Number), "127.0.0.1", `{"folder":`+string(again)+`}`)
	require.Equal(t, 200, answer.Code, answer.Body.String())
	assert.FileExists(t, filepath.Join(other, "Galaxia 2026-12-25 18-00-05.mp4"))
	shown := ""
	bench.recorder.share.mutex.Lock()
	bench.recorder.share.showFile = func(path string) error { shown = path; return nil }
	bench.recorder.share.mutex.Unlock()
	assert.Equal(t, 200, bench.ask("POST", fmt.Sprintf("/recordings/shares/%d/show", job.Number), "127.0.0.1", "").Code)
	assert.Equal(t, filepath.Join(other, "Galaxia 2026-12-25 18-00-05.mp4"), shown)
	entries, _ := os.ReadDir(other)
	assert.Len(t, entries, 1)

	// The thumb drive is gone: the clip is still among the recordings.
	require.NoError(t, os.RemoveAll(other))
	answer = bench.ask("POST", "/recordings/"+url.PathEscape(bench.source.Id)+"/share", "127.0.0.1", `{"from":5,"to":7,"folder":`+string(again)+`}`)
	assert.Equal(t, 409, answer.Code)
	assert.Contains(t, answer.Body.String(), "thumb drive")
}

func TestAClipWaitsForWhatIsMoreImportant(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it has a shell script in ffmpeg's place")
	}
	bench := newShareBench(t)
	streams := true
	bench.recorder.MayMake = func() (bool, string) {
		bench.recorder.share.mutex.Lock()
		defer bench.recorder.share.mutex.Unlock()
		return !streams, map[bool]string{true: "The stream is live."}[streams]
	}
	set := func(live bool) {
		bench.recorder.share.mutex.Lock()
		defer bench.recorder.share.mutex.Unlock()
		streams = live
	}
	end := bench.start()
	folder, _ := json.Marshal(bench.out)
	number := bench.wish(`{"from":0,"to":12,"folder":` + string(folder) + `}`)
	require.Eventually(t, func() bool { return bench.job(number).Why == "The stream is live." }, 5*time.Second, 10*time.Millisecond)

	// One that is only copied does not wait behind it.
	copied := bench.wish(`{"from":0,"to":2,"cameras":["a"],"folder":` + string(folder) + `}`)
	require.NoError(t, os.Remove(bench.becomes(copied, "saved").Path))

	// The program ends and starts again, and still knows it.
	end()
	bench.recorder.disk.flush()
	assert.Equal(t, "waiting", bench.job(number).State)
	bench.recorder.share.mutex.Lock()
	bench.recorder.share.jobs, bench.recorder.share.news = nil, nil
	bench.recorder.share.mutex.Unlock()
	// An ffmpeg that takes its time, to be stopped in the middle.
	real, slow := bench.ffmpeg, filepath.Join(t.TempDir(), "ffmpeg")
	require.NoError(t, os.WriteFile(slow, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755))
	bench.ffmpeg = slow
	set(false)
	end = bench.start()
	require.Eventually(t, func() bool { return bench.job(number).State == shareProgress }, 5*time.Second, 5*time.Millisecond)
	set(true)
	began := time.Now()
	require.Eventually(t, func() bool { return bench.job(number).State == "waiting" }, 5*time.Second, 5*time.Millisecond)
	assert.Less(t, time.Since(began), 2*time.Second)
	entries, _ := os.ReadDir(bench.out)
	assert.Empty(t, entries)
	end()
	bench.recorder.disk.flush()
	bench.recorder.share.mutex.Lock()
	bench.recorder.share.jobs, bench.recorder.share.news = nil, nil
	bench.recorder.share.mutex.Unlock()
	bench.ffmpeg = real
	set(false)
	bench.start()
	assert.Equal(t, "Galaxia 2026-12-25 18-00-00.mp4", filepath.Base(bench.becomes(number, "saved").Path))

	set(true)
	number = bench.wish(`{"from":0,"to":12}`)
	assert.Equal(t, 200, bench.ask("POST", fmt.Sprintf("/recordings/shares/%d/end", number), "127.0.0.1", "").Code)
	assert.Equal(t, "ended", bench.job(number).State)
}

func TestAClipWaitsOnlyForBlurThatComes(t *testing.T) {
	bench := newShareBench(t)
	lock := &bench.recorder.share.mutex
	answer := errors.New("waiting for blur")
	bench.recorder.FilmToShare = func(id string, film *RecordedCamera) (string, string, error) {
		lock.Lock()
		defer lock.Unlock()
		return shareBlurred("", answer)
	}
	bench.start()
	for _, one := range []struct {
		err  error
		says string
	}{
		{errors.New("it could not be blurred, so it stays on this computer: the disk is full"), "the disk is full"},
		{os.ErrNotExist, "The recording was deleted before the clip was made."},
	} {
		lock.Lock()
		answer = errors.New("waiting for blur")
		lock.Unlock()
		number := bench.wish(`{"from":9,"to":11,"cameras":["c"]}`)
		require.Eventually(t, func() bool { return strings.Contains(bench.job(number).Why, "until the film is blurred") },
			5*time.Second, 10*time.Millisecond)
		lock.Lock()
		answer = one.err
		lock.Unlock()
		assert.Contains(t, bench.becomes(number, "problem").Problem, one.says)
	}
}

func TestAClipIsMadeFromWhatMayBeShown(t *testing.T) {
	bench := newShareBench(t)
	blurred := filepath.Join(bench.folder, bench.source.Id, "a.mp4") // Stands for the blurred film of the other camera.
	waits, problem := "Not yet.", error(nil)
	lock := &bench.recorder.share.mutex
	bench.recorder.FilmToShare = func(id string, film *RecordedCamera) (string, string, error) {
		lock.Lock()
		defer lock.Unlock()
		assert.Equal(t, bench.source.Id, id)
		if film.Name != "c" {
			return filepath.Join(bench.folder, id, film.base+".mp4"), "", nil
		}
		return blurred, waits, problem
	}
	bench.start()
	folder, _ := json.Marshal(bench.out)
	wish := `{"from":9,"to":11,"cameras":["c"],"folder":` + string(folder) + `}`
	first := bench.wish(wish)
	require.Eventually(t, func() bool { return strings.Contains(bench.job(first).Why, "blurred") }, 5*time.Second, 10*time.Millisecond)
	both := bench.wish(strings.Replace(wish, `["c"]`, `["b","c"]`, 1))
	lock.Lock()
	waits = ""
	lock.Unlock()
	// The film that stands for the blurred one began 8 s earlier, so it shows 8 s less than the real one would.
	size, pictures := bench.pictures(bench.becomes(first, "saved").Path)
	assert.Equal(t, image.Pt(640, 360), size)
	assert.InDelta(t, 1, tells(pictures[0], size, image.Rectangle{Max: size}, 16.0/9), 0.05)
	size, pictures = bench.pictures(bench.becomes(both, "saved").Path)
	assert.InDelta(t, 1, tells(pictures[0], size, layShare([]string{"b", "c"}, "", 0, false, 0).cells[1].Rectangle, 16.0/9), 0.05)

	lock.Lock()
	problem = errors.New("the settings could not be read")
	lock.Unlock()
	number := bench.wish(wish)
	require.Eventually(t, func() bool { return bench.job(number).State == "problem" }, 10*time.Second, 10*time.Millisecond)
	assert.Contains(t, bench.job(number).Problem, "the settings could not be read")
	entries, _ := os.ReadDir(bench.out)
	assert.Len(t, entries, 2)
}

func TestWhoMaySaveClips(t *testing.T) {
	bench := newShareBench(t)
	bench.start()
	path := "/recordings/" + url.PathEscape(bench.source.Id) + "/share"
	bench.receiver.Viewers = nil
	assert.Equal(t, 403, bench.ask("POST", path, "10.0.100.7", `{"from":0,"to":5}`).Code)
	assert.Equal(t, 403, bench.ask("POST", "/recordings/folders", "10.0.100.7", `{}`).Code)
	assert.Equal(t, 403, bench.ask("GET", "/recordings/shares.json", "10.0.100.7", "").Code)
	for _, wrong := range []string{`{"from":0,"to":0.5}`, `{"from":0,"to":5,"folder":"clips"}`, `{"from":0,"to":5,"cameras":["none"]}`,
		`{"from":0,"to":5,"folder":"../../etc"}`, `{"from":0,"to":5,"values":["1","2","3","4","5"]}`} {
		assert.Equal(t, 409, bench.ask("POST", path, "127.0.0.1", wrong).Code, wrong)
	}
	assert.Equal(t, 404, bench.ask("POST", "/recordings/none/share", "127.0.0.1", `{"from":0,"to":5}`).Code)
	assert.Equal(t, 404, bench.ask("POST", "/recordings/shares/99/show", "127.0.0.1", `{}`).Code)
	require.NoError(t, os.MkdirAll(filepath.Join(bench.out, "Clips", "old"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bench.out, "note.txt"), nil, 0o644))
	folder, _ := json.Marshal(bench.out)
	var list folderList
	require.NoError(t, json.Unmarshal(bench.ask("POST", "/recordings/folders", "127.0.0.1", `{"folder":`+string(folder)+`}`).Body.Bytes(), &list))
	assert.Equal(t, []string{"Clips"}, list.Folders)
	assert.Equal(t, filepath.Dir(bench.out), list.Parent)
	assert.NotEmpty(t, list.Places)
}

func TestTheNameOfAClipsFile(t *testing.T) {
	started := time.Date(2026, 12, 25, 18, 0, 5, 0, time.Local)
	for title, name := range map[string]string{
		"":                       "Galaxia 2026-12-25 18-00-05",
		"  ... ":                 "Galaxia 2026-12-25 18-00-05",
		`..\..\Windows\x`:        "Windows x",
		"Good run!":              "Good run",
		"ריצה טובה 5":            "ריצה טובה 5",
		"con":                    "Clip con",
		"LPT1 x":                 "Clip LPT1 x",
		"a\x00b\nc":              "a b c",
		"evil\u202egpj.exe":      "evil gpj exe",
		strings.Repeat("a", 300): strings.Repeat("a", mostTitle),
	} {
		assert.Equal(t, name, shareName(cleanShareTitle(title), started), title)
	}
}

func TestWhereTheCamerasGo(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	for count := 1; count <= len(names); count++ {
		for _, large := range []string{"", "b"} {
			for rows := range mostDrawn + 1 {
				layout := layShare(names[:count], large, 0, rows%2 == 0, rows)
				whole := image.Rectangle{Max: layout.size}
				assert.LessOrEqual(t, layout.size.X, shareWidth)
				assert.LessOrEqual(t, layout.size.Y, shareHeight)
				assert.Zero(t, layout.size.X%2+layout.size.Y%2)
				require.Len(t, layout.cells, count)
				for i, cell := range layout.cells {
					assert.True(t, cell.In(whole) && cell.Dx() > 60 && cell.Dy() > 40, "%v in %v", cell, whole)
					assert.False(t, cell.Overlaps(layout.values) || cell.Overlaps(layout.title))
					for _, other := range layout.cells[:i] {
						assert.False(t, cell.Overlaps(other.Rectangle))
					}
				}
			}
		}
	}
}

func TestHebrewIsWrittenFromTheRight(t *testing.T) {
	for typed, seen := range map[string]string{
		"Arm up":                   "Arm up",
		"\u05d0\u05d1":             "\u05d1\u05d0",
		"\u05d0\u05d1 5987":        "5987 \u05d1\u05d0",
		"\u05d0\u05d1 5987 \u05d2": "\u05d2 5987 \u05d1\u05d0",
		"\u05d0 (\u05d1) Arm":      "Arm (\u05d1) \u05d0",
		"Arm \u05d0\u05d1 up":      "Arm \u05d1\u05d0 up",
		"Arm \u05d0\u05d1 5":       "Arm 5 \u05d1\u05d0",
	} {
		assert.Equal(t, seen, shareVisual(typed), "%q", typed)
	}
}
