package camera

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Sender takes pictures from one USB camera with ffmpeg and sends them to a Receiver.
type Sender struct {
	Name   string
	Server string // host:port of the receiver.
	FFmpeg string // The ffmpeg program.
	Device string // As Devices gives it.
	Rate   float64
}

// ValidName says whether the receiver takes a camera of this name.
func ValidName(name string) bool {
	return validName.MatchString(name)
}

// Run sends pictures until the context ends, starting the camera again whenever it stops.
func (sender *Sender) Run(ctx context.Context) {
	pictures := make(chan []byte, 1)
	go sender.send(ctx, pictures)
	try := 0
	for ctx.Err() == nil {
		count, err := sender.capture(ctx, inputTries[try], pictures)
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

func (sender *Sender) capture(ctx context.Context, try [2]bool, pictures chan []byte) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	arguments := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin"},
		inputArguments(runtime.GOOS, sender.Device, try[0], try[1])...)
	arguments = append(arguments, "-an", "-vf", "fps="+strconv.FormatFloat(sender.Rate, 'f', -1, 64),
		"-c:v", "mjpeg", "-q:v", "4", "-f", "image2pipe", "-flush_packets", "1", "pipe:1")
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
		select {
		case <-pictures:
		default:
		}
		pictures <- picture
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

func (sender *Sender) send(ctx context.Context, pictures <-chan []byte) {
	// Never through a proxy: the receiver is on the field's network.
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	address := "http://" + sender.Server + "/picture?name=" + url.QueryEscape(sender.Name)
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
					log.Printf("Sending pictures to %s as %q", sender.Server, sender.Name)
				} else {
					log.Printf("%s: the receiving computer did not take the picture: %s", sender.Name, result)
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
