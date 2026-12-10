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
