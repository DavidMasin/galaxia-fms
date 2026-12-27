package main

import (
	"github.com/DavidMasin/galaxia-fms/update"
	"os"
	"path/filepath"
	"slices"
)

// firewallRule is the name of the rules that let the field's computers, phones and devices reach the installed programs.
const firewallRule = "Galaxia (installed programs)"

// listeners are the programs of the field computer that others connect to. Windows' firewall knows a program by its path,
// and each version has its own: without a rule Windows would ask after every update, on a screen nobody may be looking at,
// and until somebody answers no driver station gets in.
var listeners = []string{"galaxia-fms", "galaxia-field"}

// listeningPrograms are the paths to let through for the versions that are on the computer, and extra.
func listeningPrograms(installation *update.Installation, extra string) []string {
	var paths []string
	for _, version := range []string{installation.Current, installation.Previous, extra} {
		for _, name := range listeners {
			path := filepath.Join(installation.VersionFolder(version), update.Program(name))
			if _, err := os.Stat(path); err == nil && version != "" && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
	}
	return paths
}
