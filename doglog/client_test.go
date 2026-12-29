package doglog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	log   = doglog.Log
	video = doglog.Video
)

func start(t *testing.T) (*pretend.Cloud, *doglog.Client) {
	cloud := pretend.New()
	cloud.Hang = 10 * time.Second
	return cloud, connect(t, cloud, func(context.Context) (string, error) { return cloud.Key() + "\n", nil })
}

func connect(t *testing.T, handler http.Handler, key func(context.Context) (string, error)) *doglog.Client {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := doglog.New(server.URL, key)
	require.NoError(t, err)
	client.Pause = time.Millisecond
	return client
}

func run(key string) *doglog.RunRef { return &doglog.RunRef{Key: key} }
func at(path string) doglog.FileRef { return doglog.FileRef{Path: path} }
func film(n int, key string) doglog.Add {
	return doglog.Add{Kind: video, Path: filmPath(n), Size: 7, Run: run(key)}
}
func filmPath(n int) string { return fmt.Sprintf("galaxia/2026-12-29/%04d.mp4", n) }
func failure(t *testing.T, err error) *doglog.Error {
	var e *doglog.Error
	require.ErrorAs(t, err, &e)
	return e
}

func TestRegisterAndList(t *testing.T) {
	_, client := start(t)
	begin := time.Date(2026, 12, 29, 22, 16, 5, 123e6, time.FixedZone("", 2*3600))
	details := doglog.Details{
		Start: doglog.StartAt(begin), Duration: 154.5, Event: "PRACTICE", Match: "P1", Team: 5987,
		Auto: doglog.Yes(false), Teleop: doglog.Yes(true),
	}
	assert.Equal(t, "2026-12-29T22:16:05+02:00", details.Start)
	changes := []doglog.Change{
		doglog.Add{Kind: log, Path: "a/field.wpilog", Size: 3e9, Run: run("one"), Details: &details},
		doglog.Add{Kind: video, Path: "a/Red wall.mp4", Size: 5, Run: run("one"), Camera: "Red wall",
			Offset: doglog.Seconds(-3.42)},
		doglog.Add{Kind: video, Path: "a/none.mp4", Run: run("one"), Camera: "None"},
		doglog.Add{Kind: log, Path: "loose.wpilog"},
	}
	require.NoError(t, client.Apply(t.Context(), changes))
	list, err := client.Runs(t.Context())
	require.NoError(t, err)

	require.Len(t, list.Runs, 1)
	one := list.Run(doglog.RunRef{Key: "one"})
	require.NotNil(t, one)
	assert.Equal(t, details, one.Details)
	assert.Len(t, one.Files, 3)
	assert.Same(t, one, list.Run(doglog.RunRef{ID: one.ID}))
	require.Len(t, list.Loose, 1)
	assert.Equal(t, "loose.wpilog", list.Loose[0].Path)
	assert.Equal(t, int64(3e9), list.File(at("a/field.wpilog")).Size)
	assert.Equal(t, -3.42, *list.File(at("a/Red wall.mp4")).Offset)
	assert.Nil(t, list.File(at("a/none.mp4")).Offset)
	assert.Nil(t, list.File(at("b")))
	for _, change := range changes {
		assert.True(t, list.Has(change), change.String())
	}

	// Each differs from what is there in one thing.
	film := changes[1].(doglog.Add)
	for _, different := range []func(*doglog.Add){
		func(a *doglog.Add) { a.Run = run("two") },
		func(a *doglog.Add) { a.Camera = "Blue wall" },
		func(a *doglog.Add) { a.Offset = doglog.Seconds(0) },
		func(a *doglog.Add) { a.Size = 6 },
		func(a *doglog.Add) { a.Kind = log },
		func(a *doglog.Add) { a.Details = &doglog.Details{Match: "P2"} },
		func(a *doglog.Add) { a.Details = &doglog.Details{Auto: doglog.Yes(true)} },
	} {
		other := film
		different(&other)
		assert.False(t, list.Has(other), "%+v", other)
	}
	assert.False(t, list.Has(doglog.Update{File: at("a/none.mp4"), Offset: doglog.Seconds(0)}), "0 is not none")
	assert.True(t, list.Has(doglog.SetDetails{Run: *run("one"), Details: doglog.Details{Start: "2026-12-29T20:16:05Z"}}),
		"the same moment in another zone")
}

func TestEveryChange(t *testing.T) {
	cloud, client := start(t)
	link := "https://www.youtube.com/watch?v=abc123"
	steps := []doglog.Change{
		film(1, "a"), film(2, "a"), film(3, "b"),
		doglog.Add{Kind: video, YouTube: link, Run: run("a"), Camera: "Stream"},
		doglog.Update{File: at(filmPath(1)), Camera: "Tower", Offset: doglog.Seconds(0)},
		doglog.SetDetails{Run: *run("a"), Details: doglog.Details{Match: "Q1"}},
		doglog.Move{From: filmPath(2), To: "new/2.mp4", Run: run("b")},
		doglog.Assign{File: at(filmPath(1)), Run: *run("b")},
		doglog.Remove{File: at(filmPath(3))},
	}
	require.NoError(t, client.Apply(t.Context(), steps))
	list, err := client.Runs(t.Context())
	require.NoError(t, err)
	for _, step := range steps[3:] {
		assert.True(t, list.Has(step), step.String())
	}
	assert.False(t, list.Has(steps[2]))
	assert.True(t, list.Has(doglog.Add{Kind: video, YouTube: "https://youtu.be/abc123", Run: run("a")}))
	assert.False(t, list.Has(doglog.Add{Kind: video, YouTube: link, Run: run("b")}))

	b := list.Run(*run("b"))
	require.Len(t, b.Files, 2)
	gone := doglog.RemoveRun{ID: b.ID}
	assert.False(t, list.Has(gone))
	require.NoError(t, client.Apply(t.Context(), []doglog.Change{gone}))
	list, err = client.Runs(t.Context())
	require.NoError(t, err)
	assert.True(t, list.Has(gone))
	assert.Len(t, cloud.Files(), 1)
}

func TestManyPagesAndRequests(t *testing.T) {
	cloud, client := start(t)
	var changes []doglog.Change
	for i := range 1201 {
		changes = append(changes, film(i, fmt.Sprintf("run %d", i%2)))
	}
	require.NoError(t, client.Apply(t.Context(), changes))
	list, err := client.Runs(t.Context())
	require.NoError(t, err)
	assert.Len(t, list.Runs, 2)
	assert.Len(t, list.Run(*run("run 0")).Files, 601, "a run that spans pages has all its files")
	assert.Equal(t, 3, cloud.Asked()["POST /v1/changes"])
	assert.Equal(t, 3, cloud.Asked()["GET /v1/runs"])
}

func TestFaults(t *testing.T) {
	// Each step undoes or builds on the one before, so that a step sent twice or left out shows in the end.
	steps := []doglog.Change{
		film(1, "a"), film(2, "a"),
		doglog.Move{From: filmPath(1), To: "b/1.mp4"},
		doglog.Move{From: "b/1.mp4", To: "c/1.mp4"},
		film(1, "a"),
		doglog.Remove{File: at(filmPath(2))},
		doglog.Add{Kind: video, YouTube: "https://youtu.be/abc", Run: run("a")},
		film(2, "b"),
		doglog.Remove{File: at(filmPath(1))},
	}
	for _, fault := range pretend.Faults {
		for skip := range 6 {
			t.Run(fmt.Sprint(fault, skip), func(t *testing.T) {
				t.Parallel()
				cloud := pretend.New()
				cloud.Hang = 10 * time.Millisecond
				posts := 0
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method == http.MethodPost {
						if posts == skip {
							require.NoError(t, cloud.Fail(fault, 2))
						}
						posts++
					}
					cloud.ServeHTTP(w, r)
				})
				client := connect(t, handler, func(context.Context) (string, error) { return cloud.Key(), nil })
				require.NoError(t, client.Apply(t.Context(), steps))
				var got []string
				for _, file := range cloud.Files() {
					got = append(got, fmt.Sprint(file["path"], file["youtube"]))
				}
				assert.Equal(t, []string{"<nil>https://youtu.be/abc", "c/1.mp4<nil>", filmPath(2) + "<nil>"}, got)
			})
		}
	}
}

func TestSecondRequestTakesEffectWithoutAnAnswer(t *testing.T) {
	cloud := pretend.New()
	var sent []int
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			var body struct{ Changes []any }
			_ = json.Unmarshal(raw, &body)
			sent = append(sent, len(body.Changes))
			if len(sent) == 2 {
				_ = cloud.Fail("500-half", 1)
			}
			r.Body = io.NopCloser(strings.NewReader(string(raw)))
		}
		cloud.ServeHTTP(w, r)
	})
	client := connect(t, handler, func(context.Context) (string, error) { return cloud.Key(), nil })
	var changes []doglog.Change
	for i := range 700 {
		changes = append(changes, film(i, "a"))
	}
	require.NoError(t, client.Apply(t.Context(), changes))
	assert.Equal(t, []int{500, 200, 100}, sent, "only what is missing is sent again")
	assert.Len(t, cloud.Files(), 700)
}

func TestGivesUpAndSaysHowFarItCame(t *testing.T) {
	cloud, client := start(t)
	var changes []doglog.Change
	for i := range 501 {
		changes = append(changes, film(i, "a"))
	}
	require.NoError(t, client.Apply(t.Context(), changes[:500]))
	require.NoError(t, cloud.Fail("500-before", 100))
	e := failure(t, client.Apply(t.Context(), changes[500:]))
	assert.Equal(t, doglog.Later, e.Try)
	assert.Equal(t, 0, e.Done)
	assert.Equal(t, 5, cloud.Asked()["POST /v1/changes"])

	require.NoError(t, cloud.Fail("none", 0))
	blocked := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloud.ServeHTTP(w, r)
		_ = cloud.Fail("500-before", 100)
	})
	cloud.Forget()
	client = connect(t, blocked, func(context.Context) (string, error) { return cloud.Key(), nil })
	assert.Equal(t, 500, failure(t, client.Apply(t.Context(), changes)).Done)
}

func TestKey(t *testing.T) {
	cloud, _ := start(t)
	asked := 0
	key := cloud.Key()
	client := connect(t, cloud, func(context.Context) (string, error) { asked++; return key, nil })
	for range 3 {
		_, err := client.Runs(t.Context())
		require.NoError(t, err)
	}
	assert.Equal(t, 1, asked, "it is kept in memory")

	key = cloud.ReplaceKey()
	require.NoError(t, client.Apply(t.Context(), []doglog.Change{film(1, "a")}))
	assert.Equal(t, 2, asked)

	cloud.Revoke()
	e := failure(t, client.Apply(t.Context(), []doglog.Change{film(2, "a")}))
	assert.Equal(t, doglog.KeyNeeded, e.Try)
	assert.Contains(t, e.Error(), "Studio")
	assert.Equal(t, 3, asked, "once more and not for ever")

	key = cloud.ReplaceKey()
	require.NoError(t, client.Apply(t.Context(), []doglog.Change{film(2, "a")}))

	away := errors.New("the storage does not answer")
	client = connect(t, cloud, func(context.Context) (string, error) { return "", away })
	_, err := client.Runs(t.Context())
	assert.ErrorIs(t, err, away)
	assert.Equal(t, doglog.KeyNeeded, failure(t, err).Try)
	for _, bad := range []string{"", " \n", "two words", "a\r\nX-Other: b"} {
		client = connect(t, cloud, func(context.Context) (string, error) { return bad, nil })
		_, err = client.Runs(t.Context())
		assert.Equal(t, doglog.KeyNeeded, failure(t, err).Try)
	}
}

func TestKeyStaysSecret(t *testing.T) {
	const key = "very-secret-key"
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("followed a redirect with the key %q", r.Header.Get("Authorization"))
	}))
	defer elsewhere.Close()
	answers := map[string]http.HandlerFunc{
		"echo": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"message":"odd header %s"}`, r.Header.Get("Authorization"))
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
		},
		"refused": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
		"broken":  func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"sign-in": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>Welcome") },
		"other":   func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") },
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			client := connect(t, answer, func(context.Context) (string, error) { return key, nil })
			_, listed := client.Runs(t.Context())
			applied := client.Apply(t.Context(), []doglog.Change{film(1, "a")})
			require.Error(t, listed)
			require.Error(t, applied)
			for _, value := range []any{listed, applied, client, *failure(t, applied)} {
				for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
					assert.NotContains(t, fmt.Sprintf(format, value), key)
				}
			}
			asJSON, _ := json.Marshal(client)
			assert.NotContains(t, string(asJSON), key)
		})
	}
}

func TestAddress(t *testing.T) {
	key := func(context.Context) (string, error) { return "pretend-key", nil }
	for _, address := range []string{"", "api.doglog.studio", "ftp://a", "https://name:word@a"} {
		_, err := doglog.New(address, key)
		assert.Error(t, err, address)
	}
	client, err := doglog.New("http://192.0.2.1", key)
	require.NoError(t, err)
	_, err = client.Runs(t.Context())
	assert.Equal(t, doglog.Never, failure(t, err).Try, "the key does not go out in the clear")
	_, err = doglog.New(doglog.Cloud, key)
	assert.NoError(t, err)
}

func TestWrongChangesAreNotSent(t *testing.T) {
	cloud, client := start(t)
	long := strings.Repeat("x", 201)
	wrong := map[string][]doglog.Change{
		"kind":     {doglog.Add{Path: "a"}},
		"path":     {doglog.Add{Kind: log}, doglog.Add{Kind: log, Path: "/a"}, doglog.Add{Kind: log, Path: `a\b`}, doglog.Remove{File: at("a//b")}, doglog.Remove{File: at("../b")}, doglog.Remove{File: at(strings.Repeat("a/", 520) + "b")}},
		"size":     {doglog.Add{Kind: log, Path: "a", Size: -1}},
		"run":      {doglog.Add{Kind: log, Path: "a", Run: &doglog.RunRef{}}, doglog.Assign{File: at("a"), Run: doglog.RunRef{ID: "1", Key: "2"}}, doglog.RemoveRun{}, doglog.Add{Kind: video, YouTube: "https://youtu.be/a"}},
		"key":      {doglog.Add{Kind: log, Path: "a", Run: run(long)}},
		"file":     {doglog.Update{Camera: "a"}},
		"camera":   {doglog.Update{File: at("a"), Camera: long}, doglog.Update{File: at("a"), Camera: " "}},
		"offset":   {doglog.Update{File: at("a"), Offset: doglog.Seconds(math.NaN())}},
		"youtube":  {doglog.Update{File: at("a"), YouTube: "youtu.be/a"}},
		"start":    {doglog.SetDetails{Run: *run("a"), Details: doglog.Details{Start: "2026-12-29 10:00"}}},
		"duration": {doglog.SetDetails{Run: *run("a"), Details: doglog.Details{Duration: -1}}},
		"details":  {doglog.SetDetails{Run: *run("a")}},
		"team":     {doglog.SetDetails{Run: *run("a"), Details: doglog.Details{Team: -1}}},
		"match":    {doglog.SetDetails{Run: *run("a"), Details: doglog.Details{Match: long}}},
		"to":       {doglog.Move{From: "a", To: "a"}},
		"":         {doglog.Update{File: at("a")}, nil},
	}
	for field, changes := range wrong {
		for _, change := range changes {
			e := failure(t, client.Apply(t.Context(), []doglog.Change{film(1, "a"), change}))
			assert.Equal(t, field, e.Field, e.Message)
			assert.Equal(t, 1, e.Index)
			assert.Equal(t, doglog.Never, e.Try)
		}
	}
	assert.Empty(t, cloud.Asked(), "nothing goes out when one is wrong")
}

func TestRefusalNamesTheChange(t *testing.T) {
	for message, want := range map[string]struct {
		index int
		field string
		says  string
	}{
		"changes.1.offset: Invalid input: expected number":                {1, "offset", "change 2 (add video " + filmPath(1) + ")"},
		"Fields the API has no use for: changes.0.confidence. Keep them.": {0, "confidence", "change 1"},
		"changes.0.details.start: bad":                                    {0, "start", "change 1"},
		"Invalid camera.":                                                 {-1, "camera", "Invalid camera."},
		"Invalid run key.":                                                {-1, "key", "Invalid run key."},
		"Invalid path: a/changes/b":                                       {-1, "path", "Invalid path"},
		"changes.7.size: bad":                                             {-1, "size", "changes.7.size"},
		"No":                                                              {-1, "", "No"},
		"":                                                                {-1, "", "did not say why"},
	} {
		answer := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"statusCode": 400, "message": message})
		})
		client := connect(t, answer, func(context.Context) (string, error) { return "pretend-key", nil })
		e := failure(t, client.Apply(t.Context(), []doglog.Change{film(0, "a"), film(1, "a")}))
		assert.Equal(t, want.index, e.Index, message)
		assert.Equal(t, want.field, e.Field, message)
		assert.Contains(t, e.Error(), want.says)
		assert.Equal(t, doglog.Never, e.Try)
	}
}

func TestStopping(t *testing.T) {
	cloud, client := start(t)
	require.NoError(t, cloud.Fail("timeout-before", 1))
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	begin := time.Now()
	err := client.Apply(ctx, []doglog.Change{film(1, "a")})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, doglog.Later, failure(t, err).Try)
	assert.Less(t, time.Since(begin), 5*time.Second)
}

func TestListWithoutAnEnd(t *testing.T) {
	endless := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"runs":[],"files":[],"nextCursor":"again"}`)
	})
	client := connect(t, endless, func(context.Context) (string, error) { return "pretend-key", nil })
	_, err := client.Runs(t.Context())
	assert.ErrorContains(t, err, "end")
}

func TestOddLists(t *testing.T) {
	odd := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"runs":[],"files":[
			{"id":"1","kind":"log","path":"a","size":1.5e9,"runId":"r","new":"field"},
			{"id":"1","kind":"log","path":"b","size":2,"runId":"r"}],"nextCursor":null}`)
	})
	client := connect(t, odd, func(context.Context) (string, error) { return "pretend-key", nil })
	list, err := client.Runs(t.Context())
	require.NoError(t, err)
	require.Len(t, list.Runs, 1, "a file whose run is not listed is not lost")
	require.Len(t, list.Runs[0].Files, 1)
	assert.Equal(t, "b", list.Runs[0].Files[0].Path)
}
