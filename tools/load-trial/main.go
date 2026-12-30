// load-trial measures what recording, uploading and making films smaller cost a livestream. It streams with OBS to this
// same computer, over a line of a chosen speed that the uploads share, and says for each step what the stream and the
// recordings lost: with package load deciding, and at the end without it.
//
// It needs galaxia-camera (or galaxia-camera demo) and galaxia-stream running, OBS installed, and ffmpeg. It changes
// where OBS's Galaxia profile streams to, so it is not for the computer at the field, and refuses one with a stream key.
//
//	go run ./tools/load-trial -line 8 -report trial.md
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/load"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	cameras = "http://localhost:8791"
	studio  = "http://localhost:8792"
	target  = "127.0.0.1:19350" // Takes the stream.
	outside = "127.0.0.1:19360" // The same, at the other end of the line.
)

type trial struct {
	ffmpeg   string
	small    bool
	folder   string
	line     *line
	uploaded atomic.Int64
	shrunk   atomic.Int32
	stopped  atomic.Int32 // Smaller films that had to end early.
	refused  atomic.Int32 // Parts of an upload that the other end did not take.
	steps    []step
}

// step is one line of the report.
type step struct {
	name          string
	seconds       float64
	dropped, slow int // Pictures of the stream.
	congestion    float64
	kbps          int // Of the stream.
	upload        float64
	films         int
	missing       float64 // Seconds of film, of all cameras together.
	filmed        float64
	processor     float64
	shrunk, cut   int32
	why           string
	latest        float64
	lost          bool // The connection of the stream broke.
}

type streamState struct {
	Obs struct {
		Connected bool   `json:"connected"`
		Streaming bool   `json:"streaming"`
		Version   string `json:"version"`
	} `json:"obs"`
	Ready   bool `json:"ready"`
	Cameras []struct {
		Live   bool    `json:"live"`
		LateMs float64 `json:"late_ms"`
	} `json:"cameras"`
	Service struct {
		Name   string `json:"name"`
		KeySet bool   `json:"key_set"`
	} `json:"service"`
	Health struct {
		Kbps         int     `json:"kbps"`
		Congestion   float64 `json:"congestion"`
		Reconnecting bool    `json:"reconnecting"`
		Dropped      int     `json:"dropped_total"`
		Slow         int     `json:"slow_total"`
	} `json:"health"`
}

type recording struct {
	Id      string  `json:"id"`
	Seconds float64 `json:"seconds"`
	GoingOn bool    `json:"going_on"`
	Cameras []struct {
		Name     string  `json:"name"`
		File     string  `json:"file"`
		StartsAt float64 `json:"starts_at"`
		Seconds  float64 `json:"seconds"`
	} `json:"cameras"`
}

func main() {
	log.SetFlags(log.Ltime)
	speed := flag.Float64("line", 8, "the line's speed in Mbit/s, which the stream and the uploads share")
	length := flag.Duration("step", 40*time.Second, "how long each step is measured")
	report := flag.String("report", "", "a file for the report, in Markdown")
	ffmpeg := flag.String("ffmpeg", "ffmpeg", "where ffmpeg is")
	small := flag.Bool("small", false, "have OBS draw a small picture, for a computer without a graphics card")
	flag.Parse()
	folder, err := os.MkdirTemp("", "galaxia-load-trial")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(folder)
	trial := &trial{ffmpeg: *ffmpeg, small: *small, folder: folder, line: &line{bytesPerSecond: *speed * 1e6 / 8}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	err = trial.run(ctx, *length)
	text := trial.report(*speed)
	fmt.Println(text)
	if *report != "" {
		err = errors.Join(err, os.WriteFile(*report, []byte(text), 0o644))
	}
	if err == nil {
		err = trial.judge()
	}
	if err != nil {
		log.Print(err)
		os.RemoveAll(folder)
		os.Exit(1)
	}
}

func (trial *trial) run(ctx context.Context, length time.Duration) error {
	var state streamState
	if err := ask(studio+"/state.json", nil, &state); err != nil {
		return fmt.Errorf("galaxia-stream does not run: %w", err)
	}
	if state.Service.KeySet && !strings.Contains(state.Service.Name, "127.0.0.1") {
		return errors.New("OBS has a stream key here. This trial is not for a computer that streams")
	}
	if !state.Obs.Connected {
		if err := order("open-obs", nil); err != nil {
			return err
		}
		if err := within(ctx, 90*time.Second, "OBS is open", func(state streamState) bool {
			return state.Obs.Connected && state.Obs.Version != ""
		}); err != nil {
			return err
		}
	}
	if err := order("set-up", nil); err != nil {
		return err
	}
	if err := within(ctx, 20*time.Second, "the scenes are ready", func(state streamState) bool { return state.Ready }); err != nil {
		return err
	}
	if err := trial.line.open(outside, target); err != nil {
		return err
	}
	sink, err := trial.line.sink()
	if err != nil {
		return err
	}
	receiving, end := context.WithCancel(ctx)
	defer end()
	go func() {
		// Again after each end, as OBS connects again when the line was too full for it.
		for receiving.Err() == nil {
			_ = exec.CommandContext(receiving, trial.ffmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-listen", "1",
				"-i", "rtmp://"+target+"/live/test", "-c", "copy", "-f", "null", "-").Run()
			_ = sleep(receiving)
		}
	}()
	time.Sleep(time.Second)
	if err := order("service", map[string]any{"service": "custom", "server": "rtmp://" + outside + "/live", "key": "test"}); err != nil {
		return err
	}
	layout := "all"
	if trial.small {
		layout = "full"
		if err := makeSmall(ctx); err != nil {
			return err
		}
	}
	if err := order("layout", map[string]any{"layout": layout}); err != nil {
		return err
	}
	time.Sleep(6 * time.Second) // The program looks at the key every five seconds.
	if err := order("go-live", map[string]any{"confirm": true}); err != nil {
		return err
	}
	if err := within(ctx, 20*time.Second, "the stream is live", func(state streamState) bool { return state.Obs.Streaming }); err != nil {
		return err
	}
	live := time.Now()
	time.Sleep(10 * time.Second) // The start of a stream is no measure.

	if err := trial.measure(ctx, "Stream alone", length, false); err != nil {
		return err
	}
	if err := trial.measure(ctx, "Recordings, one after the other", length, true); err != nil {
		return err
	}
	following, stop := context.WithCancel(ctx)
	defer stop()
	go load.Follow(following)
	time.Sleep(2 * time.Second)
	careful, endCareful := context.WithCancel(ctx)
	var working sync.WaitGroup
	for range 4 {
		working.Go(func() { trial.upload(careful, sink, true) })
	}
	working.Go(func() { trial.shrink(careful, true) })
	time.Sleep(time.Until(live.Add(65 * time.Second))) // Uploads begin after a minute.
	if err := trial.measure(ctx, "And uploads and smaller films that ask first", length, true); err != nil {
		endCareful()
		return err
	}
	endCareful()
	working.Wait()
	careless, endCareless := context.WithCancel(ctx)
	defer endCareless()
	for range 4 {
		working.Go(func() { trial.upload(careless, sink, false) })
	}
	working.Go(func() { trial.shrink(careless, false) })
	err = trial.measure(ctx, "The same without asking", length, true)
	endCareless()
	working.Wait()
	if err != nil {
		return err
	}
	if err := order("end-stream", nil); err != nil {
		return err
	}
	if err := within(ctx, 60*time.Second, "the stream has ended", func(state streamState) bool { return !state.Obs.Streaming }); err != nil {
		return err
	}
	time.Sleep(12 * time.Second) // Smaller films wait a little after everything.
	free, endFree := context.WithCancel(ctx)
	defer endFree()
	for range 4 {
		working.Go(func() { trial.upload(free, sink, true) })
	}
	working.Go(func() { trial.shrink(free, true) })
	err = trial.measure(ctx, "After the stream", length/2, false)
	endFree()
	working.Wait()
	return err
}

// measure runs one step, with recordings of ten seconds and pauses of two when asked to.
func (trial *trial) measure(ctx context.Context, name string, length time.Duration, record bool) error {
	log.Print(name)
	var before, state streamState
	if err := ask(studio+"/state.json", nil, &before); err != nil {
		return err
	}
	result := step{name: name}
	uploaded, shrunk, stopped := trial.uploaded.Load(), trial.shrunk.Load(), trial.stopped.Load()
	meter, began := load.NewMeter(), time.Now()
	ids, recording, changed := []string{}, false, time.Now()
	kbps, looks := 0, 0
	for time.Since(began) < length && ctx.Err() == nil {
		if record && !recording && time.Since(changed) > 2*time.Second && time.Since(began) < length-5*time.Second {
			var made struct {
				Id string `json:"id"`
			}
			if err := ask(cameras+"/recordings/start", map[string]any{"name": "Trial"}, &made); err != nil {
				return err
			}
			ids, recording, changed = append(ids, made.Id), true, time.Now()
		} else if recording && time.Since(changed) > 10*time.Second {
			if err := ask(cameras+"/recordings/stop", map[string]any{}, nil); err != nil {
				return err
			}
			recording, changed = false, time.Now()
		}
		time.Sleep(500 * time.Millisecond)
		if ask(studio+"/state.json", nil, &state) == nil {
			result.congestion = max(result.congestion, state.Health.Congestion)
			kbps += state.Health.Kbps
			result.lost = result.lost || state.Health.Reconnecting
			looks++
			for _, camera := range state.Cameras {
				result.latest = max(result.latest, camera.LateMs)
			}
		}
	}
	result.seconds = time.Since(began).Seconds()
	result.processor = meter.Percent()
	result.kbps = kbps / max(1, looks)
	result.dropped = state.Health.Dropped - before.Health.Dropped
	result.slow = state.Health.Slow - before.Health.Slow
	result.upload = float64(trial.uploaded.Load()-uploaded) * 8 / 1e6 / result.seconds
	result.shrunk, result.cut = trial.shrunk.Load()-shrunk, trial.stopped.Load()-stopped
	var now load.State
	if ask(cameras+"/load.json", nil, &now) == nil {
		result.why = now.Why
	}
	if recording {
		if err := ask(cameras+"/recordings/stop", map[string]any{}, nil); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := trial.count(ctx, id, &result); err != nil {
			return err
		}
	}
	trial.steps = append(trial.steps, result)
	return ctx.Err()
}

// count finds how much of a recording has no picture.
func (trial *trial) count(ctx context.Context, id string, result *step) error {
	var found recording
	for range 60 {
		var list struct {
			Recordings []recording `json:"recordings"`
		}
		if err := ask(cameras+"/recordings.json", nil, &list); err != nil {
			return err
		}
		for _, one := range list.Recordings {
			if one.Id == id && !one.GoingOn {
				found = one
			}
		}
		if found.Id != "" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if found.Id == "" {
		return fmt.Errorf("the recording %q was never finished", id)
	}
	result.films++
	names := map[string]float64{}
	for _, camera := range found.Cameras {
		names[camera.Name] += 0
		if camera.File == "" {
			continue
		}
		pictures, err := trial.pictures(ctx, cameras+camera.File)
		if err != nil {
			return err
		}
		// What a camera has before the start is extra, and does not make up for what is missing later.
		extra := max(0, -camera.StartsAt)
		names[camera.Name] += min(camera.Seconds, float64(pictures)/30) - extra
	}
	for _, seconds := range names {
		result.missing += max(0, found.Seconds-seconds)
		result.filmed += found.Seconds
	}
	return nil
}

func (trial *trial) pictures(ctx context.Context, address string) (int, error) {
	// It writes a line for each picture that it finds.
	output, err := exec.CommandContext(ctx, trial.ffmpeg, "-hide_banner", "-nostdin", "-loglevel", "error", "-i", address,
		"-map", "0:v", "-c", "copy", "-f", "framecrc", "-").Output()
	if err != nil {
		return 0, fmt.Errorf("a film cannot be read: %w", err)
	}
	count := 0
	for _, line := range strings.Split(string(output), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			count++
		}
	}
	return count, nil
}

// upload sends part after part to the other end of the line until ctx ends.
func (trial *trial) upload(ctx context.Context, sink string, asks bool) {
	block := make([]byte, 2<<20)
	_, _ = rand.Read(block)
	for ctx.Err() == nil {
		var body io.Reader = &counted{bytes.NewReader(block), &trial.uploaded}
		if asks {
			body = load.Upload(ctx, body)
		}
		request, _ := http.NewRequestWithContext(ctx, http.MethodPut, sink, body)
		request.ContentLength = int64(len(block))
		response, err := http.DefaultClient.Do(request)
		if err == nil {
			_ = response.Body.Close()
		} else if ctx.Err() == nil {
			trial.refused.Add(1)
			time.Sleep(time.Second)
		}
	}
}

type counted struct {
	io.Reader
	count *atomic.Int64
}

func (reader *counted) Read(into []byte) (int, error) {
	count, err := reader.Reader.Read(into)
	reader.count.Add(int64(count))
	return count, err
}

// shrink makes films smaller until ctx ends.
func (trial *trial) shrink(ctx context.Context, asks bool) {
	to := filepath.Join(trial.folder, "small.mp4")
	source := []string{"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-t", "30"}
	work := func(ctx context.Context) error {
		command := exec.CommandContext(ctx, trial.ffmpeg, append(append([]string{"-hide_banner", "-loglevel", "error", "-nostdin",
			"-y"}, source...), "-vf", "scale=854:480", "-c:v", "libx264", "-crf", "28", to)...)
		if asks {
			load.Background(command)
		}
		return command.Run()
	}
	for ctx.Err() == nil {
		var err error
		if asks {
			err = load.WhileFree(ctx, work)
		} else {
			err = work(ctx)
		}
		switch {
		case err == nil:
			trial.shrunk.Add(1)
		case errors.Is(err, load.ErrInterrupted):
			trial.stopped.Add(1)
		case ctx.Err() == nil:
			log.Printf("ffmpeg: %v", err)
			time.Sleep(time.Second)
		}
	}
}

func (trial *trial) report(speed float64) string {
	text := fmt.Sprintf("Over a line of %.0f Mbit/s:\n\n", speed)
	text += "| | Stream | Pictures the line did not take | Pictures the computer missed | OBS's buffer, at most | " +
		"Uploads | Films | Film missing | Latest camera | Processor | Smaller films made, broken off |\n" +
		"|---|---|---|---|---|---|---|---|---|---|---|\n"
	rate := 30.0
	if trial.small {
		rate = smallRate
	}
	for _, step := range trial.steps {
		if step.lost {
			step.name += " **(the stream's connection broke)**"
		}
		text += fmt.Sprintf("| %s | %.1f Mbit/s | %d of %.0f | %d | %.0f%% | %.2f Mbit/s | %d | %.1f of %.0f s | %.0f ms | %.0f%% | %d, %d |\n",
			step.name, float64(step.kbps)/1000, step.dropped, rate*step.seconds, step.slow, 100*step.congestion, step.upload,
			step.films, step.missing, step.filmed, step.latest, step.processor, step.shrunk, step.cut)
	}
	return text
}

// judge compares the step that asks with the stream alone.
func (trial *trial) judge() error {
	if len(trial.steps) < 4 {
		return errors.New("the trial did not get to its end")
	}
	asks := trial.steps[2]
	if asks.lost {
		return errors.New("the stream's connection broke beside uploads that ask first")
	}
	if asks.dropped > 0 {
		return fmt.Errorf("uploads that ask first cost the stream %d pictures", asks.dropped)
	}
	if asks.shrunk > 0 {
		return errors.New("a film was made smaller during the stream")
	}
	if asks.upload == 0 {
		log.Print("Nothing was uploaded during the stream: the computer was too busy for the stream itself. This says little then.")
	}
	return nil
}

func sleep(ctx context.Context) error {
	select {
	case <-ctx.Done():
	case <-time.After(200 * time.Millisecond):
	}
	return ctx.Err()
}

func order(command string, more map[string]any) error {
	what := map[string]any{"command": command}
	for name, value := range more {
		what[name] = value
	}
	if err := ask(studio+"/command", what, nil); err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	return nil
}

func within(ctx context.Context, longest time.Duration, what string, holds func(streamState) bool) error {
	for until := time.Now().Add(longest); time.Now().Before(until) && ctx.Err() == nil; time.Sleep(250 * time.Millisecond) {
		var state streamState
		if ask(studio+"/state.json", nil, &state) == nil && holds(state) {
			return nil
		}
	}
	return fmt.Errorf("not within %v: %s", longest, what)
}

// No connection is kept between asks: the camera program closes one that was idle for ten seconds, a recording here
// lasts ten seconds, and a POST that meets that moment is not sent again.
var client = &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

// ask gets something, or sends it when there is something to send.
func ask(address string, send, into any) error {
	if _, err := url.Parse(address); err != nil {
		return err
	}
	var response *http.Response
	var err error
	if send == nil {
		response, err = client.Get(address)
	} else {
		data, _ := json.Marshal(send)
		response, err = client.Post(address, "application/json", bytes.NewReader(data))
	}
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", response.Status, strings.TrimSpace(string(data)))
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(data, into)
}
