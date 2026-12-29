package main

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/update"
	"log"
	"os"
	"path/filepath"
)

// useDataFolder keeps the data apart from the program when a data folder is given, and for a Galaxia that was
// installed: its programs are replaced as a whole by each update. Otherwise both are in the working folder.
func useDataFolder(folder string, eventDbPath *string) error {
	if folder == "" {
		installation, _ := update.Find()
		if installation == nil {
			return nil
		}
		folder = installation.Data
	}
	folder, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	model.DataDir = folder
	if *eventDbPath == defaultEventDbPath {
		*eventDbPath = filepath.Join(folder, filepath.Base(defaultEventDbPath))
	} else if !filepath.IsAbs(*eventDbPath) {
		// A name without a whole path is in the data folder too. The working folder may be the programs' own, as for an
		// installed Galaxia, where nothing can be written.
		given := *eventDbPath
		*eventDbPath = filepath.Join(folder, given)
		if _, missing := os.Stat(*eventDbPath); missing != nil {
			if beside, err := filepath.Abs(given); err == nil && beside != *eventDbPath {
				if _, err = os.Stat(beside); err == nil {
					// An older Galaxia took the name from the working folder. Nothing is moved by itself.
					log.Printf("There is a %s in %s, which is not used: the database is now %s. To go on with the "+
						"old one, close Galaxia and move it there.", given, filepath.Dir(beside), *eventDbPath)
				}
			}
		}
		if err = os.MkdirAll(filepath.Dir(*eventDbPath), 0o755); err != nil {
			return err
		}
	}
	// The program's own files are found from the working folder, wherever a shortcut starts it.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(filepath.Dir(exe), "templates")); err == nil {
		return os.Chdir(filepath.Dir(exe))
	}
	return nil
}
