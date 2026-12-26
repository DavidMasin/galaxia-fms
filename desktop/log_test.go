package desktop

import (
	"github.com/stretchr/testify/assert"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Without a console, writing to standard error fails. The log file must still get the log, and the reason of a crash.
func TestTheLogFileGetsTheLogAndACrashWithoutAConsole(t *testing.T) {
	const pathVariable = "GALAXIA_TEST_LOG"
	if path := os.Getenv(pathVariable); path != "" {
		// The command below gives this process no standard error, so only the file can hold the crash.
		stderr, err := os.Open(os.DevNull)
		assert.Nil(t, err)
		stderr.Close()
		os.Stderr = stderr
		StartLog(path)
		log.Printf("the app is starting")
		go func() { panic("the reason it crashed") }()
		select {}
	}
	path := filepath.Join(t.TempDir(), "app.log")
	command := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	command.Env = append(os.Environ(), pathVariable+"="+path)
	assert.NotNil(t, command.Run())
	written, err := os.ReadFile(path)
	assert.Nil(t, err)
	assert.Contains(t, string(written), "the app is starting")
	assert.Contains(t, string(written), "the reason it crashed")
}
