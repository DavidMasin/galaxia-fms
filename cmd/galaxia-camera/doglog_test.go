package main

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/doglog/repair"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// team is a recording that is in the storage, and that DogLog lists once somebody mends that.
type team struct {
	mutex sync.Mutex
	files []repair.File
	runs  []repair.Run
	err   error
}

func (team *team) Runs(context.Context) (repair.Listing, error) {
	team.mutex.Lock()
	defer team.mutex.Unlock()
	return repair.Listing{Runs: team.runs, Files: team.files}, team.err
}

func (team *team) Apply(_ context.Context, changes []repair.Change) error {
	team.mutex.Lock()
	defer team.mutex.Unlock()
	for _, change := range changes {
		team.runs = []repair.Run{{ID: "r", Key: change.Run.Key}}
		team.files = append(team.files, repair.File{ID: change.Path, RunID: "r", Kind: change.Kind,
			Path: change.Path, Size: change.Size})
	}
	return nil
}

func (team *team) List(context.Context) ([]repair.Object, error) {
	return []repair.Object{{Path: "galaxia/a/1-field.wpilog", Size: 9}}, nil
}

func (team *team) Ours(context.Context, string) (bool, error) { return true, nil }

func (team *team) Recordings(context.Context) ([]repair.Recording, error) {
	return []repair.Recording{{ID: "a", Name: "Robot enabled", Started: time.Now(), Run: "galaxia-a", Goes: true,
		Files: []repair.WantedFile{{Kind: "log", Path: "galaxia/a/1-field.wpilog", Size: 9}}}}, nil
}

func (team *team) Send(context.Context, string) error  { return errors.New("not in this test") }
func (team *team) MayCopy() (bool, string)             { return true, "" }
func (team *team) Room(context.Context) (int64, error) { return -1, nil }

func command(handler http.Handler, t *testing.T) func(input string, arguments ...string) (string, error) {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	address, _ := url.Parse(server.URL)
	return func(input string, arguments ...string) (string, error) {
		out := &strings.Builder{}
		arguments = append(arguments[:1:1], append([]string{"-port", address.Port()}, arguments[1:]...)...)
		err := dogLog(t.Context(), arguments, strings.NewReader(input), out)
		return out.String(), err
	}
}

func TestDogLogCommands(t *testing.T) {
	team := &team{}
	service := repair.New(team, team, team, team, t.TempDir())
	go service.Run(t.Context())
	run := command(service, t)
	assert.Eventually(t, func() bool { _, err := run("", "check"); return err == nil }, 5*time.Second, 10*time.Millisecond)

	said, err := run("", "check")
	assert.Nil(t, err)
	assert.Regexp(t, `Robot enabled +0 MB +1 of 1 +0 of 1 +to mend`, said)
	said, err = run("n\n", "repair")
	assert.Nil(t, err)
	assert.Contains(t, said, "Nothing was changed.")
	assert.Empty(t, team.files)
	said, err = run("y\n", "repair")
	assert.Nil(t, err)
	assert.Contains(t, said, "1 mended.")
	said, err = run("", "repair", "-yes")
	assert.Nil(t, err)
	assert.Contains(t, said, "There is nothing to mend.")
	said, err = run("", "push")
	assert.Nil(t, err)
	assert.Contains(t, said, "0 sent. Everything that should be in DogLog is there.")
	_, err = run("", "push", "-stop")
	assert.Nil(t, err)

	team.mutex.Lock()
	team.err = errors.New("no internet")
	team.mutex.Unlock()
	_, err = run("", "check")
	assert.ErrorContains(t, err, "DogLog's list cannot be read: no internet")
}

func TestDogLogCommandsWithoutDogLog(t *testing.T) {
	var none *repair.Service
	_, err := command(none, t)("", "check")
	assert.EqualError(t, err, repair.NotConnected)
	_, err = command(http.NotFoundHandler(), t)("", "check")
	assert.ErrorContains(t, err, "older")
	assert.ErrorContains(t, dogLog(t.Context(), nil, nil, nil), "Usage")
}
