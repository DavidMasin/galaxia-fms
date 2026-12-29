package room

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	for raw, want := range map[string]Settings{
		"":                       {SizeSmaller, 9, false},
		"null":                   {SizeSmaller, 9, false},
		`{"budget_gb": 50}`:      {SizeSmaller, 50, false},
		`{"size": "whole"}`:      {SizeWhole, 9, false},
		`{"only_kept": true}`:    {SizeSmaller, 9, true},
		`{"from_later": [1, 2]}`: {SizeSmaller, 9, false},
	} {
		settings, err := Read(json.RawMessage(raw))
		assert.NoError(t, err, raw)
		assert.Equal(t, want, settings, raw)
	}
	for _, raw := range []string{"{", `{"budget_gb": 0}`, `{"budget_gb": -1}`, `{"size": "tiny"}`, `{"budget_gb": "9"}`} {
		_, err := Read(json.RawMessage(raw))
		assert.Error(t, err, raw)
	}
}

func TestPlan(t *testing.T) {
	film := doglog.Film{Name: "field-pc", File: "film.mp4", Bytes: 50_000_000, Seconds: 100}
	robot := []doglog.Robot{{ID: "7"}}
	for _, test := range []struct {
		name      string
		recording doglog.Recording
		settings  Settings
		kinds     []string
		goes      bool
		about     int64
	}{
		{"an enable", doglog.Recording{Kind: "enable"}, Defaults(), nil, true, 18_750_000},
		{"as small as can be", doglog.Recording{Kind: "match"}, Settings{SizeSmallest, 9, false}, nil, true, 8_750_000},
		{"as it is", doglog.Recording{Kind: "match"}, Settings{SizeWhole, 9, false}, nil, true, 50_000_000},
		{"by hand with a robot", doglog.Recording{Kind: "hand", Robots: robot}, Defaults(), nil, true, 18_750_000},
		{"by hand without one", doglog.Recording{Kind: "hand", Kept: true}, Defaults(), nil, false, 0},
		{"a clip", doglog.Recording{Kind: "clip", Kept: true}, Defaults(), nil, false, 0},
		{"a clip that somebody wants", doglog.Recording{Kind: "clip"}, Defaults(), []string{"clip"}, true, 18_750_000},
		{"nothing chosen", doglog.Recording{Kind: "enable"}, Defaults(), []string{}, false, 0},
		{"not kept", doglog.Recording{Kind: "enable"}, Settings{SizeSmaller, 9, true}, nil, false, 0},
		{"kept", doglog.Recording{Kind: "enable", Kept: true}, Settings{SizeSmaller, 9, true}, nil, true, 18_750_000},
		{"settings that cannot be", doglog.Recording{Kind: "enable"}, Settings{}, nil, false, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.recording.Films = []doglog.Film{film, {Name: "lost"}}
			plan := new(Room).Plan(test.recording, test.settings, test.kinds)
			assert.Equal(t, test.goes, plan.Goes)
			if !test.goes {
				assert.NotEmpty(t, plan.Why)
				assert.Empty(t, plan.Films)
				return
			}
			if assert.Len(t, plan.Films, 1) {
				assert.Equal(t, "field-pc", plan.Films[0].Name)
				assert.Equal(t, test.about, plan.Films[0].About)
			}
		})
	}
}

// makeFilm makes one as the camera program does, whose pictures come at uneven times, as from a real camera.
func makeFilm(t *testing.T, seconds string) (ffmpeg string, film doglog.Film) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	path := filepath.Join(t.TempDir(), "field pc.mp4")
	output, err := exec.Command(ffmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30",
		"-t", seconds, "-vf", "select='not(eq(mod(n,17),5))+eq(n,0)',setpts='PTS+mod(N*7,11)/11*0.02/TB',noise=alls=20:allf=t",
		"-fps_mode", "passthrough", "-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-profile:v", "baseline",
		"-pix_fmt", "yuv420p", "-b:v", "4M", "-maxrate", "4M", "-bufsize", "2M", path).CombinedOutput()
	require.NoError(t, err, string(output))
	info, err := os.Stat(path)
	require.NoError(t, err)
	times, err := pictureTimes(path)
	require.NoError(t, err)
	return ffmpeg, doglog.Film{Name: "field-pc", File: path, Bytes: info.Size(), Seconds: times[len(times)-1]}
}

func hashOf(t *testing.T, path string) [32]byte {
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return sha256.Sum256(data)
}

func files(t *testing.T, folder string) (names []string) {
	entries, err := os.ReadDir(folder)
	if !os.IsNotExist(err) {
		require.NoError(t, err)
	}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestSmallerFilm(t *testing.T) {
	ffmpeg, film := makeFilm(t, "6")
	before := hashOf(t, film.File)
	room := &Room{FFmpeg: ffmpeg, Folder: filepath.Join(t.TempDir(), "smaller")}
	recording := doglog.Recording{ID: "2026-12-29 20-15-01 Noas test", Kind: "enable", Films: []doglog.Film{film}}
	planned := room.Plan(recording, Defaults(), nil).Films[0]
	made, err := planned.Make(context.Background())
	require.NoError(t, err)
	assert.Empty(t, made.Note)
	require.NotEqual(t, film.File, made.File)
	assert.NotContains(t, made.File, "Noa")
	info, err := os.Stat(made.File)
	require.NoError(t, err)
	assert.Less(t, info.Size(), film.Bytes/2)
	assert.LessOrEqual(t, info.Size(), planned.About*5/4)
	// The same pictures at the same times, to a millisecond.
	assert.NoError(t, sameTimes(film.File, made.File))
	times, _ := pictureTimes(film.File)
	assert.Greater(t, len(times), 150)
	assert.Equal(t, before, hashOf(t, film.File))

	// Asked again it is there already, also after a restart.
	was := info.ModTime()
	again, err := (&Room{FFmpeg: "missing", Folder: room.Folder}).Plan(recording, Defaults(), nil).Films[0].Make(context.Background())
	require.NoError(t, err)
	assert.Equal(t, made.File, again.File)
	info, _ = os.Stat(made.File)
	assert.Equal(t, was, info.ModTime())

	made.Done()
	assert.Empty(t, files(t, room.Folder))
	assert.FileExists(t, film.File)
}

func TestFilmAsItIs(t *testing.T) {
	film := doglog.Film{Name: "field-pc", File: filepath.Join(t.TempDir(), "field-pc.mp4"), Seconds: 1}
	require.NoError(t, os.WriteFile(film.File, make([]byte, 1_000_000), 0o644))
	recording := doglog.Recording{ID: "one", Kind: "enable", Films: []doglog.Film{film}}
	folder := t.TempDir()
	makeIt := func(ffmpeg, size string) Made {
		made, err := (&Room{FFmpeg: ffmpeg, Folder: folder}).Plan(recording, Settings{size, 9, false}, nil).Films[0].
			Make(context.Background())
		require.NoError(t, err)
		assert.Equal(t, film.File, made.File)
		made.Done()
		assert.FileExists(t, film.File)
		assert.Empty(t, files(t, folder))
		return made
	}
	assert.Empty(t, makeIt("", SizeWhole).Note)
	assert.Contains(t, makeIt("", SizeSmaller).Note, "ffmpeg is missing")
	assert.Contains(t, makeIt(filepath.Join(folder, "no such program"), SizeSmaller).Note, "no smaller copy")
	recording.Films[0].Seconds = 60 // Then it is small already.
	assert.Empty(t, makeIt("", SizeSmaller).Note)

	require.NoError(t, os.Remove(film.File))
	_, err := new(Room).Plan(recording, Defaults(), nil).Films[0].Make(context.Background())
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestCopyWithOtherTimesIsNotSent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	ffmpeg, film := makeFilm(t, "3")
	// One that leaves pictures out.
	script := filepath.Join(t.TempDir(), "ffmpeg")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nfor last; do :; done\nexec "+ffmpeg+
		" -loglevel error -y -i '"+film.File+"' -r 10 -b:v 500k -f mp4 \"$last\"\n"), 0o755))
	folder := t.TempDir()
	made, err := (&Room{FFmpeg: script, Folder: folder}).make(context.Background(), "one", film, SizeSmaller)
	require.NoError(t, err)
	assert.Equal(t, film.File, made.File)
	assert.Contains(t, made.Note, "no smaller copy")
	assert.Empty(t, files(t, folder))
}

func TestInterrupted(t *testing.T) {
	ffmpeg, film := makeFilm(t, "20")
	before := hashOf(t, film.File)
	errInterrupted := errors.New("a stream began")
	room := &Room{FFmpeg: ffmpeg, Folder: t.TempDir()}
	begun := false
	room.WhileFree = func(ctx context.Context, work func(context.Context) error) error {
		ctx, cancel := context.WithCancel(ctx)
		time.AfterFunc(300*time.Millisecond, cancel)
		err := work(ctx)
		begun = true
		if ctx.Err() != nil {
			return errInterrupted
		}
		return err
	}
	_, err := room.make(context.Background(), "one", film, SizeSmaller)
	assert.ErrorIs(t, err, ErrNotNow)
	assert.True(t, begun)
	assert.Empty(t, files(t, room.Folder))
	assert.Equal(t, before, hashOf(t, film.File))

	// When the program ends, that is what is said, and nothing is left either.
	room.WhileFree = nil
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = room.make(ctx, "one", film, SizeSmaller)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, files(t, room.Folder))
}

func TestStandingStillIsTriedAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	defer func(was time.Duration) { stallsAfter = was }(stallsAfter)
	stallsAfter = 200 * time.Millisecond
	ffmpeg, film := makeFilm(t, "2")
	script := filepath.Join(t.TempDir(), "ffmpeg")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755))
	room := &Room{FFmpeg: script, Folder: t.TempDir()}
	for range mostStalls - 1 {
		_, err := room.make(context.Background(), "one", film, SizeSmaller)
		assert.ErrorIs(t, err, ErrNotNow)
		assert.Empty(t, files(t, room.Folder))
	}
	// One that never moves does not keep the film back for good.
	made, err := room.make(context.Background(), "one", film, SizeSmaller)
	require.NoError(t, err)
	assert.Equal(t, film.File, made.File)
	assert.NotEmpty(t, made.Note)

	// And one that gets its turn later makes the copy after all.
	_, err = room.make(context.Background(), "one", film, SizeSmaller)
	assert.ErrorIs(t, err, ErrNotNow)
	stallsAfter = time.Minute
	room.FFmpeg = ffmpeg
	made, err = room.make(context.Background(), "one", film, SizeSmaller)
	require.NoError(t, err)
	assert.NotEqual(t, film.File, made.File)
}

func TestFullDisk(t *testing.T) {
	defer func(was func(string) (uint64, error)) { freeSpace = was }(freeSpace)
	freeSpace = func(string) (uint64, error) { return leastFree - 1, nil }
	film := doglog.Film{Name: "a", File: filepath.Join(t.TempDir(), "a.mp4"), Seconds: 1}
	require.NoError(t, os.WriteFile(film.File, make([]byte, 1_000_000), 0o644))
	_, err := (&Room{FFmpeg: "ffmpeg", Folder: t.TempDir()}).make(context.Background(), "one", film, SizeSmaller)
	assert.ErrorContains(t, err, "too little room")
}

func TestTidy(t *testing.T) {
	folder := t.TempDir()
	for name, age := range map[string]time.Duration{
		"new.mp4": time.Hour, "old.mp4": 8 * 24 * time.Hour, "cut.mp4.part": time.Minute, "other.txt": 100 * 24 * time.Hour,
	} {
		path := filepath.Join(folder, name)
		require.NoError(t, os.WriteFile(path, nil, 0o644))
		require.NoError(t, os.Chtimes(path, time.Now().Add(-age), time.Now().Add(-age)))
	}
	(&Room{Folder: folder}).Tidy()
	assert.Equal(t, "new.mp4 other.txt", strings.Join(files(t, folder), " "))
	(&Room{Folder: filepath.Join(folder, "none")}).Tidy()
}

func TestPictureTimesOfNoFilm(t *testing.T) {
	for name, data := range map[string]string{
		"empty": "", "text": "this is not a film at all, only words", "cut": "\x00\x00\x00\x10moov\x00\x00",
		"no track": "\x00\x00\x00\x08moov", "size of nothing": "\x00\x00\x00\x00free",
	} {
		path := filepath.Join(t.TempDir(), "film.mp4")
		require.NoError(t, os.WriteFile(path, []byte(data), 0o644))
		_, err := pictureTimes(path)
		assert.Error(t, err, name)
	}
}
