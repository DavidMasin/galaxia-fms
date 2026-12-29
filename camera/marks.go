package camera

import (
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

// Marking a moment on this computer: one press while something is recorded, and a note to a moment afterwards. It needs
// no FMS, and it changes nothing on the robot. The referee's panel and the FMS's robot page have marks of their own.

const (
	marked = "marked" // The kind of these marks, and of the referee's.
	// A press that took longer to arrive than this was not meant for what is recorded now.
	oldestPress = 30 * time.Second
	mostNote    = 200
	// Two marks closer than this are the same one to somebody who changes it.
	sameMoment = 0.005
)

var errNothingRecorded = errors.New("nothing is being recorded now, so there is nothing to mark")

// markPress is what a mark that somebody made here has besides its moment.
type markPress struct {
	// Late is how many seconds after the mark's moment the button was pressed: people see something first and press then,
	// so the film is shown from a little earlier.
	Late float64 `json:"late,omitempty"`
	// Note is what somebody typed. It can hold anybody's name, so it leaves this computer only when a person allowed that.
	Note string `json:"note,omitempty"`
}

// markRequest is what a page sends to mark a moment.
type markRequest struct {
	Text   string  `json:"text"`
	Ago    float64 `json:"ago"` // Seconds since the press, by the page's clock.
	At     float64 `json:"at"`  // Of a finished recording, in seconds since its start.
	Remove bool    `json:"remove"`
}

// madeMark says where a mark went.
type madeMark struct {
	Recording string  `json:"recording"`
	At        float64 `json:"at"`
}

func cleanNote(text string) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	if letters := []rune(text); len(letters) > mostNote {
		text = string(letters[:mostNote])
	}
	return text
}

func markText(note string) string {
	if note == "" {
		return "Marked"
	}
	return note
}

// marksNow says whether a press of Mark would have something to go on.
func (recorder *Recorder) marksNow() bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return len(recorder.sessions) > 0
}

// MarkNow marks this moment in everything that is being recorded.
func (recorder *Recorder) MarkNow(request markRequest) ([]madeMark, error) {
	ago := time.Duration(request.Ago * float64(time.Second))
	if !(request.Ago >= 0) || ago > oldestPress { // Written so that it also refuses what is no number.
		return nil, errors.New("the press was too long ago")
	}
	note := cleanNote(request.Text)
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	pressed := recorder.now().Add(-ago)
	made, full := []madeMark{}, false
	for _, session := range recorder.sessions {
		at := math.Round(pressed.Sub(session.Started).Seconds()*100) / 100
		if session.Kind == KindClip || at < -recordBefore.Seconds() {
			continue
		}
		if len(session.Marks) >= maxMarks {
			full = true
			continue
		}
		// Not before the film.
		late := math.Round(min(markedLate.Seconds(), at+recordBefore.Seconds())*100) / 100
		mark := Mark{At: math.Round((at-late)*100) / 100, Kind: marked, Text: markText(note), markPress: markPress{late, note}}
		session.Marks = append(session.Marks, mark)
		session.changed = true
		made = append(made, madeMark{session.Id, mark.At})
	}
	if len(made) == 0 {
		if full {
			return nil, errors.New("this recording has as many marks as one can have")
		}
		return nil, errNothingRecorded
	}
	return made, nil
}

// EditMark adds a mark to a finished recording, or changes the note of the one that somebody made at that moment, or takes
// it away. The referee's marks stay as they are.
func (recorder *Recorder) EditMark(id string, request markRequest) error {
	note := cleanNote(request.Text)
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return os.ErrNotExist
	}
	if recording.GoingOn {
		return errors.New("this recording is still going on")
	}
	at := math.Round(request.At*100) / 100
	if !(at >= -recordBefore.Seconds() && at <= recording.Seconds+recordAfterEnable.Seconds()) {
		return errors.New("this moment is not in the recording")
	}
	i := slices.IndexFunc(recording.Marks, func(mark Mark) bool {
		return mark.Kind == marked && math.Abs(mark.At-at) < sameMoment && mark.Text == markText(mark.Note)
	})
	switch {
	case request.Remove && i < 0:
		return errors.New("there is no such mark; somebody may have taken it away")
	case request.Remove:
		recording.Marks = slices.Delete(recording.Marks, i, i+1)
	case i >= 0:
		recording.Marks[i].Note, recording.Marks[i].Text = note, markText(note)
	case len(recording.Marks) >= maxMarks:
		return errors.New("this recording has as many marks as one can have")
	default:
		recording.Marks = append(recording.Marks,
			Mark{At: at, Kind: marked, Text: markText(note), markPress: markPress{Note: note}})
	}
	recorder.save(recording)
	return nil
}
