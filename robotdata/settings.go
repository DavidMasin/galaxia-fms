package robotdata

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	settingsFile = "settings.json"
	mostPins     = 12
	mostLimits   = 50
	mostNameLen  = 300

	defaultMostBytes = 5_000_000_000
	smallestShare    = 100 << 20
)

// What a limit asks of its value.
const (
	Above = "above"
	Below = "below"
	On    = "on"
	Off   = "off"
)

// Limit is a value that somebody wants to know about when it goes too far.
type Limit struct {
	Id    string  `json:"id"`
	Name  string  `json:"name"`
	Topic string  `json:"topic"`
	Kind  string  `json:"kind"`
	Value float64 `json:"value"`
}

// broken reports whether a value is beyond the limit. Of a value of another kind nothing is known.
func (limit Limit) broken(value any) bool {
	switch value := value.(type) {
	case float64:
		return limit.Kind == Above && value > limit.Value || limit.Kind == Below && value < limit.Value
	case bool:
		return limit.Kind == On && value || limit.Kind == Off && !value
	}
	return false
}

// worse reports whether a is further beyond the limit than b.
func (limit Limit) worse(a, b float64) bool {
	return limit.Kind == Above && a > b || limit.Kind == Below && a < b
}

// Settings are what people choose about the robot and its recordings.
type Settings struct {
	Team int `json:"team"`
	// Address is where the robot is when it is not at its team's address, as a simulated one: a host, or host:port.
	Address string `json:"address"`
	// Record keeps a recording of each time the robot is enabled.
	Record    bool     `json:"record"`
	MostBytes int64    `json:"mostBytes"` // Together, before the oldest without a star go.
	Pins      []string `json:"pins"`
	Limits    []Limit  `json:"limits"`
}

func defaultSettings() Settings {
	return Settings{Record: true, MostBytes: defaultMostBytes, Pins: []string{}, Limits: []Limit{}}
}

func (settings Settings) clone() Settings {
	settings.Pins, settings.Limits = append([]string{}, settings.Pins...), append([]Limit{}, settings.Limits...)
	return settings
}

// check says what is wrong with the settings, for people, and puts right what needs no asking.
func (settings *Settings) check() error {
	if settings.Team < 0 || settings.Team > 25599 {
		return errors.New("a team number is from 1 to 25599")
	}
	settings.Address = strings.TrimSpace(settings.Address)
	if settings.Address != "" {
		if _, _, err := splitAddress(settings.Address); err != nil {
			return err
		}
	}
	if settings.MostBytes < smallestShare {
		return errors.New("the recordings need at least 0.1 GB")
	}
	if len(settings.Pins) > mostPins {
		return fmt.Errorf("at most %d values can be pinned", mostPins)
	}
	if len(settings.Limits) > mostLimits {
		return fmt.Errorf("at most %d limits can be set", mostLimits)
	}
	pins := []string{}
	for _, pin := range settings.Pins {
		if pin != "" && len(pin) <= mostNameLen && !slices.Contains(pins, pin) {
			pins = append(pins, pin)
		}
	}
	settings.Pins = pins
	next := 1
	for _, limit := range settings.Limits {
		if number, err := strconv.Atoi(limit.Id); err == nil {
			next = max(next, number+1)
		}
	}
	seen := map[string]bool{}
	limits := []Limit{}
	for _, limit := range settings.Limits {
		limit.Name = strings.TrimSpace(short(limit.Name, 80))
		if limit.Topic == "" || len(limit.Topic) > mostNameLen {
			return errors.New("a limit needs the name of a value")
		}
		if !slices.Contains([]string{Above, Below, On, Off}, limit.Kind) {
			return errors.New("a limit is above, below, on or off")
		}
		if math.IsNaN(limit.Value) || math.IsInf(limit.Value, 0) {
			return errors.New("a limit needs a number")
		}
		if limit.Name == "" {
			limit.Name = limit.Topic[strings.LastIndex(limit.Topic, "/")+1:]
		}
		if limit.Id == "" || seen[limit.Id] {
			limit.Id = strconv.Itoa(next)
			next++
		}
		seen[limit.Id] = true
		limits = append(limits, limit)
	}
	settings.Limits = limits
	return nil
}

// splitAddress takes "host" or "host:port" apart; without a port it is the robot program's.
func splitAddress(address string) (host, port string, err error) {
	host, port, err = net.SplitHostPort(address)
	if err != nil {
		host, port = address, robotPort
	}
	number, portErr := strconv.Atoi(port)
	if host == "" || strings.ContainsAny(host, "/@?# []") || portErr != nil || number < 1 || number > 65535 {
		return "", "", fmt.Errorf("%q is not an address such as 10.59.87.2 or localhost:5810", address)
	}
	// The field's computer may have the internet, so whoever may choose the robot must not send it anywhere: only to
	// itself, the field, the robot, and the private addresses that a robot has on a cable or at home. A name could lead
	// elsewhere each time.
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback() && !ip.IsPrivate()) {
		return "", "", fmt.Errorf(
			"%q is not on the field's or the robot's network. Enter an address such as 10.59.87.2, or localhost", host)
	}
	return host, port, nil
}

func (recorder *Recorder) loadSettings() error {
	data, err := os.ReadFile(filepath.Join(recorder.folder, settingsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	settings := defaultSettings()
	if err = json.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("the robot's settings cannot be read: %w", err)
	}
	if err = settings.check(); err != nil {
		return err
	}
	recorder.settings = settings
	return nil
}

// saveFile writes a file as a whole, so that a power cut leaves the old one or the new one.
func saveFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err = os.WriteFile(path+".new", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
