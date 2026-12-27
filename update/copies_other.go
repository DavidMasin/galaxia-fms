//go:build !windows

package update

// Away from Windows the programs are not installed, and there is nobody to tell apart.
func runningCopies() []Copy { return nil }

// Close is for Windows.
func (one *Copy) Close() bool { return false }
