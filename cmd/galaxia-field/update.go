package main

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/update"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// withFmsFlag is what galaxia-setup starts this app with after the computer has started.
const withFmsFlag = "with-fms"

// programsFolder is where the installed programs are, or "" when this app runs from a folder of its own.
func programsFolder() string {
	installation, version := update.Find()
	if installation == nil {
		return ""
	}
	return installation.VersionFolder(version)
}

// newUpdater is the Update button of this app, which also takes Galaxia FMS along.
func (s *server) newUpdater(installation *update.Installation, version string, port int) *update.Updater {
	release := func() {}
	return &update.Updater{
		Installation: installation, Version: version,
		Ready: func(ctx context.Context) error {
			if s.controller.Simulated {
				return errors.New("this is the simulated field: close it and start Galaxia Field without -simulate")
			}
			if s.timer.State().Running {
				return errors.New("the practice timer is running: stop it first")
			}
			return s.controller.Interruptible()
		},
		Close: func(ctx context.Context) ([]update.Running, error) {
			free, err := s.controller.Hold()
			if err != nil {
				return nil, err
			}
			release = free
			var programs []update.Running
			settings := s.profile.FmsAccess()
			if s.controller.Hardware.FmsRunning(ctx) {
				if err = update.CloseFms(ctx, settings.Url, settings.Token); err != nil {
					release()
					return nil, err
				}
				programs = append(programs, update.Running{Name: "fms", Args: settings.Args,
					Url: settings.Url + "/api/v1/games"})
			}
			s.controller.SaveHealth()
			return append(programs, update.Running{Name: "field", Args: argumentsAgain(os.Args[1:]),
				Url: "http://127.0.0.1:" + strconv.Itoa(port) + "/api/state"}), nil
		},
		Reopen: func(programs []update.Running) {
			for _, program := range programs {
				if program.Name == "fms" {
					if err := s.controller.Hardware.StartFms(context.Background()); err != nil {
						log.Printf("Starting Galaxia FMS again: %v", err)
					}
				}
			}
			release()
		},
		Quit:   func() { s.controller.Close(); quit(0) },
		Others: s.computers,
		Forget: s.others.Forget,
	}
}

// argumentsAgain are the arguments to start this app with after an update: Galaxia FMS is then started again only
// if it ran.
func argumentsAgain(arguments []string) []string {
	var kept []string
	for _, argument := range arguments {
		name, _, _ := strings.Cut(strings.TrimLeft(argument, "-"), "=")
		if name != withFmsFlag {
			kept = append(kept, argument)
		}
	}
	return kept
}

// matchHandler says whether a match is under way now, for the driver station app before it updates itself.
func (s *server) matchHandler(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.Interruptible(); err != nil {
		writeJson(w, http.StatusOK, fieldctl.Interruption{Busy: true, Why: err.Error()})
		return
	}
	if s.timer.State().Running {
		writeJson(w, http.StatusOK, fieldctl.Interruption{Busy: true, Why: "the practice timer is running"})
		return
	}
	writeJson(w, http.StatusOK, fieldctl.Interruption{})
}

// computers are the other programs of the field and their versions: Galaxia FMS, which runs on this computer too, and
// the driver stations.
func (s *server) computers() []update.Other {
	list := s.others.List()
	if version := s.fmsVersion.Load(); version != nil {
		list = append([]update.Other{{Title: "Galaxia FMS on this computer", Version: *version, Seen: time.Now()}}, list...)
	}
	return list
}

// watchFms asks Galaxia FMS for its version now and then. It can be another one than this app's: an older copy that was
// started by hand, or one that was not started again.
func (s *server) watchFms(ctx context.Context) {
	for {
		asking, cancel := context.WithTimeout(ctx, 5*time.Second)
		if s.controller.Hardware.FmsRunning(asking) && !s.controller.Simulated {
			version := s.fms().Version(asking)
			if !update.ValidVersion(version) {
				version = ""
			}
			s.fmsVersion.Store(&version)
		} else {
			s.fmsVersion.Store(nil)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}
