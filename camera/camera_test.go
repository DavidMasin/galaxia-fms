package camera

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func testPicture(t *testing.T, width int) []byte {
	var buffer bytes.Buffer
	assert.Nil(t, jpeg.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, width, 20)), nil))
	return buffer.Bytes()
}

func request(receiver *Receiver, method, target, from, host string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	r.RemoteAddr = from + ":5000"
	r.Host = host
	r.Header.Set("Content-Type", "image/jpeg")
	recorder := httptest.NewRecorder()
	receiver.ServeHTTP(recorder, r)
	return recorder
}

func TestReceiverKeepsTheNewestPicture(t *testing.T) {
	folder := t.TempDir()
	latest := filepath.Join(folder, "camera-pi.jpg")
	assert.Nil(t, os.WriteFile(latest, []byte("from yesterday"), 0o644))
	assert.Nil(t, os.WriteFile(filepath.Join(folder, "mine.jpg"), []byte("not ours"), 0o644))
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	assert.NoFileExists(t, latest)
	assert.FileExists(t, filepath.Join(folder, "mine.jpg"))

	now := time.Now()
	receiver.now = func() time.Time { return now }
	for _, width := range []int{30, 40} {
		response := request(receiver, "POST", "/picture?name=pi", "10.0.100.150", "10.0.100.20:8791", testPicture(t, width))
		assert.Equal(t, http.StatusNoContent, response.Code)
		now = now.Add(time.Second)
	}
	saved, err := os.ReadFile(latest)
	assert.Nil(t, err)
	assert.Equal(t, testPicture(t, 40), saved)
	history, _ := filepath.Glob(filepath.Join(folder, "history", "camera-pi", "*.jpg"))
	assert.Len(t, history, 2)
	assert.Equal(t, saved, request(receiver, "GET", "/picture/pi", "127.0.0.1", "localhost:8791", nil).Body.Bytes())

	// A silent camera's last picture is not left there to be taken for the field now.
	now = now.Add(staleAfter + time.Second)
	receiver.tidy()
	assert.NoFileExists(t, latest)
	assert.Equal(t, http.StatusNotFound, request(receiver, "GET", "/picture/pi", "127.0.0.1", "localhost:8791", nil).Code)
	assert.False(t, receiver.status().Cameras[0].Live)

	now = now.Add(keepHistory)
	receiver.tidy()
	history, _ = filepath.Glob(filepath.Join(folder, "history", "camera-pi", "*.jpg"))
	assert.Empty(t, history)
}

func TestReceiverSavesOnePictureASecond(t *testing.T) {
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	now := time.Now()
	receiver.now = func() time.Time { return now }
	for i := range 21 {
		picture := testPicture(t, 30+i)
		assert.Equal(t, http.StatusNoContent, request(receiver, "POST", "/picture?name=pi", "10.0.100.150", "x", picture).Code)
		assert.Equal(t, picture, request(receiver, "GET", "/picture/pi", "127.0.0.1", "localhost:8791", nil).Body.Bytes())
		now = now.Add(100 * time.Millisecond)
	}
	history, _ := filepath.Glob(filepath.Join(folder, "history", "camera-pi", "*.jpg"))
	assert.Len(t, history, 3)
}

func TestReceiverRefuses(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	good := testPicture(t, 30)
	assert.Equal(t, http.StatusNoContent, request(receiver, "POST", "/picture?name=a", "10.0.100.5", "x", good).Code)
	for _, test := range []struct {
		name, method, target, from, host string
		body                             []byte
		code                             int
	}{
		{"a name that is a path", "POST", "/picture?name=../a", "10.0.100.5", "x", good, http.StatusBadRequest},
		{"no name", "POST", "/picture", "10.0.100.5", "x", good, http.StatusBadRequest},
		{"no picture", "POST", "/picture?name=b", "10.0.100.5", "x", []byte("hello"), http.StatusBadRequest},
		{"a huge picture", "POST", "/picture?name=b", "10.0.100.5", "x", testPicture(t, 5000), http.StatusBadRequest},
		{"the internet", "POST", "/picture?name=b", "8.8.8.8", "x", good, http.StatusForbidden},
		{"a name in use", "POST", "/picture?name=a", "10.0.100.6", "x", good, http.StatusConflict},
		{"looking from elsewhere", "GET", "/picture/a", "10.0.100.5", "localhost:8791", nil, http.StatusForbidden},
		{"another site's name", "GET", "/picture/a", "127.0.0.1", "evil.example:8791", nil, http.StatusForbidden},
	} {
		assert.Equal(t, test.code, request(receiver, test.method, test.target, test.from, test.host, test.body).Code, test.name)
	}
}

func TestSplitPictures(t *testing.T) {
	first, second := testPicture(t, 30), testPicture(t, 700)
	stream := append(append(append([]byte{}, first...), second...), first[:50]...)
	var pictures [][]byte
	assert.Nil(t, splitPictures(iotest.HalfReader(bytes.NewReader(stream)), func(picture []byte) {
		pictures = append(pictures, picture)
	}))
	assert.Equal(t, [][]byte{first, second}, pictures)
}

func TestParseDirectShow(t *testing.T) {
	output := "[dshow @ 000001] \"HD Webcam C270\" (video)\r\n" +
		"[dshow @ 000001]   Alternative name \"@device_pnp_\\\\?\\usb#1\"\r\n" +
		"[dshow @ 000001] \"HD Webcam C270\" (none)\r\n" +
		"[dshow @ 000001]   Alternative name \"@device_pnp_\\\\?\\usb#2\"\r\n" +
		"[dshow @ 000001] \"OBS Virtual Camera\" (video)\r\n" +
		"[dshow @ 000001]   Alternative name \"@device_sw_3\"\r\n" +
		"[dshow @ 000001] \"Microphone (HD Webcam C270)\" (audio)\r\n" +
		"[dshow @ 000001]   Alternative name \"@device_cm_4\"\r\n" +
		"[in#0 @ 000002] Error opening input: Immediate exit requested\r\n"
	assert.Equal(t, []Device{
		{Kind: KindUSB, ID: `@device_pnp_\\?\usb#1`, Name: "HD Webcam C270"},
		{Kind: KindUSB, ID: `@device_pnp_\\?\usb#2`, Name: "HD Webcam C270"},
	}, parseDirectShow(output))
}

func TestOnlyColour(t *testing.T) {
	webcam := Device{Name: "HD Webcam C270"}
	colour := Device{Name: "Intel(R) RealSense(TM) Depth Camera 435i with RGB Module RGB"}
	depth := Device{Name: "Intel(R) RealSense(TM) Depth Camera 435i with RGB Module Depth"}
	assert.Equal(t, []Device{webcam, colour}, onlyColour([]Device{depth, webcam, colour}))
	assert.Equal(t, []Device{webcam, depth}, onlyColour([]Device{webcam, depth}))
	assert.Empty(t, onlyColour(nil))
}

func TestInputArguments(t *testing.T) {
	assert.Equal(t, []string{"-f", "dshow", "-rtbufsize", "64M", "-vcodec", "mjpeg", "-video_size", "1280x720", "-i", "video=cam"},
		inputArguments("windows", "cam", true, true))
	assert.Equal(t, []string{"-f", "dshow", "-rtbufsize", "64M", "-i", "video=cam"}, inputArguments("windows", "cam", false, false))
	assert.Equal(t, []string{"-f", "v4l2", "-input_format", "mjpeg", "-video_size", "1280x720", "-i", "/dev/video0"},
		inputArguments("linux", "/dev/video0", true, true))
}

func testBox(kind, content string) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(8+len(content))), kind+content...)
}

func TestVideoStream(t *testing.T) {
	stream := newVideoStream()
	early := stream.watch()
	start := append(testBox("ftyp", "a"), testBox("moov", "b")...)
	first, second := append(testBox("moof", "1"), testBox("mdat", "one")...), append(testBox("moof", "2"), testBox("mdat", "two")...)
	assert.Nil(t, stream.readFrom(iotest.OneByteReader(bytes.NewReader(append(append([]byte{}, start...), first...)))))
	late := stream.watch()
	assert.Nil(t, stream.readFrom(bytes.NewReader(append(append([]byte{}, start...), second...))))
	assert.Equal(t, start, <-early)
	assert.Equal(t, first, <-early)
	assert.Equal(t, start, <-late)
	// One that never reads is let go, and the others go on.
	for range 100 {
		stream.send(first)
	}
	assert.Empty(t, stream.watchers)
	stream.end()
	_, open := <-stream.watch()
	assert.False(t, open)
	assert.NotNil(t, newVideoStream().readFrom(bytes.NewReader([]byte("this is not a video at all"))))
}

func TestReceiverPassesVideoOn(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	server := httptest.NewServer(receiver)
	defer server.Close()
	post := func(target, kind string, body io.Reader) int {
		response, err := http.Post(server.URL+target, kind, body)
		assert.Nil(t, err)
		response.Body.Close()
		return response.StatusCode
	}
	assert.Equal(t, http.StatusConflict, post("/video?name=pi", "video/mp4", bytes.NewReader(nil)))
	assert.Equal(t, http.StatusNoContent, post("/picture?name=pi", "image/jpeg", bytes.NewReader(testPicture(t, 30))))
	assert.Equal(t, http.StatusUnsupportedMediaType, post("/video?name=pi", "text/plain", bytes.NewReader(nil)))

	reader, writer := io.Pipe()
	ended := make(chan int)
	go func() { ended <- post("/video?name=pi", "video/mp4", reader) }()
	start := append(testBox("ftyp", "a"), testBox("moov", "b")...)
	_, _ = writer.Write(start)
	assert.Eventually(t, func() bool { return receiver.status().Cameras[0].Video }, time.Second, 5*time.Millisecond)
	address, _ := url.Parse(server.URL)
	response, err := http.Get("http://127.0.0.1:" + address.Port() + "/video/pi")
	assert.Nil(t, err)
	defer response.Body.Close()
	piece := append(testBox("moof", "1"), testBox("mdat", "one")...)
	_, _ = writer.Write(piece)
	got := make([]byte, len(start)+len(piece))
	_, err = io.ReadFull(response.Body, got)
	assert.Nil(t, err)
	assert.Equal(t, append(start, piece...), got)
	writer.Close()
	assert.Equal(t, http.StatusNoContent, <-ended)
	assert.False(t, receiver.status().Cameras[0].Video)
}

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
