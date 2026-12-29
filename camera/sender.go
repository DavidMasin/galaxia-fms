package camera

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Sender takes one camera's pictures and live video with ffmpeg and sends them to one or more Receivers.
type Sender struct {
	Name    string
	Servers []string // host:port of each receiver.
	FFmpeg  string   // The ffmpeg program.
	Began   func()   // Called each time the camera begins to give pictures; may be nil.
	Source  Source
	Key     *ComputerKey // This computer's own; nil to send without one.
	Rate    float64      // Of the live video, in pictures a second.

	mutex sync.Mutex
	state SenderState
	// newest is the newest picture, for this computer's own page.
	newest []byte
}

// The states a camera can be in. The receiver adds StateSilent, for a camera whose computer is not heard from.
const (
	StateLive      = "live"
	StateStarting  = "starting"
	StateUnplugged = "unplugged"
	StateBusy      = "busy" // Another program has it open.
	StateError     = "error"
	StateOff       = "off" // A person turned it off.
	StateSilent    = "silent"
)

// SenderState is how a camera is doing.
type SenderState struct {
	State     string    `json:"state"`
	Problem   string    `json:"problem,omitempty"` // One sentence that a person can act on.
	Since     time.Time `json:"since"`
	Restarts  int       `json:"restarts"`
	Delivered time.Time `json:"-"` // When a receiver last took a picture.
	Refused   string    `json:"-"` // Why the receiver last did not take one.
}

// State says how the camera is doing now.
func (sender *Sender) State() SenderState {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	return sender.state
}

// Newest is the newest picture, or nil when the camera gives none now.
func (sender *Sender) Newest() []byte {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	if sender.state.State != StateLive {
		return nil
	}
	return sender.newest
}

func (sender *Sender) setState(state, problem string) {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	if sender.state.State != state {
		sender.state.State, sender.state.Since = state, time.Now()
	}
	sender.state.Problem = problem
}

// ValidName says whether the receiver takes a camera of this name.
func ValidName(name string) bool {
	return validName.MatchString(name)
}

// Run sends pictures until the context ends, starting the camera again whenever it stops.
func (sender *Sender) Run(ctx context.Context) {
	// Each receiver has its own queue, so that one that is away does not hold up the others.
	queues := []chan []byte{}
	for _, server := range sender.Servers {
		queue := make(chan []byte, 1)
		queues = append(queues, queue)
		go sender.send(ctx, server, queue)
	}
	sender.setState(StateStarting, "")
	var watch watch
	try, failures, said := 0, 0, ""
	for ctx.Err() == nil {
		tries := sender.Source.inputs(runtime.GOOS, sender.Rate)
		started := time.Now()
		count, err := sender.capture(ctx, tries[try%len(tries)], queues, &watch)
		if ctx.Err() != nil {
			return
		}
		if count == 0 {
			try++
		}
		// One that comes and goes all the time is no better than one that does not come.
		worked := time.Since(started) > time.Minute
		if failures++; worked {
			failures = 0
		}
		state, problem := explain(sender.Source, err)
		// Not before every way to open it was tried some times.
		problem = adviseAfter(failures/len(tries), sender.Source, problem)
		// The first ways to open a camera may fail before one works, which is no problem yet.
		if count > 0 || failures >= len(tries) || state == StateBusy {
			sender.setState(state, problem)
			// Not again and again for a camera that is away for days.
			if problem != said || worked {
				text := hidePassword(err.Error(), sender.Source.ID)
				log.Printf("%s: the camera stopped: %s. Trying again.", sender.Name, text)
			}
			said = problem
		}
		sender.mutex.Lock()
		if count > 0 {
			sender.state.Restarts++
		}
		sender.mutex.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(retryAfter(failures, len(tries))):
		}
	}
}

// retryAfter is quick at first and slower for a camera that has been away for long.
func retryAfter(failures, tries int) time.Duration {
	rounds := failures / max(tries, 1)
	return min(time.Duration(1+3*rounds)*time.Second, 20*time.Second)
}

// explain turns what ffmpeg says into a state and a sentence for people.
func explain(source Source, err error) (string, string) {
	text := strings.ToLower(err.Error())
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(text, part) })
	}
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		// The program that reads the camera, not the camera: a virus scanner can take one away.
		if source.Kind == KindPi {
			return StateError, "The program that reads the Pi's own camera is missing. Run install.sh on the Pi again."
		}
		return StateError, "A part of the camera program is missing on this computer. Run galaxia-camera from the " +
			"galaxia-cameras folder again; if it goes missing again, look whether the virus scanner removed ffmpeg."
	case errors.Is(err, errFrozen):
		return StateStarting, "Its picture stood still, so it is being started again."
	case errors.Is(err, errBehind):
		return StateStarting, "Its pictures came too late, as its computer has too much to do. It is being started again."
	case source.Kind == KindNetwork && has("401", "unauthorized"):
		return StateError, "The camera wants a name and password: use rtsp://name:password@address/..."
	case source.Kind == KindNetwork && has("404", "not found"):
		return StateError, "The camera answers, but not at this address. Look up its video address again."
	case source.Kind == KindNetwork && has("403", "forbidden"):
		return StateError, "The camera refuses this name and password. Look in the camera's own page whether that user may " +
			"see the video."
	case source.Kind == KindNetwork && has("refused", "timed out", "no route", "unreachable", "failed to resolve", "i/o error",
		"error number -138", "error number -10060"):
		return StateError, "The camera does not answer. Is it on, and on this network?"
	case source.Kind == KindUSB && has("no space left on device", "not enough bandwidth", "insufficient system resources"):
		return StateError, "This USB port carries too much already. Plug the camera into another port of the computer " +
			"itself, not into a hub that it shares with another camera."
	case has("could not run graph"):
		// Windows says the same for both.
		return StateBusy, "Another program is using this camera: close it there, OBS or a browser for example. If none is, " +
			"plug the camera into another USB port, as two on one hub can be too much."
	case has("resource busy", "already in use", "failed to acquire camera", "pipeline handler in use"):
		return StateBusy, "Another program is using this camera. Close it there, OBS or a browser for example."
	case has("no such file", "no such device", "could not find video device", "no cameras available"):
		return StateUnplugged, "The camera is not plugged in."
	case has("permission denied", "access is denied"):
		return StateError, "This computer does not let programs use the camera. Look at its camera privacy settings."
	}
	return StateError, cameraStopped
}

const (
	cameraStopped = "The camera stopped. It is being started again."
	// keepsStopping failures in a row are not going to end by themselves.
	keepsStopping = 5
)

// adviseAfter says what a person can try when a camera stops again and again for no reason that explain knows.
func adviseAfter(failures int, source Source, problem string) string {
	if problem != cameraStopped || failures < keepsStopping {
		return problem
	}
	if source.Kind == KindNetwork {
		return "The camera's video keeps breaking off. Look at its cable or Wi-Fi, and turn the camera off and on."
	}
	if source.Kind == KindUSB {
		return "The camera keeps stopping. Unplug it and plug it in again, into another USB port and without a hub or a " +
			"long cable in between."
	}
	return "The camera keeps stopping. Turn this computer off and on. If that does not help, run the check in the " +
		"galaxia-cameras folder."
}

var (
	errFrozen = errors.New("the picture stood still")
	errBehind = errors.New("the pictures came too late")
)

// frozenAfter pictures, one a second, that are the same to the last byte mean that the camera or its driver hangs: a
// working one always has a little noise. A covered lens can give such pictures too, so the same picture does not
// start the camera again twice.
const frozenAfter = 30

// watch notices a picture that stands still, over the camera's restarts.
type watch struct {
	last      []byte
	same      int
	restarted []byte
}

func (watch *watch) frozen(picture []byte) bool {
	if !bytes.Equal(picture, watch.last) {
		watch.last, watch.same = picture, 0
		return false
	}
	watch.same++
	if watch.same < frozenAfter || bytes.Equal(picture, watch.restarted) {
		return false
	}
	watch.restarted, watch.same = picture, 0
	return true
}

const (
	// Some cameras take long to open.
	firstPictureWithin = 20 * time.Second
	// Once they come, there is one every second, and a match is too short to wait long for one that hangs.
	nextPictureWithin = 5 * time.Second
	// The network takes a piece of the video, a small part of a second, or the connection is no good any more.
	videoTakenWithin = 5 * time.Second
)

func (sender *Sender) capture(ctx context.Context, way input, queues []chan []byte, watch *watch) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// ffmpeg gives the video to this program and not straight to the receiver, as it would stop altogether whenever
	// the receiver is away.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	var late atomic.Bool
	go sender.takeVideo(ctx, listener, func() {
		late.Store(true)
		cancel()
	})

	arguments := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin"}, way.arguments...)
	arguments = append(arguments, outputArguments(way.filter, sender.Rate, listener.Addr().String())...)
	command := exec.CommandContext(ctx, sender.FFmpeg, arguments...)
	var problem tail
	command.Stderr = &problem
	command.WaitDelay = 2 * time.Second
	output, err := command.StdoutPipe()
	if err != nil {
		return 0, err
	}
	var said tail
	waitForProducer := func() {}
	if len(way.producer) > 0 {
		producer := exec.CommandContext(ctx, way.producer[0], way.producer[1:]...)
		producer.WaitDelay = 2 * time.Second
		producer.Stderr = &said
		pictures, err := producer.StdoutPipe()
		if err != nil {
			return 0, err
		}
		command.Stdin = pictures
		if err := startChild(producer); err != nil {
			return 0, err
		}
		waitForProducer = func() { _ = producer.Wait() }
	}
	if err := startChild(command); err != nil {
		cancel()
		waitForProducer()
		return 0, err
	}
	// A camera that hangs or is pulled out can leave ffmpeg waiting for ever.
	watchdog := time.AfterFunc(firstPictureWithin, cancel)
	defer watchdog.Stop()
	count, frozen := 0, false
	readErr := splitPictures(output, func(picture []byte) {
		watchdog.Reset(nextPictureWithin)
		if count == 0 {
			sender.setState(StateLive, "")
			if sender.Began != nil {
				go sender.Began()
			}
		}
		count++
		sender.mutex.Lock()
		sender.newest = picture
		sender.mutex.Unlock()
		if watch.frozen(picture) {
			frozen = true
			cancel()
			return
		}
		// Only the newest picture matters: drop one that the network has not taken yet.
		for _, queue := range queues {
			select {
			case <-queue:
			default:
			}
			queue <- picture
		}
	})
	cancel()
	_ = command.Wait()
	waitForProducer()
	// ffmpeg only says that nothing came; the reason is in what the camera's own program says.
	problem = append(problem, said...)
	if frozen {
		return count, errFrozen
	}
	if late.Load() {
		return count, errBehind
	}
	if text := strings.TrimSpace(string(problem)); text != "" {
		return count, errors.New(text)
	}
	if readErr == nil {
		readErr = errors.New("no more pictures")
	}
	return count, readErr
}

// outputArguments asks ffmpeg for a picture a second as JPEG, and the live video as H.264, which takes a small part of
// the network that as many JPEGs would.
func outputArguments(filter string, rate float64, videoAddress string) []string {
	perSecond := strconv.FormatFloat(rate, 'f', -1, 64)
	return []string{
		"-map", "0:v:0", "-vf", filter + "fps=1", "-c:v", "mjpeg", "-q:v", "4", "-f", "image2pipe", "-flush_packets", "1", "pipe:1",
		"-map", "0:v:0", "-vf", filter + "fps=" + perSecond + ",scale='min(1280,iw)':-2,format=yuv420p",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-profile:v", "baseline",
		// A whole picture every second, where a new watcher can begin.
		"-force_key_frames", "expr:gte(t,n_forced)",
		"-b:v", "4M", "-maxrate", "4M", "-bufsize", "2M",
		"-f", "mp4", "-movflags", "empty_moov+default_base_moof", "-frag_duration", "60000", "-flush_packets", "1",
		"tcp://" + videoAddress,
	}
}

// takeVideo reads each run of ffmpeg's video and sends it to the receiver. It calls tooLate when the video falls behind.
func (sender *Sender) takeVideo(ctx context.Context, listener net.Listener, tooLate func()) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer connection.Close()
			stream := newVideoStream()
			var behind behind
			stream.each = func(piece []byte) {
				if behind.tooLong(time.Now(), piece) {
					tooLate()
				}
			}
			videoContext, cancel := context.WithCancel(ctx)
			defer cancel()
			for _, server := range sender.Servers {
				go sender.sendVideo(videoContext, server, stream)
			}
			_ = stream.readFrom(connection)
			stream.end()
		}()
	}
}

// dialForVideo keeps little of the video waiting in the system. On a slow network it would otherwise gather many seconds
// of it, and all that comes after would be as late. When a watcher of videoStream falls behind, it begins again at now.
func dialForVideo(ctx context.Context, network, address string) (net.Conn, error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if tcp, ok := connection.(*net.TCPConn); ok && err == nil {
		_ = tcp.SetWriteBuffer(256 << 10)
	}
	return connection, err
}

// sendVideo keeps one long request open to the receiver, and opens another when it breaks.
func (sender *Sender) sendVideo(ctx context.Context, server string, stream *videoStream) {
	client := &http.Client{Transport: &http.Transport{DialContext: dialForVideo}}
	address := "http://" + server + "/video?name=" + url.QueryEscape(sender.Name)
	for ctx.Err() == nil {
		pieces := stream.watch()
		reader, writer := io.Pipe()
		try, giveUp := context.WithCancel(ctx)
		go func() {
			for piece := range pieces {
				// After a pulled cable the system tries less and less often, so the video would come back long after the cable.
				late := time.AfterFunc(videoTakenWithin, giveUp)
				_, err := writer.Write(piece)
				late.Stop()
				if err != nil {
					break
				}
			}
			stream.leave(pieces)
			_ = writer.Close()
			// The end has to arrive as well, or a dead connection would be waited for after all.
			time.AfterFunc(videoTakenWithin, giveUp)
		}()
		if request, err := http.NewRequestWithContext(try, http.MethodPost, address, reader); err == nil {
			request.Header.Set("Content-Type", "video/mp4")
			sender.Key.sign(request, nil)
			if response, err := client.Do(request); err == nil {
				sender.Key.learn(request, response)
				_ = response.Body.Close()
			}
		}
		_ = reader.Close()
		giveUp()
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

// tail keeps the end of what ffmpeg says, where the reason is.
type tail []byte

func (t *tail) Write(data []byte) (int, error) {
	*t = append(*t, data...)
	if extra := len(*t) - 600; extra > 0 {
		// From a whole word on: half an address is no longer known for one that has a password in it.
		_, rest, _ := bytes.Cut((*t)[extra:], []byte(" "))
		*t = bytes.Clone(rest)
	}
	return len(data), nil
}

// splitPictures cuts ffmpeg's stream of JPEGs into pictures. In JPEG data FF D9 comes only at the end of a picture.
func splitPictures(stream io.Reader, each func([]byte)) error {
	reader := bufio.NewReaderSize(stream, 1<<16)
	var picture []byte
	for {
		part, err := reader.ReadSlice(0xD9)
		picture = append(picture, part...)
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if bytes.HasSuffix(picture, []byte{0xFF, 0xD9}) {
			each(picture)
			picture = nil
		} else if len(picture) > maxPictureBytes {
			return errors.New("ffmpeg sent something other than pictures")
		}
	}
}

func (sender *Sender) send(ctx context.Context, server string, pictures <-chan []byte) {
	// Never through a proxy: the receiver is on the field's network.
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	address := "http://" + server + "/picture?name=" + url.QueryEscape(sender.Name)
	last := "none yet"
	for {
		select {
		case <-ctx.Done():
			return
		case picture := <-pictures:
			result := ""
			if err := post(ctx, client, address, picture, sender.Key); err != nil {
				result = err.Error()
			}
			sender.mutex.Lock()
			if sender.state.Refused = result; result == "" {
				sender.state.Delivered = time.Now()
			}
			sender.mutex.Unlock()
			// Say it once when it changes, not for every picture.
			if result != last && ctx.Err() == nil {
				if result == "" {
					log.Printf("Sending pictures to %s as %q", server, sender.Name)
				} else {
					log.Printf("%s: %s did not take the picture: %s", sender.Name, server, result)
				}
				last = result
			}
		}
	}
}

func post(ctx context.Context, client *http.Client, address string, picture []byte, key *ComputerKey) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(picture))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "image/jpeg")
	response, err := key.post(client, request, picture)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		text, _ := io.ReadAll(io.LimitReader(response.Body, 300))
		return fmt.Errorf("%s", strings.TrimSpace(string(text)))
	}
	return nil
}
