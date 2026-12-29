// The end of this computer's time at the robot: the field says when it comes, and this program says back that its page
// showed it to somebody. What the field does at the end is in fieldctl/computerends.go.

package join

import (
	"encoding/json"
	"net/http"
	"time"
)

// Ending is there shortly before a computer's time ends, and after it while the robot may still be driving.
type Ending struct {
	// When the time ends, and when it ends whatever the robot does.
	At     time.Time `json:"at"`
	Latest time.Time `json:"latest"`
	// The time is over, and the computer keeps the robot until the robot is disabled.
	Over bool `json:"over"`
	// The warning was on the computer's own screen.
	Seen bool `json:"seen"`
	// Somebody at the computer asked for more time, and nobody gave it yet.
	Asked bool `json:"asked"`
	// All of it in a sentence, for whoever sits at the computer.
	Text string `json:"text"`
}

// SawEnding says that a person at this computer has the warning about this end on the screen.
func (computer *Computer) SawEnding(at time.Time) bool {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	ending := computer.status.Ending
	if ending == nil || !ending.At.Equal(at) {
		return false
	}
	computer.sawEnd = at
	return true
}

func (computer *Computer) endSeen() *time.Time {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	if computer.sawEnd.IsZero() {
		return nil
	}
	seen := computer.sawEnd
	return &seen
}

// askForMore keeps the wish for more time, if there is an end to ask past. The caller holds the mutex.
func (computer *Computer) askForMore() {
	if computer.status.State == In && computer.status.Ending != nil {
		computer.moreThan = computer.status.Ending.At
	}
}

func (computer *Computer) wishForMore() *time.Time {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	if computer.moreThan.IsZero() {
		return nil
	}
	wish := computer.moreThan
	return &wish
}

// more says whether somebody here can ask for more time, for Status.
func (ending *Ending) more() string {
	switch {
	case ending == nil:
		return ""
	case ending.Asked:
		return "asked"
	}
	return "can"
}

// stopsAt is when the computer gives the robot back by itself while the field does not answer, or nil for never.
func (status *Status) stopsAt() *time.Time {
	if status.Ending != nil {
		return &status.Ending.Latest
	}
	return status.Until
}

// endSeenHandler takes the page's word that it shows the warning now: {"at": "..."}.
func (computer *Computer) endSeenHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		At time.Time `json:"at"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&request); err != nil {
		writeJson(w, http.StatusBadRequest, map[string]string{"error": "the request does not read"})
		return
	}
	writeJson(w, http.StatusOK, map[string]bool{"ok": computer.SawEnding(request.At)})
}
