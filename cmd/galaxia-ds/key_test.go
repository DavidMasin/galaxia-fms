package main

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func appWithKey(t *testing.T, field *httptest.Server) *app {
	base := secrets.Base
	defer func() { secrets.Base = base }()
	secrets.Base = t.TempDir()
	a := testApp(t)
	a.loadKey()
	assert.Empty(t, a.keyState().Problem)
	a.settings.Field = strings.TrimPrefix(field.URL, "http://")
	return a
}

func TestAFieldAppOfBeforeTheKeys(t *testing.T) {
	signed := 0
	mux := http.NewServeMux()
	mux.Handle("GET /", http.NotFoundHandler())
	mux.HandleFunc("POST /api/mode", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(fieldctl.StationHeader) != "" {
			signed++
		}
		writeJson(w, http.StatusOK, map[string]bool{"started": true})
	})
	field := httptest.NewServer(mux)
	defer field.Close()
	a := appWithKey(t, field)
	assert.False(t, a.sayHello(t.Context()))
	assert.Equal(t, "old", a.keyState().State)
	var result any
	assert.Nil(t, a.changeField(t.Context(), "/api/mode", map[string]string{"mode": "fms"}, &result))
	assert.Zero(t, signed)
}

func TestTheAppWithoutAKeyWorksOn(t *testing.T) {
	field := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusForbidden, "sign in")
	}))
	defer field.Close()
	a := testApp(t)
	a.settings.Field = strings.TrimPrefix(field.URL, "http://")
	assert.EqualError(t, a.changeField(t.Context(), "/api/mode", nil, nil), "sign in")
}

func TestARefusedChangeIsAskedOnceMoreWithANewWord(t *testing.T) {
	word, refused, changed, hellos := "first", 0, 0, 0
	state := fieldctl.StationIn
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+fieldctl.StationHelloPath, func(w http.ResponseWriter, r *http.Request) {
		hellos++
		answer := fieldctl.StationAnswer{Session: word}
		if strings.Split(r.Header.Get(fieldctl.StationHeader), " ")[1] == word {
			answer.State = state
		}
		_ = json.NewEncoder(w).Encode(answer)
	})
	mux.HandleFunc("POST /api/mode", func(w http.ResponseWriter, r *http.Request) {
		if state != fieldctl.StationIn || !strings.Contains(r.Header.Get(fieldctl.StationHeader), " "+word+" ") {
			refused++
			writeError(w, http.StatusForbidden, "let this computer in first")
			return
		}
		changed++
		writeJson(w, http.StatusOK, map[string]bool{"started": true})
	})
	field := httptest.NewServer(mux)
	defer field.Close()
	a := appWithKey(t, field)
	assert.True(t, a.sayHello(t.Context()))
	word = "second" // The field app started again.
	assert.Nil(t, a.changeField(t.Context(), "/api/mode", nil, nil))
	assert.Equal(t, 1, refused)
	assert.Equal(t, 1, changed)

	state = fieldctl.StationAsking // Taken off the list.
	assert.EqualError(t, a.changeField(t.Context(), "/api/mode", nil, nil), "let this computer in first")
	assert.Equal(t, 2, refused, "not asked again")
	assert.True(t, a.keyState().Again)
	state = fieldctl.StationIn
	assert.True(t, a.sayHello(t.Context()))
	assert.False(t, a.keyState().Again)
}

func TestJoiningTheFieldDoesNotWaitForTheKey(t *testing.T) {
	hellos, joins := 0, 0
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+fieldctl.StationHelloPath, func(http.ResponseWriter, *http.Request) { hellos++ })
	mux.HandleFunc("POST /api/ds/join", func(w http.ResponseWriter, r *http.Request) {
		joins++
		writeJson(w, http.StatusOK, map[string]any{"joined": true})
	})
	field := httptest.NewServer(mux)
	defer field.Close()
	a := appWithKey(t, field)
	a.key.hello.Lock() // A hello that hangs.
	defer a.key.hello.Unlock()
	a.joinField()
	assert.Equal(t, 1, joins)
	assert.Zero(t, hellos)
	assert.True(t, a.panel.State().Bound)
}
