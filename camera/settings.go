package camera

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Settings are what one computer's camera program remembers.
type Settings struct {
	ID   string `json:"id"`   // Tells this computer apart from others, whatever it is called.
	Key  string `json:"key"`  // The secret half of this computer's own key, see keys.go. It never leaves this computer.
	Name string `json:"name"` // The first camera's name; the next ones get -2, -3 and so on behind it.

	SetUp      bool             `json:"set_up"`       // A person has chosen the cameras. Until then none is used.
	AddPlugged bool             `json:"add_plugged"`  // Use a camera that is plugged in after that without asking.
	Cameras    []CameraSettings `json:"cameras"`      // Every camera seen here.
	Rate       float64          `json:"rate"`         // Pictures a second in the live view.
	To         []string         `json:"to,omitempty"` // Receivers with a fixed address; empty to find one.
	Receiver   Found            `json:"receiver"`     // The one that was found, and
	ReceiverAt string           `json:"receiver_at"`  // where it was last.

	Receive        bool     `json:"receive"` // This computer collects the pictures.
	ReceiveFolder  string   `json:"receive_folder"`
	ReceiveOptions []string `json:"receive_options,omitempty"` // More options for "galaxia-camera receive".
}

// CameraSettings is a camera that was seen on this computer.
type CameraSettings struct {
	Name   string `json:"name"`
	Kind   Kind   `json:"kind"`
	ID     string `json:"id"` // As in Source.
	Device string `json:"device"`
	On     bool   `json:"on"`
	// Allowed is true once a person at this computer has let the camera be used. Only then does the receiver hear of
	// it and may turn it off and on: nobody else decides about, say, a laptop's own camera.
	Allowed bool `json:"allowed"`
	// MovedAt is when adopt last took a camera on another port for this one.
	MovedAt time.Time `json:"moved_at,omitzero"`
	// Locked is what the camera's exposure and focus are kept at; empty while it chooses by itself.
	Locked Controls `json:"locked,omitempty"`
}

// SettingsFolder is where the camera program keeps its settings and its log.
func SettingsFolder() string {
	if folder := os.Getenv("STATE_DIRECTORY"); folder != "" { // Given by systemd.
		return folder
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Galaxia cameras")
	}
	folder, err := os.UserConfigDir()
	if err != nil {
		folder = os.TempDir()
	}
	return filepath.Join(folder, "galaxia-cameras")
}

func newID() string {
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	return hex.EncodeToString(id)
}

// LoadSettings reads the settings, or makes the first ones.
func LoadSettings(path string) (Settings, error) {
	settings := Settings{AddPlugged: true, Rate: 30}
	data, err := os.ReadFile(path)
	if err == nil && json.Unmarshal(data, &settings) != nil {
		// A power cut can leave a broken file. Starting anew is better than not starting.
		_ = os.Rename(path, path+".broken")
		settings = Settings{AddPlugged: true, Rate: 30}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return settings, err
	}
	if settings.ID == "" {
		settings.ID = newID()
	}
	if _, err := newComputerKey(settings.ID, settings.Key); err != nil {
		settings.Key = newSeed()
	}
	if !ValidName(settings.Name) {
		host, _ := os.Hostname()
		settings.Name = nameFrom(host)
	}
	if settings.Rate < 1 || settings.Rate > 30 {
		settings.Rate = 30
	}
	if settings.ReceiveFolder == "" {
		home, _ := os.UserHomeDir()
		settings.ReceiveFolder = filepath.Join(home, "Documents", "field-cameras")
	}
	return settings, nil
}

func (settings Settings) save(path string) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return keepFile(path, data)
}

var notInNames = regexp.MustCompile(`[^a-z0-9]+`)

// nameFrom makes a camera's name of anything, short enough for a number behind it.
func nameFrom(text string) string {
	name := strings.Trim(notInNames.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if name = strings.Trim(name[:min(len(name), 26)], "-"); name == "" {
		return "camera"
	}
	return name
}

func (settings *Settings) camera(name string) *CameraSettings {
	for i := range settings.Cameras {
		if settings.Cameras[i].Name == name {
			return &settings.Cameras[i]
		}
	}
	return nil
}

// freeName is the first of name, name-2, name-3 and so on that no camera here has.
func (settings *Settings) freeName(name string) string {
	for i, try := 2, name; ; i++ {
		if settings.camera(try) == nil {
			return try
		}
		try = name + "-" + strconv.Itoa(i)
	}
}

// adopt takes the cameras that are plugged in now into the settings, and says whether that changed anything.
//
// A camera's name must stay with it, as its measured place on the field hangs on the name. Most cameras are known by
// their port, so one that is moved to another port looks new. When exactly one camera of a model is missing and exactly
// one of that model is new, it is the same one. With more it would be a guess, and they get new names instead.
func (settings *Settings) adopt(devices []Device) bool {
	changed := false
	present := func(camera CameraSettings) bool {
		return slices.ContainsFunc(devices, func(device Device) bool { return device.ID == camera.ID })
	}
	fresh := slices.DeleteFunc(slices.Clone(devices), func(device Device) bool {
		return slices.ContainsFunc(settings.Cameras, func(camera CameraSettings) bool { return camera.ID == device.ID })
	})
	for _, device := range fresh {
		missing := []int{}
		for i, camera := range settings.Cameras {
			if camera.Kind == device.Kind && camera.Device == device.Name && !present(camera) {
				missing = append(missing, i)
			}
		}
		sameModel := 0
		for _, other := range fresh {
			if other.Name == device.Name {
				sameModel++
			}
		}
		changed = true
		if len(missing) == 1 && sameModel == 1 {
			camera := &settings.Cameras[missing[0]]
			log.Printf("%s is on another port now: %s, before %s", camera.Name, device.ID, camera.ID)
			camera.ID, camera.MovedAt = device.ID, time.Now()
			continue
		}
		use := settings.SetUp && settings.AddPlugged
		settings.Cameras = append(settings.Cameras, CameraSettings{Name: settings.freeName(settings.Name),
			Kind: device.Kind, ID: device.ID, Device: device.Name, On: use, Allowed: use})
	}
	return changed
}
