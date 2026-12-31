package main

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type pretendLamp struct {
	lock    sync.Mutex
	on      bool
	changes int
}

func (l *pretendLamp) Set(on bool) error {
	l.lock.Lock()
	defer l.lock.Unlock()
	if on != l.on {
		l.changes++
	}
	l.on = on
	return nil
}

func (l *pretendLamp) Close() error { return nil }

func (l *pretendLamp) look() (bool, int) {
	l.lock.Lock()
	defer l.lock.Unlock()
	return l.on, l.changes
}

func TestRslPattern(t *testing.T) {
	for _, at := range []time.Duration{0, rslHalfBlink, 10 * time.Second} {
		assert.True(t, rslOn(robotDisabled, at))
		assert.False(t, rslOn(robotUnknown, at))
	}
	assert.False(t, rslOn(robotEnabled, 0))
	assert.True(t, rslOn(robotEnabled, rslHalfBlink))
	assert.False(t, rslOn(robotEnabled, 2*rslHalfBlink))
	assert.True(t, rslOn(robotEnabled, 3*rslHalfBlink))
}

func TestReadRobotState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "enabledro")
	_, err := readRobotState(path)
	assert.Error(t, err)
	for content, want := range map[string]robotState{"0\n": robotDisabled, "1\n": robotEnabled, "": robotUnknown} {
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		state, _ := readRobotState(path)
		assert.Equal(t, want, state, "%q", content)
	}
}

func TestTheLightFollowsTheRobot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "enabledro")
	write := func(content string) {
		// Renamed into place, so that the light never reads a half-written file.
		require.NoError(t, os.WriteFile(path+".new", []byte(content), 0o644))
		require.NoError(t, os.Rename(path+".new", path))
	}
	write("0\n")
	light := &pretendLamp{}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- showRsl(ctx, rslOptions{enabledFile: path}, light) }()
	isOn := func() bool { on, _ := light.look(); return on }

	assert.Eventually(t, isOn, time.Second, 5*time.Millisecond)
	_, before := light.look()
	time.Sleep(3 * rslHalfBlink)
	_, after := light.look()
	assert.Equal(t, before, after, "a disabled robot's light is solid")

	write("1\n")
	assert.Eventually(t, func() bool { _, changes := light.look(); return changes >= after+4 },
		5*time.Second, 5*time.Millisecond, "an enabled robot's light blinks")

	write("0\n")
	assert.Eventually(t, isOn, time.Second, 5*time.Millisecond)
	require.NoError(t, os.Remove(path))
	assert.Eventually(t, func() bool { return !isOn() }, time.Second, 5*time.Millisecond,
		"without the heartbeat module the light is off")

	write("0\n")
	assert.Eventually(t, isOn, time.Second, 5*time.Millisecond)
	stop()
	assert.NoError(t, <-done)
	assert.False(t, isOn(), "the light goes off when the program stops")
}
