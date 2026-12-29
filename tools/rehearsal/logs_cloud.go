// The internet of the evening of enables (logs_evening.go): DogLog's Cloud and the team's storage, both pretended, and the
// line to them, which can be cut. Everything the camera program sends out goes through that line, so this sees all of it.

package main

import (
	"errors"
	"sync/atomic"
)

type pretendInternet struct {
	there atomic.Bool
}

func (e *logsEvening) connect() {
	e.begin("DogLog and the team's storage")
	if e.missing("/recordings/doglog/repair.json") {
		e.notYet("DogLog")
	}
}

func (internet *pretendInternet) newKey() error { return errors.New("not written yet") }

func (internet *pretendInternet) streamBegins() {}

func (internet *pretendInternet) streamUndisturbed() error { return nil }

func (e *logsEvening) inTheCloud() {
	if e.cloud == nil {
		return
	}
	e.begin("Every enable is a run in DogLog")
}
