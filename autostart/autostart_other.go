//go:build !windows

package autostart

import "errors"

// Set lets the command line run at each sign-in, under a name that people see in Windows' settings.
func Set(string, string) error { return errors.ErrUnsupported }

// Remove takes it away again.
func Remove(string) error { return errors.ErrUnsupported }

// IsSet says whether something starts under a name.
func IsSet(string) bool { return false }

// Detached starts a program that goes on without a window when this one ends.
func Detached(string, ...string) error { return errors.ErrUnsupported }
