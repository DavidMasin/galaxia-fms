// Package settings is what was chosen about DogLog: whether recordings go there, and which storage they go to. It is one
// file, doglog.json, beside the recordings, and never holds a secret. See docs/doglog.md.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// File is the settings' name in the folder of the recordings.
const File = "doglog.json"

// The kinds of storage.
const (
	S3     = "s3"
	Folder = "folder" // A folder on this computer, for tests.
)

// Settings are off until a person has set DogLog up: nothing leaves the computer before that.
type Settings struct {
	// On says that recordings may go to the storage. Only a person turns it on, and only after a check that went well.
	On bool `json:"on"`
	// OnSince is when it was turned on. Recordings from before do not go by themselves.
	OnSince time.Time `json:"on_since,omitzero"`
	// Paused holds everything back for now, and what waits keeps waiting.
	Paused  bool    `json:"paused"`
	Storage Storage `json:"storage"`
	Team    int     `json:"team,omitempty"` // The FRC team's number, 0 for none.
	// Event is the tournament's name or code, for matches of the FMS. Empty for none.
	Event string `json:"event,omitempty"`
	// CameraNames are what DogLog calls the cameras, by their names here. People type a camera's name, and DogLog sees it.
	CameraNames map[string]string `json:"camera_names,omitempty"`
	// Notes lets what people typed at marks go into the logs that are sent. It can hold names, so it is off at first.
	Notes bool `json:"notes,omitempty"`
	// Kinds are the recordings that go: match, enable, hand, clip. Empty leaves it to doglog/room.
	Kinds []string `json:"kinds,omitempty"`
	// Room belongs to doglog/room, which alone knows what is in it.
	Room json.RawMessage `json:"room,omitempty"`
	// CheckedAt is when "Check everything" last went well with this storage.
	CheckedAt time.Time `json:"checked_at,omitzero"`
}

// Storage is the team's storage, as it is connected in DogLog Studio.
type Storage struct {
	Kind     string `json:"kind"` // S3 or Folder; empty when nothing is set up.
	Endpoint string `json:"endpoint,omitempty"`
	Region   string `json:"region,omitempty"`
	Bucket   string `json:"bucket,omitempty"`
	Root     string `json:"root,omitempty"` // The "Root folder" in Studio; empty for the whole bucket.
	Folder   string `json:"folder,omitempty"`
}

// Active says whether something may be sent now.
func (settings Settings) Active() bool {
	return settings.On && !settings.Paused && settings.Storage.Kind != ""
}

var changing sync.Mutex

// Load reads the settings in the folder of the recordings. There is no error when nobody has chosen anything yet. With
// one the settings are off, as a file that cannot be read must not send anything.
func Load(recordings string) (Settings, error) {
	data, err := os.ReadFile(filepath.Join(recordings, File))
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, fmt.Errorf("%s is damaged: %w", File, err)
	}
	return settings, nil
}

// Change reads the settings, lets change work on them, and keeps the result unless it gives an error. Changes happen one
// after the other, so that two parts of the program do not undo each other's.
func Change(recordings string, change func(*Settings) error) (Settings, error) {
	changing.Lock()
	defer changing.Unlock()
	settings, err := Load(recordings)
	if err != nil {
		return settings, err
	}
	if err := change(&settings); err != nil {
		return settings, err
	}
	return settings, write(recordings, settings)
}

// SetAside puts a damaged file out of the way, so that a person can begin anew.
func SetAside(recordings string) error {
	changing.Lock()
	defer changing.Unlock()
	path := filepath.Join(recordings, File)
	return os.Rename(path, path+".broken")
}

func write(recordings string, settings Settings) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(recordings, File)
	file, err := os.Create(path + ".new")
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync() // The old file goes only when the disk has the new one.
	}
	if closing := file.Close(); err == nil {
		err = closing
	}
	if err != nil {
		return err
	}
	// Windows refuses while somebody is reading the old one.
	for range 5 {
		if err = os.Rename(path+".new", path); err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}
