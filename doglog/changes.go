// Package doglog talks to DogLog's Cloud API, which keeps a team's runs: a run is a log of the robot with the films of
// it, seen in DogLog Studio. The API is described at https://doglog.dev/studio/http-api and in openapi.json here.
//
// The API takes no files. A log or a film goes into the team's own storage first; what is sent here is its path there,
// its size, and which run it belongs to. No person's name belongs into any of it.
//
// Where the page and openapi.json are silent, comments here say "Seen:". That is how DogLog's public server code
// (github.com/jonahsnider/doglog, commit 5ab1aaa of 2026-12-29, cloud/convex/http.ts and runs.ts) behaves. It was read
// and not tried, and it can change without notice.
package doglog

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf16"
)

// OpenAPI is DogLog's own description of its API as it was on OpenAPIDate. The types here are compared with it by a
// test, and `go run ./tools/pretend-doglog -compare` says what DogLog changed since.
//
//go:embed openapi.json
var OpenAPI string

const OpenAPIDate = "2026-12-29"

type Kind string

const (
	Log   Kind = "log"
	Video Kind = "video"
)

// RunRef names a run by Cloud's ID or by a key of our own. A key that Cloud does not know yet makes a new run.
type RunRef struct {
	ID  string `json:"id,omitempty"`
	Key string `json:"key,omitempty"`
}

// FileRef names a file by Cloud's ID or by its path in the storage.
type FileRef struct {
	ID   string `json:"id,omitempty"`
	Path string `json:"path,omitempty"`
}

// Details describe a run. What is empty is not sent, so it stays in Cloud as it is.
type Details struct {
	Start    string  `json:"start,omitempty"`    // with the offset from UTC; StartAt writes it
	Duration float64 `json:"duration,omitempty"` // seconds
	Event    string  `json:"event,omitempty"`
	Match    string  `json:"match,omitempty"`
	Team     int     `json:"team,omitempty"`
	Auto     *bool   `json:"auto,omitempty"`
	Teleop   *bool   `json:"teleop,omitempty"`
}

// StartAt writes a time the way DogLog's page shows it, in the zone that the time carries.
func StartAt(t time.Time) string {
	return t.Format("2006-01-02T15:04:05-07:00")
}

// Seconds is for an offset, where 0 is a value and nil is none.
func Seconds(s float64) *float64 { return &s }

// Yes is for Auto and Teleop, where false is a value and nil is none.
func Yes(b bool) *bool { return &b }

// Change is one of Add, Update, SetDetails, Move, Assign, Remove and RemoveRun.
type Change interface {
	json.Marshaler
	fmt.Stringer
	check() error
}

// Add registers a file that is in the storage already.
//
// Seen: for a path that Cloud knows, it sets the camera, offset, link, run and details that are given and leaves the
// others, with two exceptions: a size that is left out is forgotten, and the kind never changes. A YouTube video needs a
// run, and adding its link twice makes two videos.
type Add struct {
	Kind    Kind     `json:"kind"`
	Path    string   `json:"path,omitempty"`
	Size    int64    `json:"size,omitempty"`
	Run     *RunRef  `json:"run,omitempty"`
	Details *Details `json:"details,omitempty"`
	Camera  string   `json:"camera,omitempty"`
	Offset  *float64 `json:"offset,omitempty"` // seconds: a moment in the film is the moment in the log plus this
	YouTube string   `json:"youtube,omitempty"`
}

// Update changes what Cloud says of a film.
//
// Seen: Update, Move, Assign, Remove and RemoveRun of something that Cloud does not have do nothing and are answered as
// done. Listing.Has says afterwards whether they took effect.
type Update struct {
	File    FileRef  `json:"file"`
	Camera  string   `json:"camera,omitempty"`
	Offset  *float64 `json:"offset,omitempty"`
	YouTube string   `json:"youtube,omitempty"`
}

// SetDetails describes a run. A key that Cloud does not know makes a run, which is not listed until it has a file.
type SetDetails struct {
	Run     RunRef  `json:"run"`
	Details Details `json:"details"`
}

// Move tells Cloud that a file has another path in the storage now. It moves nothing there. Seen: what Cloud had at the
// new path before is forgotten.
type Move struct {
	From string  `json:"from"`
	To   string  `json:"to"`
	Run  *RunRef `json:"run,omitempty"`
}

// Assign puts a file into another run. Seen: a run that loses its last file is gone, and its key makes a new run with
// another ID.
type Assign struct {
	File FileRef `json:"file"`
	Run  RunRef  `json:"run"`
}

// Remove takes a file out of Cloud. The file in the storage stays.
type Remove struct {
	File FileRef `json:"file"`
}

// RemoveRun takes a run out of Cloud, by Cloud's ID and not by our key. Seen: Cloud forgets its files too,
// also those that somebody added by hand. A run goes by itself with its last file, so Remove is nearly always enough.
type RemoveRun struct {
	ID string `json:"run"`
}

// The shadow types below have the fields but not the method, so that marshalling them does not come back here.
type (
	addFields        Add
	updateFields     Update
	setDetailsFields SetDetails
	moveFields       Move
	assignFields     Assign
	removeFields     Remove
	removeRunFields  RemoveRun
)

func (c Add) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		addFields
	}{"add", addFields(c)})
}

func (c Update) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		updateFields
	}{"update", updateFields(c)})
}

func (c SetDetails) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		setDetailsFields
	}{"details", setDetailsFields(c)})
}

func (c Move) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		moveFields
	}{"move", moveFields(c)})
}

func (c Assign) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		assignFields
	}{"assign", assignFields(c)})
}

func (c Remove) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		removeFields
	}{"remove", removeFields(c)})
}

func (c RemoveRun) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		removeRunFields
	}{"removeRun", removeRunFields(c)})
}

func (r RunRef) String() string {
	if r.ID != "" {
		return r.ID
	}
	return r.Key
}

func (f FileRef) String() string {
	if f.Path != "" {
		return f.Path
	}
	return f.ID
}

func (c Add) String() string {
	if c.Path == "" {
		return fmt.Sprintf("add %s %s", c.Kind, c.YouTube)
	}
	return fmt.Sprintf("add %s %s", c.Kind, c.Path)
}
func (c Update) String() string     { return "change " + c.File.String() }
func (c SetDetails) String() string { return "describe run " + c.Run.String() }
func (c Move) String() string       { return "move " + c.From + " to " + c.To }
func (c Assign) String() string     { return "put " + c.File.String() + " into run " + c.Run.String() }
func (c Remove) String() string     { return "remove " + c.File.String() }
func (c RemoveRun) String() string  { return "remove run " + c.ID }

func (c Add) check() error {
	if c.Kind != Log && c.Kind != Video {
		return field("kind", "must be log or video")
	}
	switch {
	case c.Path == "" && c.YouTube == "":
		return field("path", "is missing")
	case c.Path == "" && c.Kind != Video:
		return field("youtube", "is only for a video")
	case c.Path == "" && c.Run == nil:
		return field("run", "is missing, and a YouTube video needs one")
	case c.Path != "":
		if err := checkPath("path", c.Path); err != nil {
			return err
		}
	}
	if c.Size < 0 {
		return field("size", "cannot be negative")
	}
	if c.Run != nil {
		if err := c.Run.check(); err != nil {
			return err
		}
	}
	if c.Details != nil {
		if err := c.Details.check(); err != nil {
			return err
		}
	}
	return checkVideo(c.Camera, c.Offset, c.YouTube)
}

func (c Update) check() error {
	if err := c.File.check(); err != nil {
		return err
	}
	if c.Camera == "" && c.Offset == nil && c.YouTube == "" {
		return errors.New("it changes nothing")
	}
	return checkVideo(c.Camera, c.Offset, c.YouTube)
}

func (c SetDetails) check() error {
	if err := c.Run.check(); err != nil {
		return err
	}
	if c.Details == (Details{}) {
		return field("details", "are empty")
	}
	return c.Details.check()
}

func (c Move) check() error {
	if err := checkPath("from", c.From); err != nil {
		return err
	}
	if err := checkPath("to", c.To); err != nil {
		return err
	}
	if c.From == c.To {
		return field("to", "is the same path as before")
	}
	if c.Run != nil {
		return c.Run.check()
	}
	return nil
}

func (c Assign) check() error {
	if err := c.File.check(); err != nil {
		return err
	}
	return c.Run.check()
}

func (c Remove) check() error { return c.File.check() }

func (c RemoveRun) check() error {
	if c.ID == "" {
		return field("run", "is missing")
	}
	return nil
}

func (r RunRef) check() error {
	if (r.ID == "") == (r.Key == "") {
		return field("run", "needs an id or a key, and not both")
	}
	return checkText("key", r.Key)
}

func (f FileRef) check() error {
	if (f.ID == "") == (f.Path == "") {
		return field("file", "needs an id or a path, and not both")
	}
	if f.Path != "" {
		return checkPath("path", f.Path)
	}
	return nil
}

func (d Details) check() error {
	if d.Start != "" {
		if _, err := time.Parse(time.RFC3339, d.Start); err != nil || len(d.Start) > 40 {
			return field("start", "must be a time with its offset from UTC, such as 2027-03-13T16:12:04-07:00")
		}
	}
	if d.Duration < 0 || !finite(d.Duration) {
		return field("duration", "must be a number of seconds")
	}
	if d.Team < 0 {
		return field("team", "cannot be negative")
	}
	if err := checkText("event", d.Event); err != nil {
		return err
	}
	return checkText("match", d.Match)
}

// Seen: these are the server's limits. It says that something is invalid, but not in which change.
const (
	longestText = 200
	longestPath = 1024
)

func checkVideo(camera string, offset *float64, youtube string) error {
	if offset != nil && !finite(*offset) {
		return field("offset", "must be a number of seconds")
	}
	if youtube != "" {
		u, err := url.Parse(youtube)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || length(youtube) > longestPath {
			return field("youtube", "must be a link that begins with https://")
		}
	}
	return checkText("camera", camera)
}

func checkText(name, text string) error {
	if text != "" && strings.TrimSpace(text) == "" {
		return field(name, "is only spaces")
	}
	if length(text) > longestText {
		return field(name, fmt.Sprintf("is longer than %d letters", longestText))
	}
	return nil
}

// length counts as JavaScript does.
func length(text string) int { return len(utf16.Encode([]rune(text))) }

// checkPath takes what a storage and a mounted folder both understand in the same way.
func checkPath(name, p string) error {
	if p == "" {
		return field(name, "is missing")
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) || path.Clean(p) != p || p == "." || p == ".." ||
		strings.HasPrefix(p, "../") {
		return field(name, "must be a path from the root of the storage, with / between folders")
	}
	if length(p) > longestPath {
		return field(name, fmt.Sprintf("is longer than %d letters", longestPath))
	}
	return nil
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

type fieldError struct{ name, wrong string }

func (e *fieldError) Error() string { return e.name + " " + e.wrong }

func field(name, wrong string) error { return &fieldError{name, wrong} }
