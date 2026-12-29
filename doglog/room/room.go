// Package room decides what of a recording goes into the team's storage in the cloud, how large, and what leaves it when it
// is full. The films on this computer are only ever read.
//
// It sends nothing and removes nothing itself: doglog/sync does both, and asks here first.
package room

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"os/exec"
	"slices"
)

// Sizes of the films in the cloud.
const (
	SizeSmaller  = "smaller"
	SizeSmallest = "smallest"
	SizeWhole    = "whole" // As the cameras sent them.
)

const (
	// GB is what storage is sold in.
	GB = 1_000_000_000
	// A little under what R2 gives for nothing: unfinished uploads and the day's peak count there too.
	defaultBudgetGB = 9
	mostBudgetGB    = 100_000
)

// DefaultKinds of recording go to the cloud when nobody has chosen. David wants each log to be with a video, so it is
// all that has a robot in it. A clip shows what another recording shows already.
var DefaultKinds = []string{"match", "enable", "hand"}

// Settings are what somebody chose about the room in the cloud.
type Settings struct {
	Size     string `json:"size"`
	BudgetGB int    `json:"budget_gb"`
	OnlyKept bool   `json:"only_kept"` // Only what somebody marked goes up.
}

// Defaults are the settings before anybody chose.
func Defaults() Settings {
	return Settings{Size: SizeSmaller, BudgetGB: defaultBudgetGB}
}

// Read reads the settings from their place in the file of the DogLog settings. After an error nothing may be sent and
// nothing taken out, as nobody knows how much room there is.
func Read(raw json.RawMessage) (Settings, error) {
	settings := Defaults()
	if raw = bytes.TrimSpace(raw); len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return settings, nil
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return Settings{}, errors.New("What was chosen about the room in the cloud cannot be read. Choose it again.")
	}
	return settings, settings.Check()
}

// Check says what cannot be.
func (settings Settings) Check() error {
	if _, known := qualities[settings.Size]; !known && settings.Size != SizeWhole {
		return errors.New("the films' size is smaller, smallest or whole")
	}
	if settings.BudgetGB < 1 || settings.BudgetGB > mostBudgetGB {
		return fmt.Errorf("the room in the cloud is 1 to %d GB", mostBudgetGB)
	}
	return nil
}

// Limit is how many bytes may lie in the storage.
func (settings Settings) Limit() int64 { return int64(settings.BudgetGB) * GB }

// Room makes the plans, and the smaller films that they need.
type Room struct {
	FFmpeg string // Its path; without one films go up as they are.
	Folder string // For the smaller films until they are sent.
	// Start starts a program that ends when this one does; nil for an ordinary start.
	Start func(*exec.Cmd) error
	// WhileFree runs work when the computer has nothing better to do, and ends its context when that changes. Nil: always.
	WhileFree func(ctx context.Context, work func(context.Context) error) error
	// Share gives the file of a film that may leave this computer, and the version of the blur that is in it, empty for none.
	// After an error the film stays here: its blurred copy is not ready. Nil when no film ever has to be blurred.
	Share func(id string, film doglog.Film) (path, blur string, err error)

	making making
}

// Plan is what is to be done with one recording.
type Plan struct {
	Goes  bool
	Why   string // Why it stays on this computer, in a sentence.
	Films []Film
}

// Film is one film of a plan.
type Film struct {
	Name  string // As in the recording.
	About int64  // How large it is going to be, about; rather too much than too little.
	// Make gives the file to send. That can take minutes, and ErrNotNow when the computer is needed for something else.
	Make func(ctx context.Context) (Made, error)
}

// Made is a file to send.
type Made struct {
	File string
	Note string // Why it is the film as it is, where a smaller one was wanted.
	Blur string // The version of the blur that is in it; empty for none.
	Done func() // To be called when the file is sent for good. It never touches the film itself.
}

// Plan says what goes up. It is fast, and looks at no file. Kinds are the kinds of recording that somebody chose; nil when
// nobody did.
func (room *Room) Plan(recording doglog.Recording, settings Settings, kinds []string) Plan {
	if err := settings.Check(); err != nil {
		return Plan{Why: err.Error()}
	}
	if kinds == nil {
		kinds = DefaultKinds
	}
	stays := func(why string) Plan { return Plan{Why: why} }
	switch {
	case settings.OnlyKept && !recording.Kept:
		return stays("Only recordings marked Keep go to DogLog.")
	case !slices.Contains(kinds, recording.Kind):
		return stays(notChosen[recording.Kind])
	case recording.Kind == "hand" && len(recording.Robots) == 0 && len(recording.Logs) == 0:
		return stays("No robot was heard in it, so there is no log for DogLog.")
	}
	plan := Plan{Goes: true}
	for _, film := range recording.Films {
		if film.File == "" {
			continue
		}
		plan.Films = append(plan.Films, Film{
			Name:  film.Name,
			About: about(film, settings.Size),
			Make: func(ctx context.Context) (Made, error) {
				return room.make(ctx, recording.ID, film, settings.Size)
			},
		})
	}
	return plan
}

var notChosen = map[string]string{
	"match":  "Matches do not go to DogLog, as chosen on the DogLog page.",
	"enable": "Enables do not go to DogLog, as chosen on the DogLog page.",
	"hand":   "Recordings by hand do not go to DogLog, as chosen on the DogLog page.",
	"clip":   "Clips do not go to DogLog: their moment is in another recording. That can be chosen on the DogLog page.",
}

// about guesses the size that a film will have in the cloud.
func about(film doglog.Film, size string) int64 {
	quality, smaller := qualities[size]
	if !smaller {
		return film.Bytes
	}
	return min(film.Bytes, int64(film.Seconds*float64(quality.mostBits)/8))
}
