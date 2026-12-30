// Package repair finds out what is out of step between the recordings on this computer, the files in the team's storage
// and DogLog's list of runs, mends it, and sends the recordings that were never sent.
//
// It deletes no file, here or in the storage. In DogLog's list it touches only what Galaxia put there: paths under
// ownFolder and runs whose key begins with ownKey.
package repair

import (
	"context"
	"strings"
	"time"
)

const (
	ownFolder = "galaxia/"
	ownKey    = "galaxia-"
	// The setup page puts a file there for a few seconds, and takes it away itself.
	setupFolder = "galaxia/setup-check/"
	kindLog     = "log"
	kindVideo   = "video"
)

// Details are a run's details, with the names of DogLog's API.
type Details struct {
	Start    string  `json:"start,omitempty"`
	Duration float64 `json:"duration,omitempty"`
	Event    string  `json:"event,omitempty"`
	Match    string  `json:"match,omitempty"`
	Team     int     `json:"team,omitempty"`
	Auto     *bool   `json:"auto,omitempty"`
	Teleop   *bool   `json:"teleop,omitempty"`
}

// Run is a run as DogLog lists it.
type Run struct {
	ID  string `json:"id"`
	Key string `json:"key,omitempty"`
	Details
}

// File is a file as DogLog lists it. Its path is empty for a video on YouTube.
type File struct {
	ID     string   `json:"id"`
	RunID  string   `json:"runId,omitempty"`
	Kind   string   `json:"kind"`
	Path   string   `json:"path,omitempty"`
	Size   int64    `json:"size,omitempty"`
	Camera string   `json:"camera,omitempty"`
	Offset *float64 `json:"offset,omitempty"`
	// Missing: the storage did not have it when Studio last looked.
	Missing bool `json:"missing,omitempty"`
}

// Listing is all that DogLog knows of the team.
type Listing struct {
	Runs  []Run
	Files []File
}

// RunRef names a run by its id or its key.
type RunRef struct {
	ID  string `json:"id,omitempty"`
	Key string `json:"key,omitempty"`
}

// FileRef names a file by its path.
type FileRef struct {
	Path string `json:"path"`
}

// Change is one change of DogLog's list, as its API takes it.
type Change struct {
	Type    string   `json:"type"`
	Kind    string   `json:"kind,omitempty"`
	Path    string   `json:"path,omitempty"`
	Size    int64    `json:"size,omitempty"`
	Run     *RunRef  `json:"run,omitempty"`
	Details *Details `json:"details,omitempty"`
	File    *FileRef `json:"file,omitempty"`
	Camera  string   `json:"camera,omitempty"`
	Offset  *float64 `json:"offset,omitempty"`
}

// Object is a file in the storage, with its path from the storage's root.
type Object struct {
	Path string
	Size int64
}

// WantedFile is a file that a recording should have in the storage and in DogLog's list.
type WantedFile struct {
	Kind string
	Path string
	// Size is 0 when nobody can say it before the file is made, as for a smaller copy of a film.
	Size   int64
	Camera string
	Offset *float64
	// SentOffset is the offset that Galaxia sent last. Any other in DogLog was set by a person, who looked at the film.
	SentOffset *float64
	// Registered: DogLog listed it once. When it does not any more, somebody took it off in Studio.
	Registered bool
}

// Recording is a recording on this computer, and what of it should be in the cloud.
type Recording struct {
	ID      string
	Name    string
	Started time.Time
	Kept    bool
	Bytes   int64 // Of its films on this computer.
	Run     string
	Details Details
	// Files keep the paths they were sent with, also when a camera was named anew since.
	Files []WantedFile
	// Goes is false for one that stays here, also one that was taken out of the cloud to make room. Why says it in words.
	Goes bool
	Why  string
	// Outdated says in words why a newer copy of its films could be sent, such as when more is blurred now; empty when not.
	Outdated string
	// Busy: it is still being recorded, or it is being sent or waits for that.
	Busy bool
	// Problem is why sending it failed the last time.
	Problem string
}

// Cloud is DogLog's API.
type Cloud interface {
	Runs(ctx context.Context) (Listing, error)
	Apply(ctx context.Context, changes []Change) error
}

// Store is the team's storage.
type Store interface {
	List(ctx context.Context) ([]Object, error)
	// Ours says whether Galaxia put a file there.
	Ours(ctx context.Context, path string) (bool, error)
}

// Field is what this computer has.
type Field interface {
	Recordings(ctx context.Context) ([]Recording, error)
	// Send puts a recording into the queue that sends, also one that was sent before, and what the storage lacks is
	// copied again. When it returns, the recording is Busy until it is there or has a Problem.
	Send(ctx context.Context, id string) error
}

// Limits say what may be done now.
type Limits interface {
	// MayCopy says whether the network and the disk are free, and if not, why.
	MayCopy() (bool, string)
	// Room is how many bytes still fit into the storage without taking anything out; below zero when there is no limit.
	Room(ctx context.Context) (int64, error)
}

func own(path string) bool {
	return strings.HasPrefix(path, ownFolder) && !strings.HasPrefix(path, setupFolder)
}
