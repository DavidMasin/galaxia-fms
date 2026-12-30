package camera

import "slices"

// Films says for the package load what this recorder does now: whether a film is being recorded or finished, and whether
// a robot may be moving meanwhile, as far as the recordings show it.
func (recorder *Recorder) Films() (recording, enabled bool) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return slices.ContainsFunc(recorder.list, func(one *Recording) bool { return one.GoingOn }),
		slices.ContainsFunc(recorder.sessions, func(one *session) bool {
			return one.Kind == KindMatch || one.Kind == KindEnable
		})
}
