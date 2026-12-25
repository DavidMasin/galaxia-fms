package camera

import (
	"runtime/debug"
	"sync"
)

// Version is the time of the source this program was built from, such as 2026-12-25T23:11:36Z, so that a later one is
// newer. It is empty where the build does not say.
var Version = sync.OnceValue(func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.time" {
			return setting.Value
		}
	}
	return ""
})
