// Finding a mode's firmware image and its checksum with as little setup as possible: an image dropped in the
// "firmware" folder beside the app is found by its name, and the checksums of Vivid-Hosting's current releases are
// known.

package fieldctl

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// The SHA-256s Vivid-Hosting publishes for the decrypted images (checked against its release pages on
// 2026-12-01): the practice access point variant, and the ordinary VH-109 radio firmware. The radio checks an
// upload against them after decrypting it.
const (
	PracticeAccessPointChecksum = "31a98e7a781aeaf8a9a38fae12ced6ae9a9cea83a06d9d824bc5ece509562b4b"
	RadioFirmwareChecksum       = "77575f490fa0a07503e5235cdd85118b0a81c69bc0b8db7a9fc131ea2d8c6315"
)

var (
	firmwareExtension    = regexp.MustCompile(`(?i)\.(img|bin|tar|age|enc)$`)
	accessPointImageName = regexp.MustCompile(`(?i)practice|offseason|(^|[^a-z])ap([^a-z]|$)|access.?point`)
)

// Firmware returns the image to flash for a mode and the checksum to send with it.
func (profile *Profile) Firmware(modeId string) (path, checksum string, err error) {
	mode := profile.Modes[modeId]
	if mode == nil {
		return "", "", fmt.Errorf("there is no mode %q", modeId)
	}
	accessPoint := mode.Radio.TeamAccessPoint == nil
	if mode.Radio.Firmware != "" {
		path = profile.Resolve(mode.Radio.Firmware)
	} else {
		path = profile.findFirmware(accessPoint)
	}
	if path == "" {
		kind := "the ordinary VH-109 radio firmware"
		if accessPoint {
			kind = "the practice access point firmware"
		}
		return "", "", fmt.Errorf("no firmware for %s: put %s (.img.enc) in the firmware folder beside the app, "+
			"or choose it on Setup", mode.Title, kind)
	}
	if _, err = os.Stat(path); err != nil {
		return path, "", fmt.Errorf("the firmware file %s is missing", path)
	}
	checksum, err = FirmwareChecksum(path, mode.Radio.Checksum)
	if err != nil && mode.Radio.Checksum != "" {
		return path, "", err
	}
	if err != nil {
		checksum, err = RadioFirmwareChecksum, nil
		if accessPoint {
			checksum = PracticeAccessPointChecksum
		}
	}
	return path, checksum, nil
}

// findFirmware looks in the firmware folder for an image whose name says it is the access point variant (or
// says it is not).
func (profile *Profile) findFirmware(accessPoint bool) string {
	matches, _ := filepath.Glob(filepath.Join(profile.Resolve("firmware"), "*"))
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	for _, match := range matches {
		name := filepath.Base(match)
		if firmwareExtension.MatchString(name) && accessPointImageName.MatchString(name) == accessPoint {
			return match
		}
	}
	return ""
}
