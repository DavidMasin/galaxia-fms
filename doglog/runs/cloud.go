package runs

import "time"

// What DogLog's Cloud knows, and what can be asked of it. These have the names and fields of package doglog, which talks to
// the Cloud. That package is not on main yet; once it is, each of these becomes "= doglog.…" and the rest of this package
// stays as it is.

// Kind is a file's kind.
type Kind string

const (
	Log   Kind = "log"
	Video Kind = "video"
)

// Details are what Studio shows about a run. Empty fields are not sent.
type Details struct {
	Start    string  `json:"start,omitempty"`    // With its UTC offset; see StartAt.
	Duration float64 `json:"duration,omitempty"` // Seconds.
	Event    string  `json:"event,omitempty"`
	Match    string  `json:"match,omitempty"`
	Team     int     `json:"team,omitempty"`
	Auto     *bool   `json:"auto,omitempty"`
	Teleop   *bool   `json:"teleop,omitempty"`
}

// StartAt writes a moment for Details.Start.
func StartAt(moment time.Time) string { return moment.Format("2006-01-02T15:04:05-07:00") }

// RunRef names a run by Cloud's id or by our key. A key that Cloud does not know makes the run.
type RunRef struct {
	ID  string `json:"id,omitempty"`
	Key string `json:"key,omitempty"`
}

// FileRef names a file by Cloud's id or by its path.
type FileRef struct {
	ID   string `json:"id,omitempty"`
	Path string `json:"path,omitempty"`
}

// Change is one of the changes below.
type Change interface{ change() }

// Add registers a file, or updates one that Cloud has at that path already.
type Add struct {
	Kind    Kind     `json:"kind"`
	Path    string   `json:"path,omitempty"`
	Size    int64    `json:"size,omitempty"`
	Run     *RunRef  `json:"run,omitempty"`
	Details *Details `json:"details,omitempty"`
	Camera  string   `json:"camera,omitempty"`
	Offset  *float64 `json:"offset,omitempty"`
}

// Update changes what Cloud knows about a film.
type Update struct {
	File   FileRef  `json:"file"`
	Camera string   `json:"camera,omitempty"`
	Offset *float64 `json:"offset,omitempty"`
}

// SetDetails changes what Cloud knows about a run.
type SetDetails struct {
	Run     RunRef  `json:"run"`
	Details Details `json:"details"`
}

// Assign puts a file into a run.
type Assign struct {
	File FileRef `json:"file"`
	Run  RunRef  `json:"run"`
}

// Remove takes a file out of Cloud. It stays in the storage.
type Remove struct {
	File FileRef `json:"file"`
}

func (Add) change()        {}
func (Update) change()     {}
func (SetDetails) change() {}
func (Assign) change()     {}
func (Remove) change()     {}

// CloudRun is a run as Cloud lists it.
type CloudRun struct {
	ID  string
	Key string
	Details
	Files []CloudFile
}

// CloudFile is a file as Cloud lists it.
type CloudFile struct {
	ID      string
	RunID   string
	Kind    Kind
	Path    string
	Size    int64
	Camera  string
	Offset  *float64
	Missing bool // The storage did not have it when Studio last looked.
}

// Listing is all that Cloud knows.
type Listing struct {
	Runs  []CloudRun
	Loose []CloudFile // Files in no run.
}
