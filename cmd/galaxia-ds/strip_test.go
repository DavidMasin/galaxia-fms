package main

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/assert"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func readJson(t *testing.T, text string, into any) {
	assert.Nil(t, json.Unmarshal([]byte(text), into))
}

// itemOf is the first item of a kind, or an empty one.
func itemOf(items []stripItem, kind string) stripItem {
	if i := slices.IndexFunc(items, func(item stripItem) bool { return item.Kind == kind }); i >= 0 {
		return items[i]
	}
	return stripItem{}
}

func stripAt(mode string) stripFacts {
	checks := readyFacts(mode)
	return stripFacts{now: time.Now(), checks: checks, team: checks.team(), deviceId: "ds-laptop"}
}

func TestStripRobot(t *testing.T) {
	said := func(text string) func(*stripFacts) {
		return func(facts *stripFacts) {
			facts.robot = &galaxiaRobot{}
			_ = json.Unmarshal([]byte(text), facts.robot)
		}
	}
	tests := []struct {
		name   string
		mode   string
		change func(facts *stripFacts)
		text   string
		level  string
	}{
		{"enabled", "normal", said(`{"team":5987,"connected":true,"enabled":true,"mode":"teleop"}`), "Enabled, driving", "on"},
		{"disabled", "normal", said(`{"team":5987,"connected":true,"enabled":false,"mode":"teleop"}`), "Disabled", "off"},
		{"E-stopped", "normal", said(`{"team":5987,"connected":true,"enabled":false,"eStop":true}`), "E-stopped", "bad"},
		{"a mode without a name", "normal", said(`{"team":5987,"connected":true,"enabled":true}`), "Enabled", "on"},
		{"quiet for a moment", "normal", said(`{"team":5987,"connected":true,"enabled":null}`), "On, may be enabled", "warn"},
		{"disabled a while ago", "normal", func(facts *stripFacts) {
			said(`{"team":5987,"connected":true,"enabled":false}`)(facts)
			facts.robotAge = 2 * time.Second
		}, "On, may be enabled", "warn"},
		{"a while ago, and this computer does not reach it", "normal", func(facts *stripFacts) {
			said(`{"team":5987,"connected":true,"enabled":false}`)(facts)
			facts.robotAge, facts.checks.robot = 2*time.Second, robotProbe{team: 5987}
		}, "On, may be enabled", "warn"},
		{"another team's robot", "normal", said(`{"team":1690,"connected":true,"enabled":false}`), "On, may be enabled", "warn"},
		{"what it said before it was lost", "normal", said(`{"team":5987,"connected":false,"enabled":false}`),
			"On, may be enabled", "warn"},
		{"Galaxia says nothing", "normal", func(*stripFacts) {}, "On, may be enabled", "warn"},
		{"linked to Galaxia", "fms", func(facts *stripFacts) { facts.checks.robot = robotProbe{} }, "On, may be enabled", "warn"},
		{"no code", "normal", func(facts *stripFacts) { facts.checks.robot.program = false }, "On, no code runs", "warn"},
		{"off", "normal", func(facts *stripFacts) { facts.checks.robot = robotProbe{team: 5987} }, "Does not answer", ""},
		{"no field", "normal", func(facts *stripFacts) { facts.checks.field = fieldView{Error: "gone"} }, "Field not found", "warn"},
		{"no team", "normal", func(facts *stripFacts) { facts.team = 0 }, "Not known", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			facts := stripAt(test.mode)
			test.change(&facts)
			item := stripItems(facts)[0]
			assert.Equal(t, "robot", item.Kind)
			assert.Equal(t, test.text, item.Text)
			assert.Equal(t, test.level, item.Level)
		})
	}
	facts := stripAt("normal")
	facts.robotClosed = true
	assert.Contains(t, stripItems(facts)[0].Title, "sign in only")
}

func TestStripBatteryAndCode(t *testing.T) {
	facts := stripAt("normal")
	assert.Zero(t, itemOf(stripItems(facts), "battery"))
	facts.robot = &galaxiaRobot{}
	readJson(t, `{"team":5987,"connected":true,"battery":10.84,
		"code":{"version":"3f2a1bc","branch":"arm","changed":true,"built":"2026-12-29 18:02"}}`, facts.robot)
	items := stripItems(facts)
	assert.Equal(t, "10.8 V, low", itemOf(items, "battery").Text)
	assert.Equal(t, "arm 3f2a1bc, changed", itemOf(items, "code").Text)
	assert.Contains(t, itemOf(items, "code").Title, "2026-12-29 18:02")

	// In FMS mode Galaxia hears the battery from the driver station too. No reading is not a flat battery.
	facts = stripAt("fms")
	assert.Zero(t, itemOf(stripItems(facts), "battery"))
	facts.checks.field.State.Health[0].Battery = 12.31
	assert.Equal(t, "12.3 V", itemOf(stripItems(facts), "battery").Text)
}

func TestStripPractice(t *testing.T) {
	facts := stripAt("normal")
	facts.practice, facts.practiceAt = &galaxiaPractice{State: "idle"}, facts.now
	assert.Zero(t, itemOf(stripItems(facts), "practice"))
	facts.practice = &galaxiaPractice{Active: true, State: "running", Phase: "Teleop", Driver: "Dana", RemainingSec: 83.4}
	facts.practiceAt = facts.now.Add(-2 * time.Second)
	item := itemOf(stripItems(facts), "practice")
	assert.Equal(t, "Teleop", item.Label)
	assert.Equal(t, "1:22, Dana", item.Text)
	facts.practice.State, facts.practice.RemainingSec = "ready", 150
	assert.Equal(t, "2:30, not started, Dana", itemOf(stripItems(facts), "practice").Text)
	facts.practice.State = "over"
	assert.Equal(t, "Run over, Dana", itemOf(stripItems(facts), "practice").Text)
	assert.Equal(t, "0:00", clock(-3))
}

func TestStripAccess(t *testing.T) {
	access := func(left time.Duration, more string) stripItem {
		facts := stripAt("normal")
		until := facts.now.Add(left)
		facts.reach = reachView{Join: &join.Status{State: join.In, Confirmed: true, Until: &until}, More: more}
		return itemOf(stripItems(facts), "access")
	}
	assert.Equal(t, "ends in 5 days", access(5*24*time.Hour+time.Minute, moreCan).Text)
	assert.False(t, access(5*24*time.Hour, moreCan).Ask, "nothing to act on yet")
	assert.Equal(t, "ends in 3 hours", access(3*time.Hour+time.Minute, "").Text)
	assert.False(t, access(3*time.Hour, "").Ask, "an older field cannot be asked")
	assert.Contains(t, access(3*time.Hour, "").Title, "ask whoever runs the field")
	soon := access(40*time.Minute+time.Second, moreCan)
	assert.Equal(t, stripItem{Kind: "access", Label: "Robot access", Text: "ends in 40 min", Level: "warn", Ask: true,
		Title: soon.Title}, soon)
	assert.Equal(t, "ends in 40 min, more is asked for", access(40*time.Minute+time.Second, moreAsked).Text)
	assert.Zero(t, access(-time.Minute, moreCan))

	// The field warns before the end, and lets a robot that may be driving go on for a while.
	facts := stripAt("normal")
	until := facts.now.Add(10*time.Minute + time.Second)
	facts.reach.Join = &join.Status{State: join.In, Confirmed: true, Until: &until}
	facts.reach.Ending = &reachEnding{At: until, Latest: until, Text: "Ten minutes left."}
	warned := itemOf(stripItems(facts), "access")
	assert.Equal(t, []any{"ends in 10 min", "Ten minutes left. For longer, ask whoever runs the field.", true}, []any{warned.Text, warned.Title, warned.Tell})
	until = facts.now.Add(-time.Minute)
	facts.reach.Ending = &reachEnding{At: until, Latest: time.Date(2026, 12, 29, 21, 40, 0, 0, time.Local), Over: true, Seen: true}
	over := itemOf(stripItems(facts), "access")
	assert.Equal(t, "is over. Disable the robot: it ends by 21:40", over.Text)
	assert.False(t, over.Tell)

	facts = stripAt("normal")
	facts.reach.Join = &join.Status{State: join.In, Confirmed: true}
	assert.Zero(t, itemOf(stripItems(facts), "access"), "a driver station has no end")
}

func TestStripSensors(t *testing.T) {
	facts := stripAt("normal")
	readJson(t, `[
		{"id":"scale","name":"Scale","state":"approved","online":true,"channels":[
			{"id":"load","name":"Load","dir":"in","type":"analog","unit":"kg","value":3.14159}]},
		{"id":"goal","name":"Goal","state":"approved","online":true,"channels":[
			{"id":"beam","name":"Beam","dir":"in","type":"digital","value":1},
			{"id":"gate","name":"Gate","dir":"in","type":"digital","value":0},
			{"id":"stop","name":"Stop","dir":"in","type":"digital","safety":true,"value":1},
			{"id":"lamp","name":"Lamp","dir":"out","type":"digital"}]},
		{"id":"far","name":"Far beam","state":"approved","online":false,"channels":[
			{"id":"beam","name":"Beam","dir":"in","type":"digital","value":1}]},
		{"id":"ds-other","name":"DS","state":"approved","online":true,"firmware":"galaxia-ds","channels":[
			{"id":"estop","name":"E-stop","dir":"in","type":"digital","value":0}]},
		{"id":"new","name":"New","state":"pending","online":true,"channels":[
			{"id":"beam","name":"Beam","dir":"in","type":"digital","value":1}]}]`, &facts.sensors)
	var said []string
	for _, item := range stripItems(facts)[1:] {
		said = append(said, item.Label+": "+item.Text)
	}
	assert.Equal(t, []string{"Goal Beam: on", "Goal Gate: off", "Far beam: not connected", "Scale: 3.14 kg"}, said)
}

// galaxiaWith plays a Galaxia that answers these paths, and a field app that says where it is.
func galaxiaWith(t *testing.T, answers map[string]string) (*app, *[]string) {
	asked := &[]string{}
	var mutex sync.Mutex
	fms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		mutex.Lock()
		*asked = append(*asked, r.URL.Path)
		mutex.Unlock()
		if answer == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(fms.Close)
	a := testApp(t)
	a.field = fieldView{Found: true, State: &fieldctl.FieldState{Mode: "normal", Team: 5987,
		Modes: []fieldctl.ModeView{{Id: "normal"}}, Fms: fieldctl.FmsView{Running: true, DriverStationUrl: fms.URL}}}
	return a, asked
}

func TestTheScreenGoesByWhatTheFieldIsUsedFor(t *testing.T) {
	answers := map[string]string{"/api/v1/field-use": `{"use":"programming","chosen":false}`}
	a, _ := galaxiaWith(t, answers)
	assert.Equal(t, dsctl.KindMatch, a.settings.layoutKind(), "nothing changes before Galaxia said it")
	a.readGalaxia(t.Context())
	assert.Equal(t, dsctl.KindProgramming, a.settings.layoutKind())

	again, err := loadSettings(a.settings.path)
	assert.Nil(t, err)
	assert.Equal(t, dsctl.KindProgramming, again.layoutKind(), "known at the next start, before the field is heard")

	answers["/api/v1/field-use"] = `{"use":"practice"}`
	a.readGalaxia(t.Context())
	assert.Equal(t, dsctl.KindProgramming, a.settings.layoutKind(), "asked every ten seconds only")
	a.strip.useAt = time.Time{}
	a.readGalaxia(t.Context())
	assert.Equal(t, dsctl.KindPractice, a.settings.layoutKind())
	for _, bad := range []string{"", `{"use":"dancing"}`, "<html>"} {
		answers["/api/v1/field-use"] = bad
		a.strip.useAt = time.Time{}
		a.readGalaxia(t.Context())
		assert.Equal(t, dsctl.KindPractice, a.settings.layoutKind())
	}
	a.settings.Layout = dsctl.KindMatch
	assert.Equal(t, dsctl.KindMatch, a.settings.layoutKind(), "a choice goes before it")
}

func TestTheStripReadsGalaxiaAndForgetsWhatIsOld(t *testing.T) {
	if dsctl.Supported {
		t.Skip("reads only while its window is open")
	}
	a, asked := galaxiaWith(t, map[string]string{
		"/api/v1/robot":    `{"team":5987,"connected":true,"enabled":false}`,
		"/api/v1/practice": `{"active":true,"state":"running","phase":"Teleop","remainingSec":20}`,
		"/api/v1/devices": `{"devices":[{"id":"goal","name":"Goal","state":"approved","online":true,"channels":[
			{"id":"beam","dir":"in","type":"digital","value":1}]}]}`,
		"/api/v1/bench": `{}`,
	})
	a.readGalaxia(t.Context())
	items := a.stripState()
	assert.Equal(t, "Disabled", itemOf(items, "robot").Text)
	assert.Equal(t, "0:20", itemOf(items, "practice").Text)
	assert.Equal(t, "on", itemOf(items, "sensor").Text)
	assert.NotContains(t, *asked, "/api/v1/bench", "asking there keeps lights on that somebody switched by hand")

	age := 2.0
	a.strip.robot.Age = &age
	assert.Equal(t, "On, may be enabled", a.stripState()[0].Text, "the robot has said nothing for two seconds")
	old := time.Now().Add(-stripFresh - time.Second)
	a.strip.robotAt, a.strip.practiceAt, a.strip.sensorsAt = old, old, old
	assert.Len(t, a.stripState(), 1)
	assert.Equal(t, "Does not answer", a.stripState()[0].Text)

	// Galaxia with accounts, which shows the robot to nobody in particular; and one of before 1.3.0.
	closed, _ := galaxiaWith(t, map[string]string{"/api/v1/robot": ""})
	closed.robot = robotProbe{team: 5987, program: true, computer: true}
	closed.readGalaxia(t.Context())
	assert.Contains(t, closed.stripState()[0].Title, "sign in only")
	older, _ := galaxiaWith(t, nil)
	older.readGalaxia(t.Context())
	assert.Len(t, older.stripState(), 1)
}

func TestOnlyTheAppsOwnPagesAreAnswered(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(a.routes())
	defer server.Close()
	own := "http://localhost:" + server.URL[strings.LastIndex(server.URL, ":")+1:]
	ask := func(method, address string, headers ...string) int {
		request, _ := http.NewRequest(method, address, strings.NewReader("{}"))
		for i := 0; i < len(headers); i += 2 {
			if headers[i] == "Host" {
				request.Host = headers[i+1]
				continue
			}
			request.Header.Set(headers[i], headers[i+1])
		}
		response, err := http.DefaultTransport.RoundTrip(request)
		if !assert.Nil(t, err) {
			return 0
		}
		response.Body.Close()
		return response.StatusCode
	}
	const stop = "/api/stop" // Of no kind here, so an answer other than 403 is a conflict.
	assert.Equal(t, 409, ask("POST", own+stop, "Origin", own, "Sec-Fetch-Site", "same-origin"))
	assert.Equal(t, 409, ask("POST", own+stop), "a program on this computer, such as the installer")
	assert.Equal(t, 409, ask("POST", server.URL+stop, "Origin", server.URL))
	assert.Equal(t, 403, ask("POST", own+stop, "Origin", "http://localhost:3000"), "another program's page")
	assert.Equal(t, 403, ask("POST", own+stop, "Origin", server.URL), "the same program under its other name")
	assert.Equal(t, 403, ask("POST", own+stop, "Origin", "null"))
	assert.Equal(t, 403, ask("POST", own+stop, "Sec-Fetch-Site", "same-site"))
	assert.Equal(t, 403, ask("POST", own+stop, "Host", "evil.example:8780"))
	assert.Equal(t, 403, ask("GET", own+"/api/state", "Origin", "http://localhost:3000"))
	assert.Equal(t, 200, ask("GET", own+"/", "Sec-Fetch-Site", "cross-site"), "a link here still works")

	response, err := http.Get(own + "/panel.html")
	assert.Nil(t, err)
	response.Body.Close()
	assert.Equal(t, "DENY", response.Header.Get("X-Frame-Options"), "nobody shows the stops inside another page")
}

// The field counts a warning as seen only for the very end that it warned of.
func TestEndSeenNamesTheEnd(t *testing.T) {
	const at = "2026-12-29T21:30:00.123456789+02:00"
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"ok": true}`))
	}))
	defer server.Close()
	a := &app{}
	a.reach.page, a.reach.client = server.URL, server.Client()
	assert.NoError(t, a.endSeen(t.Context()))
	assert.Empty(t, got, "there is no end to have seen")
	end, err := time.Parse(time.RFC3339Nano, at)
	assert.NoError(t, err)
	a.reach.ending = &reachEnding{At: end}
	assert.NoError(t, a.endSeen(t.Context()))
	assert.Equal(t, []string{`POST /api/end-seen {"at":"` + at + `"}`}, got)
}
