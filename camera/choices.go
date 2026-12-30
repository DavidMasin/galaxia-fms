package camera

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// What somebody chose about the recordings, on the cameras page. It is kept in the recordings' folder, as it is about
// what is in there, and wins over the program's options.

const (
	choicesFile = "settings.json"
	mostKeepGb  = 100_000
	mostDays    = 3650
	// Where the disk is nearly full, only enables that are older than this make room: something else may have filled it,
	// and that must not cost what was filmed tonight.
	oldEnough = 12 * time.Hour
	// So much of what was recorded last says how much room recording takes.
	measuredSeconds = 1800
)

// What the page has to tell once about recording every enable, until somebody answers.
const (
	askNewOn      = "new_on"     // It is on, and nobody chose that.
	askOldOff     = "old_off"    // It is off, and the file is from when that was so unless somebody turned it on.
	askUnreadable = "unreadable" // It is off, as nobody knows what was chosen.
)

// Choices are what was chosen about the recordings.
type Choices struct {
	Enables bool `json:"enables"` // Record every time a robot is enabled, also outside of a run or a match.
	// EnablesChosen: somebody said so. A file from before every enable was recorded from the start does not have this, and
	// its "enables": false can be from somebody who changed only the room.
	EnablesChosen bool `json:"enables_chosen,omitempty"`

	KeepGb   *int64 `json:"keep_gb,omitempty"` // As the option -keep-gb; nil when nobody has chosen.
	KeepDays int    `json:"keep_days"`         // Delete automatic recordings that are older; 0 for no such limit.
}

// choicesChange is what somebody wants to choose now; nil stays as it is.
type choicesChange struct {
	Enables  *bool  `json:"enables"`
	KeepGb   *int64 `json:"keep_gb"`
	KeepDays *int   `json:"keep_days"`
}

func (recorder *Recorder) loadChoices() {
	path := filepath.Join(recorder.folder, choicesFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		recorder.choices.Enables, recorder.enablesAsk = true, askNewOn
		return
	}
	choices := Choices{Enables: true}
	if err == nil {
		err = json.Unmarshal(data, &choices)
	}
	if err == nil && (choices.KeepGb != nil && (*choices.KeepGb < 0 || *choices.KeepGb > mostKeepGb) ||
		choices.KeepDays < 0 || choices.KeepDays > mostDays) {
		err = errors.New("it has numbers that cannot be")
	}
	if err != nil {
		// What is on the disk is what counts: without knowing how long, nothing may be deleted.
		log.Printf("Could not read %s: %v. No recording is deleted until somebody chooses again.", path, err)
		recorder.keepBytes, recorder.enablesAsk = 0, askUnreadable
		return
	}
	if !choices.Enables && !choices.EnablesChosen {
		recorder.enablesAsk = askOldOff
	}
	recorder.choices = choices
	if choices.KeepGb != nil {
		recorder.keepBytes = *choices.KeepGb << 30
	}
}

// OnlyWhenAsked leaves enables off unless somebody chose them on the page, for a program that was told not to record by
// itself.
func (recorder *Recorder) OnlyWhenAsked() {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.enablesAsk == askNewOn {
		recorder.choices.Enables, recorder.enablesAsk = false, ""
	}
}

// choose changes what was chosen, and deletes at once what is not to be kept any more.
func (recorder *Recorder) choose(change choicesChange) (Choices, error) {
	if change.KeepGb != nil && (*change.KeepGb < 0 || *change.KeepGb > mostKeepGb) {
		return Choices{}, errors.New("the room for recordings is 1 to 100000 GB, or 0 for no limit")
	}
	if change.KeepDays != nil && (*change.KeepDays < 0 || *change.KeepDays > mostDays) {
		return Choices{}, errors.New("recordings are kept for 1 to 3650 days, or 0 for no limit")
	}
	recorder.mutex.Lock()
	if recorder.disk.stuck() {
		recorder.mutex.Unlock()
		return Choices{}, errors.New(diskStuck)
	}
	choices := recorder.choices
	if change.Enables != nil {
		choices.Enables, choices.EnablesChosen = *change.Enables, true
	}
	if change.KeepGb != nil {
		choices.KeepGb = change.KeepGb
	}
	if change.KeepDays != nil {
		choices.KeepDays = *change.KeepDays
	}
	recorder.mutex.Unlock()

	data, err := json.MarshalIndent(choices, "", "  ")
	if err != nil {
		return Choices{}, err
	}
	recorder.disk.add(func() { err = keepFile(filepath.Join(recorder.folder, choicesFile), data) })
	recorder.disk.flush()
	if err != nil {
		return Choices{}, errors.New("This could not be saved: " + plainDisk(err))
	}
	recorder.mutex.Lock()
	recorder.choices = choices
	if choices.KeepGb != nil {
		recorder.keepBytes = *choices.KeepGb << 30
	}
	if choices.EnablesChosen {
		recorder.enablesAsk = ""
	}
	if !choices.Enables {
		recorder.enablesProblem, recorder.enablesWaits = "", ""
	}
	recorder.mutex.Unlock()
	recorder.disk.add(recorder.checkDisk)
	return choices, nil
}

// tooOld gives the recordings that have to go: the oldest first, and never what somebody marked or asked for. Where there
// are too many, those of enables go before those of runs and matches, so that a robot that is left enabled does not push
// out an evening's runs. On a disk that is nearly full enables from earlier days go too, before recording has to stop; with
// no limit nothing is ever deleted. The newest one stays whatever the numbers say, as somebody has just made it. The caller holds
// the mutex.
func (recorder *Recorder) tooOld(now time.Time, sizes map[*Recording]int64) (old []*Recording) {
	var may []*Recording
	for _, recording := range recorder.list {
		if recording.automatic() && !recording.GoingOn {
			may = append(may, recording)
		}
	}
	if len(may) > 0 {
		may = may[:len(may)-1]
	}
	slices.SortStableFunc(may, func(a, b *Recording) int {
		switch {
		case a.Kind == b.Kind || a.Kind != KindEnable && b.Kind != KindEnable:
			return 0
		case a.Kind == KindEnable:
			return -1
		}
		return 1
	})
	used := recorder.usedBytes
	// What is too old goes anyway, and makes room before anything else has to.
	for _, recording := range may {
		if recorder.tooLong(recording, now) {
			used -= sizes[recording]
			old = append(old, recording)
		}
	}
	free := int64(min(recorder.freeBytes, littleFree)) + recorder.usedBytes - used
	for _, recording := range may {
		if recorder.keepBytes == 0 || recorder.tooLong(recording, now) {
			continue
		}
		nearlyFull := free < littleFree && recording.Kind == KindEnable && now.Sub(recording.ended()) > oldEnough
		if used > recorder.keepBytes || nearlyFull {
			used -= sizes[recording]
			free += sizes[recording]
			old = append(old, recording)
		}
	}
	return old
}

func (recorder *Recorder) tooLong(recording *Recording, now time.Time) bool {
	days := recorder.choices.KeepDays
	return days > 0 && now.Sub(recording.ended()) > time.Duration(days)*24*time.Hour
}

// room is how many seconds can still be recorded before the disk is too full. The caller holds the mutex.
func (recorder *Recorder) room() *float64 {
	bytes, seconds := int64(0), 0.0
	for _, recording := range slices.Backward(recorder.list) {
		if recording.GoingOn || len(recording.Cameras) == 0 || recording.Seconds <= 0 {
			continue
		}
		for _, camera := range recording.Cameras {
			bytes += camera.Bytes
		}
		if seconds += recording.Seconds; seconds > measuredSeconds {
			break
		}
	}
	if bytes == 0 {
		return nil
	}
	room := max(0, float64(recorder.freeBytes)-leastFree) / (float64(bytes) / seconds)
	return &room
}

// Keep marks a recording so that it is never deleted by itself, or takes the mark off.
func (recorder *Recorder) Keep(id string, kept bool) error {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return os.ErrNotExist
	}
	recording.Kept = kept
	recorder.saveChange(recording)
	return nil
}
