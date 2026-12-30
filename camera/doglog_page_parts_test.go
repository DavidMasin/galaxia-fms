package camera

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/storage/pretends3"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestDoglogWithItsRealParts sets up with the real storage and API code, against a pretend bucket and Cloud.
func TestDoglogWithItsRealParts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	test := newDoglogTest(t)
	bucket := pretends3.New("robot-logs", testKeyID, testSecret)
	cloud := pretend.New()
	const root = "team/"
	bucket.Set(root+".doglog/api-key", []byte(cloud.Key()+"\n"))
	cloud.Exists = func(path string) bool { return bucket.Get(root+path) != nil }
	storageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, PUT")
			return
		}
		bucket.ServeHTTP(w, r)
	}))
	defer storageServer.Close()
	cloudServer := httptest.NewServer(cloud)
	defer cloudServer.Close()
	t.Setenv("GALAXIA_DOGLOG_API", cloudServer.URL)
	test.pretend.server.URL = storageServer.URL
	test.receiver.doglog.parts = nil // Those of the program.

	const more = `, "root": "team"`
	assert.Equal(t, 409, test.save(more).Code, "without a token")
	answer := test.save(more + testToken)
	assert.Equal(t, 200, answer.Code, answer.Body.String())
	state := test.check()
	assert.True(t, state.Check.OK, "%+v", state.Check)
	assert.Equal(t, []string{root + ".doglog/api-key"}, bucket.Objects(), "the test's file is gone")
	assert.Empty(t, cloud.Files(), "and what the Cloud knew of it")
	assert.Empty(t, cloud.Runs())

	failing := func(title string) (text string) {
		start := time.Now()
		state := test.check()
		assert.False(t, state.Check.OK, title)
		assert.Equal(t, []string{}, append([]string{}, cloudPaths(cloud)...), title)
		for _, step := range state.Check.Steps {
			text += fmt.Sprintf("%+v\n", step)
		}
		t.Logf("%s, %s:\n%s", title, time.Since(start).Round(time.Millisecond), text)
		return text
	}
	bucket.Delete(root + ".doglog/api-key")
	failing("no key of DogLog's")
	bucket.Set(root+".doglog/api-key", []byte("an-old-key"))
	failing("a key DogLog refuses")
	bucket.Set(root+".doglog/api-key", []byte(cloud.Key()))
	bucket.SecretAccessKey = strings.Repeat("a", 64)
	failing("a token the bucket refuses")
	bucket.SecretAccessKey = testSecret
	bucket.Fail = func(r *http.Request) pretends3.Fault {
		if r.Method == http.MethodPut || r.Method == http.MethodPost {
			return pretends3.Fault{Status: 403, Code: "AccessDenied"}
		}
		return pretends3.Fault{}
	}
	failing("a token that only reads")
	bucket.Fail = nil
	assert.True(t, test.check().Check.OK)
	assert.Empty(t, cloud.Files())
	for _, secret := range []string{testKeyID, testSecret, cloud.Key()} {
		assert.NotContains(t, test.seen.String(), secret)
	}
}

func cloudPaths(cloud *pretend.Cloud) (paths []string) {
	for _, file := range cloud.Files() {
		path, _ := file["path"].(string)
		paths = append(paths, path)
	}
	return paths
}
