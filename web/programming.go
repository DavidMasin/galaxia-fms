// The Programming page and its part of the version 1 API: the field's devices at work for the people who write robot
// code, with no match needed (package bench). It moves nothing and stops nothing.

package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"io"
	"log"
	"net/http"
	"time"
)

const programmingPeriod = 100 * time.Millisecond

// benchPermissions are who may switch outputs, set up stopwatches and share sensors with the robot: who sets up the
// field's devices, and who puts code on the robot. A team account has neither by itself.
var benchPermissions = []model.Permission{model.PermDevices, model.PermRobotCode}

// benchApiRoutes lists the operations. Reading is open to whoever may watch.
var benchApiRoutes = []apiRoute{
	{"GET", "/api/v1/bench", func(web *Web) http.HandlerFunc { return web.readerOnly(web.apiBenchHandler) }},
	{"POST", "/api/v1/bench/robot", benchChange((*Web).apiBenchRobotHandler)},
	{"POST", "/api/v1/bench/outputs/{device}/{channel}", benchChange((*Web).apiBenchOutputHandler)},
	{"POST", "/api/v1/bench/outputs/{device}/{channel}/robot", benchChange((*Web).apiBenchOutputRobotHandler)},
	{"POST", "/api/v1/bench/outputs/{device}/{channel}/nothing_moves", func(web *Web) http.HandlerFunc {
		return web.jsonOnly(deviceRoute((*Web).apiBenchNothingMovesHandler, model.PermDevices)(web))
	}},
	{"POST", "/api/v1/bench/zero", benchChange((*Web).apiBenchZeroHandler)},
	{"POST", "/api/v1/bench/stopwatches", benchChange((*Web).apiBenchStopwatchHandler)},
	{"DELETE", "/api/v1/bench/stopwatches/{id}", deviceRoute((*Web).apiBenchStopwatchDeleteHandler, benchPermissions...)},
	{"POST", "/api/v1/bench/stopwatches/{id}/clear", benchChange((*Web).apiBenchStopwatchClearHandler)},
}

func (web *Web) addProgrammingRoutes(mux *routeMux) {
	mux.HandleFunc("GET /programming", web.programmingGetHandler)
	mux.HandleFunc("GET /programming/websocket", web.programmingWebsocketHandler)
	for _, route := range benchApiRoutes {
		mux.HandleFunc(route.method+" "+route.path, route.handler(web))
	}
}

// benchChange is the handler of a change, which comes as JSON from somebody who may make it.
func benchChange(handler func(*Web, http.ResponseWriter, *http.Request)) func(*Web) http.HandlerFunc {
	return func(web *Web) http.HandlerFunc {
		return web.jsonOnly(deviceRoute(handler, benchPermissions...)(web))
	}
}

func (web *Web) programmingGetHandler(w http.ResponseWriter, r *http.Request) {
	if web.userCanRead(w, r) {
		web.renderDevicesPage(w, "templates/programming.html")
	}
}

// programmingWebsocketHandler sends the page how everything stands, whenever it changes.
func (web *Web) programmingWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userCanRead(w, r) {
		return
	}
	may := web.requestMay(r, benchPermissions...)
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer closeWebsocket(ws)
	if ws.Write("may", map[string]bool{
		"change": may, "devices": web.requestMay(r, model.PermDevices),
	}) != nil {
		return
	}
	done := make(chan struct{})
	defer close(done)
	go web.sendBench(ws, may, done)
	for {
		if _, _, err = ws.Read(); err != nil {
			if err != io.EOF {
				log.Println(err)
			}
			return
		}
	}
}

func (web *Web) sendBench(ws *websocket.Websocket, may bool, done <-chan struct{}) {
	ticker := time.NewTicker(programmingPeriod)
	defer ticker.Stop()
	var last []byte
	for {
		if may {
			web.arena.Bench.Watched()
		}
		encoded, err := json.Marshal(web.arena.Bench.Status())
		if err != nil {
			log.Printf("Programming page: %v", err)
		} else if !bytes.Equal(encoded, last) {
			last = encoded
			// With the FMS's own time, so that the page's running clocks do not go by the computer's.
			if ws.Write("bench", map[string]any{"now": time.Now(), "status": json.RawMessage(encoded)}) != nil {
				return
			}
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

func (web *Web) apiBenchHandler(w http.ResponseWriter, r *http.Request) {
	if web.requestMay(r, benchPermissions...) {
		web.arena.Bench.Watched()
	}
	web.writeBench(w)
}

func (web *Web) writeBench(w http.ResponseWriter) {
	writeJson(w, http.StatusOK, struct {
		Now time.Time `json:"now"`
		bench.Status
	}{time.Now(), web.arena.Bench.Status()})
}

// writeBenchDone answers a change: how everything stands now, or why nothing changed.
func (web *Web) writeBenchDone(w http.ResponseWriter, r *http.Request, action, detail string, err error) {
	web.audit(r, action, detail, err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	web.writeBench(w)
}

func (web *Web) apiBenchRobotHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		On *bool `json:"on"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	if request.On == nil {
		writeJsonError(w, http.StatusBadRequest, `say {"on": true} or {"on": false}`)
		return
	}
	web.writeBenchDone(w, r, "bench.robot", fmt.Sprintf("on: %t", *request.On), web.arena.Bench.SetRobotLink(*request.On))
}

func benchChannelOf(r *http.Request) device.ChannelRef {
	return device.ChannelRef{Device: r.PathValue("device"), Channel: r.PathValue("channel")}
}

// apiBenchOutputHandler switches an output, in the words robot code uses too. No value gives it back.
func (web *Web) apiBenchOutputHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Value any `json:"value"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	ref := benchChannelOf(r)
	info, _ := web.arena.Devices.Device(ref.Device)
	channel := info.Manifest.Channel(ref.Channel)
	if channel == nil || channel.Dir != device.DirOut {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no output %s", ref))
		return
	}
	var command *device.Command
	if request.Value != nil {
		var err error
		if command, err = bench.CommandFor(channel.Type, request.Value); err != nil {
			writeJsonError(w, http.StatusBadRequest, channel.DisplayName()+": "+err.Error())
			return
		}
	}
	detail := ref.String() + " as usual"
	if command != nil {
		detail = fmt.Sprintf("%s: %v", ref, request.Value)
	}
	web.writeBenchDone(w, r, "bench.output", detail, web.arena.Bench.Switch(ref, command))
}

func (web *Web) apiBenchOutputRobotHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		May *bool `json:"may"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	if request.May == nil {
		writeJsonError(w, http.StatusBadRequest, `say {"may": true} or {"may": false}`)
		return
	}
	ref := benchChannelOf(r)
	web.writeBenchDone(w, r, "bench.robot_output", fmt.Sprintf("%s: %t", ref, *request.May),
		web.arena.Bench.LetRobotSwitch(ref, *request.May))
}

// apiBenchNothingMovesHandler is only for who sets up devices: they know what hangs on an output.
func (web *Web) apiBenchNothingMovesHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Sure *bool `json:"sure"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	if request.Sure == nil {
		writeJsonError(w, http.StatusBadRequest, `say {"sure": true} or {"sure": false}`)
		return
	}
	ref := benchChannelOf(r)
	web.writeBenchDone(w, r, "bench.nothing_moves", fmt.Sprintf("%s: %t", ref, *request.Sure),
		web.arena.Bench.SetNothingMoves(ref, *request.Sure))
}

func (web *Web) apiBenchZeroHandler(w http.ResponseWriter, r *http.Request) {
	web.arena.Bench.ZeroCounts()
	web.writeBenchDone(w, r, "bench.zero", "", nil)
}

func (web *Web) apiBenchStopwatchHandler(w http.ResponseWriter, r *http.Request) {
	var def model.BenchStopwatch
	if readApiRequest(w, r, &def) {
		_, err := web.arena.Bench.SaveStopwatch(def)
		web.writeBenchDone(w, r, "bench.stopwatch", def.Name, err)
	}
}

func (web *Web) apiBenchStopwatchDeleteHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	web.writeBenchDone(w, r, "bench.stopwatch_delete", id, web.arena.Bench.DeleteStopwatch(id))
}

func (web *Web) apiBenchStopwatchClearHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Last bool `json:"last"`
	}
	if readApiRequest(w, r, &request) {
		id := r.PathValue("id")
		web.writeBenchDone(w, r, "bench.stopwatch_clear", id, web.arena.Bench.ClearRuns(id, request.Last))
	}
}
