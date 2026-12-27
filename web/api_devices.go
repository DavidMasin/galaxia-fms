// The field devices in the version 1 API: the list with the health of each in plain words, approving, naming,
// giving jobs, checking by hand, replacing and removing. The Field electronics page and the phone app both use it.
// The devices themselves talk to the addresses in routes_device_transports.go.

package web

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"slices"
	"strings"
	"time"
)

// deviceApiRoutes are the operations on devices for people and programs.
var deviceApiRoutes = []apiRoute{
	{"GET", "/api/v1/devices", func(web *Web) http.HandlerFunc { return web.readerOnly(web.apiDevicesHandler) }},
	{"GET", "/api/v1/devices/{id}", func(web *Web) http.HandlerFunc { return web.readerOnly(web.apiDeviceHandler) }},
	{"PATCH", "/api/v1/devices/{id}", deviceManager((*Web).apiDeviceChangeHandler)},
	{"DELETE", "/api/v1/devices/{id}", deviceManager((*Web).apiDeviceDeleteHandler)},
	{"POST", "/api/v1/devices/{id}/approve", deviceOperation((*device.Manager).Approve)},
	{"POST", "/api/v1/devices/{id}/block", deviceOperation((*device.Manager).Block)},
	{"POST", "/api/v1/devices/{id}/unblock", deviceOperation((*device.Manager).Unblock)},
	{"POST", "/api/v1/devices/{id}/identify", deviceOperation((*device.Manager).Identify)},
	{"POST", "/api/v1/devices/{id}/restart", deviceOperation((*device.Manager).Reboot)},
	{"POST", "/api/v1/devices/{id}/clear-faults", deviceOperation((*device.Manager).ClearFaults)},
	{"POST", "/api/v1/devices/{id}/accept-key", deviceOperation((*device.Manager).TrustNewToken)},
	{"POST", "/api/v1/devices/{id}/update", deviceManager((*Web).deviceUpdateHandler)},
	{"POST", "/api/v1/devices/{id}/copy", deviceManager((*Web).apiDeviceCopyHandler)},
	{"GET", "/api/v1/devices/{id}/replacement/{new}", deviceManager((*Web).apiDeviceReplacementHandler)},
	{"POST", "/api/v1/devices/{id}/replacement/{new}", deviceManager((*Web).apiDeviceReplaceHandler)},
	{"GET", "/api/v1/devices/{id}/channels/{channel}/jobs", deviceManager((*Web).apiDeviceJobsHandler)},
	{"PUT", "/api/v1/devices/{id}/channels/{channel}/job", deviceManager((*Web).apiDeviceJobSetHandler)},
	{"DELETE", "/api/v1/devices/{id}/channels/{channel}/job", deviceManager((*Web).apiDeviceJobClearHandler)},
	{"POST", "/api/v1/devices/{id}/channels/{channel}/show", deviceManager((*Web).apiDeviceShowHandler)},
	{"POST", "/api/v1/devices/{id}/channels/{channel}/move", deviceRoute(
		(*Web).apiDeviceMoveHandler, model.PermDevices, model.PermRunMatches,
	)},
	{"POST", "/api/v1/devices/{id}/channels/{channel}/checked", deviceManager((*Web).apiDeviceCheckedHandler)},
	{"POST", "/api/v1/device-check", deviceManager((*Web).apiDeviceCheckStartHandler)},
	{"DELETE", "/api/v1/device-check", deviceManager((*Web).apiDeviceCheckEndHandler)},
	{"POST", "/api/v1/device-motion/allow", deviceRoute(
		(*Web).apiMotionAllowHandler, model.PermDevices, model.PermRunMatches,
	)},
	{"POST", "/api/v1/device-motion/stop", deviceRoute((*Web).apiMotionStopHandler, model.PermStop)},
	{"GET", "/api/v1/device-kits", func(web *Web) http.HandlerFunc { return web.readerOnly(web.deviceKitsHandler) }},
	{"GET", "/api/v1/device-firmware", deviceManager((*Web).firmwareListHandler)},
	{"GET", "/api/v1/device-firmware/{file}", func(web *Web) http.HandlerFunc { return web.firmwareGetHandler }},
	{"PUT", "/api/v1/device-firmware/{file}", unlockedDeviceManager((*Web).firmwarePutHandler)},
	{"DELETE", "/api/v1/device-firmware/{file}", unlockedDeviceManager((*Web).firmwareDeleteHandler)},
}

// unlockedDeviceApiPaths send or receive whole files, which must not hold up the arena.
var unlockedDeviceApiPaths = map[string]bool{"/api/v1/device-firmware/{file}": true}

func (web *Web) addDeviceApiRoutes(mux *routeMux) {
	for _, route := range deviceApiRoutes {
		if unlockedDeviceApiPaths[route.path] {
			mux.HandleUnlocked(route.method+" "+route.path, route.handler(web))
		} else {
			mux.HandleFunc(route.method+" "+route.path, route.handler(web))
		}
	}
}

// deviceManager lets a request through to the handler if whoever sends it may set up devices.
func deviceManager(handler func(*Web, http.ResponseWriter, *http.Request)) func(*Web) http.HandlerFunc {
	return deviceRoute(handler, model.PermDevices)
}

// deviceRoute lets a request through if whoever sends it has any of the permissions.
func deviceRoute(
	handler func(*Web, http.ResponseWriter, *http.Request), permissions ...model.Permission,
) func(*Web) http.HandlerFunc {
	return func(web *Web) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if web.userMay(w, r, permissions...) {
				handler(web, w, r)
			}
		}
	}
}

// unlockedDeviceManager does the same for a handler that runs without the arena's lock.
func unlockedDeviceManager(handler func(*Web, http.ResponseWriter, *http.Request)) func(*Web) http.HandlerFunc {
	return func(web *Web) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			allowed := false
			web.arena.Do(func() { allowed = web.userMay(w, r, model.PermDevices) })
			if allowed {
				handler(web, w, r)
			}
		}
	}
}

// deviceOperation is the handler of something that needs only the device's id.
func deviceOperation(operation func(*device.Manager, string) error) func(*Web) http.HandlerFunc {
	return deviceManager(func(web *Web, w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		web.writeApiDevice(w, id, operation(web.arena.Devices, id))
	})
}

// apiDevice is a device as the API shows it.
type apiDevice struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Place     string             `json:"place"`
	Notes     string             `json:"notes"`
	State     string             `json:"state"`
	Online    bool               `json:"online"`
	Required  bool               `json:"required"` // A match does not start without it.
	BuiltIn   bool               `json:"builtIn"`
	Virtual   bool               `json:"virtual"`
	Kind      string             `json:"kind"`
	Board     string             `json:"board"`
	Firmware  string             `json:"firmware"`
	CanUpdate bool               `json:"canUpdate"` // It can load firmware over the network.
	LastSeen  *time.Time         `json:"lastSeen"`
	MapX      *float64           `json:"mapX"`
	MapY      *float64           `json:"mapY"`
	Health    device.Health      `json:"health"`
	Channels  []apiDeviceChannel `json:"channels"`
}

type apiDeviceChannel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Dir    string `json:"dir"`
	Type   string `json:"type"`
	Unit   string `json:"unit"`
	Safety bool   `json:"safety"`
	Moving bool   `json:"moving"`
	// Value is the last reading of an input, null if there is none. Showing is the command an output shows.
	Value   any                  `json:"value"`
	Showing *device.Command      `json:"showing"`
	Job     *device.InstalledJob `json:"job"`
	// Check is how it went when somebody last checked it, and Checking how far the check going on is.
	Check    *model.DeviceCheck `json:"check"`
	Checking string             `json:"checking"`
}

func (web *Web) apiDeviceOf(info device.Info, jobs map[string][]device.InstalledJob) apiDevice {
	view := apiDevice{
		ID: info.ID, Name: info.Name, Place: info.Place, Notes: info.Notes, State: info.State, Online: info.Online,
		Required: info.Required, BuiltIn: info.BuiltIn, Virtual: web.isVirtualDevice(info), MapX: info.MapX,
		MapY: info.MapY, Health: info.Health, Channels: []apiDeviceChannel{},
	}
	if !info.LastSeen.IsZero() {
		view.LastSeen = &info.LastSeen
	}
	if info.Manifest == nil {
		return view
	}
	view.Kind, view.Board, view.Firmware = info.Manifest.Kind, info.Manifest.Board, info.Manifest.Firmware
	view.CanUpdate = info.Manifest.OTA
	for _, channel := range info.Manifest.Channels {
		entry := apiDeviceChannel{
			ID: channel.ID, Name: channel.DisplayName(), Dir: channel.Dir, Type: channel.Type, Unit: channel.Unit,
			Safety: channel.Safety, Moving: channel.Moving, Showing: info.Outputs[channel.ID],
			Checking: info.Checking[channel.ID],
		}
		if input, ok := info.Inputs[channel.ID]; ok {
			entry.Value = input.Value
		}
		for i := range jobs[info.ID] {
			if jobs[info.ID][i].Channel == channel.ID {
				entry.Job = &jobs[info.ID][i]
			}
		}
		if check, ok := info.Checks[channel.ID]; ok {
			entry.Check = &check
		}
		view.Channels = append(view.Channels, entry)
	}
	return view
}

// Lists every device, with how each is doing.
func (web *Web) apiDevicesHandler(w http.ResponseWriter, r *http.Request) {
	jobs, err := web.arena.DeviceJobs()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	devices := []apiDevice{}
	summary := struct {
		Total     int `json:"total"` // The devices that were let in.
		Online    int `json:"online"`
		Attention int `json:"attention"` // Those with a problem or a warning.
		Waiting   int `json:"waiting"`   // Those that wait to be let in.
	}{}
	for _, info := range web.arena.Devices.Devices() {
		devices = append(devices, web.apiDeviceOf(info, jobs))
		switch {
		case info.State == model.DevicePending:
			summary.Waiting++
		case info.State == model.DeviceApproved && !info.BuiltIn:
			summary.Total++
			if info.Online {
				summary.Online++
			}
			if info.Health.Level == device.HealthProblem || info.Health.Level == device.HealthWarning {
				summary.Attention++
			}
		}
	}
	writeJson(w, http.StatusOK, map[string]any{
		"summary": summary, "devices": devices, "motion": web.motionState(),
	})
}

// deviceMotion says whether the parts that move something may move.
type deviceMotion struct {
	Parts int                `json:"parts"` // How many there are.
	Lock  *device.MotionLock `json:"lock"`  // Why they are all kept still, or nil.
}

func (web *Web) motionState() deviceMotion {
	return deviceMotion{Parts: len(web.arena.Devices.MovingParts()), Lock: web.arena.Devices.MotionLock()}
}

// Lets the moving parts move again after a stop or a start of the FMS.
func (web *Web) apiMotionAllowHandler(w http.ResponseWriter, r *http.Request) {
	err := web.arena.Devices.AllowMotion()
	web.audit(r, "devices.motion", "allowed moving parts to move", err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, web.motionState())
}

// Stops every moving part, until somebody allows them to move again.
func (web *Web) apiMotionStopHandler(w http.ResponseWriter, r *http.Request) {
	web.arena.Devices.StopMotion("somebody stopped all moving parts")
	web.audit(r, "devices.motion", "stopped all moving parts", nil)
	writeJson(w, http.StatusOK, web.motionState())
}

// Returns one device, with what happened to it lately.
func (web *Web) apiDeviceHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := web.arena.Devices.Device(id); !ok {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no device %q", id))
		return
	}
	web.writeApiDevice(w, id, nil)
}

// writeApiDevice answers a request about a device: the device as it is now, or why nothing changed.
func (web *Web) writeApiDevice(w http.ResponseWriter, id string, err error) {
	info, ok := web.arena.Devices.Device(id)
	if !ok {
		writeJsonError(w, http.StatusNotFound, fmt.Sprintf("there is no device %q", id))
		return
	}
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	jobs, err := web.arena.DeviceJobs()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{
		"device": web.apiDeviceOf(info, jobs), "history": web.arena.Devices.History(id),
	})
}

// Changes what people say about a device. Fields left out of the request keep their value.
func (web *Web) apiDeviceChangeHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name     *string `json:"name"`
		Place    *string `json:"place"`
		Notes    *string `json:"notes"`
		Required *bool   `json:"required"`
		// Where it is on the field map, from 0 to 1. onMap false takes it off.
		MapX  *float64 `json:"mapX"`
		MapY  *float64 `json:"mapY"`
		OnMap *bool    `json:"onMap"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	id := r.PathValue("id")
	manager := web.arena.Devices
	var errs []error
	if request.Name != nil {
		errs = append(errs, manager.SetName(id, strings.TrimSpace(*request.Name)))
	}
	if request.Place != nil {
		errs = append(errs, manager.SetPlace(id, strings.TrimSpace(*request.Place)))
	}
	if request.Notes != nil {
		errs = append(errs, manager.SetNotes(id, *request.Notes))
	}
	if request.Required != nil {
		errs = append(errs, manager.SetRequired(id, *request.Required))
	}
	if request.OnMap != nil && !*request.OnMap {
		errs = append(errs, manager.SetMapPosition(id, nil, nil))
	} else if request.MapX != nil || request.MapY != nil {
		errs = append(errs, manager.SetMapPosition(id, request.MapX, request.MapY))
	}
	web.writeApiDevice(w, id, errors.Join(errs...))
}

// Takes a device's jobs away and forgets it.
func (web *Web) apiDeviceDeleteHandler(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := web.arena.RemoveDevice(id); err != nil {
		web.writeApiDevice(w, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func channelRefOf(r *http.Request) device.ChannelRef {
	return device.ChannelRef{Device: r.PathValue("id"), Channel: r.PathValue("channel")}
}

// Lists the jobs a channel can have in the active game, with the questions each asks.
func (web *Web) apiDeviceJobsHandler(w http.ResponseWriter, r *http.Request) {
	ref := channelRefOf(r)
	jobs, err := web.arena.Devices.JobsFor(ref)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"jobs": jobs})
}

// Gives a channel a job, in place of the one it has.
func (web *Web) apiDeviceJobSetHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Job     string            `json:"job"`
		Answers device.JobAnswers `json:"answers"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	ref := channelRefOf(r)
	web.writeApiDevice(w, ref.Device, web.arena.SetDeviceJob(ref, request.Job, request.Answers))
}

// Takes a channel's job away.
func (web *Web) apiDeviceJobClearHandler(w http.ResponseWriter, r *http.Request) {
	ref := channelRefOf(r)
	web.writeApiDevice(w, ref.Device, web.arena.ClearDeviceJob(ref))
}

// Makes an output show itself for a few seconds.
func (web *Web) apiDeviceShowHandler(w http.ResponseWriter, r *http.Request) {
	ref := channelRefOf(r)
	web.writeApiDevice(w, ref.Device, web.arena.Devices.ShowOutput(ref))
}

// Moves a moving part while a person holds its button. The request has to be repeated for as long as it is held.
func (web *Web) apiDeviceMoveHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Level float64 `json:"level"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	ref := channelRefOf(r)
	goesOn := request.Level <= 0 || slices.ContainsFunc(web.arena.Devices.MovingParts(),
		func(part device.MovingPartStatus) bool {
			return part.Held && part.Device == ref.Device && part.Channel == ref.Channel
		})
	err := web.arena.Devices.HoldMoving(ref, request.Level)
	if goesOn {
		web.notAudited(r) // The activity log has the press already: this one comes four times a second.
	} else {
		web.audit(r, "devices.move", ref.String(), err)
	}
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Stores what a person found when they checked a channel.
func (web *Web) apiDeviceCheckedHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Ok bool `json:"ok"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	ref := channelRefOf(r)
	web.writeApiDevice(w, ref.Device, web.arena.Devices.ReportCheck(ref, request.Ok))
}

// deviceSelection names devices; none means all of them that can be checked.
type deviceSelection struct {
	Devices []string `json:"devices"`
}

// Starts checking devices by hand: until it ends, their buttons do nothing to the field, except for stops.
func (web *Web) apiDeviceCheckStartHandler(w http.ResponseWriter, r *http.Request) {
	var request deviceSelection
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	if len(request.Devices) == 0 {
		for _, info := range web.arena.Devices.Devices() {
			if info.State == model.DeviceApproved && !info.BuiltIn && info.Manifest != nil {
				request.Devices = append(request.Devices, info.ID)
			}
		}
	}
	if err := web.arena.Devices.StartCheck(request.Devices); err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	slices.Sort(request.Devices)
	writeJson(w, http.StatusOK, request)
}

// Ends every check that is going on.
func (web *Web) apiDeviceCheckEndHandler(w http.ResponseWriter, r *http.Request) {
	web.arena.Devices.EndCheck(nil)
	w.WriteHeader(http.StatusNoContent)
}

// Gives a device the jobs of another one, if asked for those of the other side of the field.
func (web *Web) apiDeviceCopyHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		From   string `json:"from"`
		Mirror bool   `json:"mirror"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	id := r.PathValue("id")
	copied, err := web.arena.CopyDeviceJobs(request.From, id, request.Mirror)
	if err == nil && len(copied) == 0 {
		err = fmt.Errorf("there was nothing to copy: the other device has no jobs that this one can do")
	}
	web.writeApiDevice(w, id, err)
}

// Says which channel of a new device would take over from which one of the old device.
func (web *Web) apiDeviceReplacementHandler(w http.ResponseWriter, r *http.Request) {
	swaps, err := web.arena.PlanDeviceReplacement(r.PathValue("id"), r.PathValue("new"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"channels": swaps})
}

// Lets a new device take over from an old one, which is then forgotten.
func (web *Web) apiDeviceReplaceHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Channels map[string]string `json:"channels"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	id := r.PathValue("new")
	web.writeApiDevice(w, id, web.arena.ReplaceDevice(r.PathValue("id"), id, request.Channels))
}
