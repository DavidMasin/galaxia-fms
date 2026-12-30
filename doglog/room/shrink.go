package room

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/disk"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// quality is how a smaller film is made. The numbers were looked at on film of a real FRC match, sent through what the
// camera program does to it: with these, an arm's joints and the pieces it holds are as clear as in the film itself. See
// docs/doglog-room.md.
type quality struct {
	height   int
	level    int // x264's crf: higher is smaller. A still field then takes much less than mostBits.
	mostBits int // A second.
}

var qualities = map[string]quality{
	SizeSmaller:  {height: 720, level: 28, mostBits: 1_500_000},
	SizeSmallest: {height: 540, level: 28, mostBits: 700_000},
}

const (
	copyEnding = ".mp4"
	unfinished = ".part"
	// A smaller film that nobody sent for so long belongs to a recording that is not going to be sent.
	copyKeptFor = 7 * 24 * time.Hour
	// The recordings need the disk more: below this no smaller film is made.
	leastFree = 6 << 30
	// A film whose copy stood still so many times goes as it is: then it is not for want of a turn.
	mostStalls = 3
)

// stallsAfter is how long ffmpeg may give no sign of life. At the lowest priority on a busy computer it may only be waiting
// for its turn, so it is tried again later.
var stallsAfter = 5 * time.Minute

var errStalled = errors.New("ffmpeg stood still")

// ErrNotNow means that the computer is needed for something else: ask again later. Nothing half made is left.
var ErrNotNow = errors.New("the computer is needed for the cameras or the stream now")

// freeSpace is how many bytes can still be written to the disk that a folder is on.
var freeSpace = disk.Free

// making makes sure that one smaller film is made at a time.
type making struct {
	once   sync.Once
	turn   chan struct{}
	stalls map[string]int // By the copy's path; only for who has the turn.
}

func (room *Room) make(ctx context.Context, id string, film doglog.Film, size string) (Made, error) {
	// From here on only what may leave this computer is looked at, and the film itself is not.
	file, blur, err := room.share(id, film)
	if err != nil {
		return Made{}, err
	}
	whole := Made{File: file, Blur: blur, Done: func() {}}
	info, err := os.Stat(file)
	if err != nil {
		return Made{}, fmt.Errorf("the film %s is not on this computer any more: %w", film.Name, err)
	}
	quality, smaller := qualities[size]
	// Not worth the work when it is about as small already.
	if !smaller || film.Seconds > 0 && float64(info.Size())*8/film.Seconds < float64(quality.mostBits) {
		return whole, nil
	}
	if room.FFmpeg == "" {
		whole.Note = "It went up as large as it is, as ffmpeg is missing on this computer."
		return whole, nil
	}

	// The name says of what film it is a copy and how it was made, so that one from before a restart can be used.
	name := fmt.Sprintf("%s\n%d\n%d\n%v\n%s", film.Name, info.Size(), info.ModTime().UnixNano(), quality, blur)
	target := filepath.Join(room.Folder, namePart(id)+"-"+namePart(name)+copyEnding)
	made := Made{File: target, Blur: blur, Done: func() { _ = os.Remove(target) }}

	room.making.once.Do(func() { room.making.turn, room.making.stalls = make(chan struct{}, 1), map[string]int{} })
	select {
	case room.making.turn <- struct{}{}:
		defer func() { <-room.making.turn }()
	case <-ctx.Done():
		return Made{}, ctx.Err()
	}
	if _, err := os.Stat(target); err == nil {
		return made, nil
	}
	if err := os.MkdirAll(room.Folder, 0o755); err != nil {
		return Made{}, err
	}
	if free, err := freeSpace(room.Folder); err == nil && free < leastFree {
		return Made{}, errors.New("The disk has too little room to make smaller films for DogLog. Make room on it.")
	}

	part := target + unfinished
	defer os.Remove(part)
	interrupted := false
	work := func(free context.Context) error {
		err := room.shrink(free, file, part, quality)
		// The context that was given here ended, and not the one of who asked: the computer is needed.
		interrupted = err != nil && free.Err() != nil && ctx.Err() == nil
		return err
	}
	if room.WhileFree != nil {
		err = room.WhileFree(ctx, work)
	} else {
		err = work(ctx)
	}
	switch {
	case ctx.Err() != nil:
		return Made{}, ctx.Err()
	case interrupted:
		return Made{}, ErrNotNow
	case errors.Is(err, errStalled):
		if room.making.stalls[target]++; room.making.stalls[target] < mostStalls {
			return Made{}, ErrNotNow
		}
	case err == nil:
		err = sameTimes(file, part)
	}
	delete(room.making.stalls, target)
	if err != nil {
		log.Printf("No smaller copy of the film %s for DogLog could be made, so it goes as large as it is: %v", film.Name, err)
		whole.Note = "It went up as large as it is, as no smaller copy of it could be made."
		return room.still(id, film, whole)
	}
	small, err := os.Stat(part)
	if err != nil {
		return Made{}, err
	}
	if small.Size() >= info.Size() {
		return room.still(id, film, whole)
	}
	if _, err := room.still(id, film, made); err != nil {
		return Made{}, err
	}
	return made, os.Rename(part, target)
}

func (room *Room) share(id string, film doglog.Film) (path, blur string, err error) {
	if room.Share == nil {
		return film.File, "", nil
	}
	path, blur, err = room.Share(id, film)
	if err == nil && path == "" {
		err = errors.New("nobody says which file may leave this computer")
	}
	return path, blur, err
}

// still gives what was made, unless somebody chose another blur meanwhile.
func (room *Room) still(id string, film doglog.Film, made Made) (Made, error) {
	_, blur, err := room.share(id, film)
	if err == nil && blur != made.Blur {
		err = ErrNotNow
	}
	if err != nil {
		return Made{}, err
	}
	return made, nil
}

// namePart is a file's name that does not say what somebody typed.
func namePart(text string) string {
	hash := sha256.Sum256([]byte(text))
	return hex.EncodeToString(hash[:8])
}

// Forget deletes the copies of a recording that were not sent. To be called when somebody deleted it.
func (room *Room) Forget(id string) {
	paths, _ := filepath.Glob(filepath.Join(room.Folder, namePart(id)+"-*"+copyEnding))
	for _, path := range paths {
		_ = os.Remove(path)
	}
}

// shrink runs ffmpeg at the lowest priority there is, so that it only gets what nothing else wants. The cameras' own ffmpeg
// is another process and keeps its priority: with less, it lost a third of a film.
func (room *Room) shrink(ctx context.Context, from, to string, quality quality) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	bits := strconv.Itoa(quality.mostBits)
	name, arguments := lowly(room.FFmpeg, []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-progress", "pipe:1", "-stats_period", "5",
		"-threads", "2", "-i", "file:" + from, "-map", "0:v:0", "-map_metadata", "-1",
		"-vf", fmt.Sprintf("scale=-2:'min(%d,ih)',format=yuv420p", quality.height),
		// Every picture keeps its time, so what lines up with the film lines up with its copy. Without pictures that wait for
		// later ones (bf 0) there is no delay at the beginning either.
		"-fps_mode", "passthrough", "-c:v", "libx264", "-preset", "veryfast", "-profile:v", "high", "-bf", "0",
		"-crf", strconv.Itoa(quality.level), "-maxrate", bits, "-bufsize", strconv.Itoa(2 * quality.mostBits),
		// A whole picture every two seconds, for moving about in it, and the index first, for playing it from the cloud.
		"-force_key_frames", "expr:gte(t,n_forced*2)", "-threads", "2", "-movflags", "+faststart", "-f", "mp4", "file:" + to,
	})
	command := exec.CommandContext(ctx, name, arguments...)
	var problem bytes.Buffer
	command.Stderr = &problem
	var stalled atomic.Bool
	watchdog := time.AfterFunc(stallsAfter, func() {
		stalled.Store(true)
		cancel()
	})
	defer watchdog.Stop()
	command.Stdout = alive(func() { watchdog.Reset(stallsAfter) })
	command.WaitDelay = 2 * time.Second
	start := room.Start
	if start == nil {
		start = (*exec.Cmd).Start
	}
	if err := start(command); err != nil {
		return err
	}
	lower(command.Process.Pid)
	if err := command.Wait(); err != nil {
		if stalled.Load() {
			return errStalled
		}
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(tail(problem.String(), 500)))
	}
	return nil
}

// alive is called whenever a program writes something.
type alive func()

func (alive alive) Write(data []byte) (int, error) {
	alive()
	return len(data), nil
}

func tail(text string, most int) string {
	return text[max(0, len(text)-most):]
}

// Tidy deletes smaller films that nobody came back for, and what was cut off while it was made. To be called when the
// program starts.
func (room *Room) Tidy() {
	entries, err := os.ReadDir(room.Folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, copyEnding+unfinished) ||
			strings.HasSuffix(name, copyEnding) && time.Since(info.ModTime()) > copyKeptFor {
			_ = os.Remove(filepath.Join(room.Folder, name))
		}
	}
}
