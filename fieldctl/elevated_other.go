//go:build !windows

package fieldctl

// elevated is only asked on Windows.
func elevated() bool { return true }
