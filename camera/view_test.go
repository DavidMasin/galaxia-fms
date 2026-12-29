package camera

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReceiverServesThePage(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	for _, test := range []struct {
		path, kind string
		code       int
	}{
		{"/", "text/html; charset=utf-8", http.StatusOK},
		{"/static/page.js", "text/javascript; charset=utf-8", http.StatusOK},
		{"/static/page.css", "text/css; charset=utf-8", http.StatusOK},
		{"/static/icon.svg", "image/svg+xml", http.StatusOK},
		{"/view/field-pc", "text/html; charset=utf-8", http.StatusOK},
		{"/watch/all", "text/html; charset=utf-8", http.StatusOK},
		{"/static/view.html", "text/plain; charset=utf-8", http.StatusNotFound},
		{"/static/../receiver.go", "text/plain; charset=utf-8", http.StatusNotFound},
		{"/live/nobody", "text/plain; charset=utf-8", http.StatusNotFound},
	} {
		response := request(receiver, "GET", test.path, "127.0.0.1", "localhost:8791", nil)
		assert.Equal(t, test.code, response.Code, test.path)
		assert.Equal(t, test.kind, response.Header().Get("Content-Type"), test.path)
		response = request(receiver, "GET", test.path, "10.0.100.5", "localhost:8791", nil)
		assert.Equal(t, http.StatusForbidden, response.Code, test.path)
	}
}

func TestReceiverLooksBack(t *testing.T) {
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	setUpBefore(receiver, "pi")
	now := time.Now()
	receiver.now = func() time.Time { return now }
	for i := range 3 {
		request(receiver, "POST", "/picture?name=pi", "10.0.100.150", "x", testPicture(t, 30+i))
		now = now.Add(time.Second)
	}
	assert.Nil(t, os.WriteFile(filepath.Join(folder, "history", "camera-pi", "notes.txt"), []byte("not ours"), 0o644))
	var list map[string][]pastPicture
	response := request(receiver, "GET", "/history.json", "127.0.0.1", "localhost:8791", nil)
	assert.Nil(t, json.Unmarshal(response.Body.Bytes(), &list))
	assert.Len(t, list["pi"], 3)
	assert.InDelta(t, time.Now().UnixMilli(), list["pi"][0].At, 5000)
	get := func(path string) *httptest.ResponseRecorder {
		return request(receiver, "GET", "/history/"+path, "127.0.0.1", "localhost:8791", nil)
	}
	assert.Equal(t, testPicture(t, 31), get("pi/"+list["pi"][1].File).Body.Bytes())
	for _, path := range []string{"pi/notes.txt", "pi/", "pi/000000.000.jpg", "../pi/" + list["pi"][0].File, "pi/../../status.json"} {
		assert.Equal(t, http.StatusNotFound, get(path).Code, path)
	}
}

func TestReceiverShowsWhatACameraShouldSee(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	assert.Nil(t, receiver.remember("pi", testPicture(t, 30), true))
	response := request(receiver, "GET", "/right-place/pi", "127.0.0.1", "localhost:8791", nil)
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "image/png", response.Header().Get("Content-Type"))
	for _, name := range []string{"field-pc", "", "../pi", "../known-cameras"} {
		assert.Equal(t, http.StatusNotFound, request(receiver, "GET", "/right-place/"+name, "127.0.0.1", "localhost:8791", nil).Code, name)
	}
	assert.Equal(t, http.StatusForbidden, request(receiver, "GET", "/right-place/pi", "10.0.100.5", "10.0.100.20:8791", nil).Code)
}

func TestReceiverSendsVideoOverAWebSocket(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	stream := newVideoStream()
	receiver.feeds["pi"] = &feed{Name: "pi", Live: true, Video: true, video: stream}
	server := httptest.NewServer(receiver)
	defer server.Close()
	address, _ := url.Parse(server.URL)
	live := "ws://localhost:" + address.Port() + "/live/pi"

	_, response, err := websocket.DefaultDialer.Dial(live, http.Header{"Origin": {"http://evil.example"}})
	assert.NotNil(t, err)
	assert.Equal(t, http.StatusForbidden, response.StatusCode)

	connection, _, err := websocket.DefaultDialer.Dial(live, nil)
	assert.Nil(t, err)
	assert.Eventually(t, func() bool {
		stream.mutex.Lock()
		defer stream.mutex.Unlock()
		return len(stream.watchers) == 1
	}, time.Second, 5*time.Millisecond)
	stream.send([]byte("start"))
	_, piece, err := connection.ReadMessage()
	assert.Nil(t, err)
	assert.Equal(t, "start", string(piece))
	// A page that is closed is let go.
	connection.Close()
	assert.Eventually(t, func() bool {
		stream.mutex.Lock()
		defer stream.mutex.Unlock()
		return len(stream.watchers) == 0
	}, time.Second, 5*time.Millisecond)
}

func TestReceiverAsksTheFollowProgram(t *testing.T) {
	var asked []string
	follow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type")+" "+string(body))
		if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "only from this page", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("{}"))
	}))
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	receiver.followAddress = strings.TrimPrefix(follow.URL, "http://")
	origin := "http://localhost:8791"
	ask := func(method, path, from, kind, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = from+":5000", "localhost:8791"
		r.Header.Set("Content-Type", kind)
		r.Header.Set("Origin", origin)
		recorder := httptest.NewRecorder()
		receiver.ServeHTTP(recorder, r)
		return recorder.Code
	}
	const here, stop = "127.0.0.1", `{"do":"stop"}`
	assert.Equal(t, http.StatusOK, ask("POST", "/follow/act", here, "application/json", stop))
	assert.Equal(t, http.StatusOK, ask("GET", "/follow/status.json", here, "", ""))
	// Another site's page can send this type, so the follow program has to see it and refuse.
	assert.Equal(t, http.StatusForbidden, ask("POST", "/follow/act", here, "text/plain", stop))
	assert.Len(t, asked, 3)
	assert.Equal(t, "POST /act application/json "+stop, asked[0])

	assert.Equal(t, http.StatusForbidden, ask("POST", "/follow/act", "10.0.100.5", "application/json", stop))
	// Nor is any other page's order taken, whatever its type.
	for _, other := range []string{"", "http://evil.example", "http://localhost:8080", "null"} {
		origin = other
		assert.Equal(t, http.StatusForbidden, ask("POST", "/follow/act", here, "application/json", stop), other)
	}
	origin = "http://localhost:8791"
	// A computer that may look at the cameras gets the bare pages and nothing of this.
	receiver.Viewers, _ = ParseViewers("10.0.100.5")
	for _, target := range []string{"GET /view/all", "GET /static/player.js", "GET /", "GET /follow/status.json", "POST /follow/act", "GET /history.json",
		"GET /history/pi/120000.000.jpg"} {
		method, path, _ := strings.Cut(target, " ")
		r := httptest.NewRequest(method, path, strings.NewReader(stop))
		r.RemoteAddr, r.Host = "10.0.100.5:5000", "10.0.100.20:8791"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://10.0.100.20:8791")
		recorder := httptest.NewRecorder()
		receiver.ServeHTTP(recorder, r)
		assert.Equal(t, path != "/view/all" && path != "/static/player.js", recorder.Code == http.StatusForbidden, target)
	}
	assert.Len(t, asked, 3)
	assert.Equal(t, http.StatusNotFound, ask("GET", "/follow/", here, "", ""))
	assert.Equal(t, http.StatusNotFound, ask("POST", "/follow/status.json", here, "application/json", "{}"))
	assert.Len(t, asked, 3)
	follow.Close()
	assert.Equal(t, http.StatusBadGateway, ask("POST", "/follow/act", here, "application/json", stop))
}
