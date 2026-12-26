package camera

import (
	"bytes"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setUpBefore gives a receiver cameras from before there were keys.
func setUpBefore(receiver *Receiver, names ...string) {
	for _, name := range names {
		receiver.feeds[name] = &feed{Name: name, open: true}
	}
	receiver.saveKnown()
}

func testKey(t *testing.T, id string) *ComputerKey {
	key, err := newComputerKey(id, newSeed())
	assert.Nil(t, err)
	return key
}

// keyed sends a request as a computer with a key does, and again when it is told to.
func keyed(receiver *Receiver, key *ComputerKey, target, from string, body []byte) *httptest.ResponseRecorder {
	kind := "image/jpeg"
	if target == "/computer" {
		kind = "application/json"
	}
	for again := false; ; again = true {
		r := httptest.NewRequest("POST", target, bytes.NewReader(body))
		r.RemoteAddr, r.Host = from+":5000", "10.0.100.20:8791"
		r.Header.Set("Content-Type", kind)
		key.sign(r, body)
		recorder := httptest.NewRecorder()
		receiver.ServeHTTP(recorder, r)
		key.learn(r, recorder.Result())
		if recorder.Code != http.StatusUnauthorized || again {
			return recorder
		}
	}
}

func testReport(t *testing.T, id string, cameras ...string) []byte {
	report := Report{ID: id, Name: strings.ToUpper(id), Cameras: []ReportCamera{}}
	for _, name := range cameras {
		report.Cameras = append(report.Cameras, ReportCamera{Name: name, Kind: KindUSB, SenderState: SenderState{State: StateLive}})
	}
	data, err := json.Marshal(report)
	assert.Nil(t, err)
	return data
}

func answer(t *testing.T, receiver *Receiver, id string, letIn bool) int {
	return sendJSON(t, receiver, "POST", "/api/computers/"+id, "127.0.0.1", "localhost:8791", map[string]any{"let_in": letIn}).Code
}

func TestANewComputerIsLetInOnce(t *testing.T) {
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	field, stranger := testKey(t, "field"), testKey(t, "field")
	good := testPicture(t, 30)
	assert.Equal(t, http.StatusForbidden, keyed(receiver, field, "/computer", "10.0.100.5", testReport(t, "field", "a")).Code)
	refused := keyed(receiver, field, "/picture?name=a", "10.0.100.5", good)
	assert.Equal(t, http.StatusForbidden, refused.Code)
	assert.Contains(t, refused.Body.String(), notLetIn)
	assert.Empty(t, receiver.status().Cameras)
	asking := receiver.status().Asking
	if !assert.Len(t, asking, 1) {
		return
	}
	assert.Equal(t, field.Code(), asking[0].Code)
	assert.Equal(t, "FIELD", asking[0].Name)
	assert.Equal(t, []string{"a"}, asking[0].Cameras)

	// Only a person at this computer lets it in.
	assert.Equal(t, http.StatusForbidden, sendJSON(t, receiver, "POST", "/api/computers/"+asking[0].ID, "10.0.100.5",
		"localhost:8791", map[string]any{"let_in": true}).Code)
	assert.Equal(t, http.StatusConflict, answer(t, receiver, "nobody", true))
	assert.Equal(t, http.StatusNoContent, answer(t, receiver, asking[0].ID, true))
	assert.Empty(t, receiver.status().Asking)

	// After a restart too, at another address, and nobody else in its place, also while it is off.
	receiver, err = NewReceiver(folder)
	assert.Nil(t, err)
	assert.Equal(t, http.StatusForbidden, request(receiver, "POST", "/picture?name=a", "10.0.100.5", "x", good).Code)
	assert.Equal(t, http.StatusForbidden, keyed(receiver, stranger, "/picture?name=a", "10.0.100.5", good).Code)
	assert.Equal(t, http.StatusForbidden, keyed(receiver, stranger, "/computer", "10.0.100.5", testReport(t, "field", "a")).Code)
	assert.Equal(t, http.StatusForbidden, sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x",
		json.RawMessage(testReport(t, "field", "a"))).Code)
	assert.Equal(t, http.StatusOK, keyed(receiver, field, "/computer", "10.0.100.99", testReport(t, "field", "a")).Code)
	assert.Equal(t, http.StatusNoContent, keyed(receiver, field, "/picture?name=a", "10.0.100.99", good).Code)
	assert.Equal(t, "own", receiver.status().Cameras[0].Key)

	// Its key is taken back: it has to ask again.
	assert.Equal(t, http.StatusNoContent, sendJSON(t, receiver, "DELETE", "/api/computers/field", "127.0.0.1", "localhost:8791", nil).Code)
	assert.Equal(t, http.StatusForbidden, keyed(receiver, field, "/picture?name=a", "10.0.100.99", good).Code)
}

func TestCamerasFromBeforeGoOnUntilTheyHaveAKey(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"the first program's status": {"status.json": `{"time": "2026-12-25T20:00:00Z", "cameras": [{"name": "pi", "live": false},
			{"name": "field-pc", "live": true}]}`},
		"the list without keys": {"known-cameras.json": `{"id": "r", "cameras": [{"name": "pi", "computer_id": "pi-id"},
			{"name": "field-pc", "computer_id": "field"}, {"name": "phone-1", "kind": "phone"}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			for file, text := range files {
				assert.Nil(t, os.WriteFile(filepath.Join(folder, file), []byte(text), 0o644))
			}
			good, now := testPicture(t, 30), time.Now()
			var receiver *Receiver
			restart := func() {
				var err error
				receiver, err = NewReceiver(folder)
				assert.Nil(t, err)
				receiver.now = func() time.Time { return now }
			}
			restart()
			restart() // The second time it reads its own list.
			take := func(camera string) int {
				return request(receiver, "POST", "/picture?name="+camera, "10.0.100.5", "x", good).Code
			}
			assert.Equal(t, http.StatusNoContent, take("pi"))
			assert.Equal(t, http.StatusNoContent, take("field-pc"))
			assert.Equal(t, http.StatusForbidden, take("new"))
			assert.Equal(t, http.StatusForbidden, take("phone-1"))

			// The new program on the same computer goes on at once, and asks for its key to count.
			field := testKey(t, "field")
			now = now.Add(time.Minute)
			receiver.tidy()
			assert.Equal(t, http.StatusOK, keyed(receiver, field, "/computer", "10.0.100.5", testReport(t, "field", "field-pc")).Code)
			assert.Equal(t, http.StatusNoContent, keyed(receiver, field, "/picture?name=field-pc", "10.0.100.5", good).Code)
			asking := receiver.status().Asking
			assert.Len(t, asking, 1)
			assert.True(t, asking[0].Sending)
			assert.Equal(t, http.StatusNoContent, answer(t, receiver, asking[0].ID, true))
			assert.Equal(t, http.StatusNoContent, keyed(receiver, field, "/picture?name=field-pc", "10.0.100.5", good).Code)

			// From then on nobody gets in without it, and the other computer's camera is as before.
			now = now.Add(time.Minute)
			receiver.tidy()
			restart()
			assert.Equal(t, http.StatusForbidden, take("field-pc"))
			assert.Equal(t, http.StatusNoContent, take("pi"))
			// An open computer cannot claim it either.
			assert.Equal(t, http.StatusOK,
				sendJSON(t, receiver, "POST", "/computer", "10.0.100.7", "x", json.RawMessage(testReport(t, "pi-id", "pi", "field-pc"))).Code)
			assert.Equal(t, "field", receiver.feeds["field-pc"].computerID)
		})
	}
}

// The way back: the older program is put on a computer again whose cameras need a key by now.
func TestAnOlderProgramCanBeLetIn(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	now := time.Now()
	receiver.now = func() time.Time { return now }
	field := testKey(t, "field")
	keyed(receiver, field, "/computer", "10.0.100.5", testReport(t, "field", "a"))
	assert.Equal(t, http.StatusNoContent, answer(t, receiver, receiver.status().Asking[0].ID, true))
	assert.Equal(t, http.StatusOK, keyed(receiver, field, "/computer", "10.0.100.5", testReport(t, "field", "a")).Code)
	old := func(from string) int {
		return sendJSON(t, receiver, "POST", "/computer", from, "x", json.RawMessage(testReport(t, "field", "a"))).Code
	}
	assert.Equal(t, http.StatusConflict, old("10.0.100.66"), "not while the real one is there")
	assert.Empty(t, receiver.status().Asking, "and nobody is asked about it")
	now = now.Add(time.Minute)
	assert.Equal(t, http.StatusForbidden, old("10.0.100.5"))
	asking := receiver.status().Asking
	assert.Len(t, asking, 1)
	assert.Empty(t, asking[0].Code)
	assert.Equal(t, http.StatusNoContent, answer(t, receiver, asking[0].ID, true))
	assert.Equal(t, http.StatusOK, old("10.0.100.5"))
	assert.Equal(t, "none", receiver.status().Cameras[0].Key)
}

func TestSignatures(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	now := time.Now()
	receiver.now = func() time.Time { return now }
	key, good, other := testKey(t, "pc"), testPicture(t, 30), testPicture(t, 31)
	receiver.trusted["pc"] = trusted{"pc", "PC", key.public()}
	assert.Equal(t, http.StatusNoContent, keyed(receiver, key, "/picture?name=a", "10.0.100.5", good).Code)

	send := func(change func(r *http.Request), signed, sent []byte) int {
		r := httptest.NewRequest("POST", "/picture?name=a", bytes.NewReader(sent))
		r.RemoteAddr, r.Host = "10.0.100.5:5000", "10.0.100.20:8791"
		r.Header.Set("Content-Type", "image/jpeg")
		key.sign(r, signed)
		change(r)
		recorder := httptest.NewRecorder()
		receiver.ServeHTTP(recorder, r)
		return recorder.Code
	}
	as := func(r *http.Request) {}
	assert.Equal(t, http.StatusNoContent, send(as, good, good))
	assert.Equal(t, http.StatusForbidden, send(as, good, other), "another picture")
	assert.Equal(t, http.StatusForbidden, send(func(r *http.Request) { r.URL.RawQuery = "name=b" }, good, good), "another name")
	assert.Equal(t, http.StatusForbidden, send(func(r *http.Request) { r.Header.Set(proofHeader, "x") }, good, good), "no signature")
	kept := ""
	assert.Equal(t, http.StatusNoContent, send(func(r *http.Request) { kept = r.Header.Get(proofHeader) }, good, good))
	again := func(r *http.Request) { r.Header.Set(proofHeader, kept) }
	assert.Equal(t, http.StatusUnauthorized, send(again, good, good), "the same once more")

	// A challenge holds a little longer than until the next one, and what was sent with it still counts only once.
	now = now.Add(challengeFor + time.Second)
	assert.Equal(t, http.StatusNoContent, send(as, good, good))
	assert.Equal(t, http.StatusUnauthorized, send(again, good, good))
	now = now.Add(3 * challengeFor)
	assert.Equal(t, http.StatusUnauthorized, send(as, good, good), "too old")
	assert.Equal(t, http.StatusNoContent, keyed(receiver, key, "/picture?name=a", "10.0.100.5", good).Code)
}

// Somebody who poses as the receiver must not pass a camera's requests on to the real one.
func TestSignatureIsForOneReceiver(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	key, good := testKey(t, "pc"), testPicture(t, 30)
	receiver.trusted["pc"] = trusted{"pc", "PC", key.public()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "10.0.100.5:5000"
		receiver.ServeHTTP(w, r)
	}))
	defer server.Close()
	send := func(meant string) int {
		r, err := http.NewRequest("POST", server.URL+"/picture?name=a", bytes.NewReader(good))
		assert.Nil(t, err)
		r.Host = meant
		r.Header.Set("Content-Type", "image/jpeg")
		response, err := key.post(http.DefaultClient, r, good)
		assert.Nil(t, err)
		response.Body.Close()
		return response.StatusCode
	}
	assert.Equal(t, http.StatusNoContent, send(strings.TrimPrefix(server.URL, "http://")))
	assert.Equal(t, http.StatusForbidden, send("10.0.100.66:8791"))
}

func TestStrangersCannotFillTheList(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	for range 3 * maxAsking {
		keyed(receiver, testKey(t, "x"), "/computer", "10.0.100.66", testReport(t, "x", "a"))
	}
	assert.Len(t, receiver.status().Asking, maxAskingFromOne)
	field := testKey(t, "field")
	keyed(receiver, field, "/computer", "10.0.100.5", testReport(t, "field", "a"))
	assert.Len(t, receiver.status().Asking, maxAskingFromOne+1)
	assert.Empty(t, receiver.computers)
	for _, one := range receiver.status().Asking {
		if one.Code == field.Code() {
			assert.Equal(t, http.StatusNoContent, answer(t, receiver, one.ID, false))
		}
	}
	keyed(receiver, field, "/computer", "10.0.100.5", testReport(t, "field", "a"))
	assert.Len(t, receiver.status().Asking, maxAskingFromOne, "not now means that it does not come back every second")
}

func TestKeptComputerKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "send-key.txt")
	first, err := KeptComputerKey(path)
	assert.Nil(t, err)
	second, err := KeptComputerKey(path)
	assert.Nil(t, err)
	assert.Equal(t, first.Code(), second.Code())
	assert.Equal(t, first.ID, second.ID)
	assert.Regexp(t, `^[A-Z2-7]{4}-[A-Z2-7]{4}$`, first.Code())
}

// TestAgentIsLetIn is the whole way: a camera program that nobody knows, over a real connection, as from another computer.
func TestAgentIsLetIn(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_FFMPEG", "video")
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			r.RemoteAddr = "10.0.100.5:5000"
		}
		receiver.ServeHTTP(w, r)
	}))
	defer server.CloseClientConnections()
	agent, err := NewAgent(os.Args[0], t.TempDir())
	assert.Nil(t, err)
	agent.listing = func() []Device { return []Device{{KindUSB, "good", "Good"}} }
	assert.Nil(t, agent.Change(func(settings *Settings) error {
		settings.Name, settings.SetUp, settings.To = "pc", true, []string{strings.TrimPrefix(server.URL, "http://")}
		return nil
	}))
	ended := make(chan struct{})
	go func() {
		agent.Run(t.Context())
		close(ended)
	}()
	defer func() {
		agent.Quit()
		<-ended
	}()
	soon := func(what string, is func() bool) {
		assert.Eventually(t, is, 20*time.Second, 50*time.Millisecond, what)
	}
	soon("it asks, and says so on its own page", func() bool {
		asking, page := receiver.status().Asking, agent.pageState()
		return len(asking) == 1 && asking[0].Code == page.Code && page.Waiting && len(page.Cameras) == 1 &&
			strings.Contains(page.Cameras[0].Problem, "Let it in")
	})
	assert.Empty(t, receiver.status().Cameras)
	assert.Equal(t, http.StatusNoContent, answer(t, receiver, receiver.status().Asking[0].ID, true))
	sending := func() bool {
		cameras := receiver.status().Cameras
		return len(cameras) == 1 && cameras[0].Live && cameras[0].Video && cameras[0].State == StateLive
	}
	soon("its pictures and its video come", sending)
	receiver.mutex.Lock()
	assert.Nil(t, receiver.takeKeyBack(agent.settings.ID))
	receiver.mutex.Unlock()
	soon("without its key its video ends too", func() bool { return !receiver.status().Cameras[0].Video })
	soon("and it asks again", func() bool { return len(receiver.status().Asking) == 1 })
	assert.Equal(t, http.StatusNoContent, answer(t, receiver, receiver.status().Asking[0].ID, true))
	soon("let in again, all of it comes back", sending)
}

// Anybody can say another computer's name and cameras. The person who is asked has to hear of it.
func TestAskingInSomebodyElsesName(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	setUpBefore(receiver, "a")
	good := testPicture(t, 30)
	real, stranger, other := testKey(t, "field"), testKey(t, "field"), testKey(t, "other")
	wish := func(key *ComputerKey) asking {
		for _, one := range receiver.status().Asking {
			if one.Code == key.Code() {
				return one
			}
		}
		return asking{}
	}
	report := testReport(t, "field", "a")
	assert.Equal(t, http.StatusNoContent, keyed(receiver, real, "/picture?name=a", "10.0.100.5", good).Code)
	keyed(receiver, real, "/computer", "10.0.100.5", report)
	assert.True(t, wish(real).Sending)
	assert.Empty(t, wish(real).Elsewhere+wish(real).Replaces)
	keyed(receiver, stranger, "/computer", "10.0.100.66", report)
	assert.False(t, wish(stranger).Sending, "the camera is known, but its pictures come from elsewhere")
	assert.Equal(t, "10.0.100.5", wish(stranger).Elsewhere)

	assert.Equal(t, http.StatusNoContent, answer(t, receiver, wish(real).ID, true))
	keyed(receiver, real, "/computer", "10.0.100.5", report)
	keyed(receiver, stranger, "/computer", "10.0.100.66", report)
	keyed(receiver, other, "/computer", "10.0.100.66", testReport(t, "other", "a"))
	assert.Equal(t, "FIELD", wish(stranger).Replaces)
	assert.Empty(t, wish(other).Replaces)
	assert.Equal(t, "FIELD", wish(other).Elsewhere)
}
