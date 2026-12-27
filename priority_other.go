//go:build !windows

package main

// runAheadOfOthers does nothing here: only on Windows may a program without special rights ask for this.
func runAheadOfOthers() {}
