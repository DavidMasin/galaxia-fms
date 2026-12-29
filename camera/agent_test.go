package camera

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v3"
	"image"
	"image/color"
	"image/jpeg"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain lets this test program play ffmpeg: a camera that gives a picture every 20 ms and breaks after 25.
func TestMain(m *testing.M) {
	if os.Getenv("GALAXIA_FAKE_CONTROLS") != "" && slices.Contains(os.Args, "controls") {
		openControls = func(id string) (cameraControls, error) { return fakeCamera(id), nil }
		if DoControls(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("GALAXIA_FAKE_FFMPEG") == "" {
		os.Exit(m.Run())
	}
	if strings.Contains(strings.Join(os.Args, " "), "busy") {
		fmt.Fprint(os.Stderr, "Device or resource busy")
		os.Exit(1)
	}
	if strings.Contains(strings.Join(os.Args, " "), "rtsp://") {
		fmt.Fprintf(os.Stderr, "%v\nError opening input: Server returned 401 Unauthorized", os.Args)
		os.Exit(1)
	}
	if mode := os.Getenv("GALAXIA_FAKE_FFMPEG"); mode == "video" || mode == "slow" {
		fakeVideo(strings.TrimPrefix(os.Args[len(os.Args)-1], "tcp://"), mode == "slow")
	}
	for i := range 25 {
		picture := image.NewGray(image.Rect(0, 0, 32, 32))
		picture.SetGray(i, i, color.Gray{Y: 255})
		_ = jpeg.Encode(os.Stdout, picture, nil)
		time.Sleep(20 * time.Millisecond)
	}
	os.Exit(1)
}

func TestAdopt(t *testing.T) {
	camera := func(id, model string) Device { return Device{Kind: KindUSB, ID: id, Name: model} }
	names := func(settings Settings) string {
		text := []string{}
		for _, one := range settings.Cameras {
			text = append(text, fmt.Sprintf("%s=%s:%t", one.Name, one.ID, one.On))
		}
		return strings.Join(text, " ")
	}
	settings := Settings{Name: "pc", AddPlugged: true}
	// Before a person chose, nothing is used: it could be a laptop's own camera.
	assert.True(t, settings.adopt([]Device{camera("1", "C270"), camera("2", "C270")}))
	assert.Equal(t, "pc=1:false pc-2=2:false", names(settings))
	assert.False(t, settings.adopt([]Device{camera("2", "C270")}))

	settings.SetUp = true
	settings.Cameras[0].On, settings.Cameras[1].On = true, true
	// One camera in another port keeps its name.
	assert.True(t, settings.adopt([]Device{camera("3", "C270"), camera("2", "C270")}))
	assert.Equal(t, "pc=3:true pc-2=2:true", names(settings))
	// Both in other ports: which is which is not known, and a wrong name would be a wrong place on the field.
	assert.True(t, settings.adopt([]Device{camera("8", "C270"), camera("9", "C270")}))
	assert.Equal(t, "pc=3:true pc-2=2:true pc-3=8:true pc-4=9:true", names(settings))
	// Another model is another camera, and is used at once.
	settings = Settings{Name: "pc", SetUp: true, AddPlugged: true, Cameras: []CameraSettings{{Name: "pc", Kind: KindUSB,
		ID: "1", Device: "C270", On: true}}}
	settings.adopt([]Device{camera("4", "Brio")})
	assert.Equal(t, "pc=1:true pc-2=4:true", names(settings))
	settings.AddPlugged = false
	settings.adopt([]Device{camera("5", "C920")})
	assert.Equal(t, "pc=1:true pc-2=4:true pc-3=5:false", names(settings))
}

// David's cameras were measured under the names that the program gave them before it had settings: the name, and -2 and
// so on behind it, in ffmpeg's order.
func TestFirstRunKeepsTheOldNames(t *testing.T) {
	output := "[dshow @ 1] \"HD Webcam C270\" (video)\n[dshow @ 1]   Alternative name \"@one\"\n" +
		"[dshow @ 1] \"HD Webcam C270\" (video)\n[dshow @ 1]   Alternative name \"@two\"\n"
	settings := Settings{Name: "field-pc", SetUp: true, AddPlugged: true}
	settings.adopt(parseDirectShow(output))
	assert.Len(t, settings.Cameras, 2)
	assert.Equal(t, "field-pc @one", settings.Cameras[0].Name+" "+settings.Cameras[0].ID)
	assert.Equal(t, "field-pc-2 @two", settings.Cameras[1].Name+" "+settings.Cameras[1].ID)
	assert.True(t, settings.Cameras[0].On && settings.Cameras[1].On)
	pi := Settings{Name: "pi", SetUp: true, AddPlugged: true}
	pi.adopt([]Device{{KindUSB, "/dev/v4l/by-id/usb-Brio", "Brio 100"}})
	assert.Equal(t, "pi", pi.Cameras[0].Name)
}

// A camera on another port keeps its name, and a person hears of it until they have looked.
func TestMovedCameraIsToBeChecked(t *testing.T) {
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	setUpBefore(receiver, "a")
	report := func(id string, movedAt time.Time) string {
		sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x", Report{ID: id, Name: "FIELD",
			Cameras: []ReportCamera{{Name: "a", MovedAt: movedAt, SenderState: SenderState{State: StateLive}}}})
		return receiver.status().Cameras[0].Check
	}
	moved := time.Now()
	assert.Empty(t, report("pc", time.Time{}))
	assert.NotEmpty(t, report("pc", moved))
	receiver, err = NewReceiver(folder)
	assert.Nil(t, err)
	assert.NotEmpty(t, report("pc", moved))
	assert.Equal(t, http.StatusConflict,
		sendJSON(t, receiver, "POST", "/api/cameras/a", "127.0.0.1", "localhost:8791", map[string]any{"checked": true}).Code)
	request(receiver, "POST", "/picture?name=a", "10.0.100.5", "x", testPicture(t, 320))
	assert.Equal(t, http.StatusNoContent,
		sendJSON(t, receiver, "POST", "/api/cameras/a", "127.0.0.1", "localhost:8791", map[string]any{"checked": true}).Code)
	assert.Empty(t, report("pc", moved))
	assert.NotEmpty(t, report("pc", moved.Add(time.Minute)))
}

// The first start of this program on a computer whose older one only sent pictures moves no camera.
func TestFirstReportOfAKnownCamera(t *testing.T) {
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	setUpBefore(receiver, "field-pc")
	request(receiver, "POST", "/picture?name=field-pc", "10.0.100.5", "x", testPicture(t, 320))
	receiver.status()
	receiver, err = NewReceiver(folder)
	assert.Nil(t, err)
	from := map[string]string{"new": "10.0.100.5", "other": "127.0.0.1"} // This computer itself needs no key.
	for _, id := range []string{"new", "new", "other"} {
		sendJSON(t, receiver, "POST", "/computer", from[id], "x", Report{ID: id, Name: "FIELD",
			Cameras: []ReportCamera{{Name: "field-pc", SenderState: SenderState{State: StateLive}}}})
		if id == "new" {
			assert.Empty(t, receiver.status().Cameras[0].Check)
		}
		receiver.computers[id].lastSeen = time.Time{}
	}
	assert.Contains(t, receiver.status().Cameras[0].Check, "another computer")
}

func TestCard(t *testing.T) {
	from, drive := t.TempDir(), t.TempDir()
	card := Card{Drive: drive, Name: "pi-2", WiFi: `Tent: "5"`, WiFiPassword: "a'b: #c d", Country: "IL"}
	assert.ErrorContains(t, card.Write(from), "not a card")
	for _, name := range []string{"cmdline.txt", "config.txt"} {
		assert.Nil(t, os.WriteFile(filepath.Join(drive, name), nil, 0o644))
	}
	assert.ErrorContains(t, card.Write(from), "too old")
	assert.Nil(t, os.WriteFile(filepath.Join(drive, "user-data"), nil, 0o644))
	for _, name := range piFiles {
		assert.Nil(t, os.WriteFile(filepath.Join(from, name), []byte("one\r\ntwo"), 0o644))
	}
	assert.Nil(t, card.Write(from))
	script, _ := os.ReadFile(filepath.Join(drive, "galaxia-camera", "install.sh"))
	assert.Equal(t, "one\ntwo", string(script))
	program, _ := os.ReadFile(filepath.Join(drive, "galaxia-camera", "galaxia-camera-arm64"))
	assert.Equal(t, "one\r\ntwo", string(program))
	user, _ := os.ReadFile(filepath.Join(drive, "user-data"))
	assert.True(t, strings.HasPrefix(string(user), "#cloud-config\n"))
	assert.Contains(t, string(user), "install.sh pi-2\n")
	// The card comes back from a Pi that protected it.
	assert.Nil(t, os.WriteFile(filepath.Join(drive, "cmdline.txt"), []byte("overlayroot=tmpfs console=tty1 quiet\n"), 0o644))
	assert.Nil(t, os.WriteFile(filepath.Join(drive, "galaxia-settings.json"), []byte("{}"), 0o644))
	card.Protect = true
	assert.Nil(t, card.Write(from))
	line, _ := os.ReadFile(filepath.Join(drive, "cmdline.txt"))
	assert.Equal(t, "console=tty1 quiet\n", string(line))
	assert.NoFileExists(t, filepath.Join(drive, "galaxia-settings.json"))
	user, _ = os.ReadFile(filepath.Join(drive, "user-data"))
	assert.Contains(t, string(user), "install.sh --protect pi-2\n")
	network, _ := os.ReadFile(filepath.Join(drive, "network-config"))
	var read map[string]any
	assert.Nil(t, yaml.Unmarshal(network, &read))
	assert.Contains(t, fmt.Sprint(read), `map[Tent: "5":map[password:a'b: #c d]]`)
	card.WiFiPassword = "short"
	assert.NotNil(t, card.Write(from))
}

func TestSettingsSurviveABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	assert.Nil(t, os.WriteFile(path, []byte(`{"name": "fie`), 0o644))
	settings, err := LoadSettings(path)
	assert.Nil(t, err)
	assert.True(t, ValidName(settings.Name))
	assert.NotEmpty(t, settings.ID)
	assert.FileExists(t, path+".broken")
	assert.Nil(t, settings.save(path))
	again, err := LoadSettings(path)
	assert.Nil(t, err)
	assert.Equal(t, settings.ID, again.ID)

	assert.Equal(t, "desktop-ab-12", nameFrom("DESKTOP_ab 12"))
	assert.Equal(t, "camera", nameFrom("מצלמה"))
	assert.True(t, ValidName(nameFrom(strings.Repeat("long-", 20))+"-16"))
}

func TestChooseReceiver(t *testing.T) {
	field := Found{ID: "a", Address: "10.0.100.20:8791"}
	other := Found{ID: "b", Address: "10.0.100.30:8791"}
	school := Found{ID: "c", Address: "10.10.3.4:8791"}
	for _, test := range []struct {
		name    string
		current Found
		found   []Found
		want    string
	}{
		{"the only one", Found{}, []Found{field}, "10.0.100.20:8791"},
		{"not one on the venue's network", Found{}, []Found{school}, ""},
		{"beside one on the venue's network", Found{}, []Found{school, field}, "10.0.100.20:8791"},
		{"a person has to choose", Found{}, []Found{field, other}, ""},
		{"the one from before, at its new address", Found{ID: "a", Address: "10.0.100.99:8791"}, []Found{other, field},
			"10.0.100.20:8791"},
		{"never another one than before", Found{ID: "a"}, []Found{other}, ""},
	} {
		chosen, ok := chooseReceiver(test.current, test.found)
		assert.Equal(t, test.want, chosen.Address, test.name)
		assert.Equal(t, test.want != "", ok, test.name)
	}
}

func TestFind(t *testing.T) {
	connection, err := net.ListenPacket("udp4", "127.0.0.1:0")
	assert.Nil(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go answerFinders(ctx, connection, "the-one", 8791)
	port := connection.LocalAddr().(*net.UDPAddr).Port
	found := find(ctx, []net.IP{net.IPv4(127, 0, 0, 1)}, port, 300*time.Millisecond)
	if assert.Len(t, found, 1) {
		assert.Equal(t, "the-one", found[0].ID)
		assert.Equal(t, "127.0.0.1:8791", found[0].Address)
	}
	assert.True(t, isLocal(&net.UDPAddr{IP: net.IPv4(10, 0, 100, 5)}))
	assert.False(t, isLocal(&net.UDPAddr{IP: net.IPv4(8, 8, 8, 8)}), "the internet gets no answer")
}

func TestNetworkCameras(t *testing.T) {
	for address, good := range map[string]bool{"rtsp://10.0.100.60/stream": true, "http://a:b@10.0.100.61:8080/video": true,
		"file:///etc/passwd": false, "concat:a|b": false, "-i": false, "10.0.100.60": false, "": false} {
		assert.Equal(t, good, CheckNetworkAddress(address) == nil, address)
	}
	assert.NotContains(t, withoutPassword("rtsp://me:secret@10.0.100.60/stream"), "secret")
}

func TestExplain(t *testing.T) {
	usb, network := Source{Kind: KindUSB}, Source{Kind: KindNetwork}
	for _, test := range []struct {
		source      Source
		text, state string
	}{
		{usb, "/dev/video0: Device or resource busy", StateBusy},
		{usb, "Could not run graph (sometimes caused by a device already in use by other application)", StateBusy},
		{usb, "Could not find video device with name [cam] among source devices", StateUnplugged},
		{usb, "something new", StateError},
		{network, "Server returned 401 Unauthorized", StateError},
		{network, "Connection refused", StateError},
	} {
		state, problem := explain(test.source, errors.New(test.text))
		assert.Equal(t, test.state, state, test.text)
		assert.NotEmpty(t, problem)
	}
}

func TestFrozenPicture(t *testing.T) {
	var watch watch
	restarts := 0
	for range 5 * frozenAfter {
		if watch.frozen([]byte("the same")) {
			restarts++
		}
	}
	assert.Equal(t, 1, restarts)
	assert.False(t, watch.frozen([]byte("another")))
}

func TestPiProblem(t *testing.T) {
	assert.Empty(t, piProblem("throttled=0x0\n"))
	assert.Empty(t, piProblem("something else"))
	assert.Contains(t, piProblem("throttled=0x50005"), "too little power now")
	assert.Contains(t, piProblem("throttled=0x50000"), "had too little power")
	assert.Contains(t, piProblem("throttled=0x8"), "too hot")
}

func TestParsePiCameras(t *testing.T) {
	output := "Available cameras\n-----------------\n" +
		"0 : imx708 [4608x2592 10-bit RGGB] (/base/axi/pcie@120000/rp1/i2c@88000/imx708@1a)\n" +
		"    Modes: 'SRGGB10_CSI2P' : 1536x864 [120.13 fps - (768, 432)/3072x1728 crop]\n" +
		"1 : Brio 100 [1920x1080] (/base/scb/pcie@7d500000/pci@0,0/usb@0,0-1.3:1.0-046d:094c)\n"
	assert.Equal(t, []Device{{Kind: KindPi, ID: "0", Name: "Pi camera imx708"}}, parsePiCameras(output))
}

func sendJSON(t *testing.T, receiver *Receiver, method, target, from, host string, what any) *httptest.ResponseRecorder {
	body, err := json.Marshal(what)
	assert.Nil(t, err)
	r := httptest.NewRequest(method, target, strings.NewReader(string(body)))
	r.RemoteAddr, r.Host = from+":5000", host
	r.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	receiver.ServeHTTP(recorder, r)
	return recorder
}

func TestReportsAndChanges(t *testing.T) {
	folder := t.TempDir()
	receiver, err := NewReceiver(folder)
	assert.Nil(t, err)
	setUpBefore(receiver, "left", "right")
	now := time.Now()
	receiver.now = func() time.Time { return now }
	report := func(names ...string) []Command {
		said := Report{ID: "pc-id", Name: "FIELD", Cameras: []ReportCamera{}}
		for _, name := range names {
			said.Cameras = append(said.Cameras, ReportCamera{Name: name, Kind: KindUSB, Device: "C270",
				SenderState: SenderState{State: StateUnplugged, Problem: "The camera is not plugged in."}})
		}
		response := sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "10.0.100.20:8791", said)
		assert.Equal(t, http.StatusOK, response.Code)
		var answer struct{ Commands []Command }
		assert.Nil(t, json.Unmarshal(response.Body.Bytes(), &answer))
		return answer.Commands
	}
	state := func(name string) string {
		for _, one := range receiver.status().Cameras {
			if one.Name == name {
				return one.State
			}
		}
		return "gone"
	}
	change := func(method, target string, what any) int {
		return sendJSON(t, receiver, method, target, "127.0.0.1", "localhost:8791", what).Code
	}
	assert.Empty(t, report("left", "right"))
	assert.Equal(t, StateUnplugged, state("left"))
	assert.Equal(t, http.StatusNoContent, request(receiver, "POST", "/picture?name=left", "10.0.100.5", "x", testPicture(t, 30)).Code)
	assert.Equal(t, StateLive, state("left"))

	assert.Equal(t, http.StatusNoContent, change("POST", "/api/cameras/right", map[string]any{"label": "Right side", "order": 1}))
	assert.Equal(t, "right", receiver.status().Cameras[0].Name)
	assert.Equal(t, http.StatusNoContent, change("POST", "/api/cameras/left", map[string]any{"on": false}))
	assert.Equal(t, http.StatusNoContent, change("POST", "/api/cameras", map[string]any{"url": "rtsp://10.0.100.60/a"}))
	assert.Equal(t, http.StatusConflict, change("POST", "/api/cameras", map[string]any{"url": "file:///etc/passwd"}))
	assert.Equal(t, http.StatusNotFound, change("POST", "/api/cameras/nobody", map[string]any{"order": 1}))
	assert.Equal(t, http.StatusForbidden,
		sendJSON(t, receiver, "POST", "/api/cameras/left", "10.0.100.5", "10.0.100.20:8791", map[string]any{"order": 1}).Code)
	off := false
	assert.Equal(t, []Command{{Camera: "left", On: &off}, {AddURL: "rtsp://10.0.100.60/a"}}, report("left", "right"))
	assert.Empty(t, report("left", "right"))

	// A removed camera does not come back with the report that carries the news to its computer.
	assert.Equal(t, http.StatusNoContent, change("DELETE", "/api/cameras/right", nil))
	assert.Equal(t, []Command{{Camera: "right", Remove: true}}, report("left", "right"))
	assert.Equal(t, "gone", state("right"))
	assert.Empty(t, report("left", "right"))
	assert.Equal(t, http.StatusNoContent, change("POST", "/api/cameras/right", map[string]any{"label": "Right side"}))

	now = now.Add(computerSilentAfter + time.Second)
	receiver.tidy()
	assert.Equal(t, StateSilent, state("left"))
	assert.Equal(t, http.StatusConflict, change("POST", "/api/cameras/left", map[string]any{"on": true}))

	// After a restart it is known who is missing, and what people called it.
	again, err := NewReceiver(folder)
	assert.Nil(t, err)
	assert.Equal(t, receiver.ID(), again.ID())
	cameras := again.status().Cameras
	assert.Len(t, cameras, 2)
	assert.Equal(t, "Right side", cameras[1].Label)
	assert.Equal(t, StateSilent, cameras[1].State)
}

func TestViewers(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	receiver.Viewers, err = ParseViewers("10.0.100.5, 10.0.100.128/25")
	assert.Nil(t, err)
	for _, test := range []struct {
		from, host string
		code       int
	}{
		{"10.0.100.5", "10.0.100.20:8791", http.StatusOK},
		{"10.0.100.200", "10.0.100.20:8791", http.StatusOK},
		{"10.0.100.6", "10.0.100.20:8791", http.StatusForbidden},
		{"10.0.100.5", "evil.example:8791", http.StatusForbidden},
	} {
		assert.Equal(t, test.code, request(receiver, "GET", "/cameras.json", test.from, test.host, nil).Code, test)
	}
	// Looking is not changing, and not looking back either.
	for _, path := range []string{"/", "/api/cameras/a", "/follow/act", "/follow/", "/history/a"} {
		assert.Equal(t, http.StatusForbidden, request(receiver, "GET", path, "10.0.100.5", "10.0.100.20:8791", nil).Code, path)
		assert.Equal(t, http.StatusForbidden, request(receiver, "POST", path, "10.0.100.5", "10.0.100.20:8791", nil).Code, path)
	}
	_, err = ParseViewers("field-pc")
	assert.NotNil(t, err)
}

// A camera that breaks every half second, and one that is busy.
func TestAgentKeepsCamerasGoing(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_FFMPEG", "1")
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	server := httptest.NewServer(receiver)
	defer server.Close()
	agent, err := NewAgent(os.Args[0], t.TempDir())
	assert.Nil(t, err)
	devices := []Device{{KindUSB, "good", "Good"}, {KindUSB, "busy", "Busy"}}
	agent.listing = func() []Device { return devices }
	assert.Nil(t, agent.Change(func(settings *Settings) error {
		settings.Name, settings.SetUp, settings.To = "pc", true, []string{strings.TrimPrefix(server.URL, "http://")}
		return nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		agent.Run(ctx)
		close(ended)
	}()
	assert.Eventually(t, func() bool {
		cameras := receiver.status().Cameras
		return len(cameras) == 2 && cameras[0].State == StateLive && cameras[0].Restarts > 0 &&
			cameras[1].State == StateBusy
	}, 20*time.Second, 50*time.Millisecond)
	// From the setup page, on this computer only.
	page := func(from, host string) int {
		r := httptest.NewRequest("GET", "/state.json", nil)
		r.RemoteAddr, r.Host = from, host
		recorder := httptest.NewRecorder()
		agent.ServeHTTP(recorder, r)
		return recorder.Code
	}
	assert.Equal(t, http.StatusOK, page("127.0.0.1:5000", "localhost:8793"))
	assert.Equal(t, http.StatusForbidden, page("127.0.0.1:5000", "evil.example:8793"))
	assert.Equal(t, http.StatusForbidden, page("10.0.100.5:5000", "10.0.100.20:8793"))
	cancel()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the agent does not stop")
	}
}

func TestFirewallPermissionRefused(t *testing.T) {
	agent, err := NewAgent("ffmpeg", t.TempDir())
	assert.Nil(t, err)
	refused := errors.New("the permission was not given")
	agent.OpenFirewall = func() error { return refused }
	on := true
	assert.ErrorContains(t, agent.do(t.Context(), asked{Receive: &on}), "not given")
	assert.True(t, agent.settings.Receive, "its own cameras need no permission")
	agent.health.FirewallClosed = true
	refused = nil
	assert.Nil(t, agent.do(t.Context(), asked{Receive: &on}))
	assert.False(t, agent.health.FirewallClosed)
}

func TestNetworkUse(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	setUpBefore(receiver, "a")
	picture := testPicture(t, 320)
	for range 20 {
		request(receiver, "POST", "/picture?name=a", "10.0.100.5", "x", picture)
		receiver.tidy()
	}
	assert.InDelta(t, len(picture)*8/1000, receiver.status().Cameras[0].Kbps, 4)
	for range 20 {
		receiver.tidy()
	}
	assert.Zero(t, receiver.status().Cameras[0].Kbps)
}

func TestOlderProgramIsSaid(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	problem := func(version string) string {
		sendJSON(t, receiver, "POST", "/computer", "127.0.0.1", "x", Report{ID: "pc", Name: "FIELD", Version: version})
		return receiver.status().Computers[0].Problem
	}
	receiver.version = "2026-12-26T10:00:00Z"
	assert.Contains(t, problem("2026-12-25T10:00:00Z"), "older")
	assert.Contains(t, problem(""), "older", "from before there were versions")
	assert.Empty(t, problem("2026-12-26T10:00:00Z"))
	receiver.version = ""
	assert.Empty(t, problem("2026-12-25T10:00:00Z"), "nobody can tell")
}

func TestOlderReceiver(t *testing.T) {
	text, code := "the pictures can only be seen on the computer that receives them", http.StatusForbidden
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, text, code)
	}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "http://")
	assert.True(t, isOlderReceiver(t.Context(), address))
	code = http.StatusOK
	assert.False(t, isOlderReceiver(t.Context(), address), "another program")

	agent, err := NewAgent("ffmpeg", t.TempDir())
	assert.Nil(t, err)
	assert.Empty(t, agent.servers())
	agent.older = usualReceiver
	assert.Equal(t, []string{usualReceiver}, agent.servers())
	agent.settings.ReceiverAt = "10.0.100.21:8791"
	assert.Equal(t, []string{"10.0.100.21:8791"}, agent.servers(), "one that was found comes first")
}

// TestKeepRunning is how the livestream program runs beside the cameras: it comes back when it ends, and is asked to end
// by the end of its input, so that it can tidy up.
func TestKeepRunning(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	folder := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		KeepRunning(ctx, func() bool { return true }, "sh", "-c",
			`cd "$0"; if [ ! -f first ]; then touch first; sleep 11; exit 1; fi; touch second; cat >input; touch tidy`, folder)
	}()
	assert.Eventually(t, func() bool { return isFile(folder + "/second") }, 25*time.Second, 50*time.Millisecond)
	assert.False(t, isFile(folder+"/tidy"), "its input stays open while it is wanted")
	cancel()
	<-done
	assert.True(t, isFile(folder+"/tidy"))
}

func isFile(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestACameraStaysItsComputers(t *testing.T) {
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	setUpBefore(receiver, "a")
	now := time.Now()
	receiver.now = func() time.Time { return now }
	report := Report{ID: "pc", Name: "FIELD", Cameras: []ReportCamera{{Name: "a", Kind: KindUSB,
		SenderState: SenderState{State: StateBusy}}}}
	good := testPicture(t, 30)
	take := func(from string) int { return request(receiver, "POST", "/picture?name=a", from, "x", good).Code }
	assert.Equal(t, http.StatusOK, sendJSON(t, receiver, "POST", "/computer", "10.0.100.5", "x", report).Code)
	assert.Equal(t, http.StatusConflict, take("10.0.100.66"), "the camera is off, but its computer is there")
	assert.Equal(t, http.StatusNoContent, take("10.0.100.5"))
	now = now.Add(computerSilentAfter + time.Second)
	receiver.tidy()
	assert.Equal(t, http.StatusNoContent, take("10.0.100.6"), "its computer has another address, or there is a new one")
}
