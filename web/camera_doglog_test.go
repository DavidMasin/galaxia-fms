package web

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestTheCamerasTellOfDoglog(t *testing.T) {
	web := setupTestWeb(t)
	report := `{"computer":"GALAXIA","cameras":[{"name":"left","live":true}],
		"doglog":{"connected":true,"storage":"films","waiting":2,"problem":"DogLog does not answer."},"recordings":[
		{"id":"a","doglog":{"state":"registered","run":"galaxia-a","link":"https://doglog.studio/runs/0123456789abcdefghij"}},
		{"id":"b","doglog":{"state":"problem","problem":"` + strings.Repeat("x", 1000) + `"}},
		{"id":"c","doglog":{"state":"something new"}},
		{"id":"d"}]}`
	require.Equal(t, 204, reportCameras(t, web, report))
	view := seeCameras(t, web)
	receiver := view.Receivers[0]
	assert.Equal(t, &reportedDoglog{Connected: true, Storage: "films", Waiting: 2, Problem: "DogLog does not answer."},
		receiver.Doglog)
	assert.Empty(t, view.Problems, "no match waits for DogLog, so it is no fault of the cameras")
	assert.Equal(t, &reportedRun{State: "registered", Run: "galaxia-a",
		Link: "https://doglog.studio/runs/0123456789abcdefghij"}, receiver.Recordings[0].Doglog)
	assert.Len(t, receiver.Recordings[1].Doglog.Problem, maxReportedText)
	assert.Nil(t, receiver.Recordings[2].Doglog)
	assert.Nil(t, receiver.Recordings[3].Doglog)

	// The camera program of before says nothing about it, and neither does the FMS.
	require.Equal(t, 204, reportCameras(t, web, `{"cameras":[],"recordings":[{"id":"a"}]}`))
	assert.NotContains(t, web.getHttpResponse("/api/v1/cameras").Body.String(), "doglog")
}

func TestOnlyLinksToStudioAreShown(t *testing.T) {
	assert.True(t, opensStudio("https://doglog.studio/runs/0123456789abcdefghij"))
	for _, link := range []string{"", "javascript:alert(1)", "http://doglog.studio/runs/a", "https://doglog.studio.evil.com/",
		"https://doglog.studio@evil.com/", "https://me@doglog.studio/", "//doglog.studio/runs/a",
		"https://doglog.studio/cloud?invite=0123456789abcdefghij",
		"https://doglog.studio/runs/0123456789abcdefghij/../../cloud", "https://doglog.studio/runs/0123456789abcdefghij\n"} {
		assert.False(t, opensStudio(link), link)
	}
}
