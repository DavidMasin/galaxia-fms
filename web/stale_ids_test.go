package web

import (
	"testing"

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
	assert.Equal(t, 500, recorder.Code)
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
	} {
		recorder := web.getHttpResponse(path)
		assert.Equal(t, status, recorder.Code, path)
		assert.NotContains(t, recorder.Body.String(), "Internal server error", path)
	}
}
