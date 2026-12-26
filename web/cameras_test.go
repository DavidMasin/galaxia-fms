package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func reportCameras(t *testing.T, web *Web, body string) int {
	return web.request("POST", "/api/v1/cameras", body, map[string]string{"Content-Type": "application/json"}).Code
}

func seeCameras(t *testing.T, web *Web) (view camerasView) {
	recorder := web.getHttpResponse("/api/v1/cameras")
	require.Equal(t, 200, recorder.Code)
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &view))
	return view
}

func TestCameras(t *testing.T) {
	web := setupTestWeb(t)
	now := time.Now()
	web.cameras.now = func() time.Time { return now }
	assert.Empty(t, seeCameras(t, web).Receivers)

	assert.NotContains(t, web.getHttpResponse("/panels/referee").Body.String(), "markMoment")
	both := `{"computer":"GALAXIA","recorder":true,"recording":true,"cameras":[
		{"name":"field-pc","live":true,"from":"10.0.100.5"},{"name":"pi","label":"Bench","live":true},
		{"name":"spare","live":false,"state":"off"}],
		"recordings":[{"id":"a","kind":"match","match":"Practice 1","matchId":1}]}`
	assert.Equal(t, 204, reportCameras(t, web, both))
	view := seeCameras(t, web)
	assert.Equal(t, []int{2, 2}, []int{view.Live, view.Total})
	assert.True(t, view.Recording)
	assert.Empty(t, view.Problems)
	assert.True(t, view.Receivers[0].Here)
	assert.Contains(t, web.getHttpResponse("/panels/referee").Body.String(), "markMoment")

	// One goes away and comes back: it is said, and published once each way.
	since := web.arena.Bus.LastSeq()
	gone := strings.Replace(both, `"label":"Bench","live":true`, `"label":"Bench","live":false,"problem":"It was unplugged."`, 1)
	assert.Equal(t, 204, reportCameras(t, web, gone))
	assert.Equal(t, 204, reportCameras(t, web, gone))
	view = seeCameras(t, web)
	assert.Equal(t, []int{1, 2}, []int{view.Live, view.Total})
	assert.Equal(t, []string{"The camera Bench is off: It was unplugged."}, view.Problems)
	assert.Equal(t, 204, reportCameras(t, web, both))
	events, _ := web.arena.Bus.Since(since, []string{"camera"})
	require.Len(t, events, 2)
	assert.Equal(t, "camera.offline", events[0].Type)
	assert.Equal(t, cameraEvent{Camera: "pi", Label: "Bench", Problem: "It was unplugged."}, events[0].Data)
	assert.Equal(t, "camera.online", events[1].Type)

	// One that was moved, or whose video comes late, is live, but somebody has to know.
	moved := strings.Replace(both, `"label":"Bench"`, `"label":"Bench","warning":"It is late.","check":"It has moved."`, 1)
	assert.Equal(t, 204, reportCameras(t, web, moved))
	view = seeCameras(t, web)
	assert.Equal(t, 2, view.Live, "a late camera is there")
	assert.Equal(t, []string{"Check what the camera Bench sees: It has moved.", "The camera Bench: It is late."},
		view.Problems)
	assert.Equal(t, "It is late.", view.Receivers[0].Cameras[1].Warning)

	// One that fell far behind is there, but does not show the field now.
	behind := strings.Replace(gone, `"problem":"It was unplugged."`, `"state":"starting","problem":"Too late."`, 1)
	require.NotEqual(t, gone, behind)
	assert.Equal(t, 204, reportCameras(t, web, behind))
	assert.Equal(t, []string{"The camera Bench is not live now: Too late."}, seeCameras(t, web).Problems)

	// The computer that collects the pictures stops.
	now = now.Add(cameraReceiverSilent + time.Second)
	view = seeCameras(t, web)
	assert.Equal(t, []int{0, 2}, []int{view.Live, view.Total})
	assert.False(t, view.Recording)
	assert.Equal(t, []string{"The camera program on GALAXIA does not report any more."}, view.Problems)
	assert.Len(t, view.Receivers[0].Recordings, 1)
}

func TestTheCamerasComputerGoesSilent(t *testing.T) {
	now := time.Now()
	reports := &cameraReports{now: func() time.Time { return now }}
	report := func(missing string) cameraReport {
		cameras := []reportedCamera{{Name: "a", Live: true}, {Name: "b", Live: true}, {Name: "spare", State: cameraOff}}
		for i := range cameras {
			cameras[i].Live = cameras[i].Live && cameras[i].Name != missing
		}
		return cameraReport{Computer: "GALAXIA", Cameras: cameras}
	}
	names := func(events []cameraEvent) (result []string) {
		for _, event := range events {
			result = append(result, fmt.Sprint(event.Camera, " ", event.Live))
		}
		return result
	}
	_, _ = reports.take("x", report(""))
	events, _ := reports.take("x", report("b"))
	assert.Equal(t, []string{"b false"}, names(events))
	now = now.Add(cameraReceiverSilent - time.Second)
	assert.Empty(t, reports.fallSilent("x"))
	now = now.Add(time.Second)
	events = reports.fallSilent("x")
	assert.Equal(t, []string{"a false"}, names(events), "b was missing already, and the spare one is meant to be off")
	assert.Equal(t, "The camera program on GALAXIA does not report any more.", events[0].Problem)
	assert.Empty(t, reports.fallSilent("x"), "only once")

	// It is back, with one camera that did not come back with it.
	events, _ = reports.take("x", report("a"))
	assert.Equal(t, []string{"b true"}, names(events))
	events, _ = reports.take("x", report(""))
	assert.Equal(t, []string{"a true"}, names(events))
	assert.Empty(t, reports.fallSilent("unknown"))
}

func TestCameraReportsAreChecked(t *testing.T) {
	web := setupTestWeb(t)
	for name, body := range map[string]string{
		"not JSON":              `hello`,
		"a name that is a path": `{"cameras":[{"name":"../a"}]}`,
		"a name that is HTML":   `{"recordings":[{"cameras":["<img>"]}]}`,
		"too many cameras":      `{"cameras":[` + strings.Repeat(`{"name":"a"},`, 32) + `{"name":"a"}]}`,
		"too many recordings":   `{"recordings":[` + strings.Repeat(`{},`, 200) + `{}]}`,
		"too long":              `{"computer":"` + strings.Repeat("a", maxCameraReportBytes) + `"}`,
	} {
		assert.Equal(t, 400, reportCameras(t, web, body), name)
	}
	assert.Equal(t, 415, web.request("POST", "/api/v1/cameras", `{}`, map[string]string{"Content-Type": "text/plain"}).Code)
	assert.Equal(t, 204, reportCameras(t, web, `{"computer":"`+strings.Repeat("a", 1000)+`","cameras":[{"name":"a","from":"<b>"}]}`))
	view := seeCameras(t, web)
	assert.Len(t, view.Receivers[0].Computer, maxReportedText)
	assert.Empty(t, view.Receivers[0].Cameras[0].From)

	reports := &cameraReports{}
	for _, address := range []string{"a", "b", "c", "d", "d"} {
		_, err := reports.take(address, cameraReport{})
		assert.NoError(t, err)
	}
	_, err := reports.take("e", cameraReport{})
	assert.Error(t, err)

	// While logins are needed, a receiver needs a token, and the read-only role is enough.
	web.arena.EventSettings.AdminPassword = "the admin password"
	assert.Equal(t, 401, reportCameras(t, web, `{}`))
	_, token, err := web.arena.Database.CreateApiToken("Cameras", model.RoleReadOnly)
	require.NoError(t, err)
	headers := bearer(token)
	headers["Content-Type"] = "application/json"
	assert.Equal(t, 204, web.request("POST", "/api/v1/cameras", `{}`, headers).Code)
	assert.Equal(t, 307, web.getHttpResponse("/cameras").Code)
}

func TestCamerasPage(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.getHttpResponse("/cameras")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "/static/js/cameras.js")
	assert.Contains(t, web.getHttpResponse("/match_play").Body.String(), "data-cameras-badge")
}
