package desktop

import (
	"io"
	"log"
	"os"
	"runtime/debug"
)

// StartLog writes the log to a file as well, and what Go says when the app crashes. The apps are built without a
// console on Windows, so what goes only to the standard error stream is lost there.
func StartLog(path string) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	// The file comes first: without a console every write to standard error fails, and MultiWriter stops at the
	// first writer that fails.
	log.SetOutput(io.MultiWriter(file, os.Stderr))
	_ = debug.SetCrashOutput(file, debug.CrashOptions{})
}
