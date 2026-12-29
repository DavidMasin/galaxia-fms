package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"path/filepath"
)

// layeredFiles looks for a file in each folder in turn.
type layeredFiles []http.FileSystem

func (layers layeredFiles) Open(name string) (http.File, error) {
	var file http.File
	var err error
	for _, layer := range layers {
		if file, err = layer.Open(name); err == nil {
			return file, nil
		}
	}
	return nil, err
}

// staticFiles is what /static/ serves: the program's own files and, where the data has a folder of its own, what was
// written or put there (match logs, avatars, sponsor pictures), which comes first.
func staticFiles() http.FileSystem {
	program := http.Dir(filepath.Join(model.BaseDir, "static"))
	if model.DataDir == "" {
		return program
	}
	return layeredFiles{http.Dir(model.DataPath("static")), program}
}
