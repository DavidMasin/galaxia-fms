package web

import (
	"github.com/DavidMasin/galaxia-fms/docs"
	"github.com/stretchr/testify/assert"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestHandbook(t *testing.T) {
	web := setupTestWeb(t)
	recorder := web.getHttpResponse("/handbook")
	assert.Equal(t, 200, recorder.Code)
	page := recorder.Body.String()
	assert.Contains(t, page, "<h1 id=\"handbook-for-a-field-evening\">")

	// Every picture is in the program, and every link leads somewhere: to a heading, or to a guide that exists.
	pictures := regexp.MustCompile(`src="(/handbook/images/[^"]+)"`).FindAllStringSubmatch(page, -1)
	assert.NotEmpty(t, pictures)
	for _, picture := range pictures {
		recorder = web.getHttpResponse(picture[1])
		assert.Equal(t, 200, recorder.Code, picture[1])
		assert.Equal(t, "image/jpeg", recorder.Header().Get("Content-Type"), picture[1])
	}
	assert.Equal(t, 404, web.getHttpResponse("/handbook/images/none.jpg").Code)
	headings := regexp.MustCompile(`href="#([^"]+)"`).FindAllStringSubmatch(page, -1)
	assert.NotEmpty(t, headings)
	for _, heading := range headings {
		assert.Contains(t, page, `id="`+heading[1]+`"`)
	}
	source, err := docs.Handbook.ReadFile("handbook.md")
	assert.Nil(t, err)
	for _, guide := range regexp.MustCompile(`]\(([a-z/-]+\.md)`).FindAllStringSubmatch(string(source), -1) {
		_, err = os.Stat(filepath.Join("..", "docs", guide[1]))
		assert.Nil(t, err, guide[1])
		assert.Contains(t, page, `href="`+guidesUrl+guidePage(guide[1]))
	}
}

// The address of the documentation site stands in mkdocs.yml, which the program does not carry.
func TestGuidesUrl(t *testing.T) {
	settings, err := os.ReadFile(filepath.Join("..", "mkdocs.yml"))
	assert.Nil(t, err)
	assert.Contains(t, string(settings), "\nsite_url: "+guidesUrl+"\n")
}

func TestGuidePage(t *testing.T) {
	assert.Equal(t, "practice/", guidePage("practice.md"))
	assert.Equal(t, "help/glossary/", guidePage("help/glossary.md"))
	assert.Equal(t, "help/", guidePage("help/index.md"))
	assert.Equal(t, "", guidePage("index.md"))
	assert.Equal(t, "openapi.yaml", guidePage("openapi.yaml"))
}
