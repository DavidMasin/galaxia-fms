package main

import (
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPracticeCard(t *testing.T) {
	var asked []string
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/start") {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"cannot start match: 5987 in R1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"state":"ready","teams":{"R1":5987},"driver":"Noa","robotsHeld":true}`))
	}))
	defer fms.Close()
	s := testServer(t)
	s.profile.Fms.Url = fms.URL
	handler := s.routes()
	ask := func(method, path, remote, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		r.RemoteAddr, r.Host = remote, host
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	const here, thisHost, other, address = "127.0.0.1:5000", "localhost:8770", "10.0.100.20:5000", "10.0.100.5:8770"
	answer := ask("GET", "/api/practice", here, thisHost).Body.String()
	assert.Contains(t, answer, `"driver":"Noa"`)
	assert.Contains(t, answer, `"here":true`)
	answer = ask("GET", "/api/practice", other, address).Body.String()
	assert.NotContains(t, answer, "Noa")
	assert.Contains(t, answer, `"url":"http://10.0.100.5:8080/practice"`)

	// Another computer may not start a run here, not even one that may change the field's mode.
	assert.Equal(t, http.StatusForbidden, ask("POST", "/api/practice/start", other, address).Code)
	assert.NotContains(t, asked, "POST /api/v1/practice/start")
	refused := ask("POST", "/api/practice/start", here, thisHost)
	assert.Equal(t, http.StatusConflict, refused.Code)
	assert.Contains(t, refused.Body.String(), "5987 in R1")
	assert.Equal(t, http.StatusOK, ask("POST", "/api/practice/stop", here, thisHost).Code)
	assert.Equal(t, http.StatusNotFound, ask("POST", "/api/practice/setup", here, thisHost).Code)

	// An older Galaxia has no practice, and the card stays away.
	old := httptest.NewServer(http.NotFoundHandler())
	defer old.Close()
	s.profile.Fms.Url = old.URL
	assert.Equal(t, http.StatusNotFound, ask("GET", "/api/practice", here, thisHost).Code)
}
