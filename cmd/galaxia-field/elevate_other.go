//go:build !windows

package main

func relaunchElevated() bool {
	return false
}

// onAnotherComputer is only known on Windows, where the app is used.
func onAnotherComputer(folder string) bool {
	return false
}

func showError(title, message string) {}

// askYesNo has no dialog away from Windows, so the start asked for wins.
func askYesNo(title, message string) bool {
	return true
}
