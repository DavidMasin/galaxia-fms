package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func zipWith(t *testing.T, names ...string) []byte {
	var file bytes.Buffer
	writer := zip.NewWriter(&file)
	for _, name := range names {
		part, err := writer.Create(name)
		assert.Nil(t, err)
		_, err = part.Write([]byte("content of " + name))
		assert.Nil(t, err)
	}
	assert.Nil(t, writer.Close())
	return file.Bytes()
}

func TestAndroidApp(t *testing.T) {
	web := setupTestWeb(t)
	folder := t.TempDir()
	before := model.DataDir
	model.DataDir = folder
	defer func() { model.DataDir = before }()
	path := filepath.Join(folder, androidAppFile)

	// Without the file the page says what is missing, and a phone is not told where Galaxia lies on its computer.
	page := web.getHttpResponse("/android")
	assert.Equal(t, 200, page.Code)
	assert.Contains(t, page.Body.String(), "not on this computer yet")
	assert.Contains(t, page.Body.String(), androidAppFile)
	assert.NotContains(t, page.Body.String(), folder)
	assert.Equal(t, 404, web.getHttpResponse(androidAppPath).Code)
	own := httptest.NewRequest(http.MethodGet, "/android", nil)
	own.RemoteAddr = "127.0.0.1:5000"
	recorder := httptest.NewRecorder()
	web.newRoutes().ServeHTTP(recorder, own)
	assert.Contains(t, recorder.Body.String(), folder)

	// Neither half a file nor another kind of file is given to a phone.
	app := zipWith(t, "AndroidManifest.xml", "classes.dex")
	for _, wrong := range [][]byte{app[:len(app)/2], []byte("hello"), zipWith(t, "other.txt")} {
		assert.Nil(t, os.WriteFile(path, wrong, 0o644))
		assert.Contains(t, web.getHttpResponse("/android").Body.String(), "not on this computer yet")
		assert.Equal(t, 404, web.getHttpResponse(androidAppPath).Code)
	}

	assert.Nil(t, os.WriteFile(path, app, 0o644))
	hash := sha256.Sum256(app)
	page = web.getHttpResponse("/android")
	assert.Contains(t, page.Body.String(), hex.EncodeToString(hash[:]))
	assert.Contains(t, page.Body.String(), `/android"></div>`)
	file := web.getHttpResponse(androidAppPath)
	assert.Equal(t, 200, file.Code)
	assert.Equal(t, app, file.Body.Bytes())
	assert.Equal(t, "application/vnd.android.package-archive", file.Header().Get("Content-Type"))

	// A new file is noticed by itself.
	newer := zipWith(t, "AndroidManifest.xml", "classes.dex", "classes2.dex")
	assert.Nil(t, os.WriteFile(path, newer, 0o644))
	hash = sha256.Sum256(newer)
	assert.Contains(t, web.getHttpResponse("/android").Body.String(), hex.EncodeToString(hash[:]))
}

func TestAndroidAppDoesNotHoldTheArenaUp(t *testing.T) {
	web := setupTestWeb(t)
	before := model.DataDir
	model.DataDir = t.TempDir()
	defer func() { model.DataDir = before }()
	assert.Nil(t, os.WriteFile(androidAppPlace(), zipWith(t, "AndroidManifest.xml"), 0o644))
	// The file is given out while something else has the arena.
	web.arena.Do(func() {
		assert.Equal(t, 200, web.getHttpResponse(androidAppPath).Code)
	})
}
