//go:build !windows

package main

func relaunchElevated() bool {
	return false
}

func showError(title, message string) {}
