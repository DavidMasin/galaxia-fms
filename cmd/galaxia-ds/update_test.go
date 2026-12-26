package main

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUpdateWaitsForTheField(t *testing.T) {
	answer, status := `{"busy":false}`, http.StatusOK
	field := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/match", r.URL.Path)
		w.WriteHeader(status)
		fmt.Fprint(w, answer)
	}))
	defer field.Close()
	app := newApp(&settings{}, 0)
	assert.NoError(t, app.interruptible(t.Context()), "never at a field")
	app.lastFound = time.Now().Add(-time.Minute)
	assert.ErrorContains(t, app.interruptible(t.Context()), "stopped answering")
	app.lastFound = time.Now().Add(-time.Hour)
	assert.NoError(t, app.interruptible(t.Context()))

	app.field = fieldView{Found: true, Address: strings.TrimPrefix(field.URL, "http://")}
	assert.NoError(t, app.interruptible(t.Context()))
	answer = `{"busy":true,"why":"a match is running"}`
	assert.ErrorContains(t, app.interruptible(t.Context()), "a match is running")
	answer, status = `{}`, http.StatusNotFound // An older field app.
	assert.ErrorContains(t, app.interruptible(t.Context()), "update the field computer first")
}

// Without the check, any web page open on this computer could press the buttons.
func TestUpdateRefusesOtherPages(t *testing.T) {
	pressed := 0
	handler := localOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { pressed++ }))
	press := func(host, origin string) int {
		request := httptest.NewRequest("POST", "http://"+host+"/api/update/back", nil)
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	for _, page := range [][2]string{
		{"localhost:8780", "http://evil.example"},
		{"localhost:8780", "null"},
		{"localhost:8780", "http://localhost.evil.example"},
		{"evil.example:8780", "http://evil.example:8780"},
	} {
		if code := press(page[0], page[1]); code != http.StatusForbidden || pressed != 0 {
			t.Errorf("%v: %d", page, code)
		}
	}
	if code := press("localhost:8780", "http://localhost:8780"); code != http.StatusOK || pressed != 1 {
		t.Errorf("the app's own page: %d", code)
	}
}
