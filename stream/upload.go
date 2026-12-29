// Whether the internet connection can carry the stream, measured before anybody watches.

package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sort"
	"sync/atomic"
	"time"
)

const (
	// A public test server that takes data and throws it away. The streaming service cannot be used for this: a
	// broadcast there may start, for everybody, as soon as something arrives.
	uploadServer = "https://speed.cloudflare.com/__up"
	// The first moments fill buffers and find the connection's speed, so they do not count.
	uploadWarmUp   = 2 * time.Second
	uploadMeasured = 8
	uploadsStop    = 2500 * time.Millisecond
	// What the server takes in one go. At 8 seconds this is enough for 80 Mbit/s; nobody needs to know more.
	uploadBytes = 100_000_000
	// The connection must be this much faster than the stream, or a small dip already costs pictures.
	uploadMargin = 1.5
)

// upload is the result of the last measurement.
type upload struct {
	Mbps   float64 `json:"mbps"`
	Lowest float64 `json:"lowest"` // The slowest second.
	Fits   string  `json:"fits"`   // The best quality for it; empty when none fits.
	Enough bool    `json:"enough"` // For the quality that is chosen.
	Text   string  `json:"text"`
}

// countingNoise is data that no program on the way can make smaller, and counts what was taken of it.
type countingNoise struct {
	block []byte
	at    int
	left  int64
	taken *atomic.Int64
}

func (noise *countingNoise) Read(into []byte) (int, error) {
	if noise.left <= 0 {
		return 0, io.EOF
	}
	count := copy(into[:min(int64(len(into)), noise.left)], noise.block[noise.at:])
	noise.at = (noise.at + count) % len(noise.block)
	noise.left -= int64(count)
	noise.taken.Add(int64(count))
	return count, nil
}

// measureUpload sends data over one connection, as a stream does, and gives the bits per second of each period.
func measureUpload(ctx context.Context, client *http.Client, address string, warmUp, period time.Duration,
	periods int) ([]float64, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	block := make([]byte, 1<<20)
	for i := range block {
		block[i] = byte(rand.Uint32())
	}
	var taken atomic.Int64
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address,
		&countingNoise{block: block, left: uploadBytes, taken: &taken})
	if err != nil {
		return nil, err
	}
	request.ContentLength = uploadBytes
	request.Header.Set("Content-Type", "application/octet-stream")
	started, ended := time.Now(), make(chan error, 1)
	go func() {
		response, err := client.Do(request)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode >= 300 {
				err = statusError(response.StatusCode)
			}
		}
		ended <- err
	}()

	rates := []float64{}
	wait := time.NewTimer(warmUp)
	defer wait.Stop()
	var last int64
	var lastAt time.Time
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-ended:
			if err != nil {
				return nil, fmt.Errorf("the test server did not take the data: %w", err)
			}
			if len(rates) == 0 {
				// Everything is through already: far more than any stream needs.
				rates = append(rates, float64(taken.Load())*8/time.Since(started).Seconds())
			}
			return rates, nil
		case now := <-wait.C:
			total := taken.Load()
			if !lastAt.IsZero() {
				rates = append(rates, float64(total-last)*8/now.Sub(lastAt).Seconds())
			}
			if len(rates) == periods {
				return rates, nil
			}
			last, lastAt = total, now
			wait.Reset(period)
		}
	}
}

// judgeUpload says which quality a connection can carry.
func judgeUpload(rates []float64, wanted string) upload {
	total, lowest := 0.0, rates[0]
	for _, rate := range rates {
		total += rate
		lowest = min(lowest, rate)
	}
	average := total / float64(len(rates))
	names := []string{}
	for name := range qualities {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return qualities[names[i]].Bitrate < qualities[names[j]].Bitrate })
	result := upload{Mbps: average / 1e6, Lowest: lowest / 1e6}
	for _, name := range names {
		needed := float64(qualities[name].Bitrate) * 1000
		if average >= uploadMargin*needed && lowest >= needed {
			result.Fits = name
		}
	}
	speed := fmt.Sprintf("The upload is %.1f Mbit/s, %.1f in its slowest second. ", result.Mbps, result.Lowest)
	say := func(name string) string {
		return fmt.Sprintf("%dp at %.1f Mbit/s", qualities[name].Height, float64(qualities[name].Bitrate)/1000)
	}
	switch {
	case result.Fits == "":
		result.Text = speed + "That is too slow for a steady stream. Try another network, or a phone's hotspot."
	case qualities[wanted].Bitrate <= qualities[result.Fits].Bitrate:
		result.Enough = true
		result.Text = speed + "That is enough for " + say(wanted) + "."
	default:
		result.Text = speed + "That is too slow for " + say(wanted) + "; choose " + say(result.Fits) + "."
	}
	return result
}

// TestUpload measures the connection for about ten seconds. Not while streaming, which it would disturb.
func (studio *Studio) TestUpload() error {
	if studio.director.Status().Streaming {
		return errors.New("OBS is streaming; the test would take the connection away from it")
	}
	if !studio.uploading.TryLock() {
		return errors.New("the test is already running")
	}
	defer studio.uploading.Unlock()
	testing := func(on bool) {
		studio.lock.Lock()
		defer studio.lock.Unlock()
		studio.testingUpload = on
	}
	testing(true)
	defer testing(false)
	// Uploads of recordings look at this once a second, and would make the connection seem slower than it is.
	time.Sleep(uploadsStop)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rates, err := measureUpload(ctx, http.DefaultClient, uploadServer, uploadWarmUp, time.Second, uploadMeasured)
	if err != nil {
		return fmt.Errorf("the internet connection could not be tested: %w", err)
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	studio.uploadRates = rates
	return nil
}
