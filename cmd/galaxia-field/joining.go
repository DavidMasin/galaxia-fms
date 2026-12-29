// Computers that come to work on the robot: where their program asks (fieldctl/joining.go), the page that helps a new one
// along, and the part of the Access tab that lets them in. The page is open to everybody on the field's network, so it
// shows nobody who is here, and nothing is changed from it.

package main

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/DavidMasin/galaxia-fms/look"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

//go:embed joinpage
var joinFiles embed.FS

var joinTemplate = template.Must(template.ParseFS(joinFiles, "joinpage/join.html"))

// joinProgram is the program for a laptop, as it lies beside this app.
type joinProgram struct {
	data []byte
	sum  string
}

// loadJoinProgram takes it from the first folder that has it: beside this app, or with the programs of an installed one.
func loadJoinProgram(folders ...string) joinProgram {
	for _, folder := range folders {
		if data, err := os.ReadFile(filepath.Join(folder, "galaxia-join.exe")); folder != "" && err == nil {
			return joinProgram{data: data, sum: fmt.Sprintf("%x", sha256.Sum256(data))}
		}
	}
	log.Printf("New computers cannot get Galaxia Join from here: galaxia-join.exe is not beside this app")
	return joinProgram{}
}

func (s *server) joinHelloHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var signed guard.Signed
	if err := readJson(r, &signed); err != nil {
		writeError(w, http.StatusBadRequest, "the hello does not read")
		return
	}
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	answer, err := s.controller.SaysToJoin(signed, address)
	if err != nil {
		status := http.StatusServiceUnavailable
		if errors.Is(err, fieldctl.ErrJoinHello) {
			status = http.StatusBadRequest
		}
		writeError(w, status, err.Error())
		return
	}
	writeJson(w, http.StatusOK, answer)
}

// joinPageHandler is the page a new computer opens.
func (s *server) joinPageHandler(w http.ResponseWriter, r *http.Request) {
	agent := r.UserAgent()
	phone := strings.Contains(agent, "Mobile") || strings.Contains(agent, "Android") || strings.Contains(agent, "iPad")
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'unsafe-inline'; font-src 'self'; "+
		"img-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	team := s.profile.RobotRadio.TeamNumber
	robot := ""
	if team > 0 {
		robot = join.RobotAddress(team)
	}
	err := joinTemplate.Execute(w, map[string]any{"Field": s.profile.FieldName, "Program": join.ProgramPath,
		"Ready": len(s.join.data) > 0, "Sum": s.join.sum, "Size": (len(s.join.data) + 1<<19) >> 20, "Team": team,
		"Robot": robot, "Phone": phone, "Windows": strings.Contains(agent, "Windows"), "Host": r.Host})
	if err != nil {
		log.Printf("Could not write the page for new computers: %v", err)
	}
}

func (s *server) joinProgramHandler(w http.ResponseWriter, r *http.Request) {
	if len(s.join.data) == 0 {
		writeError(w, http.StatusNotFound, "this field computer does not have galaxia-join.exe beside Galaxia Field")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="galaxia-join.exe"`)
	w.Header().Set("Content-Length", fmt.Sprint(len(s.join.data)))
	_, _ = w.Write(s.join.data)
}

// robotComputersHandler is who waits to work on the robot and who was let in.
func (s *server) robotComputersHandler(w http.ResponseWriter, r *http.Request) {
	computers, err := s.controller.RobotComputers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, computers)
}

// robotComputerHandler lets one in, sends it away or takes it off; see fieldctl.ComputerAnswer.
func (s *server) robotComputerHandler(w http.ResponseWriter, r *http.Request) {
	var answer fieldctl.ComputerAnswer
	if err := readJson(r, &answer); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	said, err := s.controller.AnswerComputer(r.PathValue("key"), answer)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	computers, err := s.controller.RobotComputers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"computers": computers, "said": said})
}

// extendComputerHandler gives a computer that was let in more hours: {"hours": 1}.
func (s *server) extendComputerHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Hours int `json:"hours"`
	}
	if err := readJson(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "the request does not read")
		return
	}
	s.changeComputer(w, func() (string, error) {
		return s.controller.ExtendComputer(r.PathValue("key"), request.Hours)
	})
}

// endComputerHandler ends the time of a computer soon, with a warning: Galaxia asks it when its owner's account ends.
func (s *server) endComputerHandler(w http.ResponseWriter, r *http.Request) {
	s.changeComputer(w, func() (string, error) { return s.controller.EndComputerSoon(r.PathValue("key")) })
}

func (s *server) changeComputer(w http.ResponseWriter, change func() (said string, err error)) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	said, err := change()
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	computers, err := s.controller.RobotComputers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"computers": computers, "said": said})
}

func (s *server) registerJoining(mux *http.ServeMux) {
	mux.HandleFunc("POST "+join.Path, s.joinHelloHandler)
	mux.HandleFunc("GET "+join.PagePath, s.joinPageHandler)
	mux.HandleFunc("GET "+join.ProgramPath, s.joinProgramHandler)
	look.Handle(mux, "/join/")
	mux.HandleFunc("GET /api/robot-computers", s.local(s.robotComputersHandler))
	mux.HandleFunc("POST /api/robot-computers/{key}", s.local(s.robotComputerHandler))
	mux.HandleFunc("POST /api/robot-computers/{key}/extend", s.local(s.extendComputerHandler))
	mux.HandleFunc("POST /api/robot-computers/{key}/end-soon", s.local(s.endComputerHandler))
}
