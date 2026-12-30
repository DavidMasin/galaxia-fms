// What the robot program says about itself, from whichever names the common robot libraries give it.

package robotdata

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	mostAlerts       = 100
	mostConsoleLines = 200
	mostConsoleText  = 64 << 10 // Of one value; what came before is lost.
	longestLine      = 500
)

// The robot's modes as this package names them.
const (
	ModeAuto   = "auto"
	ModeTeleop = "teleop"
	ModeTest   = "test"
)

// controlState is whether the robot is enabled, and as what.
type controlState struct {
	known   bool
	enabled bool
	mode    string
	eStop   bool
	fms     bool // An FMS is attached to the robot.
	ds      bool // A Driver Station is.
}

// WPILib's control word up to 2026, a whole number.
const (
	oldEnabled = 1 << 0
	oldAuto    = 1 << 1
	oldTest    = 1 << 2
	oldEStop   = 1 << 3
	oldFms     = 1 << 4
	oldDs      = 1 << 5
)

// WPILib's control word from 2027 on, a struct of eight bytes: the mode's hash, the mode, and these.
const (
	newModeShift = 56
	newEnabled   = 1 << 58
	newEStop     = 1 << 59
	newFms       = 1 << 60
	newDs        = 1 << 61
)

func oldControl(word int64) controlState {
	state := controlState{known: true, enabled: word&oldEnabled != 0, mode: ModeTeleop, eStop: word&oldEStop != 0,
		fms: word&oldFms != 0, ds: word&oldDs != 0}
	if word&oldAuto != 0 {
		state.mode = ModeAuto
	} else if word&oldTest != 0 {
		state.mode = ModeTest
	}
	return state
}

func newControl(data []byte) controlState {
	if len(data) < 8 {
		return controlState{}
	}
	word := binary.LittleEndian.Uint64(data)
	return controlState{known: true, enabled: word&newEnabled != 0, eStop: word&newEStop != 0, fms: word&newFms != 0,
		ds:   word&newDs != 0,
		mode: [...]string{"", ModeAuto, ModeTeleop, ModeTest}[word>>newModeShift&3]}
}

// loggedControl is the state that logging libraries copy, one flag for each thing.
type loggedControl struct {
	folder string // The one the flags are in; the first that is seen.
	flags  map[string]bool
}

const loggedFolder = "/driverstation/"

// take keeps a flag if it is one of a driver station folder.
func (logged *loggedControl) take(name string, value bool) bool {
	at := strings.LastIndex(strings.ToLower(name), loggedFolder)
	if at < 0 {
		return false
	}
	folder, flag := name[:at], strings.ToLower(name[at+len(loggedFolder):])
	if !slices.Contains([]string{"enabled", "autonomous", "test", "emergencystop", "fmsattached"}, flag) {
		return false
	}
	if logged.flags == nil {
		logged.folder, logged.flags = folder, map[string]bool{}
	}
	if folder != logged.folder {
		return false
	}
	logged.flags[flag] = value
	return true
}

func (logged *loggedControl) state() controlState {
	enabled, known := logged.flags["enabled"]
	state := controlState{known: known, enabled: enabled, mode: ModeTeleop, eStop: logged.flags["emergencystop"],
		fms: logged.flags["fmsattached"]}
	if logged.flags["autonomous"] {
		state.mode = ModeAuto
	} else if logged.flags["test"] {
		state.mode = ModeTest
	}
	return state
}

// Code is which program the robot runs, as far as it says so. It does when it is built with a version file.
type Code struct {
	Project string `json:"project"`
	Version string `json:"version"` // The Git commit, shortened.
	Branch  string `json:"branch"`
	Changed bool   `json:"changed"` // It was built with changes that were not committed.
	Built   string `json:"built"`
	// The program said whether there were such changes. Without it, no Changed does not mean that there were none.
	ChangedTold bool `json:"changedTold,omitempty"`
}

// take keeps a value if its name is that of a version file.
func (code *Code) take(name string, value any) bool {
	text := strings.TrimSpace(fmt.Sprint(value))
	leaf := strings.ToLower(name[strings.LastIndex(name, "/")+1:])
	switch strings.NewReplacer("_", "", " ", "").Replace(leaf) {
	case "gitsha", "gitcommit", "githash":
		code.Version = short(text, 9)
	case "gitbranch":
		code.Branch = short(text, 80)
	case "projectname", "mavenname":
		code.Project = short(text, 80)
	case "builddate":
		code.Built = short(text, 60)
	case "gitdirty", "dirty":
		lower := strings.ToLower(text)
		// AdvantageKit's template writes "Uncomitted changes", and gversion -1 when it does not know.
		code.Changed = lower == "1" || lower == "true" || strings.Contains(lower, "uncom")
		code.ChangedTold = code.Changed || lower == "0" || lower == "false" || strings.Contains(lower, "all changes committed")
	default:
		return false
	}
	return true
}

func short(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most])
	}
	return text
}

// Alert is something the robot program wants people to know.
type Alert struct {
	Level string    `json:"level"` // error, warning or info.
	Text  string    `json:"text"`
	Since time.Time `json:"since"`
}

var alertLevels = map[string]string{"errors": "error", "warnings": "warning", "infos": "info"}

// alertLevel is the level of the alerts in a topic, or "" if it holds none.
func alertLevel(name, kind string) string {
	if kind != "string[]" {
		return ""
	}
	return alertLevels[strings.ToLower(name[strings.LastIndex(name, "/")+1:])]
}

// alertBoard has the alerts of every topic that holds some. Logging libraries copy them, so the same alert can be in two.
type alertBoard struct {
	byTopic map[string][]string
	levels  map[string]string
	now     []Alert
}

// take replaces the alerts of a topic and says which came and which went.
func (board *alertBoard) take(topic, level string, value any, at time.Time) (came, went []Alert) {
	items, _ := value.([]any)
	texts := []string{}
	for _, item := range items {
		if text, _ := item.(string); text != "" && len(texts) < mostAlerts {
			texts = append(texts, short(text, longestLine))
		}
	}
	if board.byTopic == nil {
		board.byTopic, board.levels = map[string][]string{}, map[string]string{}
	}
	board.byTopic[topic], board.levels[topic] = texts, level

	old := board.now
	board.now = nil
	has := func(list []Alert, level, text string) int {
		return slices.IndexFunc(list, func(alert Alert) bool { return alert.Level == level && alert.Text == text })
	}
	for _, level := range []string{"error", "warning", "info"} {
		for _, name := range sortedKeys(board.byTopic) {
			for _, text := range board.byTopic[name] {
				if board.levels[name] != level || has(board.now, level, text) >= 0 {
					continue
				}
				alert := Alert{Level: level, Text: text, Since: at}
				if i := has(old, level, text); i >= 0 {
					alert.Since = old[i].Since
				} else {
					came = append(came, alert)
				}
				board.now = append(board.now, alert)
			}
		}
	}
	for _, alert := range old {
		if has(board.now, alert.Level, alert.Text) < 0 {
			went = append(went, alert)
		}
	}
	return came, went
}

// ConsoleLine is a line that the robot program printed.
type ConsoleLine struct {
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

// consoleLines splits what a robot library put on the topic of the console. Topics of other names give nothing.
func consoleLines(name string, value any, at time.Time) []ConsoleLine {
	if !strings.EqualFold(name[strings.LastIndex(name, "/")+1:], "console") {
		return nil
	}
	text, _ := value.(string)
	text = text[max(0, len(text)-mostConsoleText):]
	lines := []ConsoleLine{}
	for line := range strings.Lines(text) {
		if line = strings.TrimRight(line, " \r\n\t"); line != "" {
			lines = append(lines, ConsoleLine{at, short(line, longestLine)})
		}
	}
	return lines
}

// batteryRank says how much a topic is to be believed about the battery; 0 is not at all.
func batteryRank(name string) int {
	switch {
	case name == systemBattery:
		return 1
	case strings.EqualFold(name[strings.LastIndex(name, "/")+1:], "batteryvoltage"):
		return 2
	}
	return 0
}
