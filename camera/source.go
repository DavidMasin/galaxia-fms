package camera

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Kind says how a camera is reached.
type Kind string

const (
	KindUSB       Kind = "usb"
	KindPi        Kind = "pi"        // On the Raspberry Pi's own camera connector.
	KindNetwork   Kind = "network"   // An RTSP or HTTP address: a network camera, or a phone with a camera app.
	KindPhone     Kind = "phone"     // A phone with the receiver's page open (see phone.go), on no computer.
	KindSimulated Kind = "simulated" // A moving test picture, or a video file played over and over.
)

// Source is where a camera's pictures come from.
type Source struct {
	Kind Kind
	ID   string // What Devices calls it, a network camera's address, or a simulated camera's number or video file.
}

// input is one way to open a source. For the Raspberry Pi's own camera another program takes the pictures and ffmpeg
// reads them from it.
type input struct {
	producer  []string
	arguments []string
}

// inputs are the ways to open the source, best first.
func (source Source) inputs(goos string, rate float64) []input {
	switch source.Kind {
	case KindNetwork:
		return []input{{arguments: networkArguments(source.ID)}}
	case KindPi:
		// Bookworm's names for these programs, and the ones before it.
		tries := []input{}
		for _, program := range []string{"rpicam-vid", "libcamera-vid"} {
			tries = append(tries, input{
				producer: []string{program, "--camera", source.ID, "--timeout", "0", "--nopreview", "--codec", "mjpeg",
					"--width", "1280", "--height", "720", "--framerate", strconv.FormatFloat(rate, 'f', -1, 64),
					"--output", "-"},
				arguments: []string{"-use_wallclock_as_timestamps", "1", "-f", "mjpeg", "-i", "pipe:0"},
			})
		}
		return tries
	case KindSimulated:
		if number, err := strconv.Atoi(source.ID); err == nil {
			return []input{{arguments: []string{"-re", "-f", "lavfi", "-i",
				"testsrc2=size=1280x720:rate=30,hue=h=" + strconv.Itoa(number*75%360)}}}
		}
		return []input{{arguments: []string{"-re", "-stream_loop", "-1", "-i", "file:" + source.ID}}}
	default:
		tries := []input{}
		for _, try := range inputTries {
			tries = append(tries, input{arguments: inputArguments(goos, source.ID, try[0], try[1])})
		}
		return tries
	}
}

func networkArguments(address string) []string {
	if strings.HasPrefix(strings.ToLower(address), "rtsp") {
		// Over TCP, as lost UDP packets show as grey smears. The time limit is in microseconds.
		return []string{"-rtsp_transport", "tcp", "-timeout", "10000000", "-i", address}
	}
	// Phones and small cameras send JPEGs one after the other with no times in them.
	return []string{"-rw_timeout", "10000000", "-use_wallclock_as_timestamps", "1", "-i", address}
}

// CheckNetworkAddress says what is wrong with a network camera's address. ffmpeg would also open files and other
// things by such an address, so only the kinds that cameras have are let through.
func CheckNetworkAddress(address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" {
		return errors.New("this is not an address, such as rtsp://10.0.100.60/stream or http://10.0.100.61:8080/video")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "rtsp", "rtsps", "http", "https":
		return nil
	}
	return errors.New("a camera's address begins with rtsp:// or http://")
}

// withoutPassword is a network camera's address as it can be shown.
func withoutPassword(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return "network camera"
	}
	return parsed.Redacted()
}

// hidePassword takes a network camera's password out of what ffmpeg said about it.
func hidePassword(text, address string) string {
	text = strings.ReplaceAll(text, address, withoutPassword(address))
	parsed, err := url.Parse(address)
	if err != nil || parsed.User == nil {
		return text
	}
	password, _ := parsed.User.Password()
	_, escaped, _ := strings.Cut(parsed.User.String(), ":")
	for _, form := range []string{escaped, password} {
		if form != "" {
			text = strings.ReplaceAll(text, form, "xxxxx")
		}
	}
	return text
}
