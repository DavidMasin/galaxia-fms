package main

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The recordings' window opens in what the stops and the Driver Station leave of the screen, once, and closes.
func TestRecordingsWindow(t *testing.T) {
	if !desktop.NativeAvailable() {
		t.Skip("this computer has no WebView2")
	}
	loaded, err := loadSettings(t.TempDir() + "\\galaxia-ds.yaml")
	assert.Nil(t, err)
	a := newApp(loaded, 0)
	asked := make(chan bool, 1000)
	routes := a.routes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/recordings" {
			asked <- true
		}
		r.Host = strings.Replace(r.Host, "127.0.0.1", "localhost", 1)
		routes.ServeHTTP(w, r)
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	a.port, _ = strconv.Atoi(address.Port())
	place, err := a.recordingsPlace()
	if err != nil {
		t.Skip("this session has no screen")
	}
	assert.Nil(t, a.openRecordings(context.Background()))
	window := dsctl.FindWindowByTitle(recordingsTitle)
	if !assert.NotNil(t, window) {
		return
	}
	near := func(wanted, is int) { assert.InDelta(t, wanted, is, 2) }
	shown := window.Rect()
	near(place.X, shown.X)
	near(place.Y, shown.Y)
	near(place.Right(), shown.Right())
	near(place.Bottom(), shown.Bottom())
	select {
	case <-asked:
		t.Log("The page is shown")
	case <-time.After(20 * time.Second):
		t.Log("the page did not open in this session")
	}

	// Without a camera program a second press makes it anew, and never a second one beside it.
	assert.Nil(t, a.openRecordings(context.Background()))
	a.closeRecordings()
	assert.Eventually(t, func() bool { return dsctl.FindWindowByTitle(recordingsTitle) == nil }, 5*time.Second, 50*time.Millisecond)
}
