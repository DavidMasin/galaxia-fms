package stream

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJudgeShots(t *testing.T) {
	robot := color.RGBA{200, 30, 30, 255}
	black := testPicture(t, 0, image.Rectangle{}, robot)
	one := testPicture(t, 90, image.Rect(100, 100, 200, 200), robot)
	other := testPicture(t, 90, image.Rect(300, 100, 400, 200), robot)
	assert.Empty(t, judgeShots(one, other, one))
	assert.Contains(t, judgeShots(one, one, other), "stands still")
	assert.Contains(t, judgeShots(black, black, one), "black in OBS")
	assert.Contains(t, judgeShots(black, black, nil), "black in OBS")
	assert.Contains(t, judgeShots(black, black, black), "lens")
}

func TestLateCamera(t *testing.T) {
	assert.Empty(t, lateText(camera{Live: true}, 0), "a receiver that does not measure it")
	assert.Empty(t, lateText(camera{Live: true, LateMs: 300}, 400))
	assert.Contains(t, lateText(camera{Live: true, LateMs: 450}, 400), "Raise")
	assert.Contains(t, lateText(camera{Live: true, LateMs: 900}, maxDelayMs), "network")
}

func TestSelfTestNeedsObs(t *testing.T) {
	studio := newTestStudio(t)
	assert.ErrorContains(t, studio.StartSelfTest(), "not connected")
	assert.Empty(t, studio.State().Test.Running)
}

func TestRemoveSoon(t *testing.T) {
	folder := t.TempDir()
	file, held := filepath.Join(folder, "a.mp4"), filepath.Join(folder, "held")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	assert.NoError(t, removeSoon(time.Second, file, "", filepath.Join(folder, "gone")))
	assert.NoFileExists(t, file)
	// A folder with something in it cannot be removed, like a file that OBS holds.
	inside := filepath.Join(held, "inside")
	require.NoError(t, os.MkdirAll(inside, 0o700))
	assert.Error(t, removeSoon(0, held))
	time.AfterFunc(300*time.Millisecond, func() { _ = os.Remove(inside) })
	assert.NoError(t, removeSoon(5*time.Second, held))
}

func TestFreeSpace(t *testing.T) {
	free, err := freeSpace(t.TempDir())
	assert.NoError(t, err)
	assert.Positive(t, free)
	_, err = freeSpace(t.TempDir() + "/not/there")
	assert.Error(t, err)
}
