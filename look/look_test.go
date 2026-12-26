package look

import (
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"regexp"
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
