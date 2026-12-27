package setup

import (
	"bytes"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func send(t *testing.T, handler http.Handler, path string, body any, change func(*http.Request)) (int, map[string]any) {
	data, err := json.Marshal(body)
	require.Nil(t, err)
	request := httptest.NewRequest("POST", "http://localhost:8795"+path, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	if change != nil {
		change(request)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	var answer map[string]any
	_ = json.Unmarshal(recorder.Body.Bytes(), &answer)
	return recorder.Code, answer
}

func TestRequestLine(t *testing.T) {
	text, err := requestLine("set", map[string]any{"galaxia": "set", "config": map[string]any{"a": 1}})
	assert.Nil(t, err)
	assert.Equal(t, "\n{\"galaxia\":\"set\",\"config\":{\"a\":1}}\n", text)
	text, err = requestLine("hello", map[string]any{"galaxia": "hello"})
	assert.Nil(t, err)
	assert.Equal(t, "\n{\"galaxia\":\"hello\"}\n", text)
}

func TestOnlyThisComputersPages(t *testing.T) {
	s := New()
	defer s.Close()
	handler := s.Handler()
	stop := map[string]any{"stop": true}
	code, _ := send(t, handler, "/api/pretend", stop, nil)
	assert.Equal(t, http.StatusOK, code)
	code, _ = send(t, handler, "/api/pretend", stop, func(r *http.Request) { r.Header.Set("Origin", "https://example.com") })
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = send(t, handler, "/api/pretend", stop, func(r *http.Request) { r.Host = "example.com:8795" })
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = send(t, handler, "/api/pretend", stop, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	assert.Equal(t, http.StatusUnsupportedMediaType, code)
}

func TestPlansAndPretends(t *testing.T) {
	s := New()
	defer s.Close()
	handler := s.Handler()
	config := kits.Config{Kind: "make-your-own", Board: "devkit", Net: "wifi", SSID: "x", FMS: "127.0.0.1", Port: 1}
	part := map[string]any{"t": "strip", "id": "light", "n": 60}
	code, plan := send(t, handler, "/api/plan", map[string]any{"config": config, "parts": []any{part}}, nil)
	assert.Equal(t, http.StatusOK, code)
	assert.Nil(t, plan["problem"])
	assert.Contains(t, plan["wiring"], "<svg")
	code, answer := send(t, handler, "/api/pretend", map[string]any{"start": plan["config"]}, nil)
	assert.Equal(t, http.StatusOK, code, answer)
	code, answer = send(t, handler, "/api/pretend", map[string]any{"request": map[string]any{"galaxia": "look"}}, nil)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, true, answer["ok"])
	code, answer = send(t, handler, "/api/plan", map[string]any{"config": map[string]any{"kind": "no"}}, nil)
	assert.Equal(t, http.StatusConflict, code)
	assert.Contains(t, answer["error"], "no kit")
}
