package web

import (
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// cameraRequests are what the camera program sends all the time, with the largest report that it could.
func cameraRequests() []*http.Request {
	recording := `{"id":"2026-12-26 18-30-05 Practice 3","kind":"match","match":"Practice 3","cameras":["a","b","c"]}`
	report := `{"computer":"GALAXIA","recorder":true,"cameras":[{"name":"a","live":true}],"recordings":[` +
		strings.TrimSuffix(strings.Repeat(recording+",", maxReportedVideos), ",") + `]}`
	post := httptest.NewRequest("POST", "http://10.0.100.5:8080/api/v1/cameras", strings.NewReader(report))
	post.Header.Set("Content-Type", "application/json")
	return []*http.Request{
		post,
		httptest.NewRequest("GET", "http://10.0.100.5:8080/api/v1/cameras", nil),
		httptest.NewRequest("GET", "http://10.0.100.5:8080/api/v1/match", nil),
		httptest.NewRequest("GET", "http://10.0.100.5:8080/api/v1/events?types=match,score&since=0", nil),
	}
}

// While a handler is busy with the cameras' reports, here because somebody else has them, the arena is free.
func TestTheCameraProgramDoesNotKeepTheArena(t *testing.T) {
	web := setupTestWeb(t)
	handler := web.newHandler()
	for _, request := range cameraRequests()[:2] {
		web.cameras.mutex.Lock()
		answered := make(chan int)
		go func() {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			answered <- recorder.Code
		}()
		time.Sleep(50 * time.Millisecond) // It has got as far as it can.
		assert.True(t, arenaIsFree(web), request.Method)
		web.cameras.mutex.Unlock()
		assert.Less(t, <-answered, 300)
	}
}

// Every address the camera program uses is asked a hundred times a second, about fifty times as often as it does,
// while a match runs and the arena loop makes its passes. The loop enables and stops robots, so what counts is how long
// one of its passes can take, with its wait for the lock.
func TestTheArenaLoopKeepsItsPaceUnderTheCameraProgram(t *testing.T) {
	// Driver stations are sent a packet every 500 ms at the most. This is far below that, and far above what a pass takes;
	// it leaves room for a busy test computer.
	const longestPass, usualPass = 100 * time.Millisecond, 5 * time.Millisecond

	web := setupTestWeb(t)
	startTestMatch(t, web)
	handler := web.newHandler()
	stop := make(chan struct{})
	var asked, failed atomic.Int64
	var asking sync.WaitGroup
	for i := range cameraRequests() {
		asking.Go(func() {
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
				}
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, cameraRequests()[i])
				asked.Add(1)
				if recorder.Code >= 300 {
					failed.Add(1)
				}
			}
		})
	}
	var passes []time.Duration
	for began := time.Now(); time.Since(began) < 2*time.Second; time.Sleep(10 * time.Millisecond) {
		start := time.Now()
		web.arena.Update()
		passes = append(passes, time.Since(start))
	}
	close(stop)
	asking.Wait()

	slices.Sort(passes)
	usual, longest := passes[len(passes)/2], passes[len(passes)-1]
	t.Logf("%d passes and %d requests: half took under %v, the longest %v", len(passes), asked.Load(), usual, longest)
	assert.Greater(t, asked.Load(), int64(200))
	assert.Zero(t, failed.Load())
	assert.Less(t, usual, usualPass)
	assert.Less(t, longest, longestPass)
}
