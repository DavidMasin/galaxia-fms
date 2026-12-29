package main

import (
	"net/http"
)

// robotLinkHandler says how well the robots' radios are linked, for Galaxia on this computer.
func (s *server) robotLinkHandler(w http.ResponseWriter, _ *http.Request) {
	writeJson(w, http.StatusOK, s.controller.RobotLinks())
}
