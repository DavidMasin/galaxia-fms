// Package codejournal remembers which code ran on the robot, and when: each start of the robot's program, with what the
// program says of its own build. It learns that from package robotdata and never speaks to a robot itself.
//
// Nothing it knows is proof. A program can say anything of itself, and nobody at the field can see who put it there.
package codejournal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	lookEvery = time.Second
	// How long a program that starts takes to say which one it is, and the robot page to notice that its clock is new.
	settles = 5 * time.Second
	// How often the moment the robot was last heard goes to the disk.
	saveEvery   = time.Minute
	saveChanged = 10 * time.Second
	askLimit    = 5 * time.Second
	// A program that ran for less than this did nothing that anybody looks for.
	briefly = time.Minute

	// The file is about 2 MB then. A program that starts over and over makes eight entries a minute, as each connection has
	// to settle first.
	mostStarts   = 5000
	mostValues   = 10000
	longestNote  = 500
	longestFact  = 200
	startEvent   = "robot.code_started"
	connectEvent = "robot.connected"
)

// ErrNoEntry means that there is none by that id.
var ErrNoEntry = errors.New("there is no such entry in the journal of the robot's code")

// Robot is what is used of the robot page's recorder.
type Robot interface {
	Status() robotdata.Status
	Values(search string, names []string, limit int) (values []robotdata.ValueNow, total int)
}

// Build is what the program says about how it was built. All of it may be empty.
type Build struct {
	robotdata.Code
	Message string `json:"message"` // The first line of the commit's message.
	By      string `json:"builtBy"` // The user, and
	On      string `json:"builtOn"` // the computer it was built on.
}

// Start is one start of the robot's program.
type Start struct {
	Id   string    `json:"id"`
	Team int       `json:"team"`
	At   time.Time `json:"at"` // As the oldest of its values says.
	// When Galaxia reached it. What was recorded from then on ran this program.
	Connected time.Time `json:"connected"`
	Build     Build     `json:"build"`
	Holder    string    `json:"holder"` // Who had the robot then, as people said it.
	// The computers that were let in to the robot and there at that moment; nil when nobody could say.
	Computers []string `json:"computers"`
	Note      string   `json:"note"`
	NoteBy    string   `json:"noteBy"`
}

type kept struct {
	Starts []*Start          `json:"starts"` // Oldest first.
	Heard  map[int]time.Time `json:"heard"`  // When each team's robot was last heard.
}

// Journal keeps the starts in a file.
type Journal struct {
	robot Robot
	bus   *bus.Bus
	path  string
	// Computers names the computers that are let in to the robot and there now. It may be nil.
	Computers func(ctx context.Context) ([]string, error)
	now       func() time.Time

	mutex   sync.Mutex
	kept    kept
	savedAt time.Time
	unsaved bool // Something changed that is not on the disk yet.

	// Of the connection that is there now.
	connected time.Time // Zero without one.
	team      int
	jumped    bool // The robot's clock began anew.
	settled   bool
	running   *Start // Only once settled.
	other     Build  // What it said at the last look.
}

// New reads the journal that is kept in the file at path, if there is one.
func New(path string, robot Robot, events *bus.Bus) *Journal {
	journal := &Journal{robot: robot, bus: events, path: path, now: time.Now, kept: kept{Heard: map[int]time.Time{}}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return journal
	}
	read := kept{}
	if err == nil {
		err = json.Unmarshal(data, &read)
	}
	if err != nil {
		// It is set aside and not written over: the notes in it are people's work.
		aside := fmt.Sprintf("%s.damaged-%s", path, journal.now().Format("20060102-150405"))
		log.Printf("The journal of the robot's code cannot be read and starts anew; the old one is %s: %v", aside, err)
		if err = os.Rename(path, aside); err != nil {
			log.Printf("The damaged journal of the robot's code cannot be set aside: %v", err)
		}
		return journal
	}
	journal.kept.Starts = slices.DeleteFunc(read.Starts, func(start *Start) bool { return start == nil })
	if read.Heard != nil {
		journal.kept.Heard = read.Heard
	}
	return journal
}

// Run watches the robot until the context ends.
func (journal *Journal) Run(ctx context.Context) {
	events := journal.bus.Subscribe([]string{startEvent, connectEvent}, 64)
	defer events.Close()
	ticker := time.NewTicker(lookEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			journal.mutex.Lock()
			journal.save()
			journal.mutex.Unlock()
			return
		case event := <-events.C:
			journal.heardOf(event.Type)
		case <-ticker.C:
		}
		if start := journal.look(); start != nil && journal.Computers != nil {
			go journal.askComputers(ctx, start.Id)
		}
	}
}

func (journal *Journal) heardOf(event string) {
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	switch event {
	case connectEvent:
		journal.connected = time.Time{} // Another connection, also when nobody saw the one before end.
	case startEvent:
		journal.jumped = true
	}
}

// look sees how the robot is now. It returns a start that is new.
func (journal *Journal) look() *Start {
	status := journal.robot.Status() // Not under the mutex: this waits for the recorder's.
	var build Build
	var oldest time.Time
	if status.Connected {
		build, oldest = journal.read(status)
	}
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	now := journal.now()
	if !status.Connected {
		if !journal.connected.IsZero() {
			journal.save()
		}
		journal.connected, journal.jumped, journal.settled, journal.running = time.Time{}, false, false, nil
		return nil
	}
	if journal.connected.IsZero() || journal.team != status.Team {
		// What says that the clock began anew comes seconds after the connection, so it is this one's.
		journal.connected, journal.team = now, status.Team
		journal.jumped, journal.settled, journal.running = false, false, nil
	}
	if !journal.settled && now.Sub(journal.connected) < settles {
		return nil
	}
	var started *Start
	if !journal.settled || journal.jumped && journal.running != nil && !journal.running.Connected.Equal(journal.connected) {
		before := journal.newest(status.Team)
		if before == nil || journal.jumped || journal.isOther(before.Build, build) ||
			!oldest.IsZero() && oldest.After(journal.kept.Heard[status.Team]) {
			started = journal.add(status, build, oldest)
			before = started
		}
		journal.settled, journal.running = true, before
	}
	journal.jumped = false
	switch {
	case journal.running.Build == build || build == (Build{}):
	case !journal.isOther(journal.running.Build, build):
		journal.running.Build = build // It said some of it late.
		journal.unsaved = true
	case journal.other == build && now.Sub(journal.connected) >= settles:
		// Simulated robots do this, and nothing else should: other code without a new start. It has to say so twice, as it
		// says one thing after the other.
		journal.connected = now
		started = journal.add(status, build, time.Time{})
		journal.running = started
	}
	journal.other = build
	if status.Age != nil {
		journal.kept.Heard[status.Team] = now.Add(-time.Duration(*status.Age * float64(time.Second)))
	}
	// A program that changes what it says all the time does not keep the disk busy.
	if since := now.Sub(journal.savedAt); since > saveEvery || journal.unsaved && since > saveChanged {
		journal.save()
	}
	return started
}

// isOther reports whether the two are surely not the same program, also if one of them said less.
func (journal *Journal) isOther(before, now Build) bool {
	same, known := SameCode(before, now)
	return known && !same
}

// read gives what the program says about its build, and when the oldest of its values was set. A robot's server keeps
// every value with the time it was set and loses all of them when the program ends. So after a short break of the
// connection the program is another one if all values are newer than the break. The robot's clock alone does not tell:
// on some robot controllers it goes on while the program starts again.
func (journal *Journal) read(status robotdata.Status) (Build, time.Time) {
	values, _ := journal.robot.Values("", nil, mostValues)
	now := journal.now()
	build, oldest := Build{}, time.Time{}
	if status.Code != nil {
		build.Code = *status.Code
	}
	for _, value := range values {
		at := now.Add(-time.Duration(value.Age * float64(time.Second)))
		if oldest.IsZero() || at.Before(oldest) {
			oldest = at
		}
		text, _ := value.Value.(string)
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		switch strings.ToLower(value.Name[strings.LastIndex(value.Name, "/")+1:]) {
		case "gitmessage":
			build.Message = short(text, longestFact)
		case "builtby":
			build.By = short(text, longestFact)
		case "builton":
			build.On = short(text, longestFact)
		}
	}
	return build, oldest
}

func short(text string, most int) string {
	if line, _, more := strings.Cut(text, "\n"); more {
		text = strings.TrimSpace(line)
	}
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most])
	}
	return text
}

// newest is the last start of a team's robot. The mutex is held.
func (journal *Journal) newest(team int) *Start {
	for _, start := range slices.Backward(journal.kept.Starts) {
		if start.Team == team {
			return start
		}
	}
	return nil
}

func (journal *Journal) find(id string) *Start {
	for _, start := range slices.Backward(journal.kept.Starts) {
		if start.Id == id {
			return start
		}
	}
	return nil
}

func (journal *Journal) add(status robotdata.Status, build Build, oldest time.Time) *Start {
	at := journal.connected
	// Values from before the last program was heard say nothing of when this one started.
	if oldest.After(journal.kept.Heard[status.Team]) && oldest.Before(at) {
		at = oldest
	}
	start := &Start{Team: status.Team, At: at.UTC(), Connected: journal.connected.UTC(), Build: build}
	if status.Holder != nil {
		start.Holder = status.Holder.Name
	}
	base := journal.connected.Local().Format("20060102-150405")
	start.Id = base
	for i := 2; journal.find(start.Id) != nil; i++ {
		start.Id = fmt.Sprintf("%s-%d", base, i)
	}
	journal.kept.Starts = append(journal.kept.Starts, start)
	if len(journal.kept.Starts) > mostStarts {
		i := journal.leastWanted()
		journal.kept.Starts = slices.Delete(journal.kept.Starts, i, i+1)
	}
	journal.save()
	return start
}

// leastWanted is the start that makes room for the newest, which always stays. A program that crashes over and over must
// not push out the evenings before, so the oldest of those that ran for only a moment goes first, then the oldest, and
// what somebody wrote a note to goes last. The mutex is held.
func (journal *Journal) leastWanted() int {
	next := map[int]time.Time{} // When the start after it was, by team.
	oldest, brief := -1, -1
	for i, start := range slices.Backward(journal.kept.Starts) {
		after, found := next[start.Team]
		next[start.Team] = start.Connected
		if start.Note != "" || i == len(journal.kept.Starts)-1 {
			continue
		}
		oldest = i
		if found && after.Sub(start.Connected) < briefly {
			brief = i
		}
	}
	if brief >= 0 {
		return brief
	}
	return max(oldest, 0)
}

func (journal *Journal) askComputers(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	names, err := journal.Computers(ctx)
	if err != nil {
		return // A field without the field app, or with an older one: not known.
	}
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	if start := journal.find(id); start != nil {
		start.Computers = append([]string{}, names...)
		journal.save()
	}
}

// Annotate sets what a person says about a start.
func (journal *Journal) Annotate(id, note, by string) error {
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	start := journal.find(id)
	if start == nil {
		return ErrNoEntry
	}
	before := *start
	start.Note, start.NoteBy = strings.TrimSpace(note), by
	if letters := []rune(start.Note); len(letters) > longestNote {
		start.Note = string(letters[:longestNote])
	}
	if start.Note == "" {
		start.NoteBy = ""
	}
	if err := journal.save(); err != nil {
		*start = before
		return errors.New("the note could not be written to the disk of the field's computer")
	}
	return nil
}

// Starts gives all starts, oldest first, and the id of the one that runs now, or "".
func (journal *Journal) Starts() (starts []Start, running string) {
	journal.mutex.Lock()
	defer journal.mutex.Unlock()
	for _, start := range journal.kept.Starts {
		copied := *start
		copied.Computers = slices.Clone(start.Computers)
		starts = append(starts, copied)
	}
	if journal.running != nil {
		running = journal.running.Id
	}
	return starts, running
}

// save writes the file. The mutex is held.
func (journal *Journal) save() error {
	journal.savedAt, journal.unsaved = journal.now(), false
	if len(journal.kept.Starts) == 0 {
		return nil // Nothing to remember yet, so no file either.
	}
	return journal.write()
}

// write writes the file, also when there is nothing in it. The mutex is held.
func (journal *Journal) write() error {
	data, err := json.MarshalIndent(journal.kept, "", " ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(journal.path), 0o755)
	}
	if err == nil {
		err = os.WriteFile(journal.path+".new", data, 0o644)
	}
	if err == nil {
		err = os.Rename(journal.path+".new", journal.path)
	}
	if err != nil {
		log.Printf("The journal of the robot's code cannot be written: %v", err)
	}
	return err
}
