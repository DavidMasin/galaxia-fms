package stream

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"github.com/DavidMasin/galaxia-fms/obs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testCameras(live ...bool) []camera {
	cameras := []camera{}
	for i, one := range live {
		name := string(rune('a' + i))
		cameras = append(cameras, camera{Name: name, Label: name, Live: one, View: "/watch/" + name})
	}
	return cameras
}

func newTestBuilder(fake *fakeObs) *builder {
	return &builder{call: fake.call, ctx: context.Background(), overlay: "http://localhost:8792",
		cameras: "http://localhost:8791"}
}

func TestSetUpLeavesOwnScenesAlone(t *testing.T) {
	fake := newFakeObs()
	require.NoError(t, openCollection(context.Background(), fake.call, qualities["720p"]))
	require.NoError(t, newTestBuilder(fake).build(testCameras(true, true, true), ""))

	assert.Equal(t, collectionName, fake.collection)
	assert.Equal(t, profileName, fake.profile)
	assert.Equal(t, newFakeCollection(), fake.collections["Mine"], "the person's own scenes")
	assert.Empty(t, fake.profiles["Mine"], "the person's own settings")
	assert.Equal(t, "4000", fake.loaded["SimpleOutput.VBitrate"], "OBS opened the profile again after the change")
	assert.Zero(t, fake.count("SetVideoSettings"), "it can stop OBS 32 for good")

	made := fake.collections[collectionName]
	assert.Equal(t, map[string]bool{"Desktop Audio": true, "Mic/Aux": true, computerSound: true, microphone: true},
		made.muted, "nobody is heard without having asked for it")
	assert.Equal(t, "keyint=60", fake.loaded["SimpleOutput.x264Settings"], "recordings can start within two seconds")
	for _, scene := range []string{titleScene, replayScene, allScene, insetScene, "Camera a", "Camera b", "Camera c"} {
		items := made.scenes[scene]
		require.NotEmpty(t, items, scene)
		assert.Equal(t, overlayInput, items[len(items)-1].source, "the overlay is on top in %s", scene)
	}
	assert.Equal(t, "http://localhost:8791/watch/a", made.inputs["Picture a"]["url"])
}

func TestBuildTwiceAddsNothingAndANewCameraGetsItsScene(t *testing.T) {
	fake := newFakeObs()
	require.NoError(t, openCollection(context.Background(), fake.call, qualities["720p"]))
	require.NoError(t, newTestBuilder(fake).build(testCameras(true, true), ""))
	count := func() (scenes, items int) {
		for _, scene := range fake.collections[collectionName].scenes {
			scenes++
			items += len(scene)
		}
		return
	}
	scenes, items := count()
	// What a person moved by hand in a camera's own scene stays there.
	made := fake.collections[collectionName]
	made.scenes["Camera a"][0].transform = object{"positionX": 7.0}
	made.inputs[overlayInput]["url"] = "http://localhost:1/old"
	muted := fake.count("SetInputMute")
	require.NoError(t, openCollection(context.Background(), fake.call, qualities["720p"]))
	require.NoError(t, newTestBuilder(fake).build(testCameras(true, true), ""))
	assert.NotEqual(t, "http://localhost:1/old", made.inputs[overlayInput]["url"])
	again, itemsAgain := count()
	assert.Equal(t, scenes, again)
	assert.Equal(t, items, itemsAgain)
	assert.Equal(t, object{"positionX": 7.0}, made.scenes["Camera a"][0].transform)
	assert.Equal(t, muted, fake.count("SetInputMute"), "sound that a person turned on stays on")

	require.NoError(t, newTestBuilder(fake).build(testCameras(true, true, true), ""))
	assert.Len(t, made.scenes["Camera c"], 5, "the camera, two sounds, the overlay and the cameras kept ready")
	assert.Len(t, made.scenes[allScene], 7)
	assert.Len(t, made.scenes[readyScene], 3)
	for name, items := range made.scenes {
		for _, item := range items {
			if item.source == readyScene {
				assert.GreaterOrEqual(t, item.transform["positionX"], float64(canvasWidth), "nobody sees it in "+name)
			}
		}
	}
}

func TestCamerasThatAreNoLongerListedAreHidden(t *testing.T) {
	fake := newFakeObs()
	cameras := testCameras(true, true, true)
	shown := func(scene string) []string {
		names := []string{}
		for _, item := range fake.collections["Mine"].scenes[scene] {
			if item.enabled && strings.HasPrefix(item.source, cameraSource) {
				names = append(names, item.source)
			}
		}
		return names
	}
	require.NoError(t, newTestBuilder(fake).build(cameras, "a"))
	require.NoError(t, newTestBuilder(fake).build(cameras[2:], "a"))
	assert.Equal(t, []string{"Picture c"}, shown(allScene))
	assert.Equal(t, []string{"Picture c"}, shown(insetScene))
	require.NoError(t, newTestBuilder(fake).build(cameras, "a"))
	assert.Len(t, shown(allScene), 3)
	assert.Len(t, shown(insetScene), 3)
}

func TestOverlayIsAsLateAsTheCameras(t *testing.T) {
	fake := newFakeObs()
	for _, delayMs := range []int{400, 250} {
		builder := newTestBuilder(fake)
		builder.delayMs = delayMs
		require.NoError(t, builder.build(testCameras(true), ""))
		assert.Equal(t, object{"delay_ms": float64(delayMs)}, fake.collections["Mine"].filters[overlayInput])
	}
}

func TestSetUpWaitsForSomebodysOwnStream(t *testing.T) {
	fake := newFakeObs()
	fake.streaming = true
	assert.ErrorIs(t, openCollection(context.Background(), fake.call, qualities["720p"]), errBusy)
	assert.Error(t, setQuality(context.Background(), fake.call, qualities["720p"]))
	assert.Empty(t, fake.profiles["Mine"], "the quality is never written into somebody's own profile")
	fake.requests = fake.requests[:1]
	assert.Equal(t, []string{"GetStreamStatus"}, fake.requests, "nothing was changed")
}

func TestInsetsShowTheLargeCameraAndOnlyLiveOnesBesideIt(t *testing.T) {
	fake := newFakeObs()
	require.NoError(t, newTestBuilder(fake).build(testCameras(true, true, false), "b"))
	items := []*fakeItem{}
	for _, item := range fake.collections["Mine"].scenes[insetScene] {
		if item.source != computerSound && item.source != microphone && item.source != readyScene {
			items = append(items, item)
		}
	}
	require.Len(t, items, 4)
	assert.Equal(t, "Picture b", items[0].source, "the large one is behind the others")
	assert.Equal(t, 1920.0, items[0].transform["boundsWidth"])
	shown := map[string]bool{}
	for _, item := range items {
		shown[item.source] = item.enabled
	}
	assert.Equal(t, map[string]bool{"Picture a": true, "Picture b": true, "Picture c": false, overlayInput: true}, shown)
}

func TestGridStaysOnTheCanvas(t *testing.T) {
	assert.Empty(t, grid(0, 0, false))
	for i := range 64 {
		// Each number with and without the robot's values, and with and without the strip.
		count, free, strip := i/4+1, float64(i%2*valuesWidth), i%4 > 1
		boxes := grid(count, free, strip)
		require.Len(t, boxes, count)
		for i, one := range boxes {
			assert.InDelta(t, 16.0/9, one.width/one.height, 0.001)
			assert.True(t, one.x >= free-0.01 && one.y >= -0.01 && one.x+one.width <= canvasWidth+0.01 &&
				one.y+one.height <= canvasHeight+0.01, "%d of %d: %v", i, count, one)
			if free > 0 && strip {
				assert.True(t, one.y >= stripBottom-0.01, "%d of %d lies under the strip", i, count)
			}
			for _, other := range boxes[:i] {
				apart := one.x+0.01 >= other.x+other.width || other.x+0.01 >= one.x+one.width ||
					one.y+0.01 >= other.y+other.height || other.y+0.01 >= one.y+one.height
				assert.True(t, apart, "%d of %d lies over another", i, count)
			}
		}
	}
}

func TestChooseCamera(t *testing.T) {
	config := AutoConfig{On: true, HoldSec: 6, LongSec: 25}
	cameras := func(a, b, c int) []camera {
		all := testCameras(a >= 0, b >= 0, c >= 0)
		all[0].Activity, all[1].Activity, all[2].Activity = a, b, c
		return all
	}
	for _, test := range []struct {
		name    string
		cameras []camera
		seconds int
		want    string
	}{
		{"much more elsewhere", cameras(10, 60, 0), 7, "b"},
		{"too soon", cameras(10, 60, 0), 5, "a"},
		{"a little more elsewhere", cameras(50, 60, 0), 10, "a"},
		{"another view after a long time", cameras(50, 40, 0), 25, "b"},
		{"nothing to see elsewhere", cameras(50, 10, 0), 60, "a"},
		{"nothing moves", cameras(0, 5, 0), 60, "a"},
		{"the camera went off", cameras(-1, 0, 3), 0, "c"},
		{"every camera went off", cameras(-1, -1, -1), 60, "a"},
	} {
		assert.Equal(t, test.want, choose(test.cameras, "a", time.Duration(test.seconds)*time.Second, config), test.name)
	}
}

func testPicture(t *testing.T, ground uint8, at image.Rectangle, robot color.Color) []byte {
	picture := image.NewYCbCr(image.Rect(0, 0, 640, 360), image.YCbCrSubsampleRatio420)
	for i := range picture.Y {
		picture.Y[i] = ground
	}
	for i := range picture.Cb {
		picture.Cb[i], picture.Cr[i] = 128, 128
	}
	canvas := image.NewRGBA(picture.Bounds())
	draw.Draw(canvas, canvas.Bounds(), picture, image.Point{}, draw.Src)
	draw.Draw(canvas, at, image.NewUniform(robot), image.Point{}, draw.Src)
	var data bytes.Buffer
	require.NoError(t, jpeg.Encode(&data, canvas, nil))
	return data.Bytes()
}

func TestMotionSeesARobotAndNotTheLight(t *testing.T) {
	var still, light, robot, red motion
	for i := range 6 {
		require.NoError(t, still.add(testPicture(t, 60, image.Rect(100, 100, 150, 150), color.White)))
		require.NoError(t, light.add(testPicture(t, uint8(60+30*(i%2)), image.Rectangle{}, color.White)))
		require.NoError(t, robot.add(testPicture(t, 60, image.Rect(100+60*i, 100, 150+60*i, 150), color.White)))
		// As bright as the ground, so that only its colour shows it.
		require.NoError(t, red.add(testPicture(t, 76, image.Rect(100+60*i, 100, 150+60*i, 150), color.RGBA{255, 0, 0, 255})))
	}
	assert.Zero(t, still.activity())
	assert.Zero(t, light.activity())
	assert.Greater(t, robot.activity(), 2*quiet)
	assert.Greater(t, red.activity(), 2*quiet)
	assert.Error(t, robot.add([]byte("no picture")))
}

func TestConfigChecksWhatAPersonTypes(t *testing.T) {
	config := DefaultConfig()
	config.Cameras.Address, config.Fms.Address, config.Robot.Address = "10.0.100.20", "10.0.100.5:8080/", "254"
	config.Robot.Tiles = []Tile{{Topic: "/Robot/Shooter/SpeedRpm", Decimals: 9, Style: "pie"}}
	config.Auto = AutoConfig{HoldSec: 0, LongSec: 1}
	require.NoError(t, config.check())
	assert.Equal(t, "http://10.0.100.20:8791", config.Cameras.Address)
	assert.Equal(t, "http://10.0.100.5:8080", config.Fms.Address)
	assert.Equal(t, Tile{Topic: "/Robot/Shooter/SpeedRpm", Label: "Speed Rpm", Decimals: 4, Style: "number"},
		config.Robot.Tiles[0])
	assert.Equal(t, AutoConfig{HoldSec: 2, LongSec: 2}, config.Auto)

	for text, want := range map[string]string{"": "", "254": "10.2.54.2:5810", "10203": "10.102.3.2:5810",
		"robot.local": "robot.local:5810", "127.0.0.1:99": "127.0.0.1:99"} {
		address, err := robotAddress(text)
		require.NoError(t, err)
		assert.Equal(t, want, address)
	}
	for _, change := range []func(*Config){
		func(config *Config) { config.Robot.Address = "99999" },
		func(config *Config) { config.Robot.Address = "http://robot" },
		func(config *Config) { config.Cameras.Address = "file:///c" },
		func(config *Config) { config.Fms.Address = "http://user:word@fms" },
		func(config *Config) { config.Fms.Show = "loud" },
		func(config *Config) { config.Quality = "8k" },
		func(config *Config) { config.Robot.Tiles = make([]Tile, maxTiles+1) },
		func(config *Config) { config.Robot.Tiles = make([]Tile, 1) },
	} {
		config := DefaultConfig()
		change(&config)
		assert.Error(t, config.check())
	}
}

func TestObsServerSettings(t *testing.T) {
	folder := t.TempDir()
	_, _, err := obsServer(folder)
	assert.ErrorIs(t, err, os.ErrNotExist)

	require.NoError(t, enableObsServer(folder))
	address, password, err := obsServer(folder)
	require.NoError(t, err)
	assert.Equal(t, "localhost:4455", address)
	assert.NotEmpty(t, password)

	// OBS's own password, port and other settings stay.
	path := obsServerFile(folder)
	require.NoError(t, os.WriteFile(path, []byte(`{"server_enabled": false, "auth_required": true, "server_port": 4460,
		"server_password": "kept", "something_new": 5}`), 0o600))
	_, _, err = obsServer(folder)
	assert.ErrorIs(t, err, errServerOff)
	require.NoError(t, enableObsServer(folder))
	before, err := os.ReadFile(path + ".before-galaxia")
	require.NoError(t, err)
	assert.Contains(t, string(before), `"server_enabled": false`)
	address, password, err = obsServer(folder)
	require.NoError(t, err)
	assert.Equal(t, "localhost:4460", address)
	assert.Equal(t, "kept", password)
	data, _ := os.ReadFile(path)
	assert.Contains(t, string(data), "something_new")

	require.NoError(t, os.WriteFile(path, []byte("broken"), 0o600))
	assert.Error(t, enableObsServer(folder))
	data, _ = os.ReadFile(path)
	assert.Equal(t, "broken", string(data), "what cannot be read is not written over")
}

func TestObsOpensWithOurScenesOnceTheyAreThere(t *testing.T) {
	folder := t.TempDir()
	assert.Empty(t, ownScenes(folder))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "basic", "profiles", "Galaxia"), 0o700))
	assert.Empty(t, ownScenes(folder))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "basic", "scenes"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "basic", "scenes", "Galaxia.json"), nil, 0o600))
	assert.Equal(t, []string{"--collection", "Galaxia", "--profile", "Galaxia"}, ownScenes(folder))
}

func TestReceiverList(t *testing.T) {
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status.json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"cameras": [{"name": "pi", "live": true}, {"name": "field-pc", "live": false}]}`))
	}))
	defer old.Close()
	cameras, err := newReceiver(old.URL).list(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []camera{
		{Name: "field-pc", Label: "field-pc", View: "/watch/field-pc", Picture: "/picture/field-pc"},
		{Name: "pi", Label: "pi", Live: true, View: "/watch/pi", Picture: "/picture/pi"},
	}, cameras)

	current := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"cameras": [{"name": "a", "order": 2, "view": "https://elsewhere/"},
			{"name": "b", "label": "Left", "order": 1, "view": "/view/b", "picture": "/picture/b"}]}`))
	}))
	defer current.Close()
	cameras, err = newReceiver(current.URL).list(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Left", cameras[0].Label)
	assert.Equal(t, "/view/b", cameras[0].View)
	assert.Equal(t, "/watch/a", cameras[1].View, "only pages of the receiver itself go into OBS")
}

func TestRobotReadings(t *testing.T) {
	server := nt4.NewTestServer(t)
	program, err := nt4.Dial(context.Background(), server.Address(), "robot")
	require.NoError(t, err)
	defer program.Close()
	publish := func(name, kind string, value any) {
		publisher, err := program.Publish(name, kind)
		require.NoError(t, err)
		require.NoError(t, publisher.Set(value))
		go func() {
			for publisher.Set(value) == nil {
				time.Sleep(20 * time.Millisecond)
			}
		}()
	}
	publish("/Robot/Battery", "double", 12.5)
	publish("/Robot/Ready", "boolean", true)
	publish("/Dashboard/Mode", "string", "Left side")
	publish("/Robot/Pose", "raw", []byte{1})

	robot := newRobot()
	robot.configure(RobotConfig{Address: server.Address(), Tiles: []Tile{
		{Topic: "/Robot/Battery", Style: "graph"}, {Topic: "/Robot/Ready"}, {Topic: "/Robot/Nothing"}}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go robot.run(ctx)
	require.Eventually(t, func() bool {
		tiles, connected, _ := robot.readings()
		return connected && tiles[0].Kind == "number" && tiles[1].Kind == "flag" && len(robot.list()) == 3
	}, 5*time.Second, 10*time.Millisecond)
	robot.sample(time.Now())
	tiles, _, _ := robot.readings()
	assert.Equal(t, 12.5, tiles[0].Value)
	assert.Len(t, tiles[0].Graph, 1)
	assert.Empty(t, tiles[2].Kind)
	assert.Equal(t, "/Robot/Battery", robot.list()[0].Name)
	assert.True(t, isLogged("/Telemetry/Arm/Angle"), "a DogLog of 2027")
	assert.Equal(t, "/Dashboard/Mode", robot.list()[2].Name)

	robot.configure(RobotConfig{Address: server.Address(), Tiles: []Tile{{Topic: "/Dashboard/Mode"}}})
	require.Eventually(t, func() bool {
		tiles, _, _ := robot.readings()
		return len(tiles) == 1 && tiles[0].Value == "Left side"
	}, 5*time.Second, 10*time.Millisecond)

	robot.configure(RobotConfig{})
	require.Eventually(t, func() bool {
		_, connected, _ := robot.readings()
		return !connected
	}, 5*time.Second, 10*time.Millisecond)
}

func TestOldValuesOfTheRobotsLogAreNotShown(t *testing.T) {
	robot := newRobot()
	robot.connected = true
	robot.tiles = []Tile{{Topic: "/Robot/Speed", Style: "graph"}, {Topic: "/Dashboard/Mode"}}
	receive := func(topic string, value any) { robot.received(nt4.Value{Topic: topic, Value: value}) }
	kinds := func() string {
		tiles, _, problem := robot.readings()
		return tiles[0].Kind + " " + tiles[1].Kind + " " + short(problem, 21)
	}
	receive("/Robot/Speed", 4.5)
	receive("/Dashboard/Mode", "Left")
	robot.logAt = time.Now().Add(-time.Minute)
	assert.Equal(t, "number text ", kinds(), "a value may stand still")
	receive(controlWord, int64(0x31))
	assert.Equal(t, " text The robot's log stopp", kinds())
	robot.sample(time.Now())
	assert.Nil(t, robot.graphs["/Robot/Speed"][0])
	receive(logPulse[0], 12.1) // withNtPublish(true): the log goes on.
	assert.Equal(t, "number text ", kinds())
	robot.logAt = time.Now().Add(-time.Minute)
	receive(controlWord, int64(0x20))
	assert.Equal(t, "number text ", kinds(), "the FMS is gone")
}

// A robot program of 2027 says in another word that an FMS is attached.
func TestRobotLogStopsWithTheFmsOf2027(t *testing.T) {
	for _, topic := range newControlWords {
		server := nt4.NewServer()
		listener := httptest.NewServer(server)
		robot := newRobot()
		robot.configure(RobotConfig{Address: strings.TrimPrefix(listener.URL, "http://"), Tiles: []Tile{{Topic: "/Robot/Speed"}}})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			robot.run(ctx)
			close(done)
		}()
		problem := func() string {
			robot.lock.Lock()
			robot.logAt = time.Now().Add(-time.Minute)
			robot.lock.Unlock()
			_, _, problem := robot.readings()
			return problem
		}
		word := func(bits uint64) []byte { return binary.LittleEndian.AppendUint64(nil, bits) }
		server.Set("/Robot/Speed", "double", "", 4.5)
		server.Set(topic, "struct:ControlWord", "", word(1<<60|1<<61))
		assert.Eventually(t, func() bool { return strings.Contains(problem(), "withNtPublish") }, 5*time.Second,
			10*time.Millisecond, topic)
		server.Set(topic, "struct:ControlWord", "", word(1<<61))
		assert.Eventually(t, func() bool { return problem() == "" }, 5*time.Second, 10*time.Millisecond, topic)
		cancel()
		<-done
		listener.Close()
	}
}

func TestFmsEventsReachTheBus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "match", r.URL.Query().Get("types"))
		_, _ = w.Write([]byte("retry: 2000\n\nid: 4\nevent: match.started\n" +
			`data: {"seq": 4, "type": "match.started", "match": "P3"}` + "\n\n: keep-alive\n\ndata: broken\n\n"))
	}))
	defer server.Close()
	heard := make(chan string, 4)
	link := newFmsLink(func(kind string) { heard <- kind })
	subscription := link.bus.Subscribe([]string{"match"}, 4)
	defer subscription.Close()
	link.setAddress(server.URL, "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go link.run(ctx)
	event := <-subscription.C
	assert.Equal(t, "match.started", event.Type)
	assert.Equal(t, "P3", event.Match, "recordings are named after it")
	assert.Equal(t, "match.started", <-heard)
}

// With watching closed the FMS answers only who signs in, and the camera program passes on what it hears.
func TestEventsOfAnFmsThatWantsASignIn(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer closed.Close()
	hold := make(chan struct{})
	cameras := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/fms/events", r.URL.Path)
		_, _ = w.Write([]byte(`data: {"seq": 4, "type": "match.started", "match": "P3"}` + "\n\n"))
		_ = http.NewResponseController(w).Flush()
		<-hold
	}))
	defer cameras.Close()
	defer close(hold)

	studio := newTestStudio(t)
	texts := func() string {
		all := ""
		for _, check := range studio.checks() {
			all += check.Text + "\n"
		}
		return all
	}
	studio.receiver = newReceiver(cameras.URL)
	studio.config.Fms.Show, studio.config.Fms.Address = MatchFms, closed.URL
	studio.applyConfig()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go studio.fms.run(ctx)
	require.Eventually(t, studio.fms.wantsSignIn, 5*time.Second, time.Millisecond)
	assert.Contains(t, texts(), "give it to the camera program")

	studio.lock.Lock()
	studio.match = &matchState{Connected: true, Address: closed.URL}
	studio.lock.Unlock()
	studio.applyConfig()
	require.Eventually(t, func() bool {
		_, connected := studio.fms.state()
		return connected && studio.fms.now() == "P3"
	}, 10*time.Second, time.Millisecond)
	assert.Contains(t, texts(), "The FMS answers at")
	assert.Contains(t, texts(), "score strip in its place")
	overlay := studio.overlay()
	assert.Empty(t, overlay.Fms, "its display would be a sign-in page")
	assert.NotNil(t, overlay.Match)
}

func TestHealth(t *testing.T) {
	start := time.Now()
	now := health{}.next(health{at: start}, 4000)
	assert.Equal(t, "good", now.Verdict)
	run := func(bytes, total, skipped, rendered, slow, unencoded float64) health {
		result := now
		for i := range 15 {
			seconds := float64(i + 1)
			result = result.next(health{at: start.Add(time.Duration(i+1) * time.Second), bytes: bytes * seconds,
				total: total * seconds, skipped: skipped * seconds, stats: obsStats{Rendered: rendered * seconds, Slow: slow * seconds,
					Encoded: rendered * seconds, Unencoded: unencoded * seconds}}, 4000)
		}
		return result
	}
	good := run(500_000, 30, 0, 30, 0, 0)
	assert.Equal(t, "good", good.Verdict)
	assert.InDelta(t, 4000, good.Kbps, 1)
	assert.Equal(t, "poor", run(400_000, 30, 1, 30, 0, 0).Verdict)
	internet := run(200_000, 30, 15, 30, 0, 0)
	assert.Equal(t, "bad", internet.Verdict)
	assert.Contains(t, internet.Advice, "internet")
	assert.Contains(t, run(500_000, 30, 0, 30, 15, 0).Advice, "computer")
	assert.Contains(t, run(500_000, 30, 0, 30, 0, 15).Advice, "computer", "drawn, but never encoded")
}

func TestAnObsThatIsOpenAndSilentIsNotCalledClosed(t *testing.T) {
	studio := newTestStudio(t)
	now := time.Now()
	studio.now = func() time.Time { return now }
	studio.obsOpen, studio.obsThere, studio.obsProblem = now, true, ""
	assert.Equal(t, "OBS is starting.", studio.State().Obs.Problem)
	now = now.Add(time.Minute)
	state := studio.State()
	assert.True(t, state.Obs.Open)
	assert.Contains(t, state.Obs.Problem, "Look at its window")
	assert.Empty(t, state.Checks[0].Fix, "opening it again does not help")
	studio.obsProblem = serverOff
	assert.Contains(t, studio.State().Obs.Problem, "tick Enable WebSocket server")
	studio.cutOff = true
	assert.Regexp(t, "^OBS went away during the stream.*tick Enable", studio.State().Obs.Problem)
}

func newTestStudio(t *testing.T) *Studio {
	studio, err := NewStudio(filepath.Join(t.TempDir(), "stream.json"))
	require.NoError(t, err)
	return studio
}

func ask(studio *Studio, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://localhost:8792"+path, strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:5000"
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if change != nil {
		change(request)
	}
	recorder := httptest.NewRecorder()
	studio.Handler().ServeHTTP(recorder, request)
	return recorder
}

func TestOnlyThisComputerIsServed(t *testing.T) {
	studio := newTestStudio(t)
	assert.Equal(t, http.StatusOK, ask(studio, "GET", "/state.json", "", nil).Code)
	assert.Equal(t, http.StatusOK, ask(studio, "GET", "/", "", nil).Code)
	assert.Equal(t, http.StatusOK, ask(studio, "GET", "/overlay", "", nil).Code)
	assert.Equal(t, http.StatusOK, ask(studio, "GET", "/static/app.js", "", nil).Code)

	for name, change := range map[string]func(*http.Request){
		"another computer":     func(r *http.Request) { r.RemoteAddr = "10.0.100.7:5000" },
		"a name made to match": func(r *http.Request) { r.Host = "evil.example:8792" },
		"a page elsewhere":     func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"another local page":   func(r *http.Request) { r.Header.Set("Origin", "http://localhost:3000") },
	} {
		recorder := ask(studio, "POST", "/command", `{"command": "auto", "on": true}`, change)
		assert.Equal(t, http.StatusForbidden, recorder.Code, name)
	}
	assert.False(t, studio.Config().Auto.On)

	recorder := ask(studio, "POST", "/command", `{"command": "auto", "on": true}`, func(r *http.Request) {
		r.Header.Set("Content-Type", "text/plain")
	})
	assert.Equal(t, http.StatusUnsupportedMediaType, recorder.Code)

	recorder = ask(studio, "POST", "/command", `{"command": "auto", "on": true}`, func(r *http.Request) {
		r.Header.Set("Origin", "http://localhost:8791") // The cameras' page.
	})
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "http://localhost:8791", recorder.Header().Get("Access-Control-Allow-Origin"))
	assert.True(t, studio.Config().Auto.On)
}

func TestGoingLiveNeedsAYes(t *testing.T) {
	studio := newTestStudio(t)
	for _, body := range []string{`{"command": "go-live"}`, `{"command": "go-live", "confirm": true}`,
		`{"command": "camera", "camera": "pi"}`, `{"command": "nonsense"}`} {
		recorder := ask(studio, "POST", "/command", body, nil)
		assert.Equal(t, http.StatusConflict, recorder.Code, body)
		var answer map[string]string
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer))
		assert.NotEmpty(t, answer["error"])
	}
}

func TestPasswordAndKeyAreNotShown(t *testing.T) {
	studio := newTestStudio(t)
	config := studio.Config()
	config.Obs = ObsConfig{Address: "10.0.100.40:4455", Password: "hunter2"}
	require.NoError(t, studio.SetConfig(config))
	assert.NotContains(t, ask(studio, "GET", "/config.json", "", nil).Body.String(), "hunter2")
	assert.NotContains(t, ask(studio, "GET", "/state.json", "", nil).Body.String(), "hunter2")

	// Saving something else from the page keeps it; another address does not get it.
	config = studio.Config()
	config.Quality = "1080p"
	require.NoError(t, studio.SetConfig(config))
	assert.Equal(t, "hunter2", studio.config.Obs.Password)
	config.Obs.Address = "10.0.100.41:4455"
	require.NoError(t, studio.SetConfig(config))
	assert.Empty(t, studio.config.Obs.Password)

	err := studio.SetService("youtube", "", "very-secret")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "very-secret")
}

func TestPracticeTimerIsAMatchToo(t *testing.T) {
	seconds := func(left float64) *float64 { return &left }
	started, events := false, []string{}
	for _, match := range []*matchState{
		{Connected: true, Running: true}, // The FMS's own match has its own events.
		{Practice: true},
		{Practice: true, Running: true, SecondsLeft: seconds(150)},
		{Practice: true, Running: true, SecondsLeft: seconds(149)},
		{Practice: true, SecondsLeft: seconds(100)}, // Paused.
		nil,
		{Practice: true, Running: true, SecondsLeft: seconds(100)},
		{Practice: true, SecondsLeft: seconds(0)},
		{Practice: true, SecondsLeft: seconds(0)},
		{Practice: true, Running: true, SecondsLeft: seconds(150)},
		{Connected: true},
		{Connected: true},
	} {
		if event := practiceEvent(started, match); event != "" {
			started = event == "match.started"
			events = append(events, event)
		}
	}
	assert.Equal(t, []string{"match.started", "match.ended", "match.started", "match.ended"}, events)
}

func TestReadMatch(t *testing.T) {
	match := readMatch([]byte(`{"connected": true, "match": "Practice 3", "seconds_left": 87.5, "drives_obs": true,
		"alliances": [{"id": "red", "teams": [254, "1690B"], "score": 12}]}`))
	require.NotNil(t, match)
	assert.True(t, match.DrivesObs)
	encoded, err := json.Marshal(match)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"teams":[254,"1690B"],"score":12`)
	assert.Nil(t, readMatch([]byte("<html>")))
	assert.NotNil(t, readMatch([]byte(`{"connected": false}`)))
	_, err = json.Marshal(readMatch([]byte(`{"alliances": [{"id": "red"}]}`)))
	assert.NoError(t, err)
}

func TestAnObsWithoutTheBrowserSource(t *testing.T) {
	builder := &builder{ctx: context.Background(), inputs: map[string]bool{},
		call: func(_ context.Context, request string, _, _ any) error {
			return &obs.RequestError{Request: request, Code: 605}
		}}
	_, err := builder.place("Camera gate", "Picture gate", "browser_source", nil, nil)
	assert.ErrorContains(t, err, "Install the OBS from obsproject.com")
}
