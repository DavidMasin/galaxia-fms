// Package pretend is DogLog's doglog command without DogLog Studio: it answers as version 2026.8.0 did when it was
// tried on Linux without internet, and writes down what it was asked. For tests, and to try Galaxia's button by hand
// with tools/pretend-studio.
package pretend

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Variable names the file with the pretended Studio's state. Without it the program does nothing.
const Variable = "PRETEND_STUDIO"

// Holds is how long the pretended Studio keeps the pipes of the command that started it.
const Holds = 4 * time.Second

// Source is a log or the robot in the pretended window.
type Source struct {
	Id       string  `json:"id"`
	Type     string  `json:"type"`
	FileName string  `json:"fileName,omitempty"`
	Status   string  `json:"status"`
	Visible  bool    `json:"visible"`
	TimeBase bool    `json:"timeBase"`
	Entries  int     `json:"entries"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Run      string  `json:"run,omitempty"`
}

// State is the pretended Studio. A test can write it before and read it afterwards.
type State struct {
	Window   string     `json:"window"` // Its id; "" while Studio is closed.
	Sources  []Source   `json:"sources"`
	Time     float64    `json:"time"`
	Runs     []string   `json:"runs"`    // The Cloud runs that the team has; nil when nobody is signed in.
	Unready  int        `json:"unready"` // How many more times a run is refused, as just after Studio started.
	Hang     string     `json:"hang"`    // The command that never answers, such as "source update".
	Asked    [][]string `json:"asked"`
	Next     int        `json:"next"`
	HoldPipe bool       `json:"hold_pipe"` // Studio keeps the command's pipes open, as on Windows.
}

func Read(path string) (state State, err error) {
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &state)
	}
	return state, err
}

func (state State) Write(path string) error {
	data, err := json.MarshalIndent(state, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Main is the whole program. It gives the exit code.
func Main() int {
	if os.Getenv(Variable+"_HOLD") != "" {
		time.Sleep(Holds)
		return 0
	}
	path := os.Getenv(Variable)
	state, err := Read(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	answer, err := state.answer(os.Args[1:])
	if problem := state.Write(path); problem != nil && err == nil {
		err = problem
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if answer != nil {
		_ = json.NewEncoder(os.Stdout).Encode(answer)
	}
	if state.HoldPipe {
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), Variable+"_HOLD=1")
		child.Stdout = os.Stdout
		_ = child.Start()
	}
	return 0
}

func (state *State) answer(arguments []string) (any, error) {
	state.Asked = append(state.Asked, arguments)
	if len(arguments) < 2 {
		return nil, errors.New("not a command, file, or HTTP(S) URL")
	}
	name, options := strings.Join(arguments[:2], " "), map[string]string{}
	for _, one := range arguments[2:] {
		option, value, _ := strings.Cut(strings.TrimPrefix(one, "--"), "=")
		options[option] = value
	}
	if state.Hang == name {
		_ = state.Write(os.Getenv(Variable))
		time.Sleep(time.Hour)
	}
	if name == "window list" {
		windows := []any{}
		if state.Window != "" {
			windows = append(windows, map[string]any{"id": state.Window, "focused": true, "source": nil})
		}
		return map[string]any{"windows": windows}, nil
	}
	if window, given := options["window"]; given && window != state.Window {
		return nil, fmt.Errorf("There's no window with the ID %s, use window_list to find open windows", window)
	}
	if state.Window == "" {
		state.Window = "0d8d6bca"
	}
	switch name {
	case "source get":
	case "source update":
		if err := state.open(options); err != nil {
			return nil, err
		}
	case "source delete":
		id, given := options["id"]
		state.Sources = slices.DeleteFunc(state.Sources, func(one Source) bool { return !given || one.Id == id })
		return nil, nil
	case "timeline get", "timeline update":
		if name == "timeline update" {
			at, err := strconv.ParseFloat(options["time"], 64)
			if err != nil {
				return nil, err
			}
			state.Time = at
		}
		if len(state.Sources) == 0 {
			return map[string]any{"time": nil, "start": nil, "end": nil, "live": false}, nil
		}
		first := state.Sources[0]
		state.Time = min(max(state.Time, first.Start), first.End)
		return map[string]any{"time": state.Time, "start": first.Start, "end": first.End, "live": false}, nil
	case "run list":
		if state.Runs == nil {
			return nil, errors.New("Sign in to Cloud in Studio")
		}
		return map[string]any{"runs": []any{}, "nextCursor": nil}, nil
	default:
		return nil, fmt.Errorf("unrecognized subcommand '%s'", name)
	}
	for i := range state.Sources {
		state.Sources[i].TimeBase = i == 0
	}
	return map[string]any{"sources": append([]Source{}, state.Sources...)}, nil
}

func (state *State) open(options map[string]string) error {
	state.Next++
	log := Source{Id: fmt.Sprintf("log%d", state.Next), Type: "log", Status: "loaded", Visible: true, Entries: 3}
	if run, given := options["run-id"]; given {
		switch {
		case state.Unready > 0 || state.Runs == nil:
			state.Unready--
			return errors.New("Studio hasn't loaded the team's runs. Check that it's signed in to Cloud.")
		case !slices.Contains(state.Runs, run):
			return fmt.Errorf("The team has no run `%s`, see `run_list`.", run)
		case slices.ContainsFunc(state.Sources, func(one Source) bool { return one.Run == run }):
			return errors.New("Studio couldn't open the run's logs, it showed the user why.")
		}
		log.FileName, log.Run, log.Start, log.End = run+"-robot.wpilog", run, 100, 200
	} else if path, given := options["path"]; given {
		log.FileName = filepath.Base(path)
		if slices.ContainsFunc(state.Sources, func(one Source) bool { return one.FileName == log.FileName }) {
			return nil
		}
		var err error
		if log.Start, log.End, err = span(path); err != nil {
			return fmt.Errorf("Couldn't open %s: %w", path, err)
		}
	} else {
		// This is what the real one does, and what must never happen from Galaxia.
		state.Sources = slices.Insert(state.Sources, 0, Source{Id: "live", Type: "live", Status: "connected", Visible: true})
		return nil
	}
	if len(state.Sources) == 0 {
		state.Time = log.Start
	}
	state.Sources = append(state.Sources, log)
	return nil
}

// span reads the first and the last moment of a value in a log file.
func span(path string) (start, end float64, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	if len(data) < 12 || string(data[:6]) != "WPILOG" {
		return 0, 0, errors.New("No installed parser recognizes this recording.")
	}
	at, found := 12+int(binary.LittleEndian.Uint32(data[8:])), false
	number := func(count int) (value uint64) {
		for i := range count {
			value |= uint64(data[at+i]) << (8 * i)
		}
		at += count
		return value
	}
	for at < len(data) {
		sizes := int(data[at])
		if at++; at+sizes&3+sizes>>2&3+sizes>>4&7+3 > len(data) {
			return start, end, io.ErrUnexpectedEOF
		}
		id, size, us := number(sizes&3+1), number(sizes>>2&3+1), number(sizes>>4&7+1)
		at += int(size)
		if id == 0 {
			continue
		}
		seconds := float64(us) / 1e6
		if !found {
			start, end, found = seconds, seconds, true
		}
		start, end = min(start, seconds), max(end, seconds)
	}
	return start, end, nil
}
