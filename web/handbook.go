// The page with the handbook for a field evening: docs/handbook.md, which is part of the program, so that it opens
// without internet.

package web

import (
	"bytes"
	"github.com/DavidMasin/galaxia-fms/docs"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
)

// guidesUrl is the documentation site, built from docs/, with the other guides, which the program does not carry.
const guidesUrl = "https://galaxia5987.github.io/galaxia-fms/"

// localLink is a link or picture of the handbook that is relative to docs/.
var localLink = regexp.MustCompile(`(href|src)="([^"#:]+)(#[^"]*)?"`)

// handbookHtml is the handbook as HTML. It comes with the program and not from a person, so it needs no cleaning.
var handbookHtml = sync.OnceValues(func() (string, error) {
	source, err := docs.Handbook.ReadFile("handbook.md")
	if err != nil {
		return "", err
	}
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.Table), goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	var page bytes.Buffer
	if err = markdown.Convert(source, &page); err != nil {
		return "", err
	}
	return localLink.ReplaceAllStringFunc(page.String(), handbookLink), nil
})

// handbookLink points a picture to the program's own copy, and a link to another guide to where that guide is.
func handbookLink(link string) string {
	parts := localLink.FindStringSubmatch(link)
	if picture, found := strings.CutPrefix(parts[2], "images/handbook/"); found && parts[1] == "src" {
		return `src="/handbook/images/` + picture + `"`
	}
	return parts[1] + `="` + guidesUrl + guidePage(parts[2]) + parts[3] + `" target="_blank" rel="noopener"`
}

// guidePage is the address on the documentation site of a file in docs/: practice.md is practice/, and run/index.md is
// run/. Every other file has its own name there.
func guidePage(file string) string {
	page, found := strings.CutSuffix(file, ".md")
	if !found {
		return file
	}
	if page = strings.TrimSuffix("/"+page, "/index"); page == "" {
		return ""
	}
	return page[1:] + "/"
}

// handbookHandler shows the handbook. It needs no login: it says nothing about this field.
func (web *Web) handbookHandler(w http.ResponseWriter, r *http.Request) {
	page, err := handbookHtml()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	template, err := web.parseFiles("templates/handbook.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		Handbook string
	}{web.arena.EventSettings, page}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// handbookImageHandler serves the handbook's pictures.
func (web *Web) handbookImageHandler(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, docs.Handbook, path.Join("images/handbook", r.PathValue("name")))
}
