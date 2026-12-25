package camera

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Sender takes one USB camera's pictures and live video with ffmpeg and sends them to one or more
// Receivers.
type Sender struct {
	Name    string
	Servers []string // host:port of each receiver.
	FFmpeg  string   // The ffmpeg program.
	Device  string   // As Devices gives it.
	Rate    float64  // Of the live video, in pictures a second.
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
	// ffmpeg gives the video to this program and not straight to the receiver, as it would stop altogether whenever
	// the receiver is away.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Printf("%s: no live video, only pictures: %v", sender.Name, err)
		return
	}
	defer listener.Close()
	go sender.takeVideo(ctx, listener)
	try := 0
	for ctx.Err() == nil {
		count, err := sender.capture(ctx, inputTries[try], listener.Addr().String(), queues)
		if ctx.Err() != nil {
			return
		}
		if count == 0 {
			try = (try + 1) % len(inputTries)
		}
		log.Printf("%s: the camera stopped: %v. Trying again.", sender.Name, err)
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (sender *Sender) capture(ctx context.Context, try [2]bool, videoAddress string,
	queues []chan []byte) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	arguments := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin"},
		inputArguments(runtime.GOOS, sender.Device, try[0], try[1])...)
	arguments = append(arguments, outputArguments(sender.Rate, videoAddress)...)
	command := exec.CommandContext(ctx, sender.FFmpeg, arguments...)
	var problem tail
	command.Stderr = &problem
	command.WaitDelay = 2 * time.Second
	output, err := command.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := command.Start(); err != nil {
		return 0, err
	}
	// A camera pulled out can leave ffmpeg waiting for ever.
	watchdog := time.AfterFunc(20*time.Second, cancel)
	defer watchdog.Stop()
	count := 0
	readErr := splitPictures(output, func(picture []byte) {
		watchdog.Reset(20 * time.Second)
		count++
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
func outputArguments(rate float64, videoAddress string) []string {
	perSecond := strconv.FormatFloat(rate, 'f', -1, 64)
	return []string{
		"-map", "0:v:0", "-vf", "fps=1", "-c:v", "mjpeg", "-q:v", "4", "-f", "image2pipe", "-flush_packets", "1", "pipe:1",
		"-map", "0:v:0", "-vf", "fps=" + perSecond + ",scale='min(1280,iw)':-2,format=yuv420p",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-profile:v", "baseline",
		// A whole picture every second, where a new watcher can begin.
		"-force_key_frames", "expr:gte(t,n_forced)",
		"-b:v", "4M", "-maxrate", "4M", "-bufsize", "2M",
		"-f", "mp4", "-movflags", "empty_moov+default_base_moof", "-frag_duration", "60000", "-flush_packets", "1",
		"tcp://" + videoAddress,
	}
}

// takeVideo reads each run of ffmpeg's video and sends it to the receiver.
func (sender *Sender) takeVideo(ctx context.Context, listener net.Listener) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer connection.Close()
			stream := newVideoStream()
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

// sendVideo keeps one long request open to the receiver, and opens another when it breaks.
func (sender *Sender) sendVideo(ctx context.Context, server string, stream *videoStream) {
	client := &http.Client{Transport: &http.Transport{}}
	address := "http://" + server + "/video?name=" + url.QueryEscape(sender.Name)
	for ctx.Err() == nil {
		pieces := stream.watch()
		reader, writer := io.Pipe()
		go func() {
			for piece := range pieces {
				if _, err := writer.Write(piece); err != nil {
					break
				}
			}
			stream.leave(pieces)
			_ = writer.Close()
		}()
		if request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, reader); err == nil {
			request.Header.Set("Content-Type", "video/mp4")
			if response, err := client.Do(request); err == nil {
				_ = response.Body.Close()
			}
		}
		_ = reader.Close()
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
		*t = append([]byte(nil), (*t)[extra:]...)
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
			if err := post(ctx, client, address, picture); err != nil {
				result = err.Error()
			}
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

func post(ctx context.Context, client *http.Client, address string, picture []byte) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(picture))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "image/jpeg")
	response, err := client.Do(request)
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
