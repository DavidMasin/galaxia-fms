// Package dogsync brings every recording into DogLog Studio: its log and the films of all cameras, as one run. It is a
// queue on the disk with one worker. What a run is called, what goes up, how a film lies on its log, how files get into
// the storage and how DogLog's Cloud is spoken to are the work of others, given to it as Parts.
package dogsync

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Errors that the parts can wrap, to say what is to be done. Any other error is about the one recording.
var (
	// ErrLater: nobody answers, or it is not the time. All recordings wait, and it goes on by itself.
	ErrLater = errors.New("later")
	// ErrDenied: the storage or DogLog does not let this computer in. All recordings wait until somebody has done something.
	ErrDenied = errors.New("denied")
	// ErrNotYet: this recording has to wait a little, and the others need not.
	ErrNotYet = errors.New("not yet")
	// ErrStays: the films of this recording stay on this computer, as the storage has no room for them.
	ErrStays = errors.New("stays here")
	// ErrNotConnected: there is no storage to send anything to.
	ErrNotConnected = errors.New("DogLog is not connected on this computer. Set it up on the page DogLog first")
	// ErrNoRecording: nobody knows it.
	ErrNoRecording = errors.New("there is no such recording")
)

// Kinds of file.
const (
	KindLog   = "log"
	KindVideo = "video"
)

// Settings are what somebody chose, as of now.
type Settings struct {
	On     bool
	Since  time.Time // When it was turned on. What was recorded before only goes when somebody asks for it.
	Paused bool
	Name   string // The storage's, for people.
	Team   string // Tells one storage from another. What went to one is never looked for, or deleted, in another.
}

// Recording is what the queue has to know of a finished recording.
type Recording struct {
	Id      string
	Started time.Time
	Ended   time.Time
	Kept    bool
	// LogsKnown: it is settled which logs of the robot belong to it, also when that is none.
	LogsKnown bool
	// Mark changes with everything about the recording that DogLog may have to hear of, such as its name or Keep.
	Mark string
}

// Local is a file that can be sent.
type Local struct {
	Name    string // Its name among the files of this recording; never changes.
	Kind    string
	Seconds float64 // A film's length.
	// Version is another one when what is in the file changed after it was sent, as when a mark was added to a log. Then it is
	// sent again to the same place. A film that was made anew only goes when somebody asks for the recording again.
	Version string
	Path    string // On this computer; empty when Make makes it.
	// Make makes the file when it is really needed, and says which version it is. It is asked again right before the file is
	// sent, and after the sending was cut off, and best gives the same file at once. Done is called when all is sent and the
	// file is not needed any more.
	Make func(ctx context.Context) (path, version string, err error)
	Done func()
}

// Logs are a recording's logs.
type Logs struct {
	Files []Local
	// More: another one may still come, so ask again.
	More bool
	// Problem says why there is no log, or not all of it; for people.
	Problem string
}

// Plan says which films of a recording go into the cloud.
type Plan struct {
	Go    bool   // False: neither films nor logs.
	Why   string // Why not; or, when it goes, why one of its films stays here.
	Films []Local
}

// Description is what the recording is called in DogLog.
type Description struct {
	Key     string
	Details json.RawMessage
	Files   map[string]FileDescription // By the file's name.
}

// FileDescription is what DogLog is told about one file.
type FileDescription struct {
	Path   string // In the storage.
	Camera string
	// Offset is a film's; nil while nobody can tell.
	Offset *float64
	Sure   bool // The offset is not a guess.
}

// Record is a run as Cloud has it, or is to have it.
type Record struct {
	Key     string          `json:"key"`
	Details json.RawMessage `json:"details,omitempty"`
	Files   []RecordFile    `json:"files"`
}

// RecordFile is a file of a run.
type RecordFile struct {
	Kind   string   `json:"kind"`
	Path   string   `json:"path"`
	Bytes  int64    `json:"bytes"`
	Camera string   `json:"camera,omitempty"`
	Offset *float64 `json:"offset,omitempty"`
}

// Change is what Cloud needs to be asked for. What a person changed or deleted in Studio stays as they left it, and Was and
// Tried tell that apart from what Galaxia did.
type Change struct {
	Was   *Record // What Cloud was seen to have after the last time; nil when nothing.
	Tried *Record // What was sent since then, or is about to be, with nobody having seen how it ended. Can be nil.
	Want  *Record // What it is to have; nil for nothing.
	// Again: a person asks for the recording once more, so what they deleted in Studio may go back. Nothing else may.
	Again bool
}

// Outcome is what Cloud has after a change.
type Outcome struct {
	Id string // Cloud's own id of the run; empty when it has none.
	// Gone are the paths of wanted files that Cloud does not have, because somebody deleted them in Studio.
	Gone []string
}

// Parts are what others do for the queue. All but Settings and Recordings are only asked while a storage is connected.
type Parts struct {
	Settings func() Settings
	Now      func() time.Time // Nil for the computer's clock.
	// Recordings gives every finished recording.
	Recordings func() []Recording
	// Deleted says whether a recording's files are really gone. A disk that does not answer must not look like that.
	Deleted func(id string) bool
	// Why says what copying waits for just now; empty when for nothing.
	Why func() string
	// Plan answers at once. A film that has to be made smaller first has a Make. asked: a person wants this one there.
	Plan func(ctx context.Context, id string, asked bool) (Plan, error)
	// Logs brings the logs into the folder. sent has the versions, by name, of those that are in the storage: one that is
	// still the same needs no file.
	Logs func(ctx context.Context, id, folder string, sent map[string]string) (Logs, error)
	// Describe is asked with all files that are or will be in the run. The logs that were just fetched have a path.
	Describe func(ctx context.Context, id string, files []Local) (Description, error)
	// Room is asked before anything is sent, with the bytes that it will be. It may take others out, with TakeOut.
	Room    func(ctx context.Context, id string, bytes int64) error
	Storage Storage
	Cloud   Cloud
	// Show passes on what a recording's page shows. It is called without a lock held.
	Show func(id string, state State)
}

// Storage is the team's.
type Storage interface {
	// Put brings a file there, whole and checked. Cut off, it goes on when it is called again.
	Put(ctx context.Context, path, file string) error
	// Size is that of a file there, and -1 when there is none.
	Size(ctx context.Context, path string) (int64, error)
	// Remove deletes a file that Galaxia put there. One that is not there, or not Galaxia's, is no error and stays.
	Remove(ctx context.Context, path string) error
	// Tidy ends uploads that were begun and that nobody will finish, as they cost room.
	Tidy(ctx context.Context, wanted func(path string) bool) error
}

// Cloud is DogLog's.
type Cloud interface {
	// Change makes Cloud have a run as wanted. It looks afterwards whether Cloud really has it, as Cloud answers "ok" to what
	// it passed over. It can be asked again after it was cut off anywhere. Files that are not wanted any more are out of
	// the storage before.
	Change(ctx context.Context, change Change) (Outcome, error)
}
