// The Programming page and its part of the version 1 API: the field's devices at work for the people who write robot
// code, with no match needed (package bench). It moves nothing and stops nothing.

package web

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bench"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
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
	{"GET", "/api/v1/bench/history", func(web *Web) http.HandlerFunc { return web.readerOnly(web.apiBenchHistoryHandler) }},
	{"POST", "/api/v1/bench/trying", benchChange((*Web).apiBenchTryingHandler)},
	{"GET", "/api/v1/bench/measurements/{id}", func(web *Web) http.HandlerFunc {
		return web.resultsOnly(web.apiBenchResultsHandler)
	}},
	{"GET", "/api/v1/bench/measurements/{id}/results.csv", func(web *Web) http.HandlerFunc {
		return web.resultsOnly(web.apiBenchCsvHandler)
	}},
	{"DELETE", "/api/v1/bench/measurements/{id}/results", deviceRoute(
		(*Web).apiBenchForgetHandler, benchPermissions...,
	)},
	{"POST", "/api/v1/bench/measurements/{id}/results/{result}", benchChange((*Web).apiBenchLeaveOutHandler)},
	{"POST", "/api/v1/bench/measurements/{id}/test", benchChange((*Web).apiBenchTestHandler)},
}

func (web *Web) addProgrammingRoutes(mux *routeMux) {
	mux.HandleFunc("GET /programming", web.programmingGetHandler)
	mux.HandleFunc("GET /programming/measurements/{id}", web.programmingResultsHandler)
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

// seesResults reports whether a request may know what the programmers measured and tried: who changes things here, and who
// may see the robot that it is about. Others who may watch the field see its sensors and lights.
func (web *Web) seesResults(r *http.Request) bool {
	if web.requestMay(r, benchPermissions...) {
		return true
	}
	if !web.requestMay(r, model.PermRobot) {
		return false
	}
	who := web.robotReader(r)
	return who.team == 0 || who.team == web.arena.Robot.Team()
}

func (web *Web) resultsOnly(handler http.HandlerFunc) http.HandlerFunc {
	return web.readerOnly(func(w http.ResponseWriter, r *http.Request) {
		if !web.seesResults(r) {
			writeJsonError(w, http.StatusForbidden, "the results are for those who may see the robot")
			return
		}
		handler(w, r)
	})
}

// benchStatus is how everything stands, without the results for who may not see them.
func (web *Web) benchStatus(results bool) bench.Status {
	status := web.arena.Bench.Status()
	if !results {
		status.Measurements, status.Trying = []bench.MeasurementStatus{}, ""
		status.Robot.Missing = []bench.Missing{}
	}
	return status
}

func (web *Web) programmingGetHandler(w http.ResponseWriter, r *http.Request) {
	if web.userCanRead(w, r) {
		web.renderDevicesPage(w, "templates/programming.html")
	}
}

func (web *Web) programmingResultsHandler(w http.ResponseWriter, r *http.Request) {
	if web.userCanRead(w, r) {
		web.renderDevicesPage(w, "templates/programming_results.html")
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
		"change": may, "devices": web.requestMay(r, model.PermDevices), "results": web.seesResults(r),
	}) != nil {
		return
	}
	done := make(chan struct{})
	defer close(done)
	go web.sendBench(ws, may, web.seesResults(r), done)
	for {
		if _, _, err = ws.Read(); err != nil {
			if err != io.EOF {
				log.Println(err)
			}
			return
		}
	}
}

func (web *Web) sendBench(ws *websocket.Websocket, may, results bool, done <-chan struct{}) {
	ticker := time.NewTicker(programmingPeriod)
	defer ticker.Stop()
	var last []byte
	for {
		if may {
			web.arena.Bench.Watched()
		}
		encoded, err := json.Marshal(web.benchStatus(results))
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
	web.writeBench(w, r)
}

func (web *Web) writeBench(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, struct {
		Now time.Time `json:"now"`
		bench.Status
	}{time.Now(), web.benchStatus(web.seesResults(r))})
}

// writeBenchDone answers a change: how everything stands now, or why nothing changed.
func (web *Web) writeBenchDone(w http.ResponseWriter, r *http.Request, action, detail string, err error) {
	web.audit(r, action, detail, err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	web.writeBench(w, r)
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

// apiBenchHistoryHandler gives the last seconds of sensors, in the shape that the robot's values have.
func (web *Web) apiBenchHistoryHandler(w http.ResponseWriter, r *http.Request) {
	names := r.URL.Query()["name"]
	if len(names) > 12 {
		writeJsonError(w, http.StatusBadRequest, "at most 12 sensors at once")
		return
	}
	now, series := web.arena.Bench.History(names, time.Duration(queryNumber(r, "seconds", 30, 60))*time.Second)
	writeJson(w, http.StatusOK, map[string]any{"now": now, "series": series})
}

func (web *Web) apiBenchTryingHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Text string `json:"text"`
	}
	if readApiRequest(w, r, &request) {
		web.writeBenchDone(w, r, "bench.trying", request.Text, web.arena.Bench.SetTrying(request.Text))
	}
}

// apiBenchResultsHandler gives a measurement with all its results. Who keeps it open keeps a test going.
func (web *Web) apiBenchResultsHandler(w http.ResponseWriter, r *http.Request) {
	may := web.requestMay(r, benchPermissions...)
	if may {
		web.arena.Bench.Watched()
	}
	web.writeBenchResults(w, r.PathValue("id"), may)
}

func (web *Web) writeBenchResults(w http.ResponseWriter, id string, may bool) {
	measurement, results, err := web.arena.Bench.Results(id)
	if err != nil {
		writeJsonError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"measurement": measurement, "results": results, "mayChange": may})
}

func (web *Web) apiBenchCsvHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	measurement, results, err := web.arena.Bench.Results(id)
	if err != nil {
		writeJsonError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".csv"))
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{
		"at", "value (" + measurement.Unit + ")", "exact", "missed", "left out", "trying", "version", "branch",
		"not committed", "recording",
	})
	for _, result := range results {
		_ = writer.Write([]string{
			result.At.Local().Format("2006-01-02 15:04:05.000"), strconv.FormatFloat(result.Value, 'f', -1, 64),
			strconv.FormatFloat(result.Exact, 'f', 4, 64), strconv.FormatBool(result.Missed),
			strconv.FormatBool(result.LeftOut), plainCell(result.Trying), plainCell(result.Code.Version),
			plainCell(result.Code.Branch), strconv.FormatBool(result.Code.Changed), result.Recording,
		})
	}
	writer.Flush() // Whoever went away needs no answer.
}

// plainCell keeps a spreadsheet from taking a text of the robot's program for a formula.
func plainCell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

func (web *Web) apiBenchForgetHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	web.writeBenchDone(w, r, "bench.forget", id, web.arena.Bench.ForgetResults(id))
}

func (web *Web) apiBenchLeaveOutHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		LeftOut *bool `json:"leftOut"`
	}
	if !readApiRequest(w, r, &request) {
		return
	}
	result, err := strconv.Atoi(r.PathValue("result"))
	if err != nil || request.LeftOut == nil {
		writeJsonError(w, http.StatusBadRequest, `say {"leftOut": true} or {"leftOut": false} about a result`)
		return
	}
	id := r.PathValue("id")
	err = web.arena.Bench.LeaveOut(id, result, *request.LeftOut)
	web.writeBenchDone(w, r, "bench.leave_out", fmt.Sprintf("%s, %d: %t", id, result, *request.LeftOut), err)
}

// apiBenchTestHandler starts or ends a test: a lamp goes on, and a sensor answers.
func (web *Web) apiBenchTestHandler(w http.ResponseWriter, r *http.Request) {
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
	id := r.PathValue("id")
	change := web.arena.Bench.StopTest
	if *request.On {
		change = web.arena.Bench.StartTest
	}
	web.writeBenchDone(w, r, "bench.test", fmt.Sprintf("%s: %t", id, *request.On), change(id))
}
