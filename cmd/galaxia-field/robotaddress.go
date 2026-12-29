package main

import (
	"context"
	"net/http"
	"time"
)

// robotAddressHandler gives this computer its own address on the robot's network, or takes it off: {"on": true}. It
// answers with how that is now, and goes on when the page that asked is closed.
func (s *server) robotAddressHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		On *bool `json:"on"`
	}
	if err := readJson(r, &request); err != nil || request.On == nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	defer cancel()
	view, err := s.controller.SetRobotAddress(ctx, *request.On)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, view)
}
