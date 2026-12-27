//go:build !windows

package secrets

// SharedAs returns the name a file's folder is shared as on the network, or "". It is only known on Windows, where the
// field app shares Galaxia's folder.
func SharedAs(path string) string {
	return ""
}
