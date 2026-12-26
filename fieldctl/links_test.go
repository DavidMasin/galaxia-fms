package fieldctl

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestLinkStates(t *testing.T) {
	all := links{}
	start := time.Now()
	link := all.get("radio", "radio", "Field radio", "10.0.100.2", "This app")
	assert.Equal(t, LinkOff, link.State)

	link.report(errors.New("no answer"), true, start)
	link.report(errors.New("no answer"), true, start.Add(3*time.Second))
	assert.Equal(t, LinkTrying, link.State)
	assert.Equal(t, 2, link.Attempts)
	assert.Equal(t, start, link.Since, "still trying since the first failure")

	link.report(nil, true, start.Add(6*time.Second))
	assert.Equal(t, LinkConnected, link.State)
	assert.Equal(t, 0, link.Attempts)
	assert.Empty(t, link.Error)

	link.report(errors.New("no answer"), true, start.Add(9*time.Second))
	assert.Equal(t, LinkLost, link.State, "it answered before")
	assert.Equal(t, start.Add(9*time.Second), link.Since)

	link.off("not wanted", start.Add(12*time.Second))
	link.report(errors.New("no answer"), false, start.Add(15*time.Second))
	assert.Equal(t, LinkTrying, link.State, "off starts afresh")
	assert.Equal(t, 0, link.Attempts, "only this app's own tries are counted")
}

func TestRobotStages(t *testing.T) {
	stages, err := robotStages(StationHealth{Team: 1690})
	assert.ErrorContains(t, err, "1690's driver station")
	assert.Equal(t, []LinkStage{{"Driver station", "trying"}, {"Robot radio", "waiting"}, {"Robot code", "waiting"}},
		stages)

	stages, err = robotStages(StationHealth{Team: 1690, DriverStation: true})
	assert.ErrorContains(t, err, "robot radio")
	assert.Equal(t, "ok", stages[0].State)
	assert.Equal(t, "trying", stages[1].State)

	stages, err = robotStages(StationHealth{Team: 1690, DriverStation: true, RadioLinked: true})
	assert.ErrorContains(t, err, "robot code")
	assert.Equal(t, "trying", stages[2].State)

	_, err = robotStages(StationHealth{Team: 1690, DriverStation: true, RadioLinked: true, RobotLinked: true})
	assert.NoError(t, err)

	// A robot switched on before its driver station: its radio is linked, and shown so.
	stages, err = robotStages(StationHealth{Team: 1690, RadioLinked: true})
	assert.ErrorContains(t, err, "1690's driver station")
	assert.Equal(t, []LinkStage{{"Driver station", "trying"}, {"Robot radio", "ok"}, {"Robot code", "waiting"}},
		stages)
}

func linkOf(state FieldState, id string) *Link {
	for _, link := range state.Links {
		if link.Id == id {
			return &link
		}
	}
	return nil
}

func TestLinksInFmsMode(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	ctx := context.Background()
	assert.NoError(t, hardware.StartFms(ctx))
	controller.Refresh(ctx)
	controller.refreshHealth(ctx)
	state := controller.State()

	assert.Equal(t, LinkConnected, linkOf(state, "radio").State)
	assert.Equal(t, LinkConnected, linkOf(state, "fms").State)
	if !assert.NotNil(t, linkOf(state, "robot-R1")) {
		return
	}
	assert.Equal(t, LinkConnected, linkOf(state, "robot-R1").State)
	robot := linkOf(state, "robot-B2")
	if assert.NotNil(t, robot) {
		assert.Equal(t, LinkTrying, robot.State)
		assert.Equal(t, "Robot 1690", robot.Name)
		assert.Equal(t, "trying", robot.Stages[1].State)
	}
	assert.Nil(t, linkOf(state, "robot-R2"), "no team there")
	assert.Equal(t, LinkConnected, linkOf(state, "device:esp32-123456").State)
	assert.Equal(t, LinkTrying, linkOf(state, "device:esp32-654321").State)
	assert.Equal(t, "radio", state.Links[0].Id, "the field's own pieces first")

	// The map tells the profile where each team plays, which the app keeps for every profile.
	defer controller.Profile.SetTeamStations(map[int]string{})
	networkMap := controller.RefreshNetwork(ctx)
	for _, node := range networkMap.Nodes {
		if node.Id == "robot-B2" {
			assert.Equal(t, LinkTrying, node.Link.State)
		}
	}
}

func TestLinksInNormalMode(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	ctx := context.Background()
	controller.Refresh(ctx)
	state := controller.State()

	assert.Equal(t, LinkOff, linkOf(state, "fms").State, "normal mode stops Galaxia")
	robot := linkOf(state, "robot-team")
	if assert.NotNil(t, robot) {
		assert.Equal(t, LinkTrying, robot.State)
		assert.Contains(t, robot.Error, "5987")
	}
	assert.Nil(t, linkOf(state, "robot-R1"), "no stations without Galaxia")
}

func TestNoStationRobotsInNormalModeWithGalaxiaLeftRunning(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	ctx := context.Background()
	assert.NoError(t, hardware.StartFms(ctx))
	controller.Refresh(ctx)
	controller.refreshHealth(ctx)
	state := controller.State()

	assert.Equal(t, "normal", state.Mode)
	assert.Nil(t, linkOf(state, "robot-R1"), "the robot links to the field radio, not to Galaxia's stations")
	assert.Nil(t, linkOf(state, "robot-B2"))
	assert.NotNil(t, linkOf(state, "robot-team"))
	assert.Empty(t, state.Health)
	assert.Equal(t, LinkConnected, linkOf(state, "device:esp32-123456").State, "devices still use Galaxia")
}

func TestSwitchLink(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	controller.Profile.Switch.Driver, controller.Profile.Switch.Address = "hp1700", "10.0.100.3"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go controller.watchSwitch(ctx)
	assert.Eventually(t, func() bool {
		link := linkOf(controller.State(), "switch")
		return link != nil && link.State == LinkConnected
	}, 2*time.Second, 10*time.Millisecond)
}

func TestRobotsFollowTheirRadioWhileDriverStationsAreInControl(t *testing.T) {
	controller, hardware := simulatedController(t, "fms-ds")
	ctx := context.Background()
	assert.NoError(t, hardware.StartFms(ctx))
	assert.NoError(t, hardware.SetDriverStationControl(ctx, true))
	controller.Refresh(ctx)
	controller.refreshHealth(ctx)
	state := controller.State()

	assert.Equal(t, "fms-ds", state.Mode)
	// Galaxia turns the driver stations away on purpose and goes by each robot's radio, and so does the app.
	robot := linkOf(state, "robot-R1")
	if assert.NotNil(t, robot) {
		assert.Equal(t, LinkConnected, robot.State, "its radio is linked to the field radio")
		assert.Contains(t, robot.Detail, "Driver Station shows")
	}
	robot = linkOf(state, "robot-B2")
	if assert.NotNil(t, robot) {
		assert.Equal(t, LinkTrying, robot.State, "its radio has not linked")
		assert.Contains(t, robot.Error, "driver stations in control")
	}
}

func TestStationsInUseKeepsADriverStationThatReachedGalaxiaInNormalMode(t *testing.T) {
	health := []StationHealth{{Station: "R1", Team: 5987, DriverStation: true}, {Station: "B2", Team: 1690}}
	profile := DefaultProfile()
	assert.Equal(t, health, stationsInUse(profile.Modes["fms"], health))
	assert.Equal(t, health, stationsInUse(nil, health))
	assert.Equal(t, health[:1], stationsInUse(profile.Modes["normal"], health),
		"a driver station Galaxia controls stays; a team that will never connect goes")
}

func TestCamerasAreFollowed(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	report := func(text string) map[string]Link {
		clients := &FmsClients{}
		assert.Nil(t, json.Unmarshal([]byte(`{"cameras": {"receivers": [`+text+`]}}`), clients))
		controller.trackCameras(clients)
		links := map[string]Link{}
		controller.mutex.Lock()
		defer controller.mutex.Unlock()
		for _, link := range controller.linksLocked() {
			links[link.Id] = *link
		}
		return links
	}
	links := report(`{"address": "10.0.100.20", "computer": "GALAXIA", "live": true, "recording": true, "cameras": [
		{"name": "pi", "label": "Bench", "from": "10.0.100.207", "live": true, "width": 1280, "height": 720},
		{"name": "spare", "live": false, "state": "off"}]}`)
	assert.Equal(t, LinkConnected, links["cameras:10.0.100.20"].State)
	assert.Equal(t, "Recording.", links["cameras:10.0.100.20"].Detail)
	assert.Equal(t, "Camera Bench", links["camera:10.0.100.20:pi"].Name)
	assert.Equal(t, LinkConnected, links["camera:10.0.100.20:pi"].State)
	assert.Equal(t, LinkOff, links["camera:10.0.100.20:spare"].State)

	links = report(`{"address": "10.0.100.20", "live": true, "cameras": [
		{"name": "pi", "live": false, "problem": "It was unplugged."}]}`)
	assert.Equal(t, LinkLost, links["camera:10.0.100.20:pi"].State)
	assert.Equal(t, "It was unplugged.", links["camera:10.0.100.20:pi"].Error)
	assert.NotContains(t, links, "camera:10.0.100.20:spare")

	links = report(`{"address": "10.0.100.20", "live": false, "cameras": [{"name": "pi", "live": false}]}`)
	assert.Equal(t, LinkLost, links["cameras:10.0.100.20"].State)
	assert.Equal(t, LinkOff, links["camera:10.0.100.20:pi"].State)
	assert.NotContains(t, report(``), "cameras:10.0.100.20")
}
