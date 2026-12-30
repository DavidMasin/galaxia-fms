package camera

import "time"

// Who else has to know about the recordings: what sends them on, and the pages that show them.

// listener is told one thing after the other in the order they happened, and may take its time for each: nobody waits
// for it, and it may ask the recorder.
type listener[T any] struct {
	waiting *diskQueue // Only as a line to stand in.
	tell    func(T)
}

func (one listener[T]) say(news T) { one.waiting.add(func() { one.tell(news) }) }

// deletion is a recording whose files are gone.
type deletion struct {
	recording Recording
	byPerson  bool
}

// OnFinished has a function told of each recording once: when its films are finished and written down. That is also so
// for one that a crash cut off, which is finished at the next start, and for those that were finished before anybody
// asked to be told. One that was thrown away is not told. The robot's values come some seconds later; see OnChanged.
// News that still waits when the program ends is lost, so look through List at the start as well.
func (recorder *Recorder) OnFinished(tell func(Recording)) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	one := listener[Recording]{newDiskQueue(), tell}
	for _, recording := range recorder.list {
		if recorder.finished[recording.Id] {
			one.say(recording.clone())
		}
	}
	recorder.onFinished = append(recorder.onFinished, one)
}

// OnChanged has a function told when something about a finished recording became known or was changed: the robot's
// values (RobotData, Robots), that there will be none (Asked), the practice run, the score, or Kept.
func (recorder *Recorder) OnChanged(tell func(Recording)) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.onChanged = append(recorder.onChanged, listener[Recording]{newDiskQueue(), tell})
}

// OnDeleted has a function told when a recording is gone, and whether a person deleted it. Otherwise it had to make room.
func (recorder *Recorder) OnDeleted(tell func(recording Recording, byPerson bool)) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.onDeleted = append(recorder.onDeleted, listener[deletion]{newDiskQueue(), func(gone deletion) {
		tell(gone.recording, gone.byPerson)
	}})
}

// tellFinished is for a recording that has just been finished and saved. The caller holds the mutex.
func (recorder *Recorder) tellFinished(recording *Recording) {
	recorder.finished[recording.Id] = true
	for _, one := range recorder.onFinished {
		one.say(recording.clone())
	}
}

// saveChange writes down a change to a recording and tells those who want to know. The caller holds the mutex.
func (recorder *Recorder) saveChange(recording *Recording) {
	recorder.save(recording)
	if recording.GoingOn {
		return
	}
	for _, one := range recorder.onChanged {
		one.say(recording.clone())
	}
}

// tellDeleted is for a recording whose files are gone. The caller holds the mutex.
func (recorder *Recorder) tellDeleted(recording *Recording, byPerson bool) {
	delete(recorder.finished, recording.Id)
	for _, one := range recorder.onDeleted {
		one.say(deletion{recording.clone(), byPerson})
	}
}

const (
	// A recording after midnight belongs to the evening before.
	eveningEnds = 5 * time.Hour
	// So many evenings say how much room one takes.
	measuredEvenings = 5
)

// Evenings says how many of them fit in the room for recordings.
type Evenings struct {
	Fit   float64 `json:"fit"`
	Bytes int64   `json:"bytes"` // What one takes, by the last ones.
}

// evenings is nil while nothing says how much an evening takes. The caller holds the mutex.
func (recorder *Recorder) evenings(now time.Time) *Evenings {
	day := func(at time.Time) string { return at.Local().Add(-eveningEnds).Format(time.DateOnly) }
	var days []string // The newest first.
	bytes, automatic := map[string]int64{}, int64(0)
	for i := len(recorder.list) - 1; i >= 0; i-- {
		recording := recorder.list[i]
		if recording.Kind != KindMatch && recording.Kind != KindEnable {
			continue
		}
		size := int64(0)
		for _, camera := range recording.Cameras {
			size += camera.Bytes
		}
		if recording.automatic() {
			automatic += size
		}
		if size == 0 {
			continue
		}
		evening := day(recording.Started)
		if _, known := bytes[evening]; !known {
			days = append(days, evening)
		}
		bytes[evening] += size
	}
	// Tonight is not over, and of the oldest evening a part may be deleted already. Where there is nothing else, they count.
	if len(days) > 1 && days[0] == day(now) {
		days = days[1:]
	}
	if len(days) > 1 {
		days = days[:len(days)-1]
	}
	days = days[:min(len(days), measuredEvenings)]
	one := int64(0)
	for _, evening := range days {
		one += bytes[evening] / int64(len(days))
	}
	if one == 0 {
		return nil
	}
	room := automatic + int64(recorder.freeBytes) - leastFree
	if recorder.keepBytes > 0 {
		room = min(recorder.keepBytes-recorder.keptBytes, automatic+int64(recorder.freeBytes)-littleFree)
	}
	return &Evenings{Fit: max(float64(room), 0) / float64(one), Bytes: one}
}
