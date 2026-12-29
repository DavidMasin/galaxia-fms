// The batteries of the robot: the page, the labels to print, and the version 1 API that both and the phone use. Package
// battery keeps them; it goes by what the robot says and by what people enter, and nothing here can stop or enable a robot.
//
// Like the robot's own API (api_robot.go), it runs without the arena's lock, as the batteries are written to the disk.

package web

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/backup"
	"github.com/DavidMasin/galaxia-fms/battery"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// batteryAnswer is everything at a glance, and whether whoever asks may delete a battery.
type batteryAnswer struct {
	battery.View
	Manage bool `json:"manage"`
}

var batteryRoutes = []struct {
	pattern string
	handler robotHandler
	manage  bool
}{
	{"GET /api/v1/batteries", (*Web).apiBatteriesHandler, false},
	{"POST /api/v1/batteries", (*Web).apiBatteryAddHandler, false},
	{"POST /api/v1/batteries/current", (*Web).apiBatteryCurrentHandler, false},
	{"GET /api/v1/batteries/uses", (*Web).apiBatteryUsesHandler, false},
	{"PATCH /api/v1/batteries/uses/{recording}", (*Web).apiBatteryAssignHandler, false},
	{"GET /api/v1/batteries/{id}", (*Web).apiBatteryHandler, false},
	{"PATCH /api/v1/batteries/{id}", (*Web).apiBatteryPatchHandler, false},
	{"DELETE /api/v1/batteries/{id}", (*Web).apiBatteryDeleteHandler, true},
}

func (web *Web) addBatteryRoutes(mux *routeMux) {
	mux.HandleFunc("GET /batteries", web.batteriesPageHandler)
	mux.HandleFunc("GET /batteries/labels", web.batteriesPageHandler)
	mux.HandleFunc("GET /batteries/{id}", web.batteriesPageHandler) // What a label's code opens.
	for _, route := range batteryRoutes {
		mux.HandleUnlocked(route.pattern, func(w http.ResponseWriter, r *http.Request) {
			var who robotRequest
			if web.lockedPart(w, func(w http.ResponseWriter) bool {
				var may bool
				who, may = web.mayReadRobot(w, r)
				return may && (!route.manage || web.userMay(w, r, model.PermRobotCode))
			}) {
				route.handler(web, w, r, who)
			}
		})
	}
}

func (web *Web) batteriesPageHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermRobot) {
		return
	}
	template, err := web.parseFiles("templates/batteries.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	var addresses []string
	web.arena.Unlocked(func() { addresses = localIpv4Addresses() })
	data := struct {
		*model.EventSettings
		FieldAddress string
		Labels       bool
		One          bool // One battery, which the page finds by its address.
	}{
		web.arena.EventSettings, fieldAddress(r.Host, addresses), r.URL.Path == "/batteries/labels", r.PathValue("id") != "",
	}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

func writeBatteryError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, battery.ErrNoBattery) || errors.Is(err, battery.ErrNoUse) {
		status = http.StatusNotFound
	}
	writeJsonError(w, status, err.Error())
}

func (web *Web) apiBatteriesHandler(w http.ResponseWriter, _ *http.Request, who robotRequest) {
	writeJson(w, http.StatusOK, batteryAnswer{web.arena.Batteries.View(who.team), who.manage})
}

// batteryDone writes what was done into the activity log, and answers with how everything is now.
func (web *Web) batteryDone(
	w http.ResponseWriter, r *http.Request, who robotRequest, action, detail string, err error,
) {
	web.auditRobot(r, action, strings.TrimSpace(detail), err)
	if err != nil {
		writeBatteryError(w, err)
		return
	}
	web.apiBatteriesHandler(w, r, who)
}

func (web *Web) apiBatteryAddHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var request struct {
		Name string `json:"name"`
	}
	if readApiJson(w, r, &request) {
		_, err := web.arena.Batteries.Add(request.Name)
		web.batteryDone(w, r, who, "battery.add", request.Name, err)
	}
}

func (web *Web) apiBatteryCurrentHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var request struct {
		Battery *string   `json:"battery"`
		Same    bool      `json:"same"`
		Since   time.Time `json:"since"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	if request.Same {
		web.batteryDone(w, r, who, "battery.same", "", web.arena.Batteries.Same())
		return
	}
	if request.Battery == nil {
		writeJsonError(w, http.StatusBadRequest, "say which battery, or that it is the same")
		return
	}
	err := web.mayUseBattery(*request.Battery, who)
	if err == nil {
		err = web.arena.Batteries.PutIn(*request.Battery, who.name, request.Since)
	}
	web.batteryDone(w, r, who, "battery.current", *request.Battery, err)
}

// mayUseBattery reports a battery that is not there, or is another team's. An empty id is no battery, which is fine.
func (web *Web) mayUseBattery(id string, who robotRequest) error {
	if id == "" {
		return nil
	}
	_, err := web.arena.Batteries.Get(id, who.team)
	return err
}

func (web *Web) apiBatteryUsesHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	uses, err := web.arena.Batteries.Uses("", who.team, queryNumber(r, "limit", 100, 1000))
	if err != nil {
		writeBatteryError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"uses": uses})
}

func (web *Web) apiBatteryAssignHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var request struct {
		Battery string `json:"battery"`
	}
	if !readApiJson(w, r, &request) {
		return
	}
	recording := r.PathValue("recording")
	team, err := web.arena.Batteries.TeamOf(recording)
	if err == nil && who.team != 0 && team != who.team {
		err = battery.ErrNoUse
	}
	if err == nil {
		err = web.mayUseBattery(request.Battery, who)
	}
	if err == nil {
		err = web.arena.Batteries.Assign(recording, request.Battery)
	}
	web.batteryDone(w, r, who, "battery.recording", recording+" "+request.Battery, err)
}

func (web *Web) apiBatteryHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	one, err := web.arena.Batteries.Get(r.PathValue("id"), who.team)
	if err != nil {
		writeBatteryError(w, err)
		return
	}
	uses, err := web.arena.Batteries.Uses(one.Id, who.team, queryNumber(r, "limit", 200, 1000))
	if err != nil {
		writeBatteryError(w, err)
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"battery": one, "uses": uses, "manage": who.manage})
}

func (web *Web) apiBatteryPatchHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	var change battery.Change
	if !readApiJson(w, r, &change) {
		return
	}
	id := r.PathValue("id")
	_, err := web.arena.Batteries.Get(id, who.team)
	if err == nil {
		err = web.arena.Batteries.Change(id, change)
	}
	web.batteryDone(w, r, who, "battery.change", id, err)
}

func (web *Web) apiBatteryDeleteHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id := r.PathValue("id")
	_, err := web.arena.Batteries.Get(id, who.team)
	if err == nil {
		err = web.arena.Batteries.Delete(id)
	}
	web.batteryDone(w, r, who, "battery.delete", id, err)
}

// collectBatteries puts the batteries into a backup. A field that has none says nothing of them, so that restoring it
// does not take those of another computer away; only the whole copy, which going back restores, says that there were none.
func (web *Web) collectBatteries(contents *backup.Contents, whole bool) error {
	data, count, err := web.arena.Batteries.Export()
	if err == nil && (count > 0 || whole) {
		contents.Batteries = &data
	}
	return err
}

func (restore *fieldRestore) hasBatteries() bool {
	return restore.has(backup.PartBatteries) && restore.contents.Batteries != nil
}

// checkBatteries refuses batteries that cannot be used, before anything is changed, and says which here go away.
func (restore *fieldRestore) checkBatteries() error {
	if !restore.hasBatteries() {
		return nil
	}
	coming, err := battery.Exported(*restore.contents.Batteries)
	if err != nil {
		return err
	}
	gone := []string{}
	for _, one := range restore.web.arena.Batteries.View(0).Batteries {
		if !slices.Contains(coming, one.Name) {
			gone = append(gone, one.Name)
		}
	}
	if len(gone) > 0 {
		restore.report.Removed = append(
			restore.report.Removed, "Batteries that are here and not in the backup: "+strings.Join(gone, ", "),
		)
	}
	return nil
}

// applyBatteries puts the batteries in place, once the rest of the field is.
func (restore *fieldRestore) applyBatteries() {
	if !restore.hasBatteries() {
		return
	}
	if err := restore.web.arena.Batteries.Import(*restore.contents.Batteries); err != nil {
		restore.report.Left = append(
			restore.report.Left, "The batteries were not restored: "+err.Error()+". Restore only that part again.",
		)
	}
}

func describeBatteries(contents *backup.Contents) string {
	if contents.Batteries == nil {
		return "none"
	}
	names, err := battery.Exported(*contents.Batteries)
	if err != nil {
		return "damaged"
	}
	if len(names) == 1 {
		return "1 battery"
	}
	return strconv.Itoa(len(names)) + " batteries"
}
