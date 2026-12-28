package main

import (
	"github.com/stretchr/testify/assert"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	answer := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()

	good := &report{}
	answer = `{"galaxia_camera": true, "set_up": true, "reached": true, "cameras": [
		{"name": "a", "on": true, "state": "live"}, {"name": "b", "on": false, "state": "unplugged"}]}`
	assert.False(t, good.program(server.URL, ""))
	assert.Zero(t, good.problems, "a camera that is not used may be unplugged: %v", good.lines)

	bad := &report{}
	answer = `{"galaxia_camera": true, "set_up": true, "cameras": [
		{"name": "a", "on": true, "state": "busy", "problem": "Another program uses it."}]}`
	bad.program(server.URL, "")
	assert.Equal(t, 2, bad.problems)
	assert.Contains(t, strings.Join(bad.lines, "\n"), "a: Another program uses it.")

	bad = &report{}
	answer = `{"cameras": [{"name": "a", "state": "live", "video": true, "check": "It moved."}, {"name": "b", "state": "live"}]}`
	bad.receiver(server.URL)
	assert.Equal(t, 2, bad.problems)

	bad = &report{}
	answer = `{"galaxia_camera": true, "set_up": true, "reached": true, "waiting": true, "code": "ABCD-EF23", "cameras": [
		{"name": "a", "on": true, "state": "error", "problem": "Not let in."}]}`
	bad.program(server.URL, "")
	assert.Equal(t, 1, bad.problems, "one cause is said once: %v", bad.lines)
	assert.Contains(t, strings.Join(bad.lines, "\n"), "ABCD-EF23")

	bad = &report{}
	answer = `{"name": "another program"}`
	bad.program(server.URL, "")
	assert.Equal(t, 1, bad.problems)
}
