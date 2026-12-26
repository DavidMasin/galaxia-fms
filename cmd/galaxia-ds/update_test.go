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
