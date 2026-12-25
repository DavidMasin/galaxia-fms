package stream

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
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

func TestSelfTestNeedsObs(t *testing.T) {
	studio := newTestStudio(t)
	assert.ErrorContains(t, studio.StartSelfTest(), "not connected")
	assert.Empty(t, studio.State().Test.Running)
}

func TestFreeSpace(t *testing.T) {
	free, err := freeSpace(t.TempDir())
	assert.NoError(t, err)
	assert.Positive(t, free)
	_, err = freeSpace(t.TempDir() + "/not/there")
	assert.Error(t, err)
}
