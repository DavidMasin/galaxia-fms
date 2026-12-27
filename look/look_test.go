package look

import (
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestHandle(t *testing.T) {
	mux := http.NewServeMux()
	Handle(mux, "/static/")
	for name, kind := range map[string]string{"tokens.css": "text/css; charset=utf-8", "fonts/rubik.woff2": "font/woff2"} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest("GET", "/static/"+name, nil))
		assert.Equal(t, http.StatusOK, recorder.Code, name)
		assert.Equal(t, kind, recorder.Header().Get("Content-Type"), name)
		assert.NotEmpty(t, recorder.Body.Bytes(), name)
	}
	assert.False(t, Serve(httptest.NewRecorder(), "look.go"))
}

// The font is asked for by the style sheet, so a file that it names and nobody serves would only show as another font.
func TestStyleSheetNamesOnlyWhatIsServed(t *testing.T) {
	data, err := files.ReadFile("tokens.css")
	assert.NoError(t, err)
	for _, match := range regexp.MustCompile(`url\("([^"]+)"\)`).FindAllStringSubmatch(string(data), -1) {
		assert.Contains(t, Paths, match[1])
	}
}

// values reads each theme's variables, dark first, without the prefix they have in the FMS.
func values(sheet string) []map[string]string {
	sheet = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(sheet, "")
	var themes []map[string]string
	for _, block := range regexp.MustCompile(`(?s):root[^{]*\{(.*?)\}`).FindAllStringSubmatch(sheet, -1) {
		theme := map[string]string{}
		for _, match := range regexp.MustCompile(`--([\w-]+):\s*([^;]+);`).FindAllStringSubmatch(block[1], -1) {
			theme[strings.TrimPrefix(match[1], "gx-")] = match[2]
		}
		themes = append(themes, theme)
	}
	return themes
}

// The FMS has the same colours and sizes in a file of its own, and nothing else would notice when only one is changed.
func TestSameValuesAsTheFms(t *testing.T) {
	fms, err := os.ReadFile("../static/css/tokens.css")
	if os.IsNotExist(err) {
		t.Skip("the FMS's screens do not have the shared look yet")
	}
	assert.NoError(t, err)
	apps, err := files.ReadFile("tokens.css")
	assert.NoError(t, err)
	themes := values(string(apps))
	if assert.Len(t, themes, 2) {
		assert.NotEmpty(t, themes[0])
		assert.NotEmpty(t, themes[1])
	}
	assert.Equal(t, themes, values(string(fms)))
}
