package web

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestDriverStationControl(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/setup/field/driver_station_control")
	assert.Equal(t, 200, recorder.Code)
	assert.JSONEq(t, `{"enabled":false}`, recorder.Body.String())

	recorder = web.postHttpResponse("/setup/field/driver_station_control", `{"enabled":true}`)
	assert.Equal(t, 200, recorder.Code)
	assert.True(t, web.arena.EventSettings.DriverStationsInControl)
	settings, _ := web.arena.Database.GetEventSettings()
	assert.True(t, settings.DriverStationsInControl)
	assert.Contains(t, web.getHttpResponse("/match_play").Body.String(), "Driver stations are in control.")

	recorder = web.postHttpResponse("/setup/field/driver_station_control", `nonsense`)
	assert.Equal(t, 400, recorder.Code)
	recorder = web.postHttpResponse("/setup/field/driver_station_control", `{"enabled":false}`)
	assert.Equal(t, 200, recorder.Code)
	assert.False(t, web.arena.EventSettings.DriverStationsInControl)
}
