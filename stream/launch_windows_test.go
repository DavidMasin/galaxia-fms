package stream

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

func TestStartApartLeavesTheJob(t *testing.T) {
	if windows.GetShellWindow() == 0 {
		t.Skip("there is no desktop")
	}
	job, err := windows.CreateJobObject(nil, nil)
	require.NoError(t, err)
	defer windows.CloseHandle(job)
	require.NoError(t, windows.AssignProcessToJobObject(job, windows.CurrentProcess()))
	inJob := func(process windows.Handle) bool {
		var inside int32
		result, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob").Call(uintptr(process),
			uintptr(job), uintptr(unsafe.Pointer(&inside)))
		require.NotZero(t, result, err)
		return inside != 0
	}
	require.True(t, inJob(windows.CurrentProcess()))

	// The program says its own number, as startApart gives none.
	file := filepath.Join(t.TempDir(), "pid.txt")
	script := "$PID | Out-File -Encoding ascii '" + file + "'; Start-Sleep 5"
	require.NoError(t, startApart(exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)))
	var id uint32
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(file)
		id = 0
		for _, digit := range data {
			if digit >= '0' && digit <= '9' {
				id = id*10 + uint32(digit-'0')
			}
		}
		return err == nil && id != 0
	}, 20*time.Second, 100*time.Millisecond)
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, id)
	require.NoError(t, err)
	defer windows.CloseHandle(process)
	assert.False(t, inJob(process))
	assert.NoError(t, windows.TerminateProcess(process, 0))
}
