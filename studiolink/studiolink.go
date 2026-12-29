// Package studiolink shows a recording in DogLog Studio on this computer, through the doglog command that Studio brings.
//
// That command can do much more: it writes values to the robot while it is enabled, and changes the team, its storage
// and its dashboards. So nothing outside of this file can name what is run: every way to call it is one of the few
// functions below, and what comes from outside is checked and passed on as one argument, never through a shell.
package studiolink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	// Studio itself waits this long for its window. A run's log can have to come from the bucket first.
	openWaits  = 75 * time.Second
	quickWaits = 8 * time.Second
	// A Studio that was just started does not know the team's runs yet.
	runsComeWithin = 25 * time.Second
	mostAnswer     = 1 << 20
	mostWords      = 240
)

var (
	ErrNotInstalled = errors.New("DogLog Studio is not installed on this computer")
	ErrBusy         = errors.New("DogLog Studio is still opening something. Try again in a moment")
	ErrNothingShown = errors.New("DogLog Studio does not show a recording of Galaxia now")
	errTooSlow      = errors.New("DogLog Studio did not answer in time. Is it asking something in its window?")

	// A run's id in DogLog's Cloud. It cannot begin like an option.
	runId = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
	// What Studio itself gives as ids of its windows and logs.
	studioId = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
)

// live is Studio's id of its connection to the robot.
const live = "live"

// What is shown: a run of DogLog's Cloud, or a log file on this computer.
type What struct {
	Key  string // The caller's name for it; the same key is the same thing.
	Run  string
	Path string
}

// Studio is DogLog Studio on this computer. It remembers which logs it opened there itself: it closes no others.
type Studio struct {
	find func() (string, error)
	run  func(ctx context.Context, command string, arguments ...string) (string, error)
	now  func() time.Time
	nap  func(ctx context.Context, how time.Duration)

	busy   sync.Mutex                   // Held while something is asked, so that two do not mix.
	opened map[string]map[string]string // By window, the logs that were opened from here, and the key of each.

	mutex sync.Mutex
	shown *shown
}

type shown struct {
	key, window string
	start       float64
}

func New() *Studio {
	return &Studio{find: findCommand, run: runCommand, now: time.Now, nap: nap, opened: map[string]map[string]string{}}
}

func nap(ctx context.Context, how time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(how):
	}
}

// Installed says whether the command is there. It starts nothing.
func (studio *Studio) Installed() bool {
	_, err := studio.find()
	return err == nil
}

// source is a log or the robot's connection in one of Studio's windows.
type source struct {
	Id       string `json:"id"`
	Type     string `json:"type"`
	FileName string `json:"fileName"`
	TimeBase bool   `json:"timeBase"` // The one on whose clock Studio's seconds are.
}

type timeline struct {
	Time  *float64 `json:"time"`
	Start *float64 `json:"start"`
	End   *float64 `json:"end"`
}

// ask runs one command and reads its answer. The functions below are the only ones that call it.
func (studio *Studio) ask(ctx context.Context, waits time.Duration, answer any, arguments ...string) error {
	command, err := studio.find()
	if err != nil {
		return ErrNotInstalled
	}
	ctx, cancel := context.WithTimeout(ctx, waits)
	defer cancel()
	output, err := studio.run(ctx, command, append(arguments, "--json-output")...)
	switch {
	case ctx.Err() != nil:
		return errTooSlow
	case err != nil:
		return err
	case json.Unmarshal([]byte(output), answer) != nil:
		return errors.New("DogLog Studio gave an answer that Galaxia does not know. Is it a much newer version?")
	}
	return nil
}

func inWindow(window string, arguments ...string) []string {
	// Without a window, the command opens Studio when it is closed.
	if window == "" {
		return arguments
	}
	return append(arguments, "--window="+window)
}

// windows are Studio's open windows, the one that was used last first. It is the only question that never opens Studio.
func (studio *Studio) windows(ctx context.Context) ([]string, error) {
	var answer struct {
		Windows []struct {
			Id string `json:"id"`
		} `json:"windows"`
	}
	if err := studio.ask(ctx, quickWaits, &answer, "window", "list"); err != nil {
		return nil, err
	}
	var ids []string
	for _, window := range answer.Windows {
		if studioId.MatchString(window.Id) {
			ids = append(ids, window.Id)
		}
	}
	return ids, nil
}

func (studio *Studio) sources(ctx context.Context, window string) ([]source, error) {
	var answer struct {
		Sources []source `json:"sources"`
	}
	waits := quickWaits
	if window == "" {
		waits = openWaits
	}
	err := studio.ask(ctx, waits, &answer, inWindow(window, "source", "get")...)
	return answer.Sources, err
}

// option is how Studio is told what to open. Without one it would connect to the robot.
func (what What) option() (string, error) {
	switch {
	case what.Run != "" && what.Path == "" && runId.MatchString(what.Run):
		return "--run-id=" + what.Run, nil
	case what.Run == "" && isLogPath(what.Path):
		return "--path=" + what.Path, nil
	}
	return "", errors.New("This is not something that DogLog Studio can open")
}

// open adds a run's logs, or a log file, to a window.
func (studio *Studio) open(ctx context.Context, window string, what What) error {
	option, err := what.option()
	if err != nil {
		return err
	}
	var answer struct{}
	return studio.ask(ctx, openWaits, &answer, inWindow(window, "source", "update", option)...)
}

func isLogPath(path string) bool {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".wpilog") ||
		strings.ContainsFunc(path, unicode.IsControl) {
		return false
	}
	about, err := os.Stat(path)
	return err == nil && about.Mode().IsRegular()
}

// closeOwn takes a log out of a window that this program put there. It deletes no file. Without an id Studio would close
// everything, and the robot's connection is never one of ours.
func (studio *Studio) closeOwn(ctx context.Context, window, id string) error {
	if _, own := studio.opened[window][id]; !own || id == live || !studioId.MatchString(id) || window == "" {
		return errors.New("only a log that was opened from here is closed from here")
	}
	command, err := studio.find()
	if err != nil {
		return ErrNotInstalled
	}
	ctx, cancel := context.WithTimeout(ctx, quickWaits)
	defer cancel()
	// It answers nothing that could be read.
	if _, err := studio.run(ctx, command, "source", "delete", "--id="+id, "--window="+window); err != nil {
		return err
	}
	delete(studio.opened[window], id)
	return nil
}

func (studio *Studio) timeline(ctx context.Context, window string) (now timeline, err error) {
	err = studio.ask(ctx, quickWaits, &now, "timeline", "get", "--window="+window)
	return now, err
}

func (studio *Studio) moveTo(ctx context.Context, window string, seconds float64) error {
	var answer timeline
	return studio.ask(ctx, quickWaits, &answer, "timeline", "update",
		"--time="+strconv.FormatFloat(seconds, 'f', 3, 64), "--window="+window)
}

// Open shows something in Studio, starting it when it is closed, and goes to a moment: seconds after the log's first
// value. moved is false when it is open but Studio's clock is another log's; why then says so.
func (studio *Studio) Open(ctx context.Context, what What, after float64) (moved bool, why string, err error) {
	if _, err := what.option(); err != nil {
		return false, "", err // Before Studio is started for it.
	}
	if !studio.busy.TryLock() {
		return false, "", ErrBusy
	}
	defer studio.busy.Unlock()
	studio.show(nil)
	ctx, cancel := context.WithTimeout(ctx, openWaits)
	defer cancel()

	window, fresh, err := studio.window(ctx)
	if err != nil {
		return false, "", err
	}
	before, err := studio.sources(ctx, window)
	if err != nil {
		return false, "", err
	}
	own := studio.opened[window]
	if own == nil {
		own = map[string]string{}
		studio.opened[window] = own
	}
	wanted := func(one source) bool {
		return own[one.Id] == what.Key || what.Path != "" && one.FileName == filepath.Base(what.Path)
	}
	if !slices.ContainsFunc(before, wanted) {
		if err := studio.openPatiently(ctx, window, what, fresh); err != nil {
			return false, "", err
		}
	}
	sources, err := studio.sources(ctx, window)
	if err != nil {
		return false, "", err
	}
	for _, one := range sources {
		known := slices.ContainsFunc(before, func(other source) bool { return other.Id == one.Id })
		if !known && one.Type == "log" {
			own[one.Id] = what.Key
		}
	}
	// Studio keeps what is open and goes by the clock of the first. What was opened from here before makes room.
	for _, one := range sources {
		if key, ours := own[one.Id]; ours && key != what.Key {
			if err := studio.closeOwn(ctx, window, one.Id); err != nil {
				return false, "", err
			}
		}
	}
	if sources, err = studio.sources(ctx, window); err != nil {
		return false, "", err
	}
	first := slices.IndexFunc(sources, func(one source) bool { return one.TimeBase })
	if first < 0 || !wanted(sources[first]) {
		what := "another log"
		if first >= 0 && sources[first].Type == live {
			what = "the robot itself"
		}
		return false, "It is open in DogLog Studio, but Studio goes by the clock of " + what +
			". Close or hide that in Studio's list of sources and press again to go to this moment", nil
	}
	now, err := studio.timeline(ctx, window)
	if err != nil {
		return false, "", err
	}
	if now.Start == nil {
		return false, "It is open in DogLog Studio, but there is nothing in the log", nil
	}
	if err := studio.moveTo(ctx, window, *now.Start+max(after, 0)); err != nil {
		return false, "", err
	}
	studio.show(&shown{what.Key, window, *now.Start})
	return true, "", nil
}

// window is the one to use, and whether Studio was started for it.
func (studio *Studio) window(ctx context.Context) (id string, fresh bool, err error) {
	open, err := studio.windows(ctx)
	if err != nil {
		return "", false, err
	}
	if len(open) == 0 {
		if _, err := studio.sources(ctx, ""); err != nil {
			return "", false, err
		}
		if open, err = studio.windows(ctx); err != nil {
			return "", false, err
		}
		fresh = true
	}
	if len(open) == 0 {
		return "", false, errors.New("DogLog Studio did not open its window")
	}
	return open[0], fresh, nil
}

func (studio *Studio) openPatiently(ctx context.Context, window string, what What, fresh bool) error {
	until := studio.now().Add(runsComeWithin)
	for {
		err := studio.open(ctx, window, what)
		if err == nil || !fresh || what.Run == "" || errors.Is(err, errTooSlow) || studio.now().After(until) {
			return err
		}
		if studio.nap(ctx, 2*time.Second); ctx.Err() != nil {
			return err
		}
	}
}

func (studio *Studio) show(what *shown) {
	studio.mutex.Lock()
	defer studio.mutex.Unlock()
	studio.shown = what
}

// Cursor is where Studio is in what was opened last: its key, and seconds after the log's first value. It starts one
// short process, and never Studio.
func (studio *Studio) Cursor(ctx context.Context) (key string, after float64, err error) {
	studio.mutex.Lock()
	what := studio.shown
	studio.mutex.Unlock()
	if what == nil {
		return "", 0, ErrNothingShown
	}
	if !studio.busy.TryLock() {
		return "", 0, ErrBusy
	}
	defer studio.busy.Unlock()
	now, err := studio.timeline(ctx, what.window)
	if err != nil {
		return "", 0, err
	}
	// Another log on top, or none: the seconds are no longer this one's.
	if now.Time == nil || now.Start == nil || *now.Start != what.start {
		return "", 0, ErrNothingShown
	}
	return what.key, *now.Time - *now.Start, nil
}

// State is what a check of the connection can say about Studio on this computer.
type State struct {
	Installed bool `json:"installed"`
	Open      bool `json:"open"`
	// SignedIn is nil when nobody can say: without an open window, or without an answer in time.
	SignedIn *bool `json:"signed_in"`
}

// Check looks without starting Studio.
func (studio *Studio) Check(ctx context.Context) State {
	state := State{Installed: studio.Installed()}
	if !state.Installed || !studio.busy.TryLock() {
		return state
	}
	defer studio.busy.Unlock()
	open, err := studio.windows(ctx)
	if err != nil || len(open) == 0 {
		return state
	}
	state.Open = true
	var answer struct{}
	err = studio.ask(ctx, quickWaits, &answer, "run", "list", "--limit=1", "--window="+open[0])
	if !errors.Is(err, errTooSlow) {
		signedIn := err == nil
		state.SignedIn = &signedIn
	}
	return state
}

// limited keeps the beginning of what a program says.
type limited struct{ bytes.Buffer }

func (buffer *limited) Write(data []byte) (int, error) {
	if room := mostAnswer - buffer.Len(); room > 0 {
		_, _ = buffer.Buffer.Write(data[:min(len(data), room)])
	}
	return len(data), nil
}

func runCommand(ctx context.Context, program string, arguments ...string) (string, error) {
	output, problem, err := start(ctx, program, arguments, true)
	if errors.Is(err, os.ErrPermission) {
		// Whoever started this program does not let its children go.
		output, problem, err = start(ctx, program, arguments, false)
	}
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		return "", said(problem)
	}
	return output, err
}

func start(ctx context.Context, program string, arguments []string, leave bool) (string, string, error) {
	command := exec.CommandContext(ctx, program, arguments...)
	command.Dir = filepath.Dir(program)
	var output, problem limited
	command.Stdout, command.Stderr = &output, &problem
	// A Studio that this starts can keep the ends of these pipes for as long as it is open.
	command.WaitDelay = time.Second
	apart(command, leave)
	err := command.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return output.String(), problem.String(), err
}

// said passes on Studio's own sentence, which says best what to do.
func said(problem string) error {
	words := strings.Map(func(sign rune) rune {
		if unicode.IsControl(sign) {
			return ' '
		}
		return sign
	}, strings.TrimSpace(problem))
	if letters := []rune(words); len(letters) > mostWords {
		words = string(letters[:mostWords]) + "..."
	}
	if words == "" {
		return errors.New("DogLog Studio refused, and did not say why")
	}
	return fmt.Errorf("DogLog Studio says: %s", words)
}
