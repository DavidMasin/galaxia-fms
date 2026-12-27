// Package look holds what the pages of all Galaxia's programs share: the colours, sizes and font taken from team
// 5987's logo. They are in the program, as the field network may have no internet.

package look

import (
	"embed"
	"net/http"
	"path"
)

//go:embed tokens.css fonts/rubik.woff2
var files embed.FS

// Paths are the files a program serves for its pages, all from the same folder, because tokens.css asks for the font
// beside itself.
var Paths = []string{"tokens.css", "fonts/rubik.woff2"}

var types = map[string]string{".css": "text/css; charset=utf-8", ".woff2": "font/woff2"}

// Serve answers with one of Paths, and says whether name is one.
func Serve(w http.ResponseWriter, name string) bool {
	data, err := files.ReadFile(name)
	if err != nil {
		return false
	}
	w.Header().Set("Content-Type", types[path.Ext(name)])
	_, _ = w.Write(data)
	return true
}

// Handle serves Paths under a folder such as "/" or "/static/".
func Handle(mux *http.ServeMux, folder string) {
	for _, name := range Paths {
		mux.HandleFunc("GET "+folder+name, func(w http.ResponseWriter, r *http.Request) { Serve(w, name) })
	}
}
