package join

import (
	"context"
	"errors"
	"time"
)

// Leave gives this computer back as it was: the address goes, the field is told and forgets it, and Run ends. Whoever
// started Run then takes the program itself off, when Left says so. It works without the field too.
func (computer *Computer) Leave(ctx context.Context) error {
	done := make(chan error, 1)
	select {
	case computer.leaving <- done:
	case <-ctx.Done():
		return errors.New("Galaxia Join is busy: try again in a moment")
	}
	return <-done
}

// Left says whether Run ended because a person wants the program off this computer.
func (computer *Computer) Left() bool {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	return computer.left
}

func (computer *Computer) leave(ctx context.Context) error {
	computer.giveBack("this computer leaves the field")
	if computer.kept.Given != nil {
		return errors.New("this computer did not take the address " + computer.kept.Given.Address +
			" off: restart it and try again")
	}
	if computer.session != "" && len(computer.kept.Field) > 0 {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		// If the field does not hear it, its yes ends by itself or is taken off there. Nobody else can use it.
		_, _, _ = computer.ask(ctx, Hello{Name: computer.Status().Name, Confirmed: true, Leaving: true})
	}
	computer.mutex.Lock()
	computer.left = true
	computer.mutex.Unlock()
	return nil
}
