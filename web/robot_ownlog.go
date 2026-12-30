// The logs that the robot's program writes on the robot itself: a part of the robot's API (api_robot.go) with the same
// rights. They are read, and nothing here can change what is on the robot.

package web

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"net/http"
	"os"
	"time"
)

const checkOwnLogsFor = 15 * time.Second

func (web *Web) addRobotOwnLogRoutes(mux *routeMux) {
	web.handleRobot(mux, "GET /api/v1/robot/own-logs", (*Web).apiOwnLogsHandler, false)
	web.handleRobot(mux, "PATCH /api/v1/robot/own-logs", (*Web).apiOwnLogsPatchHandler, true)
	web.handleRobot(mux, "POST /api/v1/robot/own-logs/check", (*Web).apiOwnLogsCheckHandler, true)
	web.handleRobot(mux, "GET /api/v1/robot/recordings/{id}/own.wpilog", (*Web).apiRecordingOwnLogHandler, false)
	web.handleRobot(mux, "POST /api/v1/robot/recordings/{id}/own-log", (*Web).apiRecordingFetchOwnLogHandler, false)
}

func (web *Web) apiOwnLogsHandler(w http.ResponseWriter, _ *http.Request, _ robotRequest) {
	writeJson(w, http.StatusOK, web.arena.Robot.OwnLogStatus())
}

func (web *Web) apiOwnLogsPatchHandler(w http.ResponseWriter, r *http.Request, _ robotRequest) {
	var change robotdata.OwnLogChange
	if !readApiJson(w, r, &change) {
		return
	}
	err := web.arena.Robot.ChangeOwnLogs(change)
	web.auditRobot(r, "robot.own_logs", "", err) // Without what was changed: a password may be among it.
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, web.arena.Robot.OwnLogStatus())
}

func (web *Web) apiOwnLogsCheckHandler(w http.ResponseWriter, r *http.Request, _ robotRequest) {
	ctx, cancel := context.WithTimeout(r.Context(), checkOwnLogsFor)
	defer cancel()
	err := web.arena.Robot.CheckOwnLogs(ctx)
	web.auditRobot(r, "robot.own_logs.check", "", err)
	if err != nil {
		writeJsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJson(w, http.StatusOK, web.arena.Robot.OwnLogStatus())
}

func (web *Web) apiRecordingOwnLogHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	path, err := web.arena.Robot.OwnLogPath(id)
	if err == nil {
		if _, statErr := os.Stat(path); statErr != nil {
			err = robotdata.ErrNoOwnLog
		}
	}
	if errors.Is(err, robotdata.ErrNoOwnLog) {
		writeJsonError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeRobotError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"robot-own-%s.wpilog\"", id))
	http.ServeFile(w, r, path)
}

func (web *Web) apiRecordingFetchOwnLogHandler(w http.ResponseWriter, r *http.Request, who robotRequest) {
	id, ok := web.recordingFor(w, r, who)
	if !ok {
		return
	}
	recording, err := web.arena.Robot.FetchOwnLog(id)
	web.auditRobot(r, "robot.own_logs.fetch", id, err)
	if err != nil {
		writeRobotError(w, err)
		return
	}
	writeJson(w, http.StatusOK, recording)
}
