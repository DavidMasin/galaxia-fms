package stream

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMeasureUpload(t *testing.T) {
	const perRead, pause = 64 << 10, 5 * time.Millisecond // About 100 Mbit/s at the most.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fast" {
			_, _ = io.Copy(io.Discard, r.Body)
			return
		}
		if r.URL.Path == "/full" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		for buffer := make([]byte, perRead); ; time.Sleep(pause) {
			if _, err := io.ReadFull(r.Body, buffer); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	rates, err := measureUpload(context.Background(), server.Client(), server.URL, 200*time.Millisecond,
		100*time.Millisecond, 4)
	require.NoError(t, err)
	require.Len(t, rates, 4)
	total := 0.0
	for _, rate := range rates {
		total += rate / 4
	}
	assert.Greater(t, total, 1e6)
	assert.Less(t, total, 150e6)

	rates, err = measureUpload(context.Background(), server.Client(), server.URL+"/fast", time.Minute, time.Second, 4)
	require.NoError(t, err)
	assert.Len(t, rates, 1, "everything was through before the measuring began")

	_, err = measureUpload(context.Background(), server.Client(), server.URL+"/full", 5*time.Second, time.Second, 4)
	assert.ErrorContains(t, err, "429")
}

func TestJudgeUpload(t *testing.T) {
	for _, one := range []struct {
		name, wanted, fits, text string
		rates                    []float64
	}{
		{"fast", "1080p", "1080p", "enough for 1080p", []float64{20e6, 18e6}},
		{"middle", "1080p", "720p", "choose 720p at 4.0", []float64{7e6, 6.5e6}},
		{"middle, asked for less", "low", "720p", "enough for 720p at 2.5", []float64{7e6, 6.5e6}},
		{"fast with a dip", "1080p", "low", "choose 720p at 2.5", []float64{20e6, 3e6}},
		{"slow", "low", "", "too slow for a steady stream", []float64{2e6, 2e6}},
	} {
		t.Run(one.name, func(t *testing.T) {
			result := judgeUpload(one.rates, one.wanted)
			assert.Equal(t, one.fits, result.Fits)
			assert.Contains(t, result.Text, one.text)
		})
	}
}
