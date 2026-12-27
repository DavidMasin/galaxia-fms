package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/update"
	"net/http"
	"os"
	"strconv"
	"time"
)

// lostFieldWait is how long after the field was last heard a match may still be running on it.
const lostFieldWait = 10 * time.Minute

// newUpdater is the Update button of this app. The stop panel closes with the app, so an update waits for the end of
// a match, and takes a field that does not answer for one with a match.
func (a *app) newUpdater(installation *update.Installation, version string) *update.Updater {
	return &update.Updater{
		Installation: installation, Version: version, Ready: a.interruptible,
		Close: func(context.Context) ([]update.Running, error) {
			a.closePanel()
			return []update.Running{{Name: "ds", Args: os.Args[1:],
				Url: "http://127.0.0.1:" + strconv.Itoa(a.port) + "/api/panel"}}, nil
		},
		Reopen: func([]update.Running) {
			if a.settings.ArrangeOnStart {
				_ = a.arrange() // Brings the stop panel back.
			}
		},
		Quit: func() { os.Exit(0) },
	}
}

func (a *app) interruptible(ctx context.Context) error {
	a.mutex.Lock()
	found, address, lastFound := a.field.Found, a.field.Address, a.lastFound
	a.mutex.Unlock()
	if !found {
		if !lastFound.IsZero() && time.Since(lastFound) < lostFieldWait {
			return errors.New("the field app has stopped answering, so nobody can say whether a match is running: " +
				"connect to the field again, or wait 10 minutes")
		}
		return nil // Away from the field.
	}
	var field fieldctl.Interruption
	if err := a.fieldRequestAt(ctx, address, http.MethodGet, "/api/match", nil, &field); err != nil {
		return fmt.Errorf("the field app does not say whether a match is running (%v): update the field computer "+
			"first", err)
	}
	if field.Busy {
		return errors.New("on the field: " + field.Why)
	}
	return nil
}
