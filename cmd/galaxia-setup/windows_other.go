//go:build !windows

package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"os"
	"path/filepath"
)

// Away from Windows the programs can be installed into a folder, to try the whole thing; nothing is set up around it.

func defaultFolders(kind update.Kind) (root, data string) {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "galaxia", string(kind)), filepath.Join(home, "galaxia", string(kind)+"-data")
}

func currentUser() string { return "" }

func validUser(string) bool { return true }

func asAdministrator([]string) (bool, error) { return false, nil }

func protect(string, string) error { return nil }

func settleWindows(*update.Installation, string, bool) error { return nil }

func unsettleWindows(*update.Installation) error { return nil }

func removeSelf(root string) { _ = os.RemoveAll(root) }

func openFirewall(*update.Installation, string) error { return nil }

func showMessage(title, text string, _ bool) { fmt.Fprintln(os.Stderr, title+": "+text) }

func ask(string, string) bool { return true }

func tidyFirewall(installation *update.Installation) {}
