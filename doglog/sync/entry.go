package dogsync

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// States of a recording.
const (
	StateOff        = "off"
	StateWaiting    = "waiting"
	StateCopying    = "copying"
	StateRegistered = "registered"
	StateProblem    = "problem"
)

// State is what a page shows of a recording.
type State struct {
	State   string    `json:"state"`
	Run     string    `json:"run"` // The run's key.
	Id      string    `json:"id"`  // Cloud's own id of the run; empty until it is known.
	Problem string    `json:"problem"`
	At      time.Time `json:"at"`
}

// SentFile is a file as it was sent.
type SentFile struct {
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Path    string  `json:"path"`
	Bytes   int64   `json:"bytes"`
	Seconds float64 `json:"seconds,omitempty"` // A film's length.
	Version string  `json:"version,omitempty"`
	Stored  bool    `json:"stored"` // It is in the storage.
	// Gone: somebody deleted it in Studio. It stays away until a person sends the recording again.
	Gone bool `json:"gone,omitempty"`
}

// Entry is all the queue knows about one recording. It is a file, written after every step.
type Entry struct {
	Recording string `json:"recording"`
	Team      string `json:"team"`
	Key       string `json:"key"`
	RunId     string `json:"run_id"`
	// Told is the run as Cloud was last seen to have it, or nil. What was deleted there since is still in it, as that is
	// how one can tell. Tried is what Cloud is being told; it is written before, and becomes Told when it was seen.
	Told    *Record    `json:"told,omitempty"`
	Tried   *Record    `json:"tried,omitempty"`
	Files   []SentFile `json:"files"`
	State   string     `json:"state"`
	Problem string     `json:"problem"`
	At      time.Time  `json:"at"`
	Ended   time.Time  `json:"ended"`
	Older   bool       `json:"older"` // Somebody asked for it afterwards; new ones go first.
	Asked   bool       `json:"asked"`
	Mark    string     `json:"mark"` // The recording's, when it was last sent.
	// Due is when to look at it again; nil when nothing is left to do.
	Due   *time.Time `json:"due,omitempty"`
	Tries int        `json:"tries"` // In a row that failed.
	Looks int        `json:"looks"` // For a log that comes late.
	Check bool       `json:"check"` // Look whether the storage still has everything.
	// Out is what is to be taken out of the storage and Cloud.
	Out    string `json:"out"`
	OutWhy string `json:"out_why"` // For people.
	// Deleting: a person is deleting it on this computer. When it is gone then, that was them, even if nobody could say so.
	Deleting bool `json:"deleting,omitempty"`
	// NoFilms: they were taken out, or there was no room for them, and nobody has asked for them since.
	NoFilms bool      `json:"no_films"`
	Started time.Time `json:"started"`
	Kept    bool      `json:"kept"`
}

// What can be taken out.
const (
	OutFilms  = "films" // The logs stay, as they need hardly any room.
	OutAll    = "all"
	OutForget = "forget" // All, and then this entry goes too.
)

func (entry *Entry) clone() *Entry {
	copied := *entry
	copied.Files = slices.Clone(entry.Files)
	return &copied
}

// rest is for one that is not being sent any more, and not whole either.
func (entry *Entry) rest() {
	if entry.State == StateCopying {
		entry.State = StateWaiting
	}
}

func (entry *Entry) state() State {
	return State{State: entry.State, Run: entry.Key, Id: entry.RunId, Problem: entry.Problem, At: entry.At}
}

func (entry *Entry) file(name string) *SentFile {
	for i := range entry.Files {
		if entry.Files[i].Name == name {
			return &entry.Files[i]
		}
	}
	return nil
}

// order puts first what goes first: what somebody has to have away, then new ones before older ones, the newest first.
func order(a, b *Entry) int {
	rank := func(entry *Entry) int {
		switch {
		case entry.Out != "":
			return 0
		case entry.Older:
			return 2
		}
		return 1
	}
	return cmp.Or(cmp.Compare(rank(a), rank(b)), b.Ended.Compare(a.Ended), cmp.Compare(b.Recording, a.Recording))
}

const entryEnding = ".json"

// deleted says whether somebody deleted the whole run in Studio.
func (entry *Entry) deleted() bool {
	return entry.Told != nil && !slices.ContainsFunc(entry.Files, func(file SentFile) bool {
		return !file.Gone && entry.Told.file(file.Path) != nil
	})
}

func (record *Record) file(path string) *RecordFile {
	if record == nil {
		return nil
	}
	for i := range record.Files {
		if record.Files[i].Path == path {
			return &record.Files[i]
		}
	}
	return nil
}

// without gives a record without some of its files; nil when none is left.
func (record *Record) without(leaves func(path string) bool) *Record {
	if record == nil {
		return nil
	}
	left := *record
	left.Files = slices.DeleteFunc(slices.Clone(record.Files), func(file RecordFile) bool { return leaves(file.Path) })
	if len(left.Files) == 0 {
		return nil
	}
	return &left
}

// store keeps the entries in a folder.
type store struct {
	folder string
	step   func() // For tests: called before and after every write.
}

var notPlain = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// fileName is a name for the entry of a recording that no system objects to. The recording's own name, which people
// type, stands in the file.
func fileName(recording string) string {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(recording))
	plain := strings.Trim(notPlain.ReplaceAllString(recording, "-"), "-")
	return fmt.Sprintf("%s-%016x", plain[:min(len(plain), 40)], hash.Sum64())
}

func (store store) load() (map[string]*Entry, error) {
	if err := os.MkdirAll(store.folder, 0o755); err != nil {
		return nil, err
	}
	entries := map[string]*Entry{}
	paths, _ := filepath.Glob(filepath.Join(store.folder, "*-*"+entryEnding))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		entry := &Entry{}
		if err == nil {
			err = json.Unmarshal(data, entry)
		}
		if err == nil && fileName(entry.Recording)+entryEnding != filepath.Base(path) {
			err = errors.New("it is about another recording")
		}
		if err != nil {
			// The recording is sent once more, under the same names, so nothing is there twice.
			log.Printf("DogLog: leaving out %s: %v", path, err)
			continue
		}
		entries[entry.Recording] = entry
	}
	return entries, nil
}

func (store store) save(entry *Entry) error {
	if store.step != nil {
		store.step()
		defer store.step()
	}
	return writeFile(filepath.Join(store.folder, fileName(entry.Recording)+entryEnding), entry)
}

func (store store) forget(recording string) error {
	err := os.Remove(filepath.Join(store.folder, fileName(recording)+entryEnding))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// writeFile replaces a file so that after a power cut there is the old one or the new one.
func writeFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.Create(path + ".new")
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	// Windows refuses while a virus scanner reads the old one.
	for tries := 0; err == nil; tries++ {
		if err = os.Rename(path+".new", path); err == nil || tries >= 10 {
			break
		}
		err = nil
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

var (
	inAddress = regexp.MustCompile(`(https?://[^/\s"?]+)[^\s"]*`)
	inHeader  = regexp.MustCompile(`(?i)(bearer|authorization:?|signature=|credential=)\s*[^\s"]+`)
)

// plain is an error as a page may show it. Those who make the errors keep keys out of them; this is for the one that
// was forgotten, as an address with a signature in it.
func plain(err error) string {
	text, _, _ := strings.Cut(err.Error(), "\n")
	for _, kind := range []error{ErrLater, ErrDenied, ErrNotYet, ErrStays} {
		text = strings.TrimPrefix(text, kind.Error()+": ")
		text = strings.TrimSuffix(text, ": "+kind.Error())
	}
	text = inHeader.ReplaceAllString(inAddress.ReplaceAllString(text, "$1"), "$1 (left out)")
	if letters := []rune(text); len(letters) > 300 {
		text = string(letters[:300])
	}
	return text
}
