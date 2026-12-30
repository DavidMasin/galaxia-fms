package settings

import (
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestNothingIsOnBeforeSomebodyChose(t *testing.T) {
	settings, err := Load(t.TempDir())
	assert.NoError(t, err)
	assert.False(t, settings.Active())
}

func TestActive(t *testing.T) {
	storage := Storage{Kind: S3}
	assert.True(t, Settings{On: true, Storage: storage}.Active())
	assert.False(t, Settings{On: true}.Active())
	assert.False(t, Settings{On: true, Paused: true, Storage: storage}.Active())
	assert.False(t, Settings{Storage: storage}.Active())
}

func TestChangesKeepEachOther(t *testing.T) {
	folder := t.TempDir()
	_, err := Change(folder, func(settings *Settings) error {
		settings.Room = json.RawMessage(`{"gb":9}`)
		return nil
	})
	assert.NoError(t, err)
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			_, err := Change(folder, func(settings *Settings) error { settings.Team++; return nil })
			assert.NoError(t, err)
		})
	}
	all.Wait()
	settings, err := Load(folder)
	assert.NoError(t, err)
	assert.Equal(t, 20, settings.Team)
	assert.JSONEq(t, `{"gb":9}`, string(settings.Room))

	_, err = Change(folder, func(settings *Settings) error { settings.Team = 1; return errors.New("no") })
	assert.EqualError(t, err, "no")
	settings, _ = Load(folder)
	assert.Equal(t, 20, settings.Team)
}

func TestADamagedFileSendsNothing(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, File)
	assert.NoError(t, os.WriteFile(path, []byte(`{"on": true, "storage": {"kind": "s3"}, "team": "x"}`), 0o644))
	settings, err := Load(folder)
	assert.Error(t, err)
	assert.False(t, settings.Active())
	_, err = Change(folder, func(*Settings) error { return nil })
	assert.Error(t, err, "what cannot be read is not written over")
	assert.NoError(t, SetAside(folder))
	settings, err = Load(folder)
	assert.NoError(t, err)
	assert.False(t, settings.Active())
}
