// OBS on this computer: its password, turning on its WebSocket server, and opening it.

package stream

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/load"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func obsFolder() (string, error) {
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "obs-studio"), nil
}

func obsServerFile(folder string) string {
	return filepath.Join(folder, "plugin_config", "obs-websocket", "config.json")
}

func isLocal(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	return host == "localhost" || host == "127.0.0.1" || host == ""
}

// obsServer reads where OBS's WebSocket server is and its password from OBS's own settings, so that nobody has to copy
// them.
func obsServer(folder string) (address, password string, err error) {
	data, err := os.ReadFile(obsServerFile(folder))
	if err != nil {
		return "", "", err
	}
	var settings struct {
		Enabled      bool   `json:"server_enabled"`
		AuthRequired bool   `json:"auth_required"`
		Password     string `json:"server_password"`
		Port         int    `json:"server_port"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return "", "", err
	}
	if !settings.Enabled {
		return "", "", errServerOff
	}
	if !settings.AuthRequired {
		settings.Password = ""
	}
	if settings.Port == 0 {
		settings.Port = 4455
	}
	return net.JoinHostPort("localhost", strconv.Itoa(settings.Port)), settings.Password, nil
}

var errServerOff = errors.New("OBS's WebSocket server is off")

// enableObsServer turns the WebSocket server on in OBS's settings. OBS reads them only as it starts, and writes them
// as it closes, so this is for when it is not running.
func enableObsServer(folder string) error {
	path := obsServerFile(folder)
	settings := map[string]any{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("OBS's WebSocket settings cannot be read: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if settings["server_enabled"] == true {
		return nil
	}
	if data != nil {
		// As it was before this program touched it, once.
		backup := path + ".before-galaxia"
		if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(backup, data, 0o600); err != nil {
				return err
			}
		}
	}
	settings["server_enabled"] = true
	if password, _ := settings["server_password"].(string); password == "" {
		random := make([]byte, 12)
		if _, err := rand.Read(random); err != nil {
			return err
		}
		settings["server_password"] = base64.RawURLEncoding.EncodeToString(random)
		settings["auth_required"] = true
		settings["server_port"] = 4455
		settings["first_load"] = false
		settings["alerts_enabled"] = false
	}
	if data, err = json.MarshalIndent(settings, "", "  "); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

const obsMissing = "OBS Studio is not installed on this computer. Get it from obsproject.com, install it, and come " +
	"back here"

const (
	serverOff     = "OBS's WebSocket server is off."
	serverOffHelp = "OBS is open, but its WebSocket server is off. In OBS, choose Tools, WebSocket Server Settings, " +
		"tick Enable WebSocket server and press OK; or close OBS and open it from here"
	// OBS takes this long to answer after it was opened, at the most.
	obsStarts = 15 * time.Second
)

// openObs starts OBS on this computer with its WebSocket server on.
func openObs() error {
	running, err := load.ObsRuns()
	if err != nil {
		return err
	}
	folder, err := obsFolder()
	if err != nil {
		return err
	}
	if running {
		if _, _, err := obsServer(folder); errors.Is(err, errServerOff) {
			return errors.New(serverOffHelp)
		}
		return errors.New("OBS is open already")
	}
	if obsProgram() == "" {
		return errors.New(obsMissing)
	}
	if err := enableObsServer(folder); err != nil {
		return err
	}
	return startObs(ownScenes(folder)...)
}

// ownScenes makes OBS open with this program's scenes and settings, once they are there. After a crash it could come
// back with others.
func ownScenes(folder string) []string {
	for _, path := range []string{filepath.Join("scenes", collectionName+".json"),
		filepath.Join("profiles", profileName)} {
		if _, err := os.Stat(filepath.Join(folder, "basic", path)); err != nil {
			return nil
		}
	}
	return []string{"--collection", collectionName, "--profile", profileName}
}
