package pretend

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ask(t *testing.T, c *Cloud, method, target, body string) (int, map[string]any) {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+c.Key())
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	var answer map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &answer))
	return w.Code, answer
}

func change(t *testing.T, c *Cloud, changes string) (int, string) {
	status, answer := ask(t, c, http.MethodPost, "/v1/changes", `{"changes":[`+changes+`]}`)
	message, _ := answer["message"].(string)
	return status, message
}

func good(t *testing.T, c *Cloud, changes string) {
	status, message := change(t, c, changes)
	require.Equal(t, http.StatusOK, status, message)
}

// The example of DogLog's page.
const example = `{"type":"add","kind":"log","path":"CAPH/Q18/robot.wpilog","run":{"key":"2027-CAPH-Q18"},
	"details":{"event":"CAPH","match":"Q18","team":581}},
	{"type":"add","kind":"video","path":"CAPH/Q18/stands.mp4","run":{"key":"2027-CAPH-Q18"},"camera":"Stands","offset":-3.42}`

func TestExampleOfTheirPage(t *testing.T) {
	c := New()
	good(t, c, example)
	status, answer := ask(t, c, http.MethodGet, "/v1/runs", "")
	assert.Equal(t, http.StatusOK, status)
	assert.Len(t, answer["runs"], 1)
	assert.Len(t, answer["files"], 2)
	assert.Contains(t, answer, "nextCursor")
	assert.Nil(t, answer["nextCursor"])
}

func TestRefusals(t *testing.T) {
	for changes, says := range map[string]string{
		`{"type":"add","kind":"log","path":"a","confidence":1}`:            "changes.0.confidence",
		`{"type":"add","kind":"log","path":"a"},{"type":"add","path":"a"}`: "changes.1.kind",
		`{"type":"add","kind":"film","path":"a"}`:                          "changes.0.kind",
		`{"type":"add","kind":"log","path":"a","size":1.5}`:                "changes.0.size",
		`{"type":"update","file":{"path":"a"},"offset":"1"}`:               "changes.0.offset",
		`{"type":"update","file":{}}`:                                      "changes.0.file",
		`{"type":"details","run":{"key":"a","id":"b"},"details":{}}`:       "changes.0.run",
		`{"type":"details","run":{"key":"a"},"details":{"driver":"x"}}`:    "changes.0.details.driver",
		`{"type":"missing","path":"a"}`:                                    "changes.0.type",
		`{"type":"add","kind":"log","path":"/a"}`:                          "Invalid path",
		`{"type":"add","kind":"log"}`:                                      "path",
		`{"type":"add","kind":"video","youtube":"https://youtu.be/a"}`:     "run",
		`{"type":"update","file":{"path":"a"},"camera":" "}`:               "Invalid camera.",
		`{"type":"details","run":{"key":"a"},"details":{"team":0}}`:        "Invalid team.",
		`{"type":"removeRun","run":"my key"}`:                              "ID",
		`7`:                                                                "changes.0",
	} {
		c := New()
		status, message := change(t, c, changes)
		assert.Equal(t, http.StatusBadRequest, status, changes)
		assert.Contains(t, message, says)
		assert.Empty(t, c.Files(), "a refused request changes nothing")
	}
	status, answer := ask(t, New(), http.MethodPost, "/v1/changes", `{"changes":[],"more":1}`)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Contains(t, answer["message"], "more")
	many := strings.Repeat(`{"type":"remove","file":{"path":"a"}},`, 501)
	status, _ = change(t, New(), strings.TrimSuffix(many, ","))
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestAsTheServerIsSeenToBehave(t *testing.T) {
	c := New()
	good(t, c, example)
	runID := c.Runs()[0]["id"]

	// An add for a known path takes over what it gives, and forgets a size that it does not.
	good(t, c, `{"type":"add","kind":"log","path":"CAPH/Q18/stands.mp4","size":5,"camera":"Tower"}`)
	good(t, c, `{"type":"add","kind":"log","path":"CAPH/Q18/stands.mp4","offset":0}`)
	assert.Equal(t, File{"id": c.Files()[1]["id"], "kind": "video", "path": "CAPH/Q18/stands.mp4", "camera": "Tower",
		"offset": 0.0, "runId": runID}, c.Files()[1])

	// Details that are left out stay.
	good(t, c, `{"type":"details","run":{"key":"2027-CAPH-Q18"},"details":{"duration":150}}`)
	assert.Equal(t, "Q18", c.Runs()[0]["match"])

	// What is not there does nothing and is no fault.
	before := c.Files()
	good(t, c, `{"type":"update","file":{"path":"no"},"camera":"a"},{"type":"move","from":"no","to":"yes"},
		{"type":"assign","file":{"path":"no"},"run":{"key":"new"}},{"type":"remove","file":{"id":"file_999999"}},
		{"type":"removeRun","run":"run_999999"},{"type":"details","run":{"id":"run_999999"},"details":{"match":"Q1"}}`)
	assert.Equal(t, before, c.Files())
	assert.Len(t, c.Runs(), 1)

	// Moving over a file replaces it.
	good(t, c, `{"type":"move","from":"CAPH/Q18/stands.mp4","to":"CAPH/Q18/robot.wpilog"}`)
	require.Len(t, c.Files(), 1)
	assert.Equal(t, "Tower", c.Files()[0]["camera"])

	// A run without files is gone when it lost the last one, and stays unlisted when it never had one.
	good(t, c, `{"type":"assign","file":{"path":"CAPH/Q18/robot.wpilog"},"run":{"key":"other"}}`)
	require.Len(t, c.Runs(), 1)
	assert.Equal(t, "other", c.Runs()[0]["key"])
	good(t, c, `{"type":"details","run":{"key":"empty"},"details":{"match":"Q1"}}`)
	assert.Len(t, c.Runs(), 2)
	_, answer := ask(t, c, http.MethodGet, "/v1/runs", "")
	assert.Len(t, answer["runs"], 1)

	// Removing a run forgets its files. Two adds of one link make two videos, before the files with a path.
	good(t, c, fmt.Sprintf(`{"type":"removeRun","run":%q}`, c.Files()[0]["runId"]))
	assert.Empty(t, c.Files())
	link := `{"type":"add","kind":"video","youtube":"https://youtu.be/a","run":{"key":"y"}}`
	good(t, c, link+","+link+`,{"type":"add","kind":"log","path":"a"}`)
	require.Len(t, c.Files(), 3)
	assert.Equal(t, "a", c.Files()[2]["path"])
}

func TestPages(t *testing.T) {
	c := New()
	for i := range 5 {
		good(t, c, fmt.Sprintf(`{"type":"add","kind":"log","path":"%d","run":{"key":"a"}}`, i))
	}
	var paths []string
	target := "/v1/runs?limit=2"
	for range 3 {
		status, answer := ask(t, c, http.MethodGet, target, "")
		require.Equal(t, http.StatusOK, status)
		assert.Len(t, answer["runs"], 1, "the run is on every page")
		for _, file := range answer["files"].([]any) {
			paths = append(paths, file.(map[string]any)["path"].(string))
		}
		cursor, _ := answer["nextCursor"].(string)
		target = "/v1/runs?limit=2&cursor=" + cursor
	}
	assert.Equal(t, []string{"0", "1", "2", "3", "4"}, paths)
	assert.True(t, strings.HasSuffix(target, "cursor="))
	for _, wrong := range []string{"limit=0", "limit=501", "limit=a", "cursor=!"} {
		status, answer := ask(t, c, http.MethodGet, "/v1/runs?"+wrong, "")
		assert.Equal(t, http.StatusBadRequest, status, wrong)
		assert.EqualValues(t, 400, answer["statusCode"])
	}
}

func TestControl(t *testing.T) {
	c := New()
	old := c.Key()
	written := ""
	c.NewKey = func(key string) { written = key }
	c.Exists = func(path string) bool { return path == "there" }
	good(t, c, `{"type":"add","kind":"log","path":"there"},{"type":"add","kind":"log","path":"not"}`)
	assert.Equal(t, true, c.Files()[0]["missing"])
	assert.NotContains(t, c.Files()[1], "missing")

	status, _ := ask(t, c, http.MethodPost, "/pretend/fault?kind=500-after&times=1", "")
	assert.Equal(t, http.StatusOK, status)
	status, _ = change(t, c, `{"type":"remove","file":{"path":"not"}}`)
	assert.Equal(t, http.StatusInternalServerError, status)
	assert.Len(t, c.Files(), 1, "it took effect all the same")
	status, _ = ask(t, c, http.MethodPost, "/pretend/fault?kind=fire", "")
	assert.Equal(t, http.StatusBadRequest, status)

	_, _ = ask(t, c, http.MethodPost, "/pretend/new-key", "")
	assert.Equal(t, c.Key(), written)
	assert.NotEqual(t, old, written)
	_, _ = ask(t, c, http.MethodPost, "/pretend/revoke", "")
	status, answer := ask(t, c, http.MethodGet, "/v1/runs", "")
	assert.Equal(t, http.StatusUnauthorized, status, "an empty key is no key")
	assert.EqualValues(t, 401, answer["statusCode"])
	_, answer = ask(t, c, http.MethodGet, "/pretend/state", "")
	assert.Len(t, answer["files"], 1)
	assert.NotContains(t, fmt.Sprint(answer), written)
}

func TestCompare(t *testing.T) {
	same, err := Compare([]byte(doglog.OpenAPI), []byte(doglog.OpenAPI))
	require.NoError(t, err)
	assert.Empty(t, same)

	now := strings.Replace(doglog.OpenAPI, `"maxItems": 500`, `"maxItems": 100`, 1)
	now = strings.Replace(now, `"additionalProperties": false,`, ``, 1)
	now = strings.Replace(now, `"camera": {`, `"lens": {"type": "string"}, "camera": {`, 1)
	lines, err := Compare([]byte(doglog.OpenAPI), []byte(now))
	require.NoError(t, err)
	assert.Len(t, lines, 3)
	all := strings.Join(lines, "\n")
	assert.Contains(t, all, "500 is now 100")
	assert.Contains(t, all, "gone:    /components/schemas/Change/oneOf/add/additionalProperties")
	assert.Contains(t, all, "/lens")
	_, err = Compare([]byte("{}"), []byte("<html>"))
	assert.Error(t, err)
}

func TestTimeoutCutsTheConnection(t *testing.T) {
	c := New()
	c.Hang = 1
	server := httptest.NewServer(c)
	defer server.Close()
	require.NoError(t, c.Fail("timeout-after", 1))
	r, _ := http.NewRequest(http.MethodPost, server.URL+"/v1/changes",
		strings.NewReader(`{"changes":[{"type":"add","kind":"log","path":"a"}]}`))
	r.Header.Set("Authorization", "Bearer "+c.Key())
	r.Header.Set("Content-Type", "application/json")
	answer, err := http.DefaultClient.Do(r)
	if err == nil {
		_, _ = io.Copy(io.Discard, answer.Body)
		answer.Body.Close()
	}
	assert.Error(t, err)
	assert.Len(t, c.Files(), 1)
}
