// Firmware files for field devices: a person puts a file here once, and any connected board that can update itself
// over the network fetches it from the FMS. The files live in the firmware folder beside the database.

package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	firmwareDir = "firmware"
	// No board the FMS supports has room for a larger program.
	maxFirmwareBytes = 8 << 20
	// Where an ESP32 program says what it is: a magic number, then its version and its project's name.
	espImageMagic     = 0xE9
	espDescriptionAt  = 32
	espVersionAt      = espDescriptionAt + 16
	espProjectAt      = espDescriptionAt + 48
	espTextLength     = 32
	espFirmwareHeader = espProjectAt + espTextLength
)

var (
	espDescriptionMagic = []byte{0x32, 0x54, 0xCD, 0xAB}
	firmwareNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,80}\.bin$`)
)

// firmwareFile is one stored firmware file.
type firmwareFile struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Added   time.Time `json:"added"`
	Version string    `json:"version"` // As the program says itself, or empty.
	Project string    `json:"project"`
}

func firmwarePath(name string) (string, error) {
	if !firmwareNamePattern.MatchString(name) {
		return "", fmt.Errorf("a firmware file has a name of letters, digits, dashes and dots that ends in .bin")
	}
	return filepath.Join(model.BaseDir, firmwareDir, name), nil
}

// readFirmwareDescription returns the version and project an ESP32 program carries, or empty texts.
func readFirmwareDescription(header []byte) (version, project string) {
	if len(header) < espFirmwareHeader ||
		!bytes.Equal(header[espDescriptionAt:espDescriptionAt+len(espDescriptionMagic)], espDescriptionMagic) {
		return "", ""
	}
	text := func(at int) string {
		value, _, _ := bytes.Cut(header[at:at+espTextLength], []byte{0})
		return strings.ToValidUTF8(string(value), "")
	}
	return text(espVersionAt), text(espProjectAt)
}

func firmwareFiles() ([]firmwareFile, error) {
	files := []firmwareFile{}
	entries, err := os.ReadDir(filepath.Join(model.BaseDir, firmwareDir))
	if errors.Is(err, os.ErrNotExist) {
		return files, nil
	} else if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || entry.IsDir() || !firmwareNamePattern.MatchString(entry.Name()) {
			continue
		}
		file := firmwareFile{Name: entry.Name(), Size: info.Size(), Added: info.ModTime().UTC()}
		if opened, err := os.Open(filepath.Join(model.BaseDir, firmwareDir, entry.Name())); err == nil {
			header := make([]byte, espFirmwareHeader)
			n, _ := io.ReadFull(opened, header)
			_ = opened.Close()
			file.Version, file.Project = readFirmwareDescription(header[:n])
		}
		files = append(files, file)
	}
	slices.SortFunc(files, func(a, b firmwareFile) int { return b.Added.Compare(a.Added) })
	return files, nil
}

// Lists the firmware files.
func (web *Web) firmwareListHandler(w http.ResponseWriter, r *http.Request) {
	files, err := firmwareFiles()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]any{"files": files})
}

// Stores a firmware file: the body is the file.
func (web *Web) firmwarePutHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	path, err := firmwarePath(name)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFirmwareBytes))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "the file did not arrive, or is larger than 8 MB: "+err.Error())
		return
	}
	if len(data) < espFirmwareHeader || data[0] != espImageMagic {
		writeJsonError(w, http.StatusBadRequest, "this is not a program for an ESP32 board")
		return
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err == nil {
		// A board may be fetching the file this one replaces: it is swapped whole.
		temporary := path + ".part"
		if err = os.WriteFile(temporary, data, 0644); err == nil {
			err = os.Rename(temporary, path)
		}
	}
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, "the file could not be stored: "+err.Error())
		return
	}
	web.arena.Do(func() { web.audit(r, "devices.firmware", "stored "+name, nil) })
	version, project := readFirmwareDescription(data)
	writeJson(w, http.StatusOK, firmwareFile{
		Name: name, Size: int64(len(data)), Added: time.Now().UTC(), Version: version, Project: project,
	})
}

// Removes a firmware file.
func (web *Web) firmwareDeleteHandler(w http.ResponseWriter, r *http.Request) {
	path, err := firmwarePath(r.PathValue("file"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err = os.Remove(path); err != nil {
		writeJsonError(w, http.StatusNotFound, "there is no such firmware file")
		return
	}
	web.arena.Do(func() { web.audit(r, "devices.firmware", "removed "+r.PathValue("file"), nil) })
	w.WriteHeader(http.StatusNoContent)
}

// Serves a firmware file to the boards. They have no login; the file holds a program, and no passwords.
func (web *Web) firmwareGetHandler(w http.ResponseWriter, r *http.Request) {
	path, err := firmwarePath(r.PathValue("file"))
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeJsonError(w, http.StatusNotFound, "there is no such firmware file")
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

// Asks a device to load a stored firmware file.
func (web *Web) deviceUpdateHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		File string `json:"file"`
	}
	if !decodeDevicesPageRequest(w, r, &request) {
		return
	}
	id := r.PathValue("id")
	path, err := firmwarePath(request.File)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeJsonError(w, http.StatusBadRequest, "there is no such firmware file")
		return
	}
	sum := sha256.Sum256(data)
	version, _ := readFirmwareDescription(data)
	err = web.arena.Devices.UpdateFirmware(id, device.DeviceCommand{
		URL:  "http://" + web.addressFor(id, r.Host) + "/api/v1/device-firmware/" + request.File,
		Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Version: version,
	})
	web.writeApiDevice(w, id, err)
}

// addressFor returns the host and port a device reaches the FMS's web server at: on the network the device is on.
func (web *Web) addressFor(deviceID, requestHost string) string {
	_, port, err := net.SplitHostPort(requestHost)
	if err != nil {
		port = "80"
	}
	if info, ok := web.arena.Devices.Device(deviceID); ok {
		for _, presence := range info.Presence {
			// Nothing is sent: this only asks which of this computer's addresses leads there.
			connection, err := net.Dial("udp4", presence.Remote)
			if err != nil {
				continue
			}
			host, _, _ := net.SplitHostPort(connection.LocalAddr().String())
			_ = connection.Close()
			return net.JoinHostPort(host, port)
		}
	}
	return net.JoinHostPort(web.devicesPageMqtt(requestHost).Hosts[0], port)
}
