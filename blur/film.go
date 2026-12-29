package blur

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// Film is one film to be blurred.
type Film struct {
	From          string
	To            string // A fragmented MP4 comes there, with one picture for each of the film and no right times.
	Width, Height int
	Times         []float64 // When each picture is shown, in seconds since the first one.
	TicksASecond  uint64    // The clock of the new film.
}

// Maker makes films with ffmpeg.
type Maker struct {
	FFmpeg  string
	Start   func(*exec.Cmd) error // Starts a program; nil: as it is.
	Workers int                   // Pictures that are searched at the same time; 0: half of the processor.
}

// Result says what was done.
type Result struct {
	Faces int `json:"faces"` // Tracks: somebody who left the picture and came back counts twice.
}

// Make writes the film with its areas, and the faces if that is wanted, blurred.
func (maker Maker) Make(ctx context.Context, film Film, settings Settings) (Result, error) {
	if film.Width < 16 || film.Height < 16 || film.Width > 8192 || film.Height > 8192 || film.Width%2+film.Height%2 != 0 {
		return Result{}, errors.New("a film of this size cannot be blurred")
	}
	var tracks []track
	if settings.Faces {
		var err error
		if tracks, err = maker.look(ctx, film); err != nil {
			return Result{}, err
		}
	}
	return Result{len(tracks)}, maker.write(ctx, film, settings.Areas, tracks)
}

func (maker Maker) start(command *exec.Cmd) error {
	if maker.Start != nil {
		return maker.Start(command)
	}
	return command.Start()
}

// lastWords keeps the end of what a program says, for when it fails.
type lastWords struct{ bytes.Buffer }

func (words *lastWords) Write(data []byte) (int, error) {
	if words.Len() > 1<<16 {
		words.Reset()
	}
	return words.Buffer.Write(data)
}

func (words *lastWords) after(err error) error {
	lines := strings.Split(strings.TrimSpace(words.String()), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return fmt.Errorf("%w: %s", err, last)
	}
	return err
}

// pictures gives each picture of the film to take, which owns it only until it returns.
func (maker Maker) pictures(ctx context.Context, film Film, take func(number int, picture []byte) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	command := exec.CommandContext(ctx, maker.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-i", film.From,
		"-map", "0:v:0", "-fps_mode", "passthrough", "-pix_fmt", "yuv420p", "-f", "rawvideo", "pipe:1")
	words := &lastWords{}
	command.Stderr = words
	output, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := maker.start(command); err != nil {
		return err
	}
	picture, count := make([]byte, film.Width*film.Height*3/2), 0
	reader := bufio.NewReaderSize(output, 1<<20)
	for {
		if _, err = io.ReadFull(reader, picture); err != nil {
			break
		}
		if count == len(film.Times) {
			err = errors.New("the film has more pictures than its table says")
			break
		}
		if err = take(count, picture); err != nil {
			break
		}
		count++
	}
	if !errors.Is(err, io.EOF) {
		cancel()
		_ = command.Wait()
		return err
	}
	if err := command.Wait(); err != nil {
		return words.after(err)
	}
	// A picture that was left out would move all that come after it, and what is blurred with them.
	if count != len(film.Times) {
		return fmt.Errorf("only %d of the film's %d pictures could be read", count, len(film.Times))
	}
	return nil
}

// look finds the faces of a film.
func (maker Maker) look(ctx context.Context, film Film) ([]track, error) {
	workers := maker.Workers
	if workers <= 0 {
		workers = max(runtime.GOMAXPROCS(0)/2, 1)
	}
	type job struct {
		at      float64
		picture []byte
		found   chan []Box
	}
	jobs, ordered := make(chan job), make(chan job, workers*2)
	spare := make(chan []byte, workers*4)
	var working sync.WaitGroup
	for range workers {
		finder, err := NewFinder(film.Width, film.Height)
		if err != nil {
			close(jobs)
			return nil, err
		}
		working.Go(func() {
			for one := range jobs {
				one.found <- finder.Find(one.picture, sureAgain)
				select {
				case spare <- one.picture:
				default:
				}
			}
		})
	}
	all := &tracker{}
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		for one := range ordered {
			all.add(one.at, <-one.found)
		}
	}()
	next := 0.0
	err := maker.pictures(ctx, film, func(number int, picture []byte) error {
		// The last one too: a face that comes in at the very end would be missed.
		at := film.Times[number]
		if at < next && number != len(film.Times)-1 {
			return nil
		}
		next = at + lookEvery - 0.001
		var copied []byte
		select {
		case copied = <-spare:
		default:
			copied = make([]byte, len(picture))
		}
		copy(copied, picture)
		one := job{at, copied, make(chan []Box, 1)}
		ordered <- one
		jobs <- one
		return ctx.Err()
	})
	close(jobs)
	close(ordered)
	working.Wait()
	<-joined
	if err != nil {
		return nil, err
	}
	return all.finish(), nil
}

// write makes the new film.
func (maker Maker) write(ctx context.Context, film Film, areas []Area, tracks []track) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	size := strconv.Itoa(film.Width) + "x" + strconv.Itoa(film.Height)
	command := exec.CommandContext(ctx, maker.FFmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", "yuv420p", "-video_size", size, "-framerate", "30", "-i", "pipe:0",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-maxrate", "6M", "-bufsize", "12M",
		// No picture needs a later one, so that they stay in their order; and a whole one every second, as in the film.
		"-bf", "0", "-g", "30", "-pix_fmt", "yuv420p", "-map_metadata", "-1", "-fps_mode", "passthrough",
		"-video_track_timescale", strconv.FormatUint(film.TicksASecond, 10),
		"-movflags", "empty_moov+default_base_moof+frag_keyframe", "-f", "mp4", film.To)
	words := &lastWords{}
	command.Stderr = words
	input, err := command.StdinPipe()
	if err != nil {
		return err
	}
	if err := maker.start(command); err != nil {
		return err
	}
	err = maker.pictures(ctx, film, func(number int, picture []byte) error {
		coverAll(picture, film.Width, film.Height, areas, places(tracks, film.Times[number]))
		_, err := input.Write(picture)
		return err
	})
	if err != nil {
		cancel()
		_ = command.Wait()
		return words.after(err)
	}
	if err := input.Close(); err != nil {
		return err
	}
	if err := command.Wait(); err != nil {
		return words.after(err)
	}
	return nil
}

// Picture blurs one yuv420p picture, as a look at what the settings do. It gives how many faces were found.
func Picture(picture []byte, width, height int, settings Settings) (int, error) {
	var faces []Box
	if settings.Faces {
		finder, err := NewFinder(width, height)
		if err != nil {
			return 0, err
		}
		all := &tracker{}
		all.add(0, finder.Find(picture, sureAgain))
		faces = places(all.finish(), 0)
	}
	coverAll(picture, width, height, settings.Areas, faces)
	return len(faces), nil
}
