package camera

import (
	"context"
	"errors"
	"github.com/stretchr/testify/assert"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeVideo plays an ffmpeg that works: a picture ten times a second, and a video of 2 MB a second to that address. It
// ends when nobody takes them. When it is slow, it takes three seconds for one second of video.
func fakeVideo(address string, slow bool) {
	connection, err := net.Dial("tcp", address)
	if err != nil {
		os.Exit(1)
	}
	video := fragments{}
	start, _ := video.start(32, 32, []byte{1, 66, 0, 30, 255, 224, 0})
	_, err = connection.Write(start)
	for i := 0; err == nil; i++ {
		if i%5 == 0 {
			picture := image.NewGray(image.Rect(0, 0, 32, 32))
			picture.SetGray(i/5%32, i/160%32, color.Gray{Y: 255})
			if jpeg.Encode(os.Stdout, picture, nil) != nil {
				break
			}
		}
		_, err = connection.Write(video.add([]frame{{at: uint64(i) * 20_000, key: i%50 == 0, data: make([]byte, 40_000)}}))
		time.Sleep(20 * time.Millisecond)
		if slow {
			time.Sleep(40 * time.Millisecond)
		}
	}
	os.Exit(1)
}

// badNetwork is what lies between the cameras and the receiver, and does what networks do.
type badNetwork struct {
	listener net.Listener
	to       string
	mutex    sync.Mutex
	links    map[net.Conn]*link
	away     bool // New connections are not answered.
	delay    time.Duration
}

// link is dead once nothing passes it any more. Neither side hears of that, as when a cable is pulled.
type link struct{ dead chan struct{} }

func newBadNetwork(t *testing.T, to string) *badNetwork {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	assert.Nil(t, err)
	network := &badNetwork{listener: listener, to: to, links: map[net.Conn]*link{}}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go network.pass(connection)
		}
	}()
	return network
}

func (network *badNetwork) pass(near net.Conn) {
	defer near.Close()
	_ = near.(*net.TCPConn).SetReadBuffer(1 << 14) // So that the sender soon notices that nothing is taken.
	one := &link{dead: make(chan struct{})}
	network.mutex.Lock()
	network.links[near] = one
	if network.away {
		close(one.dead)
	}
	network.mutex.Unlock()
	defer func() {
		network.mutex.Lock()
		delete(network.links, near)
		network.mutex.Unlock()
	}()
	far, err := net.Dial("tcp", network.to)
	if err != nil {
		return
	}
	defer far.Close()
	ended := make(chan error, 2)
	carry := func(to, from net.Conn) {
		data := make([]byte, 1<<14)
		for {
			count, err := from.Read(data)
			network.mutex.Lock()
			delay := network.delay
			network.mutex.Unlock()
			time.Sleep(delay)
			select {
			case <-one.dead:
				return
			default:
			}
			if err == nil {
				_, err = to.Write(data[:count])
			}
			if err != nil {
				ended <- err
				return
			}
		}
	}
	go carry(far, near)
	go carry(near, far)
	select {
	case <-ended:
	case <-one.dead:
		// The far side hears nothing either. The near one gives up by itself, or the test ends.
		_, _ = io.Copy(io.Discard, neverRead{network})
	}
}

// neverRead blocks until the network is gone for good.
type neverRead struct{ network *badNetwork }

func (never neverRead) Read([]byte) (int, error) {
	for {
		never.network.mutex.Lock()
		gone := never.network.links == nil
		never.network.mutex.Unlock()
		if gone {
			return 0, io.EOF
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (network *badNetwork) set(away bool, delay time.Duration) {
	network.mutex.Lock()
	defer network.mutex.Unlock()
	network.away, network.delay = away, delay
}

// cut ends every connection, and pull lets every one go dead without a word.
func (network *badNetwork) cut() {
	network.mutex.Lock()
	defer network.mutex.Unlock()
	for connection := range network.links {
		_ = connection.Close()
	}
}

func (network *badNetwork) pull() {
	network.mutex.Lock()
	defer network.mutex.Unlock()
	for _, one := range network.links {
		select {
		case <-one.dead:
		default:
			close(one.dead)
		}
	}
}

// TestBadDay breaks everything between three cameras and their receiver, one thing at a time and then together. After
// each, every camera's pictures and video have to come again by themselves, and in the end nothing may be left over.
// GALAXIA_BAD_DAYS=20 repeats it.
func TestBadDay(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_FFMPEG", "video")
	days, _ := strconv.Atoi(os.Getenv("GALAXIA_BAD_DAYS"))
	before := runtime.NumGoroutine()
	folder := t.TempDir()

	var receiver *Receiver
	var server *http.Server
	address := "127.0.0.1:0"
	start := func() {
		var err error
		receiver, err = NewReceiver(folder)
		assert.Nil(t, err)
		var listener net.Listener
		assert.Eventually(t, func() bool {
			listener, err = net.Listen("tcp", address)
			return err == nil
		}, 5*time.Second, 20*time.Millisecond)
		address = listener.Addr().String()
		server = &http.Server{Handler: receiver}
		stop := make(chan struct{})
		server.RegisterOnShutdown(func() { close(stop) })
		go receiver.Run(stop)
		go server.Serve(listener)
	}
	end := func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = server.Shutdown(ctx)
		_ = server.Close()
	}
	start()
	network := newBadNetwork(t, address)

	agent, err := NewAgent(os.Args[0], t.TempDir())
	assert.Nil(t, err)
	agent.listing = func() []Device {
		return []Device{{KindUSB, "one", "One"}, {KindUSB, "two", "Two"}, {KindUSB, "three", "Three"}}
	}
	assert.Nil(t, agent.Change(func(settings *Settings) error {
		settings.Name, settings.SetUp, settings.To = "pc", true, []string{network.listener.Addr().String()}
		return nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		agent.Run(ctx)
		close(ended)
	}()

	// well waits until the pictures and the video of every camera come, and new ones at that.
	well := func(what string, within time.Duration) bool {
		began := time.Now()
		newest := map[string]time.Duration{}
		ok := assert.Eventually(t, func() bool {
			receiver.mutex.Lock()
			defer receiver.mutex.Unlock()
			good := 0
			for name, feed := range receiver.feeds {
				if !feed.Live || !feed.Video || feed.LastSeen.Before(began) {
					continue
				}
				if first, seen := newest[name]; !seen {
					newest[name] = feed.clock.newest
				} else if feed.clock.newest != first {
					good++
				}
			}
			return good == 3
		}, within, 50*time.Millisecond, what)
		t.Logf("%s: well again after %.1f s", what, time.Since(began).Seconds())
		return ok
	}
	ok := well("the start", 20*time.Second)
	for day := 0; ok && day < max(days, 1); day++ {
		network.cut()
		ok = ok && well("connections cut", 10*time.Second)
		network.set(false, 150*time.Millisecond)
		time.Sleep(time.Second)
		network.set(false, 0)
		ok = ok && well("a slow network", 15*time.Second)
		network.pull()
		ok = ok && well("a cable pulled and put back", 25*time.Second)
		end()
		start()
		ok = ok && well("the receiver ended and started", 10*time.Second)
		network.set(true, 100*time.Millisecond)
		network.pull()
		end()
		time.Sleep(time.Second)
		start()
		network.set(false, 0)
		ok = ok && well("all of it together", 25*time.Second)
	}

	// A receiver that starts deletes the pictures there were, and the last stretch can be a short one.
	assert.Eventually(t, func() bool {
		kept, _ := filepath.Glob(filepath.Join(folder, "history", "camera-*", "*"))
		return len(kept) > 5
	}, 10*time.Second, 50*time.Millisecond)
	cancel()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Error("the agent does not stop")
	}
	end()
	_ = network.listener.Close()
	network.cut()
	network.mutex.Lock()
	network.links = nil
	network.mutex.Unlock()
	for range 200 {
		if runtime.NumGoroutine() <= before {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !assert.LessOrEqual(t, runtime.NumGoroutine(), before) {
		stacks := make([]byte, 1<<20)
		t.Logf("%s", stacks[:runtime.Stack(stacks, true)])
	}
	// Pictures are replaced in one step, so there is never half of one.
	pictures, _ := filepath.Glob(filepath.Join(folder, "history", "camera-*", "*"))
	newest, _ := filepath.Glob(filepath.Join(folder, "camera-*"))
	assert.Greater(t, len(pictures), 5)
	for _, path := range append(pictures, newest...) {
		file, err := os.Open(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		_, err = jpeg.Decode(file)
		_ = file.Close()
		assert.Nil(t, err, path)
	}
}

// TestSlowComputer has an ffmpeg that gets a third of the time it needs. Its pictures keep coming, but later and later.
func TestSlowComputer(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_FFMPEG", "slow")
	sender := &Sender{Name: "slow", FFmpeg: os.Args[0], Rate: 30, Source: Source{Kind: KindSimulated, ID: "0"}}
	began := time.Now()
	count, err := sender.capture(context.Background(), input{}, nil, &watch{})
	assert.ErrorIs(t, err, errBehind)
	assert.Greater(t, count, 10)
	assert.Less(t, time.Since(began), 14*time.Second)
	state, problem := explain(sender.Source, err)
	assert.Equal(t, StateStarting, state)
	assert.Contains(t, problem, "too much to do")
}

// TestSlowNetwork lets a tenth of the video through. What comes in may not get later and later.
func TestSlowNetwork(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_FFMPEG", "video")
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	server := httptest.NewServer(receiver)
	defer server.Close()
	network := newBadNetwork(t, strings.TrimPrefix(server.URL, "http://"))
	defer network.listener.Close()
	defer network.cut()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sender := &Sender{Name: "far", FFmpeg: os.Args[0], Rate: 30, Source: Source{Kind: KindSimulated, ID: "0"},
		Servers: []string{network.listener.Addr().String()}}
	go sender.Run(ctx)
	time.Sleep(5 * time.Second)
	network.set(false, 80*time.Millisecond)
	latest := time.Duration(0)
	for range 200 {
		time.Sleep(100 * time.Millisecond)
		receiver.mutex.Lock()
		if feed := receiver.feeds["far"]; feed != nil {
			latest = max(latest, feed.clock.late)
		}
		receiver.mutex.Unlock()
	}
	t.Logf("at most %.1f s late", latest.Seconds())
	assert.Greater(t, latest, time.Second)
	assert.Less(t, latest, 10*time.Second)
}
