package camera

import (
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Card makes an SD card with Raspberry Pi OS into one that turns a Raspberry Pi into a field camera by itself: put it
// in, plug the camera and the network in, turn it on.
type Card struct {
	Drive        string   `json:"drive"` // The card's first partition, such as E:\
	Name         string   `json:"name"`  // Of its first camera.
	WiFi         string   `json:"wifi"`  // Empty for a cable.
	WiFiPassword string   `json:"wifi_password"`
	Protect      bool     `json:"protect"` // Nothing but the settings is written on it later (see pi/check.sh).
	Country      string   `json:"-"`       // For the Wi-Fi's channels, such as IL.
	Timezone     string   `json:"-"`
	Keys         []string `json:"-"` // Public SSH keys that may sign in as pi.
}

// piFiles are what install.sh needs, from the folder field-devices/camera/pi.
var piFiles = []string{"install.sh", "check.sh", "galaxia-camera-arm64", "galaxia-camera-armhf"}

// FindCards gives the drives that look like a card with Raspberry Pi OS.
func FindCards() []string {
	places := []string{}
	if runtime.GOOS == "windows" {
		for letter := 'D'; letter <= 'Z'; letter++ {
			places = append(places, string(letter)+`:\`)
		}
	} else {
		for _, pattern := range []string{"/media/*/*", "/run/media/*/*", "/Volumes/*"} {
			found, _ := filepath.Glob(pattern)
			places = append(places, found...)
		}
	}
	return slices.DeleteFunc(places, func(place string) bool { return checkCard(place) != nil })
}

func checkCard(folder string) error {
	for _, name := range []string{"cmdline.txt", "config.txt"} {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			return errors.New(folder + " is not a card with Raspberry Pi OS. Write that on it first, with Raspberry Pi Imager")
		}
	}
	if _, err := os.Stat(filepath.Join(folder, "user-data")); err != nil {
		return errors.New("this card's Raspberry Pi OS is too old for this. Write the newest one on it, Trixie or later")
	}
	return nil
}

// Write puts everything on the card. The files come from the folder with install.sh.
func (card Card) Write(from string) error {
	if err := checkCard(card.Drive); err != nil {
		return err
	}
	if !ValidName(card.Name) || len(card.Name) > 26 {
		return errors.New("a name is 1-26 small letters, digits and dashes")
	}
	if card.WiFi != "" && (len(card.WiFi) > 32 || len(card.WiFiPassword) < 8 || len(card.WiFiPassword) > 63) {
		return errors.New("a Wi-Fi name has up to 32 letters, and its password 8 to 63")
	}
	folder := filepath.Join(card.Drive, "galaxia-camera")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	for _, name := range piFiles {
		if err := copyTo(filepath.Join(from, name), filepath.Join(folder, name)); err != nil {
			return fmt.Errorf("the files for the Raspberry Pi: %w", err)
		}
	}
	if err := card.reset(); err != nil {
		return err
	}
	files := map[string]any{
		"network-config": card.network(),
		"user-data":      card.userData(),
		// Another number makes a card that ran before set itself up again.
		"meta-data": map[string]any{"instance_id": "galaxia-camera-" + newID(), "dsmode": "local"},
	}
	for _, name := range []string{"meta-data", "network-config", "user-data"} {
		data, err := yaml.Marshal(files[name])
		if err != nil {
			return err
		}
		if name == "user-data" {
			data = append([]byte("#cloud-config\n# A Galaxia field camera, made by galaxia-camera.\n"), data...)
		}
		if err := writeThrough(filepath.Join(card.Drive, name), data); err != nil {
			return err
		}
	}
	return nil
}

// reset makes a card that was in a Raspberry Pi before start as a new one: not protected, without its old settings.
func (card Card) reset() error {
	if err := os.Remove(filepath.Join(card.Drive, "galaxia-settings.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	path := filepath.Join(card.Drive, "cmdline.txt")
	line, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(line), "overlayroot=tmpfs") {
		return err
	}
	return writeThrough(path, []byte(strings.ReplaceAll(string(line), "overlayroot=tmpfs ", "")))
}

func (card Card) network() any {
	network := map[string]any{"version": 2,
		"ethernets": map[string]any{"eth0": map[string]any{"dhcp4": true, "optional": true}}}
	if card.WiFi != "" {
		network["wifis"] = map[string]any{"wlan0": map[string]any{"dhcp4": true, "optional": true,
			"regulatory-domain": card.Country,
			"access-points":     map[string]any{card.WiFi: map[string]any{"password": card.WiFiPassword}}}}
	}
	return network
}

// The program that install.sh puts in place last. Until it is there, the setup is tried again: the first start needs the
// internet for ffmpeg, which may not be there yet.
const cardUnit = `[Unit]
Description=Install the Galaxia field camera from the SD card
After=network-online.target time-sync.target
Wants=network-online.target
ConditionPathExists=!/usr/local/bin/galaxia-camera

[Service]
Type=oneshot
ExecStart=/bin/sh /boot/firmware/galaxia-camera/install.sh %s
Restart=on-failure
RestartSec=30
TimeoutStartSec=30min

[Install]
WantedBy=multi-user.target
`

func (card Card) userData() any {
	user := map[string]any{"name": "pi", "groups": "users,adm,sudo,video,netdev", "shell": "/bin/bash",
		"lock_passwd": true, "sudo": "ALL=(ALL) NOPASSWD:ALL"}
	if len(card.Keys) > 0 {
		user["ssh_authorized_keys"] = card.Keys
	}
	options := card.Name
	if card.Protect {
		options = "--protect " + options
	}
	return map[string]any{
		// A name of its own on the network for each Pi.
		"hostname": "galaxia-camera-" + card.Name, "manage_etc_hosts": true, "timezone": card.Timezone,
		"enable_ssh": len(card.Keys) > 0, "ssh_pwauth": false,
		"users": []any{user},
		"write_files": []any{map[string]any{"path": "/etc/systemd/system/galaxia-camera-setup.service",
			"content": fmt.Sprintf(cardUnit, options)}},
		// On a card that ran before, the old name and settings would stay otherwise.
		"runcmd": [][]string{{"systemctl", "stop", "galaxia-camera"},
			{"rm", "-rf", "/usr/local/bin/galaxia-camera", "/var/lib/private/galaxia-camera"},
			{"systemctl", "daemon-reload"}, {"systemctl", "enable", "galaxia-camera-setup.service"},
			{"systemctl", "start", "--no-block", "galaxia-camera-setup.service"}},
	}
}

func copyTo(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	data, err := io.ReadAll(source)
	if err != nil {
		return err
	}
	if strings.HasSuffix(to, ".sh") {
		// A zip or git on Windows may have changed the line ends, and the Pi's shell stumbles over them.
		data = []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))
	}
	return writeThrough(to, data)
}

// writeThrough writes a file and waits until the card has it, as people pull cards out soon.
func writeThrough(path string, data []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}
