package update

import (
	"path/filepath"
	"strings"
)

// Copy is a program of Galaxia that runs on this computer now.
type Copy struct {
	Id     uint32 // The process.
	Name   string // field, fms or ds
	Folder string
}

// Stranger is a running copy of a program that does not belong to the installation: one that was copied by hand and is
// still started by an old shortcut, say. It has the settings and the matches of its own folder, so whoever starts the
// installed program and gets to see that one would work on the wrong event without a word.
func (installation *Installation) Stranger(name string) *Copy {
	return installation.stranger(name, runningCopies())
}

func (installation *Installation) stranger(name string, running []Copy) *Copy {
	versions := strings.ToLower(filepath.Join(installation.root, versionsFolder)) + string(filepath.Separator)
	for _, one := range running {
		if one.Name == name && !strings.HasPrefix(strings.ToLower(one.Folder), versions) {
			return &one
		}
	}
	return nil
}

// RunningFolders are the folders that programs of Galaxia run from now.
func RunningFolders() []string {
	var folders []string
	for _, one := range runningCopies() {
		folders = append(folders, one.Folder)
	}
	return folders
}

func nameOf(file string) string {
	for name, program := range programs {
		if strings.EqualFold(file, Program(program)) {
			return name
		}
	}
	return ""
}
