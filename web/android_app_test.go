package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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

// signedBy puts a block of signatures into the file where Android has it: before the list of contents.
func signedBy(app []byte, who string) []byte {
	end := len(app) - 22
	contents := int(binary.LittleEndian.Uint32(app[end+16:]))
	size := binary.LittleEndian.AppendUint64(nil, uint64(len(who)+24))
	block := slices.Concat(size, []byte(who), size, []byte("APK Sig Block 42"))
	signed := slices.Concat(app[:contents], block, app[contents:])
	binary.LittleEndian.PutUint32(signed[end+len(block)+16:], uint32(contents+len(block)))
	return signed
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

	// An app that is signed with the key of Android's tools says so.
	assert.NotContains(t, page.Body.String(), "This file is for trying")
	assert.Nil(t, os.WriteFile(path, signedBy(app, "CN=Android Debug"), 0o644))
	assert.Contains(t, web.getHttpResponse("/android").Body.String(), "This file is for trying")
	assert.Nil(t, os.WriteFile(path, signedBy(app, "CN=Galaxia, OU=not Android's"), 0o644))
	page = web.getHttpResponse("/android")
	assert.Contains(t, page.Body.String(), "Download the app")
	assert.NotContains(t, page.Body.String(), "This file is for trying")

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
