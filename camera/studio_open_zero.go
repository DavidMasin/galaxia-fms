package camera

import "os"

// studioZero is where the log of a recording's run begins, in seconds since the recording's start, as timing.go works it
// out. It is sure when every film's place is.
func (recorder *Recorder) studioZero(id string) (seconds float64, sure bool, err error) {
	plan, err := recorder.LineUp(id)
	if err != nil {
		return 0, false, err
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recording := recorder.find(id)
	if recording == nil {
		return 0, false, os.ErrNotExist
	}
	sure = len(plan.Films) > 0
	for _, film := range plan.Films {
		sure = sure && film.Sure
	}
	return plan.Zero.Sub(recording.Started).Seconds(), sure, nil
}
