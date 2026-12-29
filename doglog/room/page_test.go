package room

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testPage(bucket *bucket) *Page {
	settings, kinds := Defaults(), []string(nil)
	film := []doglog.Film{{Name: "a", File: "a.mp4", Bytes: 5 * GB, Seconds: 6000}}
	return &Page{
		Room: &Room{},
		Load: func() (Settings, []string, error) { return settings, kinds, nil },
		Save: func(chosen Settings, chosenKinds []string) error {
			settings, kinds = chosen, chosenKinds
			return nil
		},
		Budget: func() *Budget {
			if bucket == nil {
				return nil
			}
			budget := bucket.budget(settings.Limit())
			return &budget
		},
		Recordings: func() []doglog.Recording {
			return []doglog.Recording{
				{ID: "1", Kind: "match", Started: evening(1), Films: film},
				{ID: "5", Kind: "enable", Started: evening(5), Films: film},
				{ID: "6", Kind: "enable", Started: evening(5).Add(3 * time.Hour), Films: film},
				{ID: "7", Kind: "clip", Title: "Clip", Started: evening(6), Films: film},
			}
		},
		State: func(id string) (string, string) {
			return map[string]string{"1": "registered", "5": "waiting", "6": "registered", "7": "off"}[id], ""
		},
		Priced: func() bool { return true },
	}
}

func ask(t *testing.T, page *Page, method, body string, change func(*http.Request)) (int, map[string]any) {
	request := httptest.NewRequest(method, "http://localhost:8791/doglog/room", strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:50000"
	request.Header.Set("Content-Type", "application/json")
	if change != nil {
		change(request)
	}
	recorder := httptest.NewRecorder()
	page.ServeHTTP(recorder, request)
	answer := map[string]any{}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
	return recorder.Code, answer
}

func TestPageTells(t *testing.T) {
	bucket := &bucket{sent: days(3, 1), other: 5 * GB}
	bucket.sent[0].OnPC = false
	code, told := ask(t, testPage(bucket), "GET", "", nil)
	assert.Equal(t, http.StatusOK, code)
	assert.EqualValues(t, 11*GB, told["used"])
	assert.EqualValues(t, 2*GB, told["kept"])
	assert.EqualValues(t, 5*GB, told["other"])
	assert.EqualValues(t, 3, told["recordings"])
	assert.EqualValues(t, 1, told["only_there"])
	// Two evenings with a film and one that is two films, each 6000 s of at most 1.5 Mbit/s. The clip does not go.
	assert.EqualValues(t, 1_125_000_000*3/2, told["evening_bytes"])
	assert.EqualValues(t, 1, told["fit"])
	assert.EqualValues(t, 0.0185, told["price"].(map[string]any)["now"])
	whys := []string{}
	for _, one := range told["here"].([]any) {
		whys = append(whys, one.(map[string]any)["why"].(string))
	}
	assert.Equal(t, []string{
		notChosen["clip"], "Only its log is in DogLog.", "It is on its way to DogLog.",
	}, whys)

	// Without a storage nothing is asked for and nothing promised.
	_, told = ask(t, testPage(nil), "GET", "", nil)
	assert.Equal(t, false, told["connected"])
	assert.Empty(t, told["here"])
	assert.Nil(t, told["price"])
}

func TestEveningFromWhatWasSent(t *testing.T) {
	bucket := &bucket{sent: []Sent{{ID: "1", Started: evening(1), Bytes: 75_000_000, FilmSeconds: 1000}}}
	_, told := ask(t, testPage(bucket), "GET", "", nil)
	assert.EqualValues(t, 1_125_000_000*3/2*0.4, told["evening_bytes"]) // 0.6 Mbit/s and not 1.5.
}

func TestPageChanges(t *testing.T) {
	bucket := &bucket{sent: days(4)}
	bucket.sent[3].OnPC = false // The oldest.
	page := testPage(bucket)
	code, answer := ask(t, page, "POST", `{"budget_gb": 5}`, nil)
	assert.Equal(t, http.StatusConflict, code)
	assert.EqualValues(t, 2, answer["leaving"])
	assert.EqualValues(t, 1, answer["only_there"])
	assert.Empty(t, bucket.left)
	settings, _, _ := page.Load()
	assert.Equal(t, 9, settings.BudgetGB)

	code, _ = ask(t, page, "POST", `{"budget_gb": 50, "size": "whole", "kinds": ["match"], "only_kept": true}`, nil)
	assert.Equal(t, http.StatusOK, code)
	settings, kinds, _ := page.Load()
	assert.Equal(t, Settings{SizeWhole, 50, true}, settings)
	assert.Equal(t, []string{"match"}, kinds)

	for _, body := range []string{`{"budget_gb": 0}`, `{"size": "huge"}`, `{"kinds": ["everything"]}`, `{`} {
		code, answer = ask(t, page, "POST", body, nil)
		assert.Equal(t, http.StatusBadRequest, code, body)
		assert.NotEmpty(t, answer["error"])
	}
}

func TestPageTrimsWhenSure(t *testing.T) {
	bucket := &bucket{sent: days(4)}
	page := testPage(bucket)
	done := make(chan string, 4)
	inner := page.Budget
	page.Budget = func() *Budget {
		budget := inner()
		takeOut := budget.TakeOut
		budget.TakeOut = func(id, why string) error {
			defer func() { done <- id }()
			return takeOut(id, why)
		}
		return budget
	}
	code, _ := ask(t, page, "POST", `{"budget_gb": 5, "sure": true}`, nil)
	assert.Equal(t, http.StatusOK, code)
	for _, want := range []string{"1", "2"} {
		select {
		case id := <-done:
			assert.Equal(t, want, id)
		case <-time.After(5 * time.Second):
			t.Fatal("nothing left")
		}
	}
}

func TestPageIsForThisComputerOnly(t *testing.T) {
	page := testPage(&bucket{})
	for name, change := range map[string]func(*http.Request){
		"another computer":          func(r *http.Request) { r.RemoteAddr = "10.0.100.7:4000" },
		"another site's name":       func(r *http.Request) { r.Host = "evil.example:8791" },
		"a form of another site":    func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		"a method that is not used": func(r *http.Request) { r.Method = "DELETE" },
	} {
		code, _ := ask(t, page, "POST", `{"budget_gb": 50}`, change)
		assert.GreaterOrEqual(t, code, 400, name)
	}
	settings, _, _ := page.Load()
	assert.Equal(t, 9, settings.BudgetGB)
	code, _ := ask(t, page, "GET", "", func(r *http.Request) { r.Host = "127.0.0.1:8791" })
	assert.Equal(t, http.StatusOK, code)
}

func TestNothingChangesWhenTheStorageIsAway(t *testing.T) {
	page := testPage(&bucket{})
	inner := page.Budget
	page.Budget = func() *Budget {
		budget := inner()
		budget.List = func(context.Context) ([]Object, error) { return nil, errors.New("no internet") }
		return budget
	}
	code, answer := ask(t, page, "POST", `{"budget_gb": 5}`, nil)
	assert.Equal(t, http.StatusBadGateway, code)
	assert.Contains(t, answer["error"], "nothing was changed")
	_, told := ask(t, page, "GET", "", nil)
	assert.Contains(t, told["problem"], "no internet")
}
