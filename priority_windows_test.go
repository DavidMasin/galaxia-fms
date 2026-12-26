package main

import (
	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
	"testing"
)

func TestRunAheadOfOthers(t *testing.T) {
	before, err := windows.GetPriorityClass(windows.CurrentProcess())
	assert.Nil(t, err)
	defer func() {
		assert.Nil(t, windows.SetPriorityClass(windows.CurrentProcess(), before))
	}()
	runAheadOfOthers()
	class, err := windows.GetPriorityClass(windows.CurrentProcess())
	assert.Nil(t, err)
	assert.Equal(t, uint32(windows.ABOVE_NORMAL_PRIORITY_CLASS), class)
}
