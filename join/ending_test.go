package join

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTheWarningIsPassedOn(t *testing.T) {
	computer, field, _ := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	until := time.Now().Add(10 * time.Minute).UTC().Truncate(time.Second)
	field.answer.Until = &until
	field.answer.Ending = &Ending{At: until, Latest: until.Add(time.Hour), Text: "It ends."}
	require.Equal(t, "It ends.", computer.step(t.Context()).Ending.Text)
	assert.Nil(t, field.last().EndSeen, "nobody saw it yet")

	page := computer.Page()
	say := func(origin, body string) int {
		request := httptest.NewRequest("POST", "http://"+PageAddress+"/api/end-seen", strings.NewReader(body))
		request.Header.Set("Origin", origin)
		recorder := httptest.NewRecorder()
		page.ServeHTTP(recorder, request)
		return recorder.Code
	}
	shown := `{"at":"` + until.Format(time.RFC3339) + `"}`
	assert.Equal(t, http.StatusForbidden, say("http://evil.example", shown))
	assert.Equal(t, http.StatusOK, say("http://"+PageAddress, `{"at":"2020-01-01T00:00:00Z"}`))
	assert.Equal(t, http.StatusBadRequest, say("http://"+PageAddress, `{`))
	computer.step(t.Context())
	assert.Nil(t, field.last().EndSeen, "another end than the one there is")
	assert.Equal(t, http.StatusOK, say("http://"+PageAddress, shown))
	computer.step(t.Context())
	require.NotNil(t, field.last().EndSeen)
	assert.True(t, until.Equal(*field.last().EndSeen))
}

func TestAskingForMoreTime(t *testing.T) {
	computer, field, _ := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	computer.AskAgain()
	computer.step(t.Context())
	assert.Nil(t, field.last().More, "there is no end to ask past")
	until := time.Now().Add(10 * time.Minute).UTC().Truncate(time.Second)
	field.answer.Ending = &Ending{At: until, Latest: until}
	assert.Equal(t, "can", computer.step(t.Context()).More)
	computer.AskAgain()
	computer.step(t.Context())
	require.NotNil(t, field.last().More)
	assert.True(t, until.Equal(*field.last().More))
	field.answer.Ending.Asked = true
	assert.Equal(t, "asked", computer.step(t.Context()).More)
	field.answer.Ending = nil
	assert.Empty(t, computer.step(t.Context()).More)
}

// The field app may be closed at that very moment: a robot that drives is not cut off then either.
func TestTheRobotStaysPastTheEndWhileTheFieldIsQuiet(t *testing.T) {
	computer, field, _ := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	until := time.Now().Add(-time.Minute)
	field.answer.Until = &until
	field.answer.Ending = &Ending{At: until, Latest: time.Now().Add(time.Minute), Over: true}
	require.Equal(t, givenIp, computer.step(t.Context()).Address)
	field.broken = true
	assert.Equal(t, givenIp, computer.step(t.Context()).Address)
	assert.NotNil(t, computer.Status().Ending)

	field.broken = false
	field.answer.Ending.Latest = time.Now().Add(-time.Second)
	require.Equal(t, givenIp, computer.step(t.Context()).Address, "the field decides while it answers")
	field.broken = true
	assert.Empty(t, computer.step(t.Context()).Address)
}
