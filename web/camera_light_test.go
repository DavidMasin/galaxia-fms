package web

import (
	"github.com/DavidMasin/galaxia-fms/notices"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func lightReport(recording bool, problems ...cameraLightProblem) cameraReport {
	state := "ready"
	if len(problems) > 0 {
		state = "wrong"
	} else if recording {
		state = "recording"
	}
	return cameraReport{Computer: "galaxia-ds", Light: &cameraLight{State: state, Recording: recording, Cameras: 2, Expected: 3,
		Problems: problems}}
}

func TestNoticesOfFilms(t *testing.T) {
	test := newNoticeTest(t)
	reports := &cameraReports{}
	reports.now = func() time.Time { return test.now }
	black := cameraLightProblem{Code: "black", Camera: "left", Level: "warn", Short: "Left is black",
		Text: "Its picture is black.", Do: "Look for something over the lens."}
	enabled, silent := false, false
	pass := func(length time.Duration, report cameraReport) {
		test.look(length, func(now time.Time) {
			if !silent {
				_, err := reports.take("10.0.100.20", report)
				require.NoError(t, err)
			}
			test.films.look(test.noticeSources, reports.view(""), enabled, now)
		})
	}

	// At night the cameras are dark, and nobody has to know.
	pass(time.Hour, lightReport(false, black))
	assert.Nil(t, test.is("cameras.trouble"))

	enabled = true
	pass(2*filmTroubleFor, lightReport(true, black))
	notice := test.is("cameras.trouble")
	require.NotNil(t, notice)
	assert.Equal(t, "Left is black", notice.Title)
	assert.Equal(t, "Its picture is black. Look for something over the lens.", notice.Text)
	assert.Equal(t, notices.Warning, notice.Level)
	assert.Equal(t, "/cameras", notice.Page)
	pass(2*filmTroubleFor, lightReport(true))
	assert.Nil(t, test.is("cameras.trouble"))

	// DogLog can be told at any time, and disturbs nobody.
	pass(time.Minute, lightReport(false, cameraLightProblem{Code: "doglog", Level: "info", Text: "DogLog has not been reached."}))
	require.NotNil(t, test.is("cameras.later"))
	assert.Equal(t, notices.Info, test.is("cameras.later").Level)
	assert.Nil(t, test.is("cameras.trouble"))

	// A film with something missing is told until one is whole again.
	report := lightReport(false)
	report.Light.Saved = &cameraLightSaved{Id: "1", Text: "Saved: 14 s, 2 of 3 cameras. Right has no film"}
	pass(time.Minute, report)
	require.NotNil(t, test.is("cameras.saved"))
	pass(time.Minute, lightReport(false))
	assert.NotNil(t, test.is("cameras.saved"))
	report.Light.Saved = &cameraLightSaved{Id: "2", Text: "Saved: 9 s, 3 cameras", Whole: true}
	pass(time.Minute, report)
	assert.Nil(t, test.is("cameras.saved"))

	// The camera program is gone: only the FMS can say so.
	silent = true
	pass(cameraReceiverSilent+10*time.Second, cameraReport{})
	notice = test.is("cameras.silent")
	require.NotNil(t, notice)
	assert.Equal(t, notices.Problem, notice.Level)
	assert.Contains(t, notice.Text, "galaxia-ds")
	enabled = false
	pass(fieldInUseFor+time.Minute, cameraReport{})
	assert.Nil(t, test.is("cameras.silent"), "the evening is over")
}

func TestReportWithALightIsChecked(t *testing.T) {
	report := lightReport(false)
	for range 100 {
		report.Light.Problems = append(report.Light.Problems, cameraLightProblem{Code: "black", Camera: "<b>",
			Text: strings.Repeat("x", 5000)})
	}
	require.NoError(t, report.check())
	assert.Len(t, report.Light.Problems, mostLightProblems)
	assert.Empty(t, report.Light.Problems[0].Camera)
	assert.Len(t, report.Light.Problems[0].Text, maxReportedText)
	old := cameraReport{}
	require.NoError(t, old.check())
}

func TestWorkshopCameras(t *testing.T) {
	web := setupTestWeb(t)
	assert.Nil(t, web.workshopCameras())
	_, err := web.cameras.take("10.0.100.20", cameraReport{}) // From before the light.
	require.NoError(t, err)
	assert.Nil(t, web.workshopCameras())

	now := time.Now()
	web.cameras.now = func() time.Time { return now }
	_, err = web.cameras.take("10.0.100.20", lightReport(true,
		cameraLightProblem{Code: "black", Camera: "left", Level: "warn", Short: "Noa's camera is black", Text: "Noa"},
		cameraLightProblem{Code: "doglog", Level: "info", Text: "x"},
		cameraLightProblem{Code: "something new", Camera: "left", Level: "warn", Short: "Noa's camera", Text: "Noa"}))
	require.NoError(t, err)
	shown := web.workshopCameras()
	// Without what somebody calls the camera.
	assert.Equal(t, &workshopCameras{State: "wrong", Records: true, Cameras: 2, Expected: 3,
		Lines: []workshopLine{{"warn", "left shows nothing"}}}, shown)
	now = now.Add(time.Minute)
	shown = web.workshopCameras()
	assert.Equal(t, "silent", shown.State)
	assert.False(t, shown.Records)
}
