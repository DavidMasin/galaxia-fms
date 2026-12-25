package camera

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Device is a camera on this computer.
type Device struct {
	ID   string // What ffmpeg opens.
	Name string // What a person reads.
}

// Devices lists this computer's cameras.
func Devices(ffmpeg string) []Device {
	if runtime.GOOS == "windows" {
		// ffmpeg always ends this with an error, as "dummy" is no camera; the list is in what it says.
		output, _ := exec.Command(ffmpeg, "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy").
			CombinedOutput()
		return parseDirectShow(string(output))
	}
	// These names stay with the camera when the numbers of /dev/video* change. index0 is the picture; a camera's
	// other entries carry only its data.
	paths, _ := filepath.Glob("/dev/v4l/by-id/usb-*-video-index0")
	devices := []Device{}
	for _, path := range paths {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "usb-"), "-video-index0")
		devices = append(devices, Device{ID: path, Name: strings.ReplaceAll(name, "_", " ")})
	}
	return devices
}

var (
	directShowName        = regexp.MustCompile(`"([^"]+)" \(([^)]*)\)\s*$`)
	directShowAlternative = regexp.MustCompile(`Alternative name "([^"]+)"`)
)

// parseDirectShow reads ffmpeg's list. The alternative name tells two cameras of the same model apart.
func parseDirectShow(output string) []Device {
	devices := []Device{}
	isCamera := false
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r", ""), "\n") {
		if match := directShowAlternative.FindStringSubmatch(line); match != nil {
			if isCamera {
				devices[len(devices)-1].ID = match[1]
			}
			isCamera = false
		} else if match := directShowName.FindStringSubmatch(line); match != nil {
			// "none" is a camera that another program has open.
			isCamera = strings.Contains(match[2], "video") || match[2] == "none"
			// OBS and others add cameras that are no camera.
			if strings.Contains(strings.ToLower(match[1]), "virtual") {
				isCamera = false
			}
			if isCamera {
				devices = append(devices, Device{ID: match[1], Name: match[1]})
			}
		}
	}
	return onlyColour(devices)
}

// onlyColour leaves out a RealSense's depth and infrared sensors, which Windows lists as cameras of their own beside
// the colour one ("... with RGB Module Depth" and "... with RGB Module RGB"). They stay when no colour one is listed,
// so that a model with other names can still be chosen.
func onlyColour(devices []Device) []Device {
	isRealSense := func(device Device) bool { return strings.Contains(strings.ToLower(device.Name), "realsense") }
	isColour := func(device Device) bool { return strings.HasSuffix(strings.ToLower(device.Name), "rgb") }
	if !slices.ContainsFunc(devices, func(device Device) bool { return isRealSense(device) && isColour(device) }) {
		return devices
	}
	return slices.DeleteFunc(devices, func(device Device) bool { return isRealSense(device) && !isColour(device) })
}

// inputTries are the ways to open a camera, best first. Uncompressed pictures of 1280x720 are more than USB 2 carries at
// a good rate, let alone from two cameras, so compressed ones are asked for before leaving it to the camera.
var inputTries = [][2]bool{{true, true}, {false, true}, {true, false}, {false, false}}

func inputArguments(goos, device string, compressed, hd bool) []string {
	arguments, compressedOption, input := []string{"-f", "v4l2"}, "-input_format", device
	if goos == "windows" {
		arguments, compressedOption, input = []string{"-f", "dshow", "-rtbufsize", "64M"}, "-vcodec", "video="+device
	}
	if compressed {
		arguments = append(arguments, compressedOption, "mjpeg")
	}
	if hd {
		arguments = append(arguments, "-video_size", "1280x720")
	}
	return append(arguments, "-i", input)
}
