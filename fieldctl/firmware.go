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
	// The releases those checksums belong to.
	PracticeAccessPointVersion = "1.2.9"
	RadioFirmwareVersion       = "2.0.1"
)

var (
	firmwareExtension    = regexp.MustCompile(`(?i)\.(img|bin|tar|age|enc)$`)
	accessPointImageName = regexp.MustCompile(`(?i)practice|offseason|(^|[^a-z])ap([^a-z]|$)|access.?point`)
	firmwareVersion      = regexp.MustCompile(`\d+\.\d+\.\d+`)
)

// builtInChecksum is the checksum the app knows for an image, or why it knows none: an image whose name gives
// another release than the one the built-in checksum belongs to would be refused by the radio.
func builtInChecksum(path string, accessPoint bool) (string, error) {
	checksum, version := RadioFirmwareChecksum, RadioFirmwareVersion
	if accessPoint {
		checksum, version = PracticeAccessPointChecksum, PracticeAccessPointVersion
	}
	if named := firmwareVersion.FindString(filepath.Base(path)); named != "" && named != version {
		return "", fmt.Errorf("%s is release %s, and the app only knows the checksum of %s: put the SHA-256 from "+
			"Vivid-Hosting's release page in a .sha256 file beside it, or on the Radio tab",
			filepath.Base(path), named, version)
	}
	return checksum, nil
}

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
			"or choose it on the Radio tab", mode.Title, kind)
	}
	if _, err = os.Stat(path); err != nil {
		return path, "", fmt.Errorf("the firmware file %s is missing: put it back, or choose another for %s on the Radio tab",
			path, mode.Title)
	}
	checksum, err = FirmwareChecksum(path, mode.Radio.Checksum)
	if err != nil && mode.Radio.Checksum != "" {
		return path, "", err
	}
	if err != nil {
		if checksum, err = builtInChecksum(path, accessPoint); err != nil {
			return path, "", err
		}
	}
	return path, checksum, nil
}

// findFirmware looks in the firmware folder for an image whose name says it is the access point variant (or
// says it is not). Of several, it takes the newest-named one whose checksum is known, so that a newer image
// dropped in without its .sha256 does not hide the one that can be flashed.
func (profile *Profile) findFirmware(accessPoint bool) string {
	matches, _ := filepath.Glob(filepath.Join(profile.Resolve("firmware"), "*"))
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	first := ""
	for _, match := range matches {
		name := filepath.Base(match)
		if !firmwareExtension.MatchString(name) || accessPointImageName.MatchString(name) != accessPoint {
			continue
		}
		if _, err := FirmwareChecksum(match, ""); err == nil {
			return match
		}
		if _, err := builtInChecksum(match, accessPoint); err == nil {
			return match
		}
		if first == "" {
			first = match
		}
	}
	return first
}
