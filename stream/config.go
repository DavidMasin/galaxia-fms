// Package stream makes a live programme out of the field cameras. It runs beside OBS Studio on the computer that
// receives the cameras: it makes OBS's scenes, puts cameras on air by hand or by itself, plays the last seconds again,
// starts and stops the stream, and serves the overlays with the match and the robot's data.
package stream

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// DefaultPort is the port of the page and the overlays.
const DefaultPort = 8792

// The ways the match can be shown over the cameras.
const (
	MatchFms   = "fms"   // The FMS's own audience display.
	MatchStrip = "strip" // A small strip with the score and the time.
	MatchOff   = "off"
)

const (
	maxTiles      = 8
	maxDelayMs    = 500 // OBS's own limit for delaying a picture.
	maxTextLength = 120
)

// Config is what a person sets, kept in a file under their own folder.
type Config struct {
	Obs     ObsConfig     `json:"obs"`
	Cameras CamerasConfig `json:"cameras"`
	Fms     FmsConfig     `json:"fms"`
	Robot   RobotConfig   `json:"robot"`
	Auto    AutoConfig    `json:"auto"`
	Replay  ReplayConfig  `json:"replay"`
	Title   TitleConfig   `json:"title"`
	Quality string        `json:"quality"`
	Films   bool          `json:"films"` // Make a short film of each match.
	// How much the recordings of matches and the replays may take before the oldest are deleted.
	KeepGB int `json:"keep_gb"`
	// How much later the overlay is shown, so that the clock and the score fit the picture, which takes this long to
	// come from the camera.
	OverlayDelayMs int `json:"overlay_delay_ms"`
}

// ObsConfig says where OBS is. With no password, the one in OBS's own settings on this computer is used.
type ObsConfig struct {
	Address  string `json:"address"`
	Password string `json:"password,omitempty"`
}

// CamerasConfig says where the camera receiver is.
type CamerasConfig struct {
	Address string `json:"address"`
	// The names of the cameras that are kept off the stream, and of all that have been seen. Only the program changes
	// these two; settings from the page keep them as they are.
	Off  []string `json:"off,omitempty"`
	Seen []string `json:"seen,omitempty"`
	// FacesShown are cameras whose films have faces blurred, and that a person let on the stream all the same.
	FacesShown []string `json:"faces_shown,omitempty"`
}

// FmsConfig says where the FMS is and what is shown and done with its match.
type FmsConfig struct {
	Address       string `json:"address"` // Empty: the one the camera receiver uses.
	Show          string `json:"show"`
	Sound         bool   `json:"sound"`
	RecordMatches bool   `json:"record_matches"`
	ReplayAtEnd   bool   `json:"replay_at_end"`
}

// RobotConfig says where the robot's NetworkTables are and which values are shown.
type RobotConfig struct {
	Address string `json:"address"` // A team number, or an address.
	Show    bool   `json:"show"`
	Tiles   []Tile `json:"tiles"`
}

// Tile is one value of the robot on the stream.
type Tile struct {
	Topic    string  `json:"topic"`
	Label    string  `json:"label"`
	Unit     string  `json:"unit"`
	Decimals int     `json:"decimals"`
	Style    string  `json:"style"` // number, bar or graph; other kinds of value are shown as text.
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
}

// AutoConfig says how cameras are chosen without a person.
type AutoConfig struct {
	On      bool `json:"on"`
	HoldSec int  `json:"hold_sec"` // The shortest time on one camera.
	LongSec int  `json:"long_sec"` // After this long another camera that has something to show gets a turn.
}

// ReplayConfig says how the last seconds are played again.
type ReplayConfig struct {
	Seconds int `json:"seconds"`
	Speed   int `json:"speed"` // Percent.
}

// TitleConfig is the full-screen card for before and after.
type TitleConfig struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
}

// quality is a size and bitrate for the stream.
type quality struct {
	Width, Height, Bitrate int
}

// Qualities are the choices for the stream, by what the internet connection can take.
var qualities = map[string]quality{
	"720p":  {1280, 720, 4000},
	"1080p": {1920, 1080, 6000},
	"low":   {1280, 720, 2500},
}

// beside says how much of the picture's left side the robot's values take when all cameras are shown, and if the score
// strip is above the cameras. It goes by the settings and not by what arrives, or the cameras would jump each time that
// the robot connects.
func (config *Config) beside() (free float64, strip bool) {
	if !config.Robot.Show || len(config.Robot.Tiles) == 0 {
		return 0, false
	}
	return valuesWidth, config.Fms.Show == MatchStrip
}

// DefaultConfig is what a new installation starts with.
func DefaultConfig() Config {
	return Config{
		Obs:     ObsConfig{Address: "localhost:4455"},
		Cameras: CamerasConfig{Address: "http://localhost:8791"},
		Fms:     FmsConfig{Show: MatchFms, Sound: true},
		Robot:   RobotConfig{Show: true, Tiles: []Tile{}},
		Auto:    AutoConfig{HoldSec: 6, LongSec: 25},
		Replay:  ReplayConfig{Seconds: 8, Speed: 50},
		Title:   TitleConfig{Heading: "Starting soon"},
		Quality: "720p",
		KeepGB:  20,

		OverlayDelayMs: 400,
	}
}

// ConfigPath is where the settings are kept: in the person's own folder, not beside the program, which may be on a
// drive that is pulled out.
func ConfigPath() (string, error) {
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "Galaxia stream", "stream.json"), nil
}

// LoadConfig reads the settings; with no file yet they are the default ones.
func LoadConfig(path string) (Config, error) {
	config := DefaultConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return DefaultConfig(), fmt.Errorf("the settings in %s cannot be read: %w", path, err)
	}
	return config, config.check()
}

func (config Config) save(path string) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return keepFile(path, data)
}

// keepFile replaces a file only when the disk really has the new one, so that a power cut leaves the old one or the new
// one and never an empty one.
func keepFile(path string, data []byte) error {
	file, err := os.OpenFile(path+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// check puts the settings in order and says what a person has to correct.
func (config *Config) check() error {
	var err error
	if config.Cameras.Address, err = webAddress(config.Cameras.Address, "8791"); err != nil {
		return fmt.Errorf("the cameras' address: %w", err)
	}
	if config.Fms.Address != "" {
		if config.Fms.Address, err = webAddress(config.Fms.Address, "8080"); err != nil {
			return fmt.Errorf("the FMS's address: %w", err)
		}
	}
	if _, err := robotAddress(config.Robot.Address); err != nil {
		return err
	}
	switch config.Fms.Show {
	case MatchFms, MatchStrip, MatchOff:
	default:
		return fmt.Errorf("the match cannot be shown as %q", config.Fms.Show)
	}
	if _, ok := qualities[config.Quality]; !ok {
		return fmt.Errorf("there is no quality %q", config.Quality)
	}
	if len(config.Robot.Tiles) > maxTiles {
		return fmt.Errorf("at most %d robot values fit on the picture", maxTiles)
	}
	if config.Robot.Tiles == nil {
		config.Robot.Tiles = []Tile{}
	}
	for i := range config.Robot.Tiles {
		tile := &config.Robot.Tiles[i]
		if tile.Topic == "" {
			return errors.New("a robot value has no topic")
		}
		if tile.Label = short(tile.Label, 30); tile.Label == "" {
			tile.Label = labelFor(tile.Topic)
		}
		tile.Unit = short(tile.Unit, 12)
		tile.Decimals = max(0, min(4, tile.Decimals))
		switch tile.Style {
		case "bar", "graph":
		default:
			tile.Style = "number"
		}
	}
	config.Auto.HoldSec = max(2, min(120, config.Auto.HoldSec))
	config.Auto.LongSec = max(config.Auto.HoldSec, min(600, config.Auto.LongSec))
	config.Replay.Seconds = max(3, min(replayBufferSec, config.Replay.Seconds))
	config.Replay.Speed = max(20, min(100, config.Replay.Speed))
	if config.KeepGB == 0 { // Settings from before there was this one.
		config.KeepGB = DefaultConfig().KeepGB
	}
	config.KeepGB = max(5, min(5000, config.KeepGB))
	config.OverlayDelayMs = max(0, min(maxDelayMs, config.OverlayDelayMs))
	config.Title.Heading = short(config.Title.Heading, maxTextLength)
	config.Title.Text = short(config.Title.Text, maxTextLength)
	return nil
}

func short(text string, length int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > length {
		runes = runes[:length]
	}
	return string(runes)
}

// webAddress turns what a person types ("10.0.100.5", "10.0.100.5:8080", "http://...") into the start of a URL.
func webAddress(address, port string) (string, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || parsed.Path != "" || parsed.User != nil || parsed.RawQuery != "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("%q is not an address; write it as host or host:port", address)
	}
	if parsed.Port() == "" && parsed.Scheme == "http" {
		parsed.Host = net.JoinHostPort(parsed.Hostname(), port)
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

var teamNumber = regexp.MustCompile(`^[0-9]{1,5}$`)

// robotAddress is where a robot's NetworkTables server is: a team number stands for the usual address of its robot.
func robotAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	if teamNumber.MatchString(text) {
		team, _ := strconv.Atoi(text)
		if team > 25599 {
			return "", fmt.Errorf("%s is not a team number", text)
		}
		text = fmt.Sprintf("10.%d.%d.2", team/100, team%100)
	}
	if strings.ContainsAny(text, "/ ?#@") {
		return "", fmt.Errorf("%q is neither a team number nor an address", text)
	}
	if _, _, err := net.SplitHostPort(text); err != nil {
		text = net.JoinHostPort(text, "5810")
	}
	return text, nil
}

// labelFor makes a name for people out of a topic: the last part, with its words apart.
func labelFor(topic string) string {
	parts := strings.Split(strings.Trim(topic, "/"), "/")
	label := parts[len(parts)-1]
	var spaced strings.Builder
	runes := []rune(strings.NewReplacer("_", " ", "-", " ").Replace(label))
	for i, r := range runes {
		if i > 0 && r >= 'A' && r <= 'Z' && runes[i-1] >= 'a' && runes[i-1] <= 'z' {
			spaced.WriteByte(' ')
		}
		spaced.WriteRune(r)
	}
	return short(spaced.String(), 30)
}
