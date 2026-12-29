// The arena's side of the check of the robot: what the field itself knows of the robot's link, and the news of the check.
// Package robotcheck judges. Nothing of the arena goes by it.

package field

import (
	"github.com/DavidMasin/galaxia-fms/robotcheck"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"time"
)

const (
	askRadioEvery = 3 * time.Second
	// checkWindow is how much of the connection a check goes by, unless it was measured just now.
	checkWindow = time.Minute
)

// CheckRobot says what is wrong with the robot. It needs no lock of the arena, and only reads.
func (arena *Arena) CheckRobot() robotcheck.Result {
	return robotcheck.Judge(arena.Robot.Facts(checkWindow), time.Now())
}

// watchRobotLink tells the robot's recorder what the field's radio and a driver station say of the robot's link.
func (arena *Arena) watchRobotLink() {
	asked := time.Time{}
	for ; ; time.Sleep(time.Second) {
		team := arena.Robot.Team()
		station, radio := arena.robotStation(team)
		arena.Robot.SetStation(station)
		if time.Since(asked) < askRadioEvery {
			continue
		}
		asked = time.Now()
		if arena.AskRobotRadio != nil && team > 0 {
			if told, err := arena.AskRobotRadio(team); err == nil {
				radio = told
			}
		}
		arena.Robot.SetRadio(radio)
	}
}

// robotStation is what the arena knows of a team's robot when it is on the field in FMS mode.
func (arena *Arena) robotStation(team int) (*robotdata.Station, *robotdata.Radio) {
	arena.Lock()
	defer arena.Unlock()
	if team == 0 || arena.EventSettings.DriverStationsInControl {
		return nil, nil
	}
	for _, station := range arena.AllianceStations {
		if station.Team == nil || station.Team.Id != team {
			continue
		}
		told := &robotdata.Station{EStop: station.EStop}
		if station.DsConn != nil {
			told.Linked, told.Lost = station.DsConn.RobotLinked, station.DsConn.MissedPacketCount
		}
		wifi := station.WifiStatus
		if !arena.EventSettings.NetworkSecurityEnabled || wifi.TeamId != team {
			return told, nil
		}
		return told, &robotdata.Radio{Linked: wifi.RadioLinked, SignalDb: wifi.SignalNoiseRatio, RxMbps: wifi.RxRate,
			TxMbps: wifi.TxRate, UsedMbps: wifi.MBits}
	}
	return nil, nil
}

// watchRobotCheck puts it on the bus when a line of the check changes for good. It comes from what the robot says of
// itself: news for people, and never proof of anything.
func (arena *Arena) watchRobotCheck() {
	var watcher robotcheck.Watcher
	for ; ; time.Sleep(time.Second) {
		result := arena.CheckRobot()
		for _, change := range watcher.Look(result) {
			arena.Bus.Publish("robot.check", map[string]any{
				"team": result.Team, "id": change.Id, "name": change.Name, "state": string(change.State),
				"was": string(change.Was), "words": change.Words, "fix": change.Fix,
			})
		}
	}
}
