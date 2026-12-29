// What the field saw and did, on the time line of the robot's recordings.

package robotdata

import (
	"time"
)

const (
	marksTopic     = "Marks"
	mostFieldMarks = 1000
)

// Field adds something that the field saw or did to the recording that goes on, so that the robot's values and the
// field's have one time line. A recording begins with what each was last.
func (recorder *Recorder) Field(name string, value any) {
	recorder.FieldAt(name, value, time.Time{})
}

// FieldAt is Field, with the moment it happened by this computer's clock.
func (recorder *Recorder) FieldAt(name string, value any, at time.Time) {
	kind := ""
	switch typed := value.(type) {
	case bool:
		kind = "boolean"
	case float64:
		kind = "double"
	case string:
		kind, value = "string", short(typed, longestLine)
	default:
		return
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if _, seen := recorder.field[name]; seen || len(recorder.field) < mostField {
		recorder.field[name] = fieldValue{kind, value}
	}
	if recorder.session != nil && recorder.client != nil {
		recorder.session.add("/Field/"+name, kind, recorder.robotTimeUs(at), value)
	}
}

// MarkField puts something the field saw into the recording that goes on: into a list of its own, as the marks of people
// have little room, and into the log. exact is how far off the moment may be. Without a recording it does nothing.
func (recorder *Recorder) MarkField(text, source string, at time.Time, exact time.Duration) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.session == nil || recorder.client == nil {
		return
	}
	atUs, recording := recorder.robotTimeUs(at), recorder.session.recording
	if text = short(text, 300); len(recording.FieldMarks) < mostFieldMarks {
		recording.FieldMarks = append(recording.FieldMarks, FieldMark{
			At: recorder.session.at(atUs), Text: text, Source: short(source, 80), ExactMs: *milliseconds(max(exact, 0)),
		})
	}
	recorder.session.add("/Field/"+marksTopic, "string", atUs, text)
}

// robotTimeUs is a moment by the robot's clock, and now if it is none. The mutex is held and there is a client.
func (recorder *Recorder) robotTimeUs(at time.Time) int64 {
	nowUs := recorder.client.ServerTimeUs()
	if at.IsZero() {
		return nowUs
	}
	return min(nowUs-recorder.now().Sub(at).Microseconds(), nowUs)
}
