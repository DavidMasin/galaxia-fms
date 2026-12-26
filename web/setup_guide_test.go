package web

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/url"
	"strings"
	"testing"
)

func (web *Web) guideStates(t *testing.T) string {
	t.Helper()
	guide, err := web.setupGuide()
	require.Nil(t, err)
	var states []string
	for _, step := range guide.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, " ")
}

func TestSetupGuideFromAnEmptyField(t *testing.T) {
	web, _ := setupAutomationWeb(t)
	require.Nil(t, web.arena.Devices.Delete("box"))
	assert.Equal(t, "open open open open open open", web.guideStates(t))
	assert.Contains(t, web.requestAtField("GET", "/", "").Body.String(), "set up the whole field step by step")

	// Another device cannot name the field, and is told where to do it.
	body := web.getHttpResponse("/setup/guide").Body.String()
	assert.Contains(t, body, "only its own computer can do this")
	assert.NotContains(t, body, web.setupCode)
	assert.Equal(t, 403, web.postHttpResponse("/setup/guide/name", "name=Mine").Code)

	// The usual name can be kept, and a bad one is refused on the guide.
	recorder := web.requestAtField("POST", "/setup/guide/name", "name=")
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "1 to 40 characters")
	name := url.QueryEscape(model.DefaultFieldName)
	assert.Equal(t, 303, web.requestAtField("POST", "/setup/guide/name", "name="+name).Code)
	assert.Equal(t, "done open open open open open", web.guideStates(t))
	assert.Equal(t, 303, web.requestAtField("POST", "/setup/guide/name", "name=Hall+%3Cb%3E").Code)
	body = web.requestAtField("GET", "/setup/guide", "").Body.String()
	assert.Contains(t, body, "Hall &lt;b&gt;")
	assert.NotContains(t, body, "Hall <b>")

	// The owner's account is made by the Accounts page's own handler, which comes back to the guide, also with an error.
	recorder = web.requestAtField("POST", "/setup/users", "from=guide&username=anna&password=short")
	assert.Equal(t, 400, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Set up this field")
	recorder = web.requestAtField("POST", "/setup/users", "from=guide&username=anna&password=password-of-anna&sign_in=on")
	require.Equal(t, 303, recorder.Code)
	assert.True(t, strings.HasPrefix(recorder.Header().Get("Location"), "/setup/guide?message="))
	cookie := map[string]string{"Cookie": strings.Split(recorder.Header().Get("Set-Cookie"), ";")[0]}
	assert.Equal(t, "done done open open open open", web.guideStates(t))
	assert.Equal(t, "Hall <b>", web.fieldInfo().Name)

	// From now on it needs a login.
	assert.Equal(t, 307, web.getHttpResponse("/setup/guide").Code)
	assert.NotContains(t, web.getHttpResponse("/").Body.String(), "/setup/guide\">Go on")
	assert.Equal(t, 307, web.request("POST", "/setup/guide/change", `{"hidden":true}`,
		map[string]string{"Content-Type": "application/json"}).Code)
	body = web.request("GET", "/setup/guide", "", cookie).Body.String()
	assert.Contains(t, body, "galaxia://join?")
	assert.Contains(t, web.request("GET", "/", "", cookie).Body.String(), "2 of 6 steps done")

	// A browser's login is not a phone.
	_, err := web.arena.Database.NewUserSession(&model.UserSession{Username: "anna", App: true, Device: "Phone"})
	require.Nil(t, err)
	assert.Equal(t, "done done done open open open", web.guideStates(t))
}

func TestSetupGuideDevicesAndAutomations(t *testing.T) {
	web, _ := setupAutomationWeb(t)
	assert.Equal(t, "open open open done open open", web.guideStates(t))

	// It offers what fits the box, and never its motor.
	suggestions := web.guideSuggestions()
	require.NotEmpty(t, suggestions)
	for _, suggestion := range suggestions {
		assert.Equal(t, "Box", suggestion.Device)
		assert.NotContains(t, suggestion.Link, "motor")
	}
	link, err := url.Parse(suggestions[0].Link)
	require.Nil(t, err)
	answers := map[string]string{"alliance": "red"}
	for id, values := range link.Query() {
		answers[id] = values[0]
	}
	code, answer := web.postJson(t, "/setup/automation/templates/"+answers["add"],
		map[string]any{"answers": answers}, nil)
	require.Equal(t, 200, code, answer)
	assert.Equal(t, "open open open done done open", web.guideStates(t))
}

func TestSetupGuideLeavingStepsOut(t *testing.T) {
	web := setupTestWeb(t)
	offered := func() bool {
		return strings.Contains(web.getHttpResponse("/").Body.String(), "set up the whole field step by step")
	}
	next := func(body any) string {
		code, _ := web.postJson(t, "/setup/guide/change", body, nil)
		require.Equal(t, 200, code)
		var guide setupGuide
		require.Nil(t, json.Unmarshal(web.getHttpResponse("/setup/guide/state").Body.Bytes(), &guide))
		if step := guide.Next(); step != nil {
			return step.Id
		}
		return ""
	}
	require.Nil(t, web.arena.Database.ChangeSetupGuide(func(guide *model.SetupGuide) { guide.Named = true }))
	assert.Equal(t, "app", next(map[string]any{"step": "owner", "skip": true}))
	assert.Equal(t, "owner", next(map[string]any{"step": "owner", "skip": false}))
	for _, step := range []string{"owner", "app", "device", "automation"} {
		next(map[string]any{"step": step, "skip": true})
	}
	assert.Equal(t, "", next(map[string]any{"step": "rehearsal", "skip": true}))
	assert.Contains(t, web.getHttpResponse("/setup/guide").Body.String(), "is set up.")
	assert.False(t, offered())

	code, _ := web.postJson(t, "/setup/guide/change", map[string]any{"step": "name", "skip": true}, nil)
	assert.Equal(t, 400, code)
	next(map[string]any{"step": "app", "skip": false})
	assert.True(t, offered())
	next(map[string]any{"hidden": true})
	assert.False(t, offered())
}
