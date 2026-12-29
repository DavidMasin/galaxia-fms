package camera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"github.com/stretchr/testify/assert"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testKeyID     = "0123456789abcdef0123456789abcdef"
	testSecret    = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	testDoglogKey = "dl_a-key-nobody-may-see"
)

// pretendDoglog is a storage and a Cloud in one, and can be told to fail.
type pretendDoglog struct {
	mutex       sync.Mutex
	credentials map[string][2]string
	objects     map[string]string
	files       []DoglogFile
	calls       int

	open, put, key, list, add, remove error
	stay                              bool // A run that is removed stays.
	cors                              string
	clock                             time.Duration
	server                            *httptest.Server
}

func newPretendDoglog(t *testing.T) *pretendDoglog {
	pretend := &pretendDoglog{credentials: map[string][2]string{}, objects: map[string]string{}, cors: "*"}
	pretend.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pretend.mutex.Lock()
		defer pretend.mutex.Unlock()
		pretend.calls++
		w.Header().Set("Date", time.Now().Add(pretend.clock).UTC().Format(http.TimeFormat))
		if pretend.cors == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", pretend.cors)
		w.Header().Set("Access-Control-Allow-Methods", "GET, PUT")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(pretend.server.Close)
	t.Setenv("GALAXIA_DOGLOG_API", "http://127.0.0.1:1")
	return pretend
}

func (pretend *pretendDoglog) parts() *DoglogParts {
	return &DoglogParts{
		Store: func(settings.Storage) (DoglogStore, error) { return pretendStore{pretend}, nil },
		Cloud: func(func(context.Context) (string, error)) (DoglogCloud, error) { return pretendCloud{pretend}, nil },
		SaveCredentials: func(endpoint, bucket, id, secret string) error {
			pretend.credentials[endpoint+bucket] = [2]string{id, secret}
			return nil
		},
		HasCredentials: func(endpoint, bucket string) bool {
			_, has := pretend.credentials[endpoint+bucket]
			return has
		},
		ForgetCredentials: func(endpoint, bucket string) error { delete(pretend.credentials, endpoint+bucket); return nil },
	}
}

func (pretend *pretendDoglog) lock() func() {
	pretend.mutex.Lock()
	pretend.calls++
	return pretend.mutex.Unlock
}

type pretendStore struct{ *pretendDoglog }

func (store pretendStore) List(context.Context, string) ([]string, error) {
	defer store.lock()()
	return nil, store.open
}
func (store pretendStore) Put(_ context.Context, path, file string) error {
	defer store.lock()()
	data, err := os.ReadFile(file)
	if store.put != nil {
		return store.put
	}
	store.objects[path] = string(data)
	return err
}
func (store pretendStore) Read(_ context.Context, path string) ([]byte, error) {
	defer store.lock()()
	return []byte(store.objects[path]), nil
}
func (store pretendStore) Remove(_ context.Context, path string) error {
	defer store.lock()()
	delete(store.objects, path)
	return nil
}
func (store pretendStore) Key(context.Context) (string, error) {
	defer store.lock()()
	return testDoglogKey, store.key
}

type pretendCloud struct{ *pretendDoglog }

func (cloud pretendCloud) Files(context.Context) ([]DoglogFile, error) {
	defer cloud.lock()()
	return append([]DoglogFile{}, cloud.files...), cloud.list
}
func (cloud pretendCloud) AddLog(_ context.Context, path string, _ int64, runKey string) error {
	defer cloud.lock()()
	if cloud.add == nil || errors.Is(cloud.add, ErrDoglogLater) { // An answer that is lost does not undo anything.
		cloud.files = append(cloud.files, DoglogFile{Path: path, RunID: "id", RunKey: runKey})
	}
	return cloud.add
}
func (cloud pretendCloud) Remove(_ context.Context, file DoglogFile) error {
	defer cloud.lock()()
	kept := []DoglogFile{}
	for _, one := range cloud.files {
		if cloud.stay || one.Path != file.Path {
			kept = append(kept, one)
		}
	}
	cloud.files = kept
	return cloud.remove
}

type doglogTest struct {
	*testing.T
	receiver *Receiver
	folder   string
	pretend  *pretendDoglog
	seen     strings.Builder // Every answer.
}

func newDoglogTest(t *testing.T) *doglogTest {
	receiver, err := NewReceiver(t.TempDir())
	assert.NoError(t, err)
	folder := t.TempDir()
	receiver.Recorder, err = NewRecorder(folder, 0)
	assert.NoError(t, err)
	pretend := newPretendDoglog(t)
	receiver.doglog.parts = pretend.parts()
	return &doglogTest{T: t, receiver: receiver, folder: folder, pretend: pretend}
}

func (test *doglogTest) ask(method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://localhost:8791"+path, strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:5000"
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	if change != nil {
		change(request)
	}
	answer := httptest.NewRecorder()
	test.receiver.ServeHTTP(answer, request)
	test.seen.WriteString(answer.Body.String())
	return answer
}

func (test *doglogTest) state() (state doglogState) {
	assert.NoError(test, json.Unmarshal(test.ask("GET", "/doglog.json", "", nil).Body.Bytes(), &state))
	return state
}

func (test *doglogTest) save(more string) *httptest.ResponseRecorder {
	return test.ask("POST", "/doglog/storage", fmt.Sprintf(`{"account": %q, "bucket": "robot-logs"%s}`, test.pretend.server.URL, more), nil)
}

func (test *doglogTest) check() doglogState {
	assert.Equal(test, 200, test.ask("POST", "/doglog/check", "{}", nil).Code)
	for range 500 {
		if state := test.state(); !state.Check.Running {
			return state
		}
		time.Sleep(5 * time.Millisecond)
	}
	test.Fatal("the check does not end")
	return doglogState{}
}

const testToken = `, "access_key_id": "` + testKeyID + `", "secret_access_key": "` + testSecret + `"`

func TestDoglogFromNothingToOn(t *testing.T) {
	test := newDoglogTest(t)
	var logged strings.Builder
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	assert.False(t, test.state().Settings.Active())
	assert.Equal(t, 409, test.ask("POST", "/doglog/check", "{}", nil).Code)
	assert.Equal(t, 409, test.ask("POST", "/doglog/switch", `{"on": true}`, nil).Code)
	assert.Equal(t, 409, test.save("").Code, "without a token")
	assert.Zero(t, test.pretend.calls, "nothing leaves the computer before it is set up")

	assert.Equal(t, 200, test.save(testToken).Code)
	state := test.state()
	assert.True(t, state.Credentials)
	assert.False(t, state.Settings.On)
	assert.Equal(t, 409, test.ask("POST", "/doglog/switch", `{"on": true}`, nil).Code, "not before a good check")

	state = test.check()
	assert.True(t, state.Check.OK, "%+v", state.Check)
	assert.Len(t, state.Check.Steps, 7)
	assert.Empty(t, test.pretend.objects, "the test's file is gone")
	assert.Empty(t, test.pretend.files, "and its run")
	assert.False(t, test.state().Settings.On, "a check turns nothing on")

	assert.Equal(t, 200, test.ask("POST", "/doglog/switch", `{"on": true}`, nil).Code)
	chosen, err := settings.Load(test.folder)
	assert.NoError(t, err)
	assert.True(t, chosen.Active())
	assert.WithinDuration(t, time.Now(), chosen.OnSince, time.Minute)
	assert.Equal(t, 200, test.ask("POST", "/doglog/switch", `{"paused": true}`, nil).Code)
	chosen, _ = settings.Load(test.folder)
	assert.True(t, chosen.On)
	assert.False(t, chosen.Active())

	// The secrets are nowhere: not in an answer, the log, or the settings.
	file, _ := os.ReadFile(test.folder + "/" + settings.File)
	for _, secret := range []string{testKeyID, testSecret, testDoglogKey} {
		assert.NotContains(t, test.seen.String(), secret)
		assert.NotContains(t, logged.String(), secret)
		assert.NotContains(t, string(file), secret)
	}
}

func TestDoglogChangedStorage(t *testing.T) {
	test := newDoglogTest(t)
	test.save(testToken)
	assert.True(t, test.check().Check.OK)
	test.ask("POST", "/doglog/switch", `{"on": true}`, nil)

	// A new token for the same bucket goes on.
	assert.Equal(t, 200, test.save(testToken).Code)
	state := test.state()
	assert.True(t, state.Settings.On)
	assert.True(t, state.Settings.CheckedAt.IsZero())

	// Another root is another place, where nobody agreed to.
	assert.Equal(t, 200, test.save(`, "root": "/season/2027/"`).Code)
	state = test.state()
	assert.False(t, state.Settings.On)
	assert.Equal(t, "season/2027", state.Settings.Storage.Root)

	// The token of one bucket is not used for another one, nor for another server.
	other := `{"account": "https://example.com", "bucket": "robot-logs"}`
	assert.Equal(t, 409, test.ask("POST", "/doglog/storage", other, nil).Code)
	other = strings.Replace(other, "}", testToken+"}", 1)
	assert.Equal(t, 200, test.ask("POST", "/doglog/storage", other, nil).Code)
	assert.Len(t, test.pretend.credentials, 1, "the token for the bucket before is forgotten")

	assert.Equal(t, 200, test.ask("POST", "/doglog/forget", "{}", nil).Code)
	assert.Empty(t, test.pretend.credentials)
	assert.Empty(t, test.state().Settings.Storage.Kind)
}

func TestDoglogCheckSaysWhatToDo(t *testing.T) {
	refused, later := fmt.Errorf("%w: 403", ErrDoglogRefused), fmt.Errorf("%w: 503", ErrDoglogLater)
	for name, one := range map[string]struct {
		break_ func(*pretendDoglog)
		step   string
		fix    string
	}{
		"no internet":        {func(p *pretendDoglog) { p.server.Close() }, "reach", "internet"},
		"wrong token":        {func(p *pretendDoglog) { p.open = refused }, "open", "new token"},
		"read-only token":    {func(p *pretendDoglog) { p.put = refused }, "write", "Object Read & Write"},
		"no key":             {func(p *pretendDoglog) { p.key = ErrDoglogNoKey }, "key", "Off in read-only mode"},
		"no key and no CORS": {func(p *pretendDoglog) { p.key, p.cors = ErrDoglogNoKey, "" }, "key", "First add the CORS policy"},
		"key ended":          {func(p *pretendDoglog) { p.list = refused }, "cloud", "as an admin"},
		"cloud is down":      {func(p *pretendDoglog) { p.list = later }, "cloud", "a few minutes"},
		"refused run":        {func(p *pretendDoglog) { p.add = errors.New("changes.0.path is invalid") }, "run", "needs an update"},
		"run stays":          {func(p *pretendDoglog) { p.stay = true }, "run", doglogCheckRun},
	} {
		t.Run(name, func(t *testing.T) {
			test := newDoglogTest(t)
			test.save(testToken)
			one.break_(test.pretend)
			state := test.check()
			assert.False(t, state.Check.OK)
			assert.True(t, state.Settings.CheckedAt.IsZero())
			failed := []string{}
			for _, step := range state.Check.Steps {
				if step.State == "failed" {
					failed = append(failed, step.ID)
					assert.NotEmpty(t, step.Says)
					assert.Contains(t, step.Fix, one.fix)
				}
			}
			assert.Equal(t, []string{one.step}, failed)
			assert.Empty(t, test.pretend.objects, "the test's file is gone all the same")
		})
	}
}

func TestDoglogCheckWithoutCors(t *testing.T) {
	test := newDoglogTest(t)
	test.pretend.cors = ""
	test.save(testToken)
	state := test.check()
	assert.True(t, state.Check.OK, "Studio's desktop app needs none")
	assert.Equal(t, "warning", state.Check.Steps[1].State)
}

func TestDoglogCheckWithAWrongClock(t *testing.T) {
	test := newDoglogTest(t)
	test.pretend.clock = -time.Hour
	test.save(testToken)
	state := test.check()
	assert.True(t, state.Check.OK, "the storage allows for it")
	assert.Equal(t, "warning", state.Check.Steps[0].State)
	assert.Contains(t, state.Check.Steps[0].Says, "minutes ahead")
}

func TestDoglogCheckLostAnswerAndLeftovers(t *testing.T) {
	test := newDoglogTest(t)
	test.pretend.add = fmt.Errorf("%w: timeout", ErrDoglogLater)
	left, theirs := DoglogFile{doglogCheckPath + "old/test.wpilog", "1", doglogCheckRun + "old"}, DoglogFile{"a.wpilog", "2", "theirs"}
	test.pretend.files = []DoglogFile{left, theirs}
	test.pretend.objects = map[string]string{left.Path: "", theirs.Path: ""}
	test.save(testToken)
	assert.True(t, test.check().Check.OK)
	assert.Equal(t, []DoglogFile{theirs}, test.pretend.files)
	assert.Equal(t, map[string]string{theirs.Path: ""}, test.pretend.objects)
}

func TestDoglogIsOnlyForThisComputer(t *testing.T) {
	test := newDoglogTest(t)
	test.receiver.Viewers, _ = ParseViewers("10.0.100.0/24")
	for name, change := range map[string]func(*http.Request){
		"a viewer":          func(r *http.Request) { r.RemoteAddr, r.Host = "10.0.100.5:5000", "10.0.100.20:8791" },
		"another host name": func(r *http.Request) { r.Host = "example.com:8791" },
	} {
		for _, path := range []string{"/doglog", "/doglog.json", "/doglog/page.js"} {
			assert.Equal(t, http.StatusForbidden, test.ask("GET", path, "", change).Code, name+path)
		}
		assert.Equal(t, http.StatusForbidden, test.ask("POST", "/doglog/forget", "{}", change).Code, name)
	}
	test.receiver.doglog.parts.Room = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	assert.Equal(t, http.StatusTeapot, test.ask("GET", "/doglog/room.json", "", nil).Code)
	fromOutside := func(r *http.Request) { r.RemoteAddr, r.Host = "10.0.100.5:5000", "10.0.100.20:8791" }
	assert.Equal(t, http.StatusForbidden, test.ask("GET", "/doglog/room.json", "", fromOutside).Code)
	// What a form on another website can send without asking.
	form := func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }
	assert.Equal(t, http.StatusUnsupportedMediaType, test.ask("POST", "/doglog/forget", "{}", form).Code)
}

func TestDoglogWithoutItsParts(t *testing.T) {
	test := newDoglogTest(t)
	test.receiver.doglog.parts = nil
	defer func(before *DoglogParts) { doglogParts = before }(doglogParts)
	doglogParts = nil
	assert.False(t, test.state().Can)
	assert.Equal(t, 409, test.save(testToken).Code)
	page := test.ask("GET", "/doglog", "", nil)
	assert.Equal(t, 200, page.Code)
	assert.NotContains(t, page.Body.String(), "<!-- extras -->")
}

func TestDoglogDamagedSettings(t *testing.T) {
	test := newDoglogTest(t)
	assert.NoError(t, os.WriteFile(test.folder+"/"+settings.File, []byte(`{"on": tr`), 0o644))
	state := test.state()
	assert.True(t, state.Damaged)
	assert.False(t, state.Settings.On)
	assert.Equal(t, 409, test.save(testToken).Code)
	assert.Equal(t, 200, test.ask("POST", "/doglog/forget", "{}", nil).Code)
	assert.Equal(t, 200, test.save(testToken).Code)
}

func TestDoglogDetails(t *testing.T) {
	test := newDoglogTest(t)
	assert.Equal(t, 200, test.ask("POST", "/doglog/details", `{"team": 5987, "event": "ISR 1", "notes": true, "camera_names": {"noas-laptop": "Stands", "pi": ""}}`, nil).Code)
	chosen, _ := settings.Load(test.folder)
	assert.Equal(t, 5987, chosen.Team)
	assert.Equal(t, map[string]string{"noas-laptop": "Stands"}, chosen.CameraNames)
	test.ask("POST", "/doglog/details", `{"camera_names": {"noas-laptop": ""}}`, nil)
	chosen, _ = settings.Load(test.folder)
	assert.Equal(t, 5987, chosen.Team)
	assert.Equal(t, "ISR 1", chosen.Event)
	assert.True(t, chosen.Notes)
	assert.Empty(t, chosen.CameraNames)
	for _, wrong := range []string{`{"team": -1}`, `{"event": "a/b"}`, `{"camera_names": {"../x": "a"}}`, `{"camera_names": {"pi": "a/b"}}`} {
		assert.Equal(t, 409, test.ask("POST", "/doglog/details", wrong, nil).Code, wrong)
	}
}

func TestWhatIsTypedForTheStorage(t *testing.T) {
	r2 := "https://" + testKeyID + ".r2.cloudflarestorage.com"
	for _, one := range []struct {
		account, bucket, endpoint, named string
		good                             bool
	}{
		{" " + strings.ToUpper(testKeyID) + " ", "robot-logs", r2, "robot-logs", true},
		{r2 + "/robot-logs", "", r2, "robot-logs", true},
		{r2 + "/robot-logs/", "robot-logs", r2, "robot-logs", true},
		{r2 + "/other", "robot-logs", "", "", false},
		{"https://" + testKeyID + ".eu.r2.cloudflarestorage.com", "robot-logs", "https://" + testKeyID + ".eu.r2.cloudflarestorage.com",
			"robot-logs", true},
		{"my account", "robot-logs", "", "", false},
		{testKeyID, "Robot logs", "", "", false},
		{testKeyID, "", "", "", false},
		{"http://" + testKeyID + ".r2.cloudflarestorage.com", "robot-logs", "", "", false},
		{"https://me:secret@example.com", "robot-logs", "", "", false},
	} {
		storage, err := storageOf(doglogRequest{Account: one.account, Bucket: one.bucket})
		assert.Equal(t, one.good, err == nil, one.account)
		if err == nil {
			assert.Equal(t, one.endpoint, storage.Endpoint)
			assert.Equal(t, one.named, storage.Bucket)
		} else {
			assert.NotContains(t, err.Error(), "secret@")
		}
	}
	assert.Equal(t, "auto", regionOf(r2))
	assert.Equal(t, "us-west-004", regionOf("https://s3.us-west-004.backblazeb2.com"))
	assert.Empty(t, regionOf("https://nas.example.com"))
	_, err := storageOf(doglogRequest{Account: testKeyID, Bucket: "robot-logs", Root: "../x"})
	assert.Error(t, err)

	assert.NoError(t, checkToken(r2, testKeyID, testSecret))
	assert.ErrorContains(t, checkToken(r2, testSecret, testKeyID), "wrong way round")
	assert.ErrorContains(t, checkToken(r2, "v1.0-abc", testSecret), "Token value")
	assert.ErrorContains(t, checkToken(r2, testKeyID, "abc"), "Secret Access Key")
	assert.Error(t, checkToken(r2, testKeyID, ""))
	assert.NoError(t, checkToken("https://nas.example.com", "minio", "minio123"))
}
