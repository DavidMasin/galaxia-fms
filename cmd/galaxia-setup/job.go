package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/update"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Job is one installation, with the choices of the page.
type Job struct {
	Root     string `json:"root"`
	Data     string `json:"data"`
	From     string `json:"from"`
	AtSignIn bool   `json:"atSignIn"`
	StartFms bool   `json:"startFms"`
	Open     bool   `json:"open"`

	archive    *zip.Reader
	release    *update.Release
	user, home string

	mutex sync.Mutex
	step  string
	done  string // What was done, once it is.
	from  string // The version from before, for an update.
}

func newJob(archive *zip.Reader, release *update.Release) *Job {
	root, data := defaultFolders(release.Kind)
	home, _ := os.UserHomeDir()
	return &Job{Root: root, Data: data, AtSignIn: true, StartFms: true, Open: true, archive: archive,
		release: release, user: currentUser(), home: home}
}

func (job *Job) say(step string) {
	job.mutex.Lock()
	job.step = step
	job.mutex.Unlock()
}

func (job *Job) outcome() string {
	job.mutex.Lock()
	defer job.mutex.Unlock()
	return job.done
}

// programs are what runs on a kind of computer, by where it answers.
func addresses(kind update.Kind) map[string]string {
	if kind == update.DriverStationPc {
		return map[string]string{"Galaxia Driver Station": fmt.Sprintf("http://127.0.0.1:%d/api/panel",
			fieldctl.DriverStationPort)}
	}
	return map[string]string{
		"Galaxia Field": fmt.Sprintf("http://127.0.0.1:%d/api/state", fieldctl.FieldAppPort),
		"Galaxia FMS":   "http://127.0.0.1:8080/api/v1/games",
	}
}

// open lists the programs that run now.
func (job *Job) open() []string {
	var names []string
	for _, name := range []string{"Galaxia Field", "Galaxia FMS", "Galaxia Driver Station"} {
		if address := addresses(job.release.Kind)[name]; address != "" && (update.Running{Url: address}).Answers() {
			names = append(names, name)
		}
	}
	return names
}

func (job *Job) run() error {
	installation, err := update.Open(job.Root)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return job.install()
	case err != nil:
		return err
	case installation.Kind != job.release.Kind:
		return fmt.Errorf("%s holds the programs of the %s", job.Root, installation.Kind.Title())
	}
	return job.update(installation)
}

// install is the first installation. Until the last file, installed.json, is written nothing uses what is there, so
// it can be cut short and run again.
func (job *Job) install() error {
	if open := job.open(); len(open) > 0 {
		return fmt.Errorf("%s runs now: close it, then install", strings.Join(open, " and "))
	}
	installation := update.New(job.Root, job.Data, job.release.Kind)
	job.say("Making the folders")
	for _, folder := range []string{job.Root, job.Data} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}
	if job.release.Kind == update.FieldPc {
		if err := protect(job.Data, job.user); err != nil {
			return fmt.Errorf("the data folder could not be closed to others: %w", err)
		}
	}
	job.say("Unpacking and checking the programs")
	version, err := installation.Stage(context.Background(), job.archive)
	if err != nil {
		return err
	}
	if job.From != "" && !same(job.From, job.Data) {
		job.say("Taking your settings and data along")
		if err = setAside(job.Data); err == nil {
			err = takeAlong(job.From, job.Data, job.release)
		}
		if err != nil {
			return fmt.Errorf("your settings and data could not be copied, so nothing was installed: %w", err)
		}
	}
	installation.Current, installation.StartFms = version, job.StartFms
	if err = installation.Save(); err != nil {
		return err
	}
	if err = job.settle(installation); err != nil {
		return err
	}
	job.finish(fmt.Sprintf("Galaxia %s is installed.", version))
	if job.Open {
		return exec.Command(installation.Setup(), "start").Start()
	}
	return nil
}

// settle puts what Windows needs in place: the program that starts the others, shortcuts, the start at sign-in and
// the line in Windows' list of programs. It can be done again at any time.
func (job *Job) settle(installation *update.Installation) error {
	folder := installation.VersionFolder(installation.Current)
	fresh, err := os.ReadFile(filepath.Join(folder, update.Program(update.SetupName)))
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(installation.Setup()); err != nil || !bytes.Equal(old, fresh) {
		if err = os.WriteFile(installation.Setup()+".new", fresh, 0o755); err != nil {
			return err
		}
		if err = os.Rename(installation.Setup()+".new", installation.Setup()); err != nil {
			return err
		}
	}
	job.say("Setting up the shortcuts and the start with Windows")
	icons := filepath.Join(installation.Root(), "icons")
	if err = os.MkdirAll(icons, 0o755); err != nil {
		return err
	}
	found, _ := filepath.Glob(filepath.Join(folder, "icons", "*.ico"))
	for _, icon := range found {
		data, err := os.ReadFile(icon)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(icons, filepath.Base(icon)), data, 0o644); err != nil {
			return err
		}
	}
	return settleWindows(installation, job.user, job.AtSignIn)
}

func (job *Job) finish(text string) {
	job.mutex.Lock()
	job.done = text
	job.mutex.Unlock()
}

// update puts the package's version on an installed computer, without the internet. The program that runs there makes
// the change, by the same rules as with its Update button.
func (job *Job) update(installation *update.Installation) error {
	job.from = installation.Current
	switch order := update.Compare(job.release.Version, installation.Current); {
	case order < 0:
		return fmt.Errorf("version %s is installed, which is newer than this one (%s). To go back, use the program's "+
			"own button", installation.Current, job.release.Version)
	case order == 0:
		job.say("Checking the installed programs")
		repaired := false
		if err := installation.Verify(installation.Current); err != nil {
			if open := job.open(); len(open) > 0 {
				return fmt.Errorf("%w. Close %s, then press the button again to repair it", err,
					strings.Join(open, " and "))
			}
			job.say("Repairing the installed programs")
			if err = installation.Repair(context.Background(), job.archive); err != nil {
				return err
			}
			repaired = true
		}
		installation.StartFms = job.StartFms
		if err := installation.Save(); err != nil {
			return err
		}
		if err := job.settle(installation); err != nil {
			return err
		}
		if repaired {
			job.finish(fmt.Sprintf("Galaxia %s was damaged, and is repaired.", installation.Current))
			return nil
		}
		job.finish(fmt.Sprintf("Galaxia %s was installed already, and is complete.", installation.Current))
		return nil
	}
	job.say("Unpacking and checking the programs")
	version, err := installation.Stage(context.Background(), job.archive)
	if err != nil {
		return err
	}
	job.say("Changing the version")
	kind := job.release.Kind
	port := fieldctl.FieldAppPort
	if kind == update.DriverStationPc {
		port = fieldctl.DriverStationPort
	}
	open := job.open()
	switch {
	case len(open) == 0:
		if err = installation.WritePlan(update.Plan{To: version}); err != nil {
			return err
		}
		if err = exec.Command(installation.Setup(), "switch").Run(); err != nil {
			return errors.New("the version could not be changed; see switch.log in " + installation.Root())
		}
		if err = job.changed(version); err == nil && job.Open {
			err = exec.Command(installation.Setup(), "start").Start()
		}
		return err
	case len(open) == 1 && open[0] == "Galaxia FMS":
		return errors.New("Galaxia FMS runs without Galaxia Field: open Galaxia Field, or close Galaxia FMS, and try " +
			"again")
	}
	if err = askToUse(fmt.Sprintf("http://localhost:%d", port), version); err != nil {
		return err
	}
	// The program closes, changes and comes back, or has gone back to the version before.
	for deadline := time.Now().Add(6 * time.Minute); time.Now().Before(deadline); time.Sleep(time.Second) {
		if fresh, err := update.Open(job.Root); err == nil && fresh.Last != nil && fresh.Last.To == version &&
			time.Since(fresh.Last.At) < 10*time.Minute {
			return job.changed(version)
		}
		if problem := problemOf(fmt.Sprintf("http://localhost:%d", port)); problem != "" {
			return errors.New(problem)
		}
	}
	return errors.New("the change of version takes too long; see switch.log in " + job.Root)
}

func (job *Job) changed(version string) error {
	installation, err := update.Open(job.Root)
	if err != nil {
		return err
	}
	if installation.Current != version {
		if installation.Last != nil {
			return errors.New(installation.Last.Message)
		}
		return errors.New("the version was not changed")
	}
	job.finish(fmt.Sprintf("Galaxia was updated from %s to %s.", job.from, version))
	return nil
}

var client = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{}}

// askToUse asks the program that runs to change to a version that is unpacked.
func askToUse(address, version string) error {
	body, _ := json.Marshal(map[string]string{"version": version})
	response, err := client.Post(address+"/api/update/use", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var problem struct {
		Error string `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&problem) != nil || problem.Error == "" {
		return errors.New("a copy of Galaxia that is not the installed one runs now: close it, and try again")
	}
	return errors.New(problem.Error)
}

// problemOf is what the running program says went wrong with the change, or "".
func problemOf(address string) string {
	response, err := client.Get(address + "/api/update")
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	var status update.Status
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&status) != nil || status.Phase != "" {
		return ""
	}
	return status.Problem
}

// sentence makes an error read as one.
func sentence(text string) string {
	if text == "" {
		return ""
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.ContainsAny(text[len(text)-1:], ".!?") {
		text += "."
	}
	return text
}
