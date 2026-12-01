package fieldctl

import (
	"embed"
	"net/http"
)

//go:embed ui/base.css
var baseCss []byte

// BaseCssHandler serves the look both apps share, at /base.css.
func BaseCssHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(baseCss)
}

var _ embed.FS
