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
	"slices"
	"strings"
)

//go:embed joinpage
var joinFiles embed.FS

var joinTemplate = template.Must(template.ParseFS(joinFiles, "joinpage/join.html"))
var signTemplate = template.Must(template.ParseFS(joinFiles, "joinpage/sign.html"))

// joinProgram is Galaxia Join for one kind of computer, as it lies beside this app.
type joinProgram struct {
	fieldctl.JoinProgram
	data []byte
}

// joinPrograms are those that are there.
type joinPrograms []joinProgram

// The names are what "uname -s" and "uname -m" say on such a computer, so that one line in a terminal fits all of them.
var joinKinds = []struct {
	system, file string
	unames       []string
}{
	{"Windows", "galaxia-join.exe", nil},
	{"Mac (Apple chip)", "galaxia-join-darwin-arm64", []string{"Darwin-arm64"}},
	{"Mac (Intel)", "galaxia-join-darwin-amd64", []string{"Darwin-x86_64"}},
	{"Linux (Intel, AMD)", "galaxia-join-linux-amd64", []string{"Linux-x86_64"}},
	{"Linux (ARM)", "galaxia-join-linux-arm64", []string{"Linux-aarch64", "Linux-arm64"}},
}

// loadJoinPrograms takes each from the first folder that has it: beside this app, or with the programs of an installed one.
func loadJoinPrograms(folders ...string) joinPrograms {
	var found joinPrograms
	for _, kind := range joinKinds {
		for _, folder := range folders {
			if data, err := os.ReadFile(filepath.Join(folder, kind.file)); folder != "" && err == nil {
				found = append(found, joinProgram{data: data, JoinProgram: fieldctl.JoinProgram{System: kind.system,
					File: kind.file, Sum: fmt.Sprintf("%x", sha256.Sum256(data))}})
				break
			}
		}
	}
	if len(found) < len(joinKinds) {
		log.Printf("Galaxia Join lies beside this app for %d of %d kinds of computers", len(found), len(joinKinds))
	}
	return found
}

func (programs joinPrograms) list() []fieldctl.JoinProgram {
	var list []fieldctl.JoinProgram
	for _, program := range programs {
		list = append(list, program.JoinProgram)
	}
	return list
}

func (programs joinPrograms) file(name string) joinProgram {
	for _, program := range programs {
		if program.File == name {
			return program
		}
	}
	return joinProgram{}
}

// joinNamesFirst sends whoever comes by the short name on, also while the sign-in page has port 80.
func joinNamesFirst(controller *fieldctl.Controller, page http.Handler) http.Handler {
	door := controller.JoinDoor()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fieldctl.IsJoinName(r.Host) {
			door.ServeHTTP(w, r)
			return
		}
		page.ServeHTTP(w, r)
	})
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
	windows, mac := strings.Contains(agent, "Windows"), strings.Contains(agent, "Macintosh")
	linux := strings.Contains(agent, "Linux") && !phone
	program := s.join.file("galaxia-join.exe")
	var others []fieldctl.JoinProgram
	for _, one := range s.join.list() {
		if one.File != program.File || program.File == "" {
			others = append(others, one)
		}
	}
	err := joinTemplate.Execute(w, map[string]any{"Field": s.profile.FieldName, "Program": join.ProgramPath,
		"Ready": len(program.data) > 0, "Sum": program.Sum, "Size": (len(program.data) + 1<<19) >> 20, "Team": team,
		"Robot": robot, "Phone": phone, "Windows": windows, "Host": r.Host, "Mac": mac, "Linux": linux,
		"Others": others, "Terminal": mac || linux, "Get": join.GetPath, "Waits": s.controller.WhyJoiningWaits()})
	if err != nil {
		log.Printf("Could not write the page for new computers: %v", err)
	}
}

// joinSignHandler is a page for a wall screen or for paper: where a new computer starts, to scan and to type.
func (s *server) joinSignHandler(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'unsafe-inline'; font-src 'self'; "+
		"script-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'")
	if err := signTemplate.Execute(w, s.controller.JoinStart()); err != nil {
		log.Printf("Could not write the sign for new computers: %v", err)
	}
}

func joinFile(name, kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, _ := joinFiles.ReadFile("joinpage/" + name)
		if data == nil {
			data, _ = uiFiles.ReadFile("ui/" + name)
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(data)
	}
}

func (s *server) joinProgramHandler(w http.ResponseWriter, r *http.Request) {
	name := "galaxia-join.exe"
	if uname := r.PathValue("uname"); uname != "" {
		name = ""
		for _, kind := range joinKinds {
			if slices.Contains(kind.unames, uname) {
				name = kind.file
			}
		}
		if name == "" {
			writeError(w, http.StatusNotFound, "there is no Galaxia Join for this kind of computer")
			return
		}
	}
	program := s.join.file(name)
	if len(program.data) == 0 {
		writeError(w, http.StatusNotFound, "this field computer does not have "+name+" beside Galaxia Field")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", fmt.Sprint(len(program.data)))
	_, _ = w.Write(program.data)
}

// robotComputersHandler is who waits to work on the robot and who was let in.
func (s *server) robotComputersHandler(w http.ResponseWriter, r *http.Request) {
	computers, err := s.controller.FindRobotComputers(r.URL.Query().Get("code"))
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
	mux.HandleFunc("GET "+join.GetPath+"{uname}", s.joinProgramHandler)
	mux.HandleFunc("GET /join/sign", s.joinSignHandler)
	mux.HandleFunc("GET /join/sign.js", joinFile("sign.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /join/qrcode.js", joinFile("qrcode.js", "text/javascript; charset=utf-8"))
	// What Galaxia tells the phone app and a wall screen. It says nothing of who is here.
	mux.HandleFunc("GET /api/join", func(w http.ResponseWriter, r *http.Request) {
		writeJson(w, http.StatusOK, s.controller.JoinStart())
	})
	look.Handle(mux, "/join/")
	mux.HandleFunc("GET /api/robot-computers", s.local(s.robotComputersHandler))
	mux.HandleFunc("POST /api/robot-computers/{key}", s.local(s.robotComputerHandler))
	mux.HandleFunc("POST /api/robot-computers/{key}/extend", s.local(s.extendComputerHandler))
	mux.HandleFunc("POST /api/robot-computers/{key}/end-soon", s.local(s.endComputerHandler))
}
