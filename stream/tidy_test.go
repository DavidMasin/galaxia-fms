package stream

import (
	"github.com/DavidMasin/galaxia-fms/obs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestKeepRoom(t *testing.T) {
	folder, now := t.TempDir(), time.Now()
	write := func(name string, size int) string {
		path := filepath.Join(folder, name)
		require.NoError(t, os.WriteFile(path, make([]byte, size), 0o600))
		return path
	}
	left := func() []string {
		names := []string{}
		entries, err := os.ReadDir(folder)
		require.NoError(t, err)
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	write("0 somebody's own.mp4", 5000)
	files := []ownFile{}
	for _, name := range []string{"1.mp4", "2.mp4", "3.mp4", "4.mp4"} {
		files = append(files, ownFile{Path: write(name, 100), Made: now.Add(-time.Hour)})
	}
	files = keepRoom(files, 400, 0, now)
	assert.Len(t, files, 4, "just enough")

	files = keepRoom(files, 250, -1000, now)
	assert.Equal(t, []string{"0 somebody's own.mp4", "3.mp4", "4.mp4"}, left())

	write("3.mp4", 170) // A person has edited it.
	files = append(files, ownFile{Path: write("5.mp4", 100), Made: now.Add(-time.Hour)})
	files = keepRoom(files, 250, 1, now)
	assert.Equal(t, []string{"0 somebody's own.mp4", "3.mp4", "5.mp4"}, left(), "the disk is full, and 3 is theirs")
	assert.Len(t, files, 1)

	files = keepRoom(files, 0, 1<<40, now)
	assert.Equal(t, []string{"0 somebody's own.mp4", "3.mp4", "5.mp4"}, left(), "the newest one stays")
	require.NoError(t, os.Remove(files[0].Path))
	assert.Empty(t, keepRoom(files, 0, 1, now))

	fresh := []ownFile{{Path: write("6.mp4", 100), Made: now}, {Path: write("7.mp4", 100), Made: now}}
	assert.Len(t, keepRoom(fresh, 0, 1, now), 2, "OBS may still be writing")
}

func TestOnlyRecordingsOfMatchesAreOwned(t *testing.T) {
	studio := newTestStudio(t)
	studio.noteRecording(obs.Status{Recording: true})
	studio.noteRecording(obs.Status{LastFile: "by hand.mp4"})
	studio.noteRecording(obs.Status{LastFile: "by hand.mp4", RecordingMatch: "Q1"})
	assert.Empty(t, studio.ownFiles)
	studio.noteRecording(obs.Status{LastFile: "Q1.mp4"})
	studio.noteRecording(obs.Status{LastFile: "Q1.mp4"})
	again, err := NewStudio(studio.path)
	require.NoError(t, err)
	require.Len(t, again.ownFiles, 1)
	assert.Equal(t, "Q1.mp4", again.ownFiles[0].Path)
}
