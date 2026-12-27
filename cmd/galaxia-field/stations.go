// Driver station apps that sign what they ask for; see fieldctl/driverstations.go.

package main

import (
	"bytes"
	"context"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"io"
	"net"
	"net/http"
	"time"
)

type stationContext struct{}

// stationKeys reads the signature of a request that has one. One that does not count changes nothing: the request goes
// on as if it had none.
func (s *server) stationKeys(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if header := r.Header.Get(fieldctl.StationHeader); header != "" {
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if err != nil {
				writeError(w, http.StatusBadRequest, "the request does not read")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			if proof := s.controller.CheckStation(header, r.Method, r.URL.RequestURI(), body); proof != nil {
				r = r.WithContext(context.WithValue(r.Context(), stationContext{}, proof))
			}
		}
		handler.ServeHTTP(w, r)
	})
}

// stationOf is the driver station app that signed a request; an empty one, which was not let in, for none.
func stationOf(r *http.Request) *fieldctl.StationProof {
	if proof, ok := r.Context().Value(stationContext{}).(*fieldctl.StationProof); ok {
		return proof
	}
	return &fieldctl.StationProof{}
}

// letInFirst says what to do when a request is refused: for a driver station app with a key, to let it in.
func (s *server) letInFirst(r *http.Request, otherwise string) string {
	if proof := stationOf(r); proof.Id != "" {
		if s.profile.NetworkRules().DriverStations[proof.Id] != nil {
			return "this computer is let in, but its request came too late or twice: try again"
		}
		if code := s.controller.StationCode(proof); code != "" {
			return "let this computer in first: on the field computer, Galaxia Field, Access, with the code " + code
		}
	}
	return otherwise
}

// stationName is for the log.
func (s *server) stationName(r *http.Request) string {
	if known := s.profile.NetworkRules().DriverStations[stationOf(r).Id]; known != nil {
		return " (" + known.Name + ")"
	}
	return ""
}

func (s *server) stationHelloHandler(w http.ResponseWriter, r *http.Request) {
	var hello fieldctl.StationHello
	proof := stationOf(r)
	if proof.Id == "" || readJson(r, &hello) != nil {
		writeError(w, http.StatusBadRequest, "the hello is not signed, or does not read")
		return
	}
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	answer, err := s.controller.StationSaysHello(proof, hello, address)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJson(w, http.StatusOK, answer)
}

// stationsHandler is the driver station apps that ask to be let in, and those that were.
func (s *server) stationsHandler(w http.ResponseWriter, r *http.Request) {
	stations, err := s.controller.DriverStations()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, stations)
}

// stationsChangeHandler lets one in, takes it off the list, or has it go by its key and no longer by its address:
// {"action": "accept"|"remove"|"keyonly", "key": "..."}.
func (s *server) stationsChangeHandler(w http.ResponseWriter, r *http.Request) {
	var request struct{ Action, Key string }
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	change := map[string]func(string) error{
		"accept": s.controller.LetStationIn, "remove": s.controller.RemoveStation,
		"keyonly": func(key string) error { return s.controller.StationKeyOnly(ctx, key) },
	}[request.Action]
	if change == nil {
		writeError(w, http.StatusBadRequest, "the action is accept, remove or keyonly")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := change(request.Key); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.stationsHandler(w, r)
}
