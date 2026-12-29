// The check of the robot and its connection over the evening: a part of the robot's API (api_robot.go) with the same
// rights. It reads and measures, and cannot enable, stop or change a robot.

package web

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/robotcheck"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"net/http"
	"sync"
	"time"
)

const measureFor = 3 * time.Second

// robotMeasuring lets everybody who asks at once share one measurement.
type robotMeasuring struct {
	mutex  sync.Mutex
	going  chan struct{} // Closed when the one that goes on is over.
	result robotcheck.Result
}

func (web *Web) addRobotCheckRoutes(mux *routeMux) {
	web.handleRobot(mux, "GET /api/v1/robot/check", (*Web).apiRobotCheckHandler, false)
	web.handleRobot(mux, "GET /api/v1/robot/connection", (*Web).apiRobotConnectionHandler, false)
}

func (web *Web) apiRobotCheckHandler(w http.ResponseWriter, r *http.Request, _ robotRequest) {
	if r.URL.Query().Get("measure") != "1" {
		writeJson(w, http.StatusOK, web.arena.CheckRobot())
		return
	}
	result, err := web.measureRobot(r.Context())
	if err != nil {
		return // Whoever asked has gone.
	}
	writeJson(w, http.StatusOK, result)
}

// measureRobot looks closely at the link for some seconds: it asks the robot for its time twenty times a second, which
// is less than a hundredth of what a driver station and a dashboard send. During a match it only looks.
func (web *Web) measureRobot(ctx context.Context) (robotcheck.Result, error) {
	var matchOn bool
	web.arena.Do(func() { matchOn = web.arena.MatchState == field.Countdown || web.arena.MatchState == field.InMatch })
	if matchOn {
		return web.arena.CheckRobot(), nil
	}
	measuring := &web.robotMeasuring
	measuring.mutex.Lock()
	going := measuring.going
	if going == nil {
		going = make(chan struct{})
		measuring.going = going
		// Not with this request's end: others may wait for it too.
		go func() {
			err := web.arena.Robot.Measure(context.Background(), measureFor)
			result := web.arena.CheckRobot()
			if err == nil {
				result = robotcheck.Judge(web.arena.Robot.Facts(measureFor), time.Now())
			}
			measuring.mutex.Lock()
			measuring.result, measuring.going = result, nil
			measuring.mutex.Unlock()
			close(going)
		}()
	}
	measuring.mutex.Unlock()
	select {
	case <-ctx.Done():
		return robotcheck.Result{}, ctx.Err()
	case <-going:
	}
	measuring.mutex.Lock()
	defer measuring.mutex.Unlock()
	return measuring.result, nil
}

func (web *Web) apiRobotConnectionHandler(w http.ResponseWriter, r *http.Request, _ robotRequest) {
	points := web.arena.Robot.Connection(time.Duration(queryNumber(r, "minutes", 240, 1440)) * time.Minute)
	writeJson(w, http.StatusOK, map[string]any{
		"now": time.Now().UTC(), "every": robotdata.PointLasts.Seconds(), "points": points, "words": robotcheck.Explain(points),
	})
}

var errNoRobotRadio = errors.New("the field's radio does not tell about this robot")

// askRobotRadio asks the field app what the field's radio says of a team's robot.
func askRobotRadio(team int) (*robotdata.Radio, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var links fieldctl.RobotLinks
	if err := askFieldApp(ctx, http.MethodGet, "/api/robot-link", nil, &links); err != nil {
		return nil, err
	}
	for _, link := range links.Links {
		if links.Reachable && link.Team == team {
			return &robotdata.Radio{Linked: link.Linked, SignalDb: link.SignalDb, RxMbps: link.RxMbps, TxMbps: link.TxMbps,
				UsedMbps: link.UsedMbps, At: links.Checked}, nil
		}
	}
	return nil, errNoRobotRadio
}
