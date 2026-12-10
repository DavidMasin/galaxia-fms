package web

import (
	"testing"

	"github.com/DavidMasin/galaxia-fms/model"

	"github.com/stretchr/testify/assert"
)

// A page left open while something on it was deleted (the schedule made again, a slide deleted from another browser)
// sends ids that are gone. Each is answered with what happened, not a crash.
func TestPagesWithIdsThatAreGone(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.postHttpResponse("/setup/breaks", "id=9999&description=Lunch")
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "There is no scheduled break 9999 any more; reload the page.")

	recorder = web.postHttpResponse("/setup/sponsor_slides", "action=delete&id=9999")
	assert.Equal(t, 303, recorder.Code)

	recorder = web.postHttpResponse("/setup/sponsor_slides", "action=reorderUp&id=9999")
	assert.Equal(t, 404, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "there is no sponsor slide 9999 any more")

	assert.EqualError(t, web.reorderLowerThird(9999, true), "there is no lower third 9999 any more; reload the page")
}

// A page asked for with a name or number that is not there is answered 404 (or 400 when the number does not read),
// not as a server error, and the log is not filled with errors the server did not make.
func TestRequestsForThingsThatAreNotThere(t *testing.T) {
	web := setupTestWeb(t)

	for path, status := range map[string]int{
		"/api/matches/bogus":          404,
		"/reports/csv/schedule/bogus": 404,
		"/reports/pdf/schedule/bogus": 404,
		"/match_review/12345/edit":    404,
		"/match_review/abc/edit":      400,
		"/panels/scoring/bogus":       404,
		"/api/teams/abc/avatar":       400,
	} {
		recorder := web.getHttpResponse(path)
		assert.Equal(t, status, recorder.Code, path)
		assert.NotContains(t, recorder.Body.String(), "Internal server error", path)
	}
}

// A form that sends something the server cannot read is the request's fault, answered 400 (or 404 for an award that
// is gone), not 500.
func TestFormsThatCannotBeReadAreNotServerErrors(t *testing.T) {
	web := setupTestWeb(t)
	assert.Nil(t, web.arena.Database.CreateMatch(&model.Match{Type: model.Practice, ShortName: "P1"}))
	for path, body := range map[string]string{
		"/setup/awards":        "action=save&awardName=Spirit&tbaTypeEnum=many",
		"/match_review/1/edit": "stateJson=not+json",
	} {
		recorder := web.postHttpResponse(path, body)
		assert.Equal(t, 400, recorder.Code, path)
		assert.NotContains(t, recorder.Body.String(), "Internal server error", path)
	}
	recorder := web.postHttpResponse("/setup/awards", "action=delete&id=9999")
	assert.Equal(t, 404, recorder.Code)
}
