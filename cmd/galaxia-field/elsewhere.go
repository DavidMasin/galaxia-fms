package main

import (
	"log"
	"path/filepath"
	"strings"
)

// mayRunFrom asks before the app runs on settings which are in another computer's shared folder. Opened there by
// mistake, on the driver station computer say, it would be a second field app for one field: both would answer the
// driver station apps, set the switch and the radios, and write over each other's settings. Without a window there is
// nobody to ask, so it only says so in the log.
func mayRunFrom(profilePath string, ask bool) bool {
	folder, err := filepath.Abs(filepath.Dir(profilePath))
	if err != nil || !onAnotherComputer(folder) {
		return true
	}
	log.Printf("The settings are in a folder of another computer: %s", folder)
	return !ask || askYesNo("This folder is on another computer", "Galaxia Field was opened from\n"+folder+
		"\n\nThat is a shared folder of another computer. If the field runs from that computer, open Galaxia Field "+
		"there and press No here: two of them would change the field and its settings against each other."+
		"\n\nRun the field from this computer?")
}

// networkPath says whether a Windows path names another computer's share, such as \\10.0.100.5\Galaxia.
func networkPath(path string) bool {
	path = strings.ReplaceAll(path, "/", `\`)
	if strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) {
		return strings.HasPrefix(strings.ToUpper(path[4:]), `UNC\`)
	}
	return strings.HasPrefix(path, `\\`)
}
