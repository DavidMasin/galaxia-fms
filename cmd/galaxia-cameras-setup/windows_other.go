//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// The camera program sets itself up on Windows only. Elsewhere this program is for working on its page.

func programsFolder() string { return filepath.Join(os.TempDir(), "galaxia-cameras-setup") }

func (job *Job) strangers() []string { return nil }

func makeShortcuts(*Job, bool) error { return nil }

func openPage(string) error { return nil }

func showMessage(title, text string) { fmt.Fprintln(os.Stderr, title+": "+text) }
