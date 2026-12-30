package main

import (
	"context"
	"github.com/stretchr/testify/assert"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAskCameras(t *testing.T) {
	library := `<script src="/recordings/library.js" type="module"></script>`
	for name, test := range map[string]struct {
		pages map[string]string
		state string
		list  string
	}{
		"the library":           {map[string]string{libraryPath: library, "/recordings.json": `{"recordings": []}`}, recordingsReady, ""},
		"an older one":          {map[string]string{"/recordings.json": `{"recordings": [{"id": "a"}]}`}, recordingsOld, `[{"id": "a"}]`},
		"without recordings":    {map[string]string{}, recordingsNone, ""},
		"another program there": {map[string]string{libraryPath: "<h1>Hello</h1>", "/recordings.json": "<h1>Hello</h1>"}, recordingsNone, ""},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				page, ok := test.pages[r.URL.Path]
				if !ok {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write([]byte(page))
			}))
			defer server.Close()
			view := askCameras(context.Background(), http.DefaultClient, server.URL)
			assert.Equal(t, test.state, view.State)
			assert.Equal(t, test.list, string(view.List))
			if test.state == recordingsReady {
				assert.Equal(t, server.URL+libraryPath, view.Address)
			} else {
				assert.Equal(t, server.URL+"/", view.Address)
			}
		})
	}
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	assert.Equal(t, recordingsOff, askCameras(context.Background(), http.DefaultClient, server.URL).State)
}

func TestCameraLightOnTheStrip(t *testing.T) {
	answer := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answer == "" || r.URL.Path != "/rec-light.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	for name, test := range map[string]struct {
		answer string
		wanted *stripItem
	}{
		"recording": {`{"state": "recording", "level": "rec", "text": "Recording, 3 cameras", "title": ""}`,
			&stripItem{Kind: "cameras", Label: "Cameras", Text: "Recording, 3 cameras", Level: "rec", Link: cameraProgram + "/"}},
		"something wrong": {`{"state": "wrong", "level": "warn", "text": "Left is black", "title": "Clean it"}`,
			&stripItem{Kind: "cameras", Label: "Cameras", Text: "Left is black", Title: "Clean it", Level: "warn", Link: cameraProgram + "/"}},
		"no cameras":            {`{"state": "none", "text": "No cameras"}`, nil},
		"an older one":          {"", nil},
		"another program there": {`{"hello": 1}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			a := &app{client: http.DefaultClient}
			answer = test.answer
			a.readCameraLight(context.Background(), server.URL)
			assert.Equal(t, test.wanted, stripFacts{cameras: a.strip.cameras}.camerasItem())
		})
	}
}

func TestMarkFromTheStrip(t *testing.T) {
	status, answer, sent := http.StatusOK, `{"recording": true}`, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rec-light.json" {
			_, _ = w.Write([]byte(`{"state": "recording", "recording": true, "level": "rec", "text": "Recording"}`))
			return
		}
		assert.Equal(t, "/recordings/mark", r.URL.Path)
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			sent = r.Header.Get("Content-Type") + " " + string(body)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	a := &app{client: http.DefaultClient}
	a.readCameraLight(context.Background(), server.URL)
	assert.True(t, stripFacts{cameras: a.strip.cameras}.camerasItem().Mark)
	assert.Nil(t, markNow(context.Background(), http.DefaultClient, server.URL))
	assert.Equal(t, `application/json {"ago": 0}`, sent)

	status, answer = http.StatusConflict, `{"error": "nothing is being recorded"}`
	assert.EqualError(t, markNow(context.Background(), http.DefaultClient, server.URL), "nothing is being recorded")

	// An older camera program has no marks: no button.
	status, answer = http.StatusNotFound, "404 page not found"
	a.readCameraLight(context.Background(), server.URL)
	assert.False(t, stripFacts{cameras: a.strip.cameras}.camerasItem().Mark)
	assert.ErrorContains(t, markNow(context.Background(), http.DefaultClient, server.URL), "404")
}
