package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/storage/pretends3"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testKeyID  = "KEYIDKEYIDKEYID"
	testSecret = "very/secret+word"
	film       = "galaxia/2026-12-29/201501-enable/stands.mp4"
)

var background = context.Background()

func TestMain(m *testing.M) {
	partSize = 64 << 10
	retryWait = time.Millisecond
	os.Exit(m.Run())
}

// bucket is a pretend bucket with a store on its folder "team".
type bucket struct {
	*pretends3.Server
	url    string
	config Config
}

func newBucket(t *testing.T) *bucket {
	server := pretends3.New("films", testKeyID, testSecret)
	server.MinPart = partSize
	web := httptest.NewServer(server)
	t.Cleanup(web.Close)
	return &bucket{server, web.URL, Config{Kind: KindS3, Endpoint: web.URL, Bucket: "films", Root: "team",
		State: filepath.Join(t.TempDir(), "state"), Credentials: Credentials{testKeyID, testSecret}}}
}

func open(t *testing.T, config Config) *store {
	made, err := New(config)
	require.Nil(t, err)
	return made.(*store)
}

func writeFile(t *testing.T, size int) (string, []byte) {
	data := make([]byte, size)
	rand.New(rand.NewSource(int64(size))).Read(data)
	path := filepath.Join(t.TempDir(), "film.mp4")
	require.Nil(t, os.WriteFile(path, data, 0o644))
	return path, data
}

func readAll(t *testing.T, store Store, path string) []byte {
	body, err := store.Open(background, path)
	require.Nil(t, err)
	defer body.Close()
	data, err := io.ReadAll(body)
	require.Nil(t, err)
	return data
}

func notes(t *testing.T, config Config) []os.DirEntry {
	entries, _ := os.ReadDir(config.State)
	return entries
}

// eachKind runs a test on both kinds of storage. foreign puts a file there as another program would.
func eachKind(t *testing.T, test func(t *testing.T, config Config, foreign func(path, text string))) {
	t.Run("s3", func(t *testing.T) {
		bucket := newBucket(t)
		test(t, bucket.config, func(path, text string) { bucket.Set("team/"+path, []byte(text)) })
	})
	t.Run("folder", func(t *testing.T) {
		config := Config{Kind: KindFolder, Folder: t.TempDir(), State: filepath.Join(t.TempDir(), "state")}
		test(t, config, func(path, text string) {
			file := filepath.Join(config.Folder, filepath.FromSlash(path))
			require.Nil(t, os.MkdirAll(filepath.Dir(file), 0o755))
			require.Nil(t, os.WriteFile(file, []byte(text), 0o644))
		})
	})
}

func TestPutStatOpenListRemove(t *testing.T) {
	for _, size := range []int{0, 10, 64 << 10, 64<<10 + 1, 200 << 10} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
				foreign("2027/CAPH/Q1/רובוט 1&2.wpilog", "a log of the team")
				foreign(".doglog/api-key", "\ufeffdl_key\r\n")
				store := open(t, config)
				file, data := writeFile(t, size)
				var last int64 = -1
				info, err := store.Put(background, film, file, func(done, total int64) {
					assert.GreaterOrEqual(t, done, last)
					last = done
					assert.Equal(t, int64(size), total)
				})
				require.Nil(t, err)
				assert.Equal(t, int64(size), last)
				assert.True(t, info.Ours)
				assert.Equal(t, int64(size), info.Size)
				assert.Empty(t, notes(t, config))
				assert.True(t, bytes.Equal(data, readAll(t, store, film)))

				all, err := store.List(background, "")
				require.Nil(t, err)
				paths := map[string]int64{}
				for _, info := range all {
					paths[info.Path] = info.Size
				}
				assert.Equal(t, map[string]int64{film: int64(size), "2027/CAPH/Q1/רובוט 1&2.wpilog": 17}, paths)
				some, err := store.List(background, "galaxia/2026-12-29")
				assert.Nil(t, err)
				assert.Len(t, some, 1)
				none, err := store.List(background, "galaxia/2026")
				assert.Nil(t, err)
				assert.Empty(t, none)

				key, err := store.Key(background)
				assert.Nil(t, err)
				assert.Equal(t, "dl_key", key)
				assert.Equal(t, "a log of the team", string(readAll(t, store, "2027/CAPH/Q1/רובוט 1&2.wpilog")))

				assert.Nil(t, store.Remove(background, film))
				assert.Nil(t, store.Remove(background, film))
				_, err = store.Stat(background, film)
				assert.ErrorIs(t, err, ErrNotFound)
				_, err = store.Open(background, film)
				assert.ErrorIs(t, err, ErrNotFound)
			})
		})
	}
}

func TestLeavesFilesOfOthersAlone(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		foreign("galaxia/theirs.mp4", "theirs")
		store := open(t, config)
		file, _ := writeFile(t, 100)
		_, err := store.Put(background, "galaxia/theirs.mp4", file, nil)
		assert.ErrorIs(t, err, ErrNotOurs)
		assert.ErrorIs(t, store.Remove(background, "galaxia/theirs.mp4"), ErrNotOurs)
		info, err := store.Stat(background, "galaxia/theirs.mp4")
		assert.Nil(t, err)
		assert.False(t, info.Ours)

		// Ours, until somebody writes over it.
		_, err = store.Put(background, "galaxia/ours.mp4", file, nil)
		assert.Nil(t, err)
		foreign("galaxia/ours.mp4", "theirs now")
		assert.ErrorIs(t, store.Remove(background, "galaxia/ours.mp4"), ErrNotOurs)
		assert.Equal(t, "theirs now", string(readAll(t, store, "galaxia/ours.mp4")))

		for _, path := range []string{".doglog/api-key", ".DOGLOG/api-key", ".galaxia/files/x", "../films2/x", "a/../../x",
			"/x", "a//b", "a/", "", ".", "..", `a\b`, "C:/x", "a/b.", "a/b ", "nul.mp4", "a/COM1", "a\nb", "é.mp4",
			strings.Repeat("a", 101), strings.Repeat("abc/", 200) + "x"} {
			_, err = store.Put(background, path, file, nil)
			assert.ErrorIs(t, err, ErrBadPath, path)
			assert.ErrorIs(t, store.Remove(background, path), ErrBadPath, path)
		}
		for _, path := range []string{".doglog/api-key", ".galaxia/files", "../films2/x", "/x", "a/../../x", "a//b", ""} {
			_, err = store.Open(background, path)
			assert.ErrorIs(t, err, ErrBadPath, path)
			_, err = store.Stat(background, path)
			assert.ErrorIs(t, err, ErrBadPath, path)
		}
	})
}

func TestStaysInItsRoot(t *testing.T) {
	bucket := newBucket(t)
	for _, key := range []string{"team2/a.mp4", "other.mp4", ".doglog/api-key", "team/b.mp4"} {
		bucket.Set(key, []byte("x"))
	}
	store := open(t, bucket.config)
	all, err := store.List(background, "")
	assert.Nil(t, err)
	assert.Len(t, all, 1)
	assert.Equal(t, "b.mp4", all[0].Path)
	_, err = store.Key(background)
	assert.ErrorIs(t, err, ErrNoKey)

	if runtime.GOOS == "windows" {
		return
	}
	outside, inside := t.TempDir(), t.TempDir()
	require.Nil(t, os.WriteFile(filepath.Join(outside, "a.mp4"), []byte("x"), 0o644))
	require.Nil(t, os.Symlink(outside, filepath.Join(inside, "galaxia")))
	folder := open(t, Config{Kind: KindFolder, Folder: inside, State: t.TempDir()})
	_, err = folder.Open(background, "galaxia/a.mp4")
	assert.NotNil(t, err)
	file, _ := writeFile(t, 10)
	_, err = folder.Put(background, "galaxia/b.mp4", file, nil)
	assert.NotNil(t, err)
	entries, _ := os.ReadDir(outside)
	assert.Len(t, entries, 1)
}

// errStop is how a test ends an upload in the middle, as a restart would.
var errStop = errors.New("stop")

// putUntil ends an upload when so much is up.
func putUntil(store Store, path, file string, stopAt int64) error {
	ctx, stop := context.WithCancelCause(background)
	_, err := store.Put(ctx, path, file, func(done, total int64) {
		if done >= stopAt {
			stop(errStop)
		}
	})
	return err
}

func TestGoesOnAfterARestart(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		file, data := writeFile(t, 10*int(partSize)-5)
		assert.NotNil(t, putUntil(open(t, config), film, file, 4*partSize))
		assert.Len(t, notes(t, config), 1)
		_, err := open(t, config).Stat(background, film)
		assert.ErrorIs(t, err, ErrNotFound)

		first := int64(-1)
		_, err = open(t, config).Put(background, film, file, func(done, total int64) {
			if first < 0 {
				first = done
			}
		})
		assert.Nil(t, err)
		assert.Equal(t, 4*partSize, first)
		assert.True(t, bytes.Equal(data, readAll(t, open(t, config), film)))
		assert.Empty(t, notes(t, config))
		left, err := open(t, config).uploads(background, film)
		assert.Nil(t, err)
		assert.Empty(t, left)
	})
}

func TestAnotherFileAtThePath(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		file, _ := writeFile(t, 5*int(partSize))
		store := open(t, config)
		assert.NotNil(t, putUntil(store, film, file, 2*partSize))
		// The film was made anew meanwhile.
		data := bytes.Repeat([]byte("new "), int(partSize))
		require.Nil(t, os.WriteFile(file, data, 0o644))
		_, err := store.Put(background, film, file, nil)
		assert.Nil(t, err)
		assert.True(t, bytes.Equal(data, readAll(t, store, film)))
		left, _ := store.uploads(background, film)
		assert.Empty(t, left)
		// And once more, small, over the finished one.
		require.Nil(t, os.WriteFile(file, []byte("small"), 0o644))
		_, err = store.Put(background, film, file, nil)
		assert.Nil(t, err)
		assert.Equal(t, "small", string(readAll(t, store, film)))
	})
}

func TestFileChangesOrGoesDuringTheUpload(t *testing.T) {
	for name, change := range map[string]func(file string) error{
		"changes": func(file string) error { return os.WriteFile(file, []byte("other"), 0o644) },
		"goes":    os.Remove,
	} {
		if name == "goes" && runtime.GOOS == "windows" {
			continue // An open file cannot be deleted there.
		}
		t.Run(name, func(t *testing.T) {
			eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
				file, _ := writeFile(t, 5*int(partSize))
				store := open(t, config)
				_, err := store.Put(background, film, file, func(done, total int64) {
					if done == 2*partSize {
						assert.Nil(t, change(file))
					}
				})
				assert.ErrorIs(t, err, ErrChanged)
				assert.Empty(t, notes(t, config))
				left, _ := store.uploads(background, film)
				assert.Empty(t, left)
			})
		})
	}
}

func TestGivenUpUploadsLeaveNothing(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		file, _ := writeFile(t, 5*int(partSize))
		store := open(t, config)
		assert.NotNil(t, putUntil(store, "a.mp4", file, partSize))
		assert.NotNil(t, putUntil(store, "b.mp4", file, partSize))
		assert.NotNil(t, putUntil(store, "c.mp4", file, partSize))
		assert.Nil(t, store.Tidy(background, time.Hour, func(string) bool { return false }))
		assert.Len(t, notes(t, config), 3)
		assert.Nil(t, store.Tidy(background, 0, func(path string) bool { return path != "a.mp4" }))
		assert.Len(t, notes(t, config), 2)
		assert.Nil(t, store.Remove(background, "b.mp4"))
		// The film was deleted before it was up.
		require.Nil(t, os.Remove(file))
		_, err := store.Put(background, "c.mp4", file, nil)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.Empty(t, notes(t, config))
		for _, path := range []string{"a.mp4", "b.mp4", "c.mp4"} {
			left, err := store.uploads(background, path)
			assert.Nil(t, err)
			assert.Empty(t, left)
		}
	})
}

func TestStartWhoseAnswerWasLost(t *testing.T) {
	bucket := newBucket(t)
	// An upload of somebody else to the same path, which must stay.
	theirs, err := open(t, bucket.config).start(background, film, "")
	require.Nil(t, err)
	var once atomic.Bool
	bucket.Fail = func(r *http.Request) pretends3.Fault {
		if r.Method == http.MethodPost && r.URL.Query().Has("uploads") && !once.Swap(true) {
			return pretends3.Fault{Status: 500, Code: "InternalError", After: true}
		}
		return pretends3.Fault{}
	}
	file, data := writeFile(t, 3*int(partSize))
	_, err = open(t, bucket.config).Put(background, film, file, nil)
	assert.True(t, Temporary(err))
	assert.Len(t, bucket.Unfinished(), 2)
	_, err = open(t, bucket.config).Put(background, film, file, nil)
	assert.Nil(t, err)
	assert.True(t, bytes.Equal(data, bucket.Get("team/"+film).Data))
	left, _ := open(t, bucket.config).uploads(background, film)
	assert.Equal(t, []string{theirs}, left)
}

// Every request fails once in each way, and everything arrives all the same.
func TestBadLine(t *testing.T) {
	for name, fault := range map[string]pretends3.Fault{
		"500": {Status: 500, Code: "InternalError"}, "answer lost": {Status: 503, Code: "SlowDown", After: true},
		"cut": {Cut: 1000}, "429": {Status: 429}, "a proxy's page": {Status: 502, Code: "<html>"},
	} {
		t.Run(name, func(t *testing.T) {
			bucket := newBucket(t)
			var mutex sync.Mutex
			failed := map[string]bool{}
			bucket.Fail = func(r *http.Request) pretends3.Fault {
				mutex.Lock()
				defer mutex.Unlock()
				what := r.Method + r.URL.Query().Get("partNumber") + fmt.Sprint(r.URL.Query().Has("uploads"))
				if failed[what] || fault.Cut > 0 && r.ContentLength < fault.Cut {
					return pretends3.Fault{}
				}
				failed[what] = true
				return fault
			}
			store := open(t, bucket.config)
			file, data := writeFile(t, 6*int(partSize)+7)
			var err error
			for try := 0; try < 3; try++ {
				if _, err = store.Put(background, film, file, nil); err == nil {
					break
				}
				assert.True(t, Temporary(err), err)
			}
			assert.Nil(t, err)
			assert.True(t, bytes.Equal(data, bucket.Get("team/"+film).Data))
			assert.Empty(t, bucket.Unfinished())
			assert.Empty(t, notes(t, bucket.config))
		})
	}
}

func TestFinishedButNotHeardOf(t *testing.T) {
	bucket := newBucket(t)
	file, _ := writeFile(t, 3*int(partSize))
	bucket.Fail = func(r *http.Request) pretends3.Fault {
		if r.Method == http.MethodPost && r.URL.Query().Has("uploadId") {
			return pretends3.Fault{Status: 500, After: true}
		}
		if r.Method == http.MethodHead && bucket.Get("team/"+film) != nil {
			return pretends3.Fault{Status: 500}
		}
		return pretends3.Fault{}
	}
	_, err := open(t, bucket.config).Put(background, film, file, nil)
	assert.True(t, Temporary(err))
	assert.Len(t, notes(t, bucket.config), 1)
	puts := 0
	bucket.Fail = nil
	bucket.Seen = func(method, _ string) {
		if method == http.MethodPut {
			puts++
		}
	}
	_, err = open(t, bucket.config).Put(background, film, file, nil)
	assert.Nil(t, err)
	_, err = open(t, bucket.config).Put(background, film, file, nil)
	assert.Nil(t, err)
	assert.Zero(t, puts)
	assert.Empty(t, notes(t, bucket.config))
}

func TestStorageThrewTheUploadAway(t *testing.T) {
	bucket := newBucket(t)
	file, data := writeFile(t, 5*int(partSize))
	assert.NotNil(t, putUntil(open(t, bucket.config), film, file, 3*partSize))
	bucket.ForgetUploads()
	_, err := open(t, bucket.config).Put(background, film, file, nil)
	assert.Nil(t, err)
	assert.True(t, bytes.Equal(data, bucket.Get("team/"+film).Data))
}

func TestDamagedInTheStorage(t *testing.T) {
	for _, otherSums := range []bool{false, true} {
		bucket := newBucket(t)
		bucket.OtherSums = otherSums
		store := open(t, bucket.config)
		file, data := writeFile(t, 5*int(partSize))
		var damage atomic.Bool
		damage.Store(true)
		bucket.Fail = func(r *http.Request) pretends3.Fault {
			if r.Method == http.MethodHead && damage.Load() {
				if object := bucket.Get("team/" + film); object != nil {
					damage.Store(false)
					object.Data = append([]byte{}, object.Data...)
					object.Data[3*partSize+1] ^= 1
					object.ETag = "another"
				}
			}
			return pretends3.Fault{}
		}
		_, err := store.Put(background, film, file, nil)
		assert.True(t, Temporary(err))
		assert.ErrorIs(t, err, errDamaged)
		assert.Nil(t, bucket.Get("team/"+film))
		// A server whose checksums mean nothing to us is believed after reading the file back.
		_, err = store.Put(background, film, file, nil)
		assert.Nil(t, err)
		assert.True(t, bytes.Equal(data, bucket.Get("team/"+film).Data))
	}
}

func TestDamagedInTheFolder(t *testing.T) {
	config := Config{Kind: KindFolder, Folder: t.TempDir(), State: filepath.Join(t.TempDir(), "state")}
	file, data := writeFile(t, 5*int(partSize))
	assert.NotNil(t, putUntil(open(t, config), film, file, 4*partSize))
	ids, _ := open(t, config).uploads(background, film)
	require.Len(t, ids, 1)
	unfinished := filepath.Join(config.Folder, ".galaxia", "uploads", ids[0])
	// A power cut lost the end of what was written.
	require.Nil(t, os.Truncate(unfinished, 2*partSize+10))
	first := int64(-1)
	_, err := open(t, config).Put(background, film, file, func(done, _ int64) {
		if first < 0 {
			first = done
		}
	})
	assert.Nil(t, err)
	assert.Equal(t, 2*partSize, first)
	assert.True(t, bytes.Equal(data, readAll(t, open(t, config), film)))

	gone := open(t, Config{Kind: KindFolder, Folder: filepath.Join(config.Folder, "unplugged"), State: config.State})
	_, err = gone.Put(background, film, file, nil)
	assert.True(t, Temporary(err))
	assert.NoDirExists(t, filepath.Join(config.Folder, "unplugged"))
}

func TestManyFilesAndParts(t *testing.T) {
	bucket := newBucket(t)
	bucket.PageSize = 3
	for i := range 10 {
		bucket.Set(fmt.Sprintf("team/a b+c/%d.mp4", i), []byte("x"))
	}
	store := open(t, bucket.config)
	all, err := store.List(background, "")
	assert.Nil(t, err)
	assert.Len(t, all, 10)
	assert.Equal(t, "a b+c/0.mp4", all[0].Path)
	for range 7 {
		_, err = store.start(background, film, "")
		assert.Nil(t, err)
	}
	ids, err := store.uploads(background, film)
	assert.Nil(t, err)
	assert.Len(t, ids, 7)
	file, _ := writeFile(t, 9*int(partSize))
	assert.NotNil(t, putUntil(store, "x.mp4", file, 8*partSize))
	first := int64(-1)
	_, err = store.Put(background, "x.mp4", file, func(done, _ int64) {
		if first < 0 {
			first = done
		}
	})
	assert.Nil(t, err)
	assert.Equal(t, 8*partSize, first)
}

func TestWrongClock(t *testing.T) {
	bucket := newBucket(t)
	bucket.Now = func() time.Time { return time.Now().Add(-20 * time.Minute) }
	file, _ := writeFile(t, 10)
	_, err := open(t, bucket.config).Put(background, film, file, nil)
	assert.Nil(t, err)
	assert.ErrorContains(t, (&s3{}).meaning("GET", "", 403, s3Error{Code: "RequestTimeTooSkewed"}), "clock is wrong")
}

func TestRefusalsSayNothingSecret(t *testing.T) {
	bucket := newBucket(t)
	file, _ := writeFile(t, 3*int(partSize))
	silent := func(err error, config Config) {
		t.Helper()
		require.NotNil(t, err)
		for _, text := range []string{err.Error(), fmt.Sprintf("%+v %#v", err, err), fmt.Sprintf("%+v %#v", config, config)} {
			assert.NotContains(t, text, testSecret)
			assert.NotContains(t, text, testKeyID)
			assert.NotContains(t, text, "Signature=")
		}
	}
	assert.NotNil(t, putUntil(open(t, bucket.config), film, file, partSize))
	for _, entry := range notes(t, bucket.config) {
		data, _ := os.ReadFile(filepath.Join(bucket.config.State, entry.Name()))
		assert.NotContains(t, string(data), testSecret)
		assert.NotContains(t, string(data), testKeyID)
	}
	data, err := json.Marshal(bucket.config.Credentials)
	assert.Nil(t, err)
	assert.Equal(t, "{}", string(data))

	wrong := bucket.config
	wrong.Credentials.SecretAccessKey = testSecret + "x"
	_, err = open(t, wrong).Put(background, film, file, nil)
	assert.ErrorIs(t, err, ErrRefused)
	silent(err, wrong)
	_, err = open(t, wrong).List(background, "")
	assert.ErrorIs(t, err, ErrRefused)
	silent(err, wrong)

	missing := bucket.config
	missing.Bucket = "flims"
	_, err = open(t, missing).List(background, "")
	assert.ErrorContains(t, err, `no bucket called "flims"`)
	silent(err, missing)
	_, err = open(t, missing).Put(background, film, file, nil)
	assert.NotErrorIs(t, err, ErrNotFound)
	silent(err, missing)

	closed := bucket.config
	closed.Endpoint = "http://127.0.0.1:1"
	_, err = open(t, closed).List(background, "")
	assert.True(t, Temporary(err))
	silent(err, closed)

	// Nothing follows an answer to another address.
	asked := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer elsewhere.Close()
	redirect := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()
	moved := bucket.config
	moved.Endpoint = redirect.URL
	_, err = open(t, moved).Put(background, film, file, nil)
	silent(err, moved)
	assert.False(t, asked)
}

func TestAddressesThatAreRefused(t *testing.T) {
	good := Config{Kind: KindS3, Bucket: "films", Credentials: Credentials{testKeyID, testSecret}}
	for address, fine := range map[string]bool{
		"https://abc.r2.cloudflarestorage.com": true, "https://abc.r2.cloudflarestorage.com/": true,
		"http://127.0.0.1:9000": true, "http://localhost:9000": true, "http://10.0.100.5:9000": false,
		"http://nas:9000": false, "": false, "abc.r2.cloudflarestorage.com": false, "ftp://abc": false,
		"https://abc.r2.cloudflarestorage.com/films": false, "https://key:secret@abc": false, "https://abc?x=1": false,
	} {
		config := good
		config.Endpoint = address
		store, err := New(config)
		assert.Equal(t, fine, err == nil, address)
		if strings.Contains(address, "r2") && fine {
			assert.Equal(t, "Cloudflare R2, bucket films", store.Name())
		}
	}
	good.Endpoint, good.AllowHTTP = "http://10.0.100.5:9000", true
	_, err := New(good)
	assert.Nil(t, err)
}

func TestCredentialsBelongToOneBucket(t *testing.T) {
	secrets.Base = t.TempDir()
	defer func() { secrets.Base = "" }()
	const address = "https://abc.r2.cloudflarestorage.com"
	assert.ErrorIs(t, SaveCredentials(address, "films", Credentials{testKeyID, " "}), ErrNoCredentials)
	assert.Nil(t, SaveCredentials(address+"/", "films", Credentials{testKeyID + "\n", " " + testSecret}))
	credentials, err := LoadCredentials(address, "films")
	assert.Nil(t, err)
	assert.True(t, credentials == Credentials{testKeyID, testSecret})
	for _, config := range []Config{{Kind: KindS3, Endpoint: address, Bucket: "other"},
		{Kind: KindS3, Endpoint: "https://elsewhere.example", Bucket: "films"}} {
		_, err = New(config)
		assert.ErrorIs(t, err, ErrNoCredentials)
	}
	_, err = New(Config{Kind: KindS3, Endpoint: address, Bucket: "films"})
	assert.Nil(t, err)
	assert.Nil(t, ForgetCredentials(address, "films"))
	assert.Nil(t, ForgetCredentials(address, "films"))
	_, err = LoadCredentials(address, "films")
	assert.ErrorIs(t, err, ErrNoCredentials)
}

func TestKey(t *testing.T) {
	bucket := newBucket(t)
	store := open(t, bucket.config)
	for text, good := range map[string]bool{"abc": true, "": false, " \n": false, "a b": false, "<html>\n</html>": false,
		strings.Repeat("a", 5000): false} {
		bucket.Set("team/.doglog/api-key", []byte(text))
		key, err := store.Key(background)
		assert.Equal(t, good, err == nil)
		if !good {
			assert.Empty(t, key)
			assert.NotContains(t, err.Error(), "html")
		}
	}
}

func TestCheck(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		store := open(t, config)
		assert.ErrorIs(t, Check(background, store, "galaxia"), ErrNoKey)
		foreign(".doglog/api-key", "key")
		assert.Nil(t, Check(background, store, "galaxia"))
		all, err := store.List(background, "")
		assert.Nil(t, err)
		assert.Empty(t, all)
	})
	bucket := newBucket(t)
	bucket.Fail = func(r *http.Request) pretends3.Fault {
		if r.Method == http.MethodPut {
			return pretends3.Fault{Status: 403, Code: "AccessDenied"}
		}
		return pretends3.Fault{}
	}
	assert.ErrorContains(t, Check(background, open(t, bucket.config), "galaxia"), "can be read, but not written to")
}

func TestLimit(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		store := open(t, config)
		file, data := writeFile(t, 4*int(partSize))
		store.Limit().Set(0)
		done := make(chan error, 1)
		go func() {
			_, err := store.Put(background, film, file, nil)
			done <- err
		}()
		select {
		case err := <-done:
			t.Fatal("went up while it had to stand still", err)
		case <-time.After(200 * time.Millisecond):
		}
		begun := time.Now()
		store.Limit().Set(4 * partSize) // About a second for all of it
		time.Sleep(300 * time.Millisecond)
		select {
		case err := <-done:
			t.Fatal("too fast", err)
		default:
		}
		time.Sleep(200 * time.Millisecond)
		store.Limit().Set(NoLimit)
		assert.Nil(t, <-done)
		assert.Less(t, time.Since(begun), 5*time.Second)
		assert.True(t, bytes.Equal(data, readAll(t, store, film)))

		store.Limit().Set(0)
		ctx, cancel := context.WithTimeout(background, 50*time.Millisecond)
		defer cancel()
		require.Nil(t, os.WriteFile(file, []byte("other"), 0o644))
		_, err := store.Put(ctx, film, file, nil)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func TestPaceIsPutAroundWhatIsSent(t *testing.T) {
	bucket := newBucket(t)
	var paced atomic.Int64
	bucket.config.Pace = func(_ context.Context, body io.Reader) io.Reader {
		return io.TeeReader(body, writerFunc(func(data []byte) { paced.Add(int64(len(data))) }))
	}
	file, _ := writeFile(t, 3*int(partSize))
	_, err := open(t, bucket.config).Put(background, film, file, nil)
	assert.Nil(t, err)
	assert.GreaterOrEqual(t, paced.Load(), 3*partSize)
}

type writerFunc func([]byte)

func (write writerFunc) Write(data []byte) (int, error) {
	write(data)
	return len(data), nil
}

func TestTwoAtOnce(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		store := open(t, config)
		file, data := writeFile(t, 5*int(partSize))
		var all sync.WaitGroup
		for _, path := range []string{film, film, "other.mp4"} {
			all.Go(func() {
				_, err := store.Put(background, path, file, nil)
				assert.Nil(t, err)
			})
		}
		all.Wait()
		assert.True(t, bytes.Equal(data, readAll(t, store, film)))
		assert.Empty(t, notes(t, config))
	})
}

// The example of AWS's documentation, "Signature Calculations for the Authorization Header", GET Object.
func TestSignatureOfAmazonsExample(t *testing.T) {
	request, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	request.Header.Set("Range", "bytes=0-9")
	sign(request, Credentials{"AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}, "us-east-1", emptyPayload,
		time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	assert.Equal(t, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request,"+
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date,"+
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41", request.Header.Get("Authorization"))
}

// Cloudflare speaks HTTP/2, where a request that is cut or held back ends in other ways.
func TestOverHTTP2(t *testing.T) {
	bucket := newBucket(t)
	web := httptest.NewUnstartedServer(bucket.Server)
	web.EnableHTTP2 = true
	web.StartTLS()
	defer web.Close()
	var requests, second atomic.Int64
	bucket.Fail = func(r *http.Request) pretends3.Fault {
		if r.ProtoMajor == 2 {
			second.Add(1)
		}
		if r.Method == http.MethodPut && requests.Add(1)%3 == 2 {
			return pretends3.Fault{Cut: 1000}
		}
		return pretends3.Fault{}
	}
	bucket.config.Endpoint = web.URL
	store := open(t, bucket.config)
	store.target.(*s3).client.Transport = web.Client().Transport
	file, data := writeFile(t, 6*int(partSize)+7)
	store.Limit().Set(20 * partSize)
	_, err := store.Put(background, film, file, nil)
	assert.Nil(t, err)
	assert.True(t, bytes.Equal(data, bucket.Get("team/"+film).Data))
	assert.Positive(t, second.Load())
}

func TestPictureGoesWithItsFilm(t *testing.T) {
	eachKind(t, func(t *testing.T, config Config, foreign func(path, text string)) {
		store := open(t, config)
		file, _ := writeFile(t, 3*int(partSize))
		there := func() string {
			all, err := store.List(background, "")
			require.Nil(t, err)
			paths := []string{}
			for _, info := range all {
				paths = append(paths, info.Path)
			}
			return strings.Join(paths, " ")
		}
		for _, path := range []string{"g/a.mp4", "g/log.wpilog"} {
			_, err := store.Put(background, path, file, nil)
			require.Nil(t, err)
		}
		for _, path := range []string{"g/a.mp4.jpg", "g/a.jpg", "g/a.mp4.jpg.jpg", "g/log.wpilog.jpg", "g/theirs.mp4",
			"g/theirs.mp4.jpg", "g/gone.mp4.jpg"} {
			foreign(path, "theirs")
		}
		const others = "g/a.jpg g/a.mp4.jpg.jpg g/gone.mp4.jpg"
		// The same film again, and films that are not ours or not there, touch no picture.
		_, err := store.Put(background, "g/a.mp4", file, nil)
		assert.Nil(t, err)
		assert.ErrorIs(t, store.Remove(background, "g/theirs.mp4"), ErrNotOurs)
		assert.ErrorIs(t, store.Remove(background, "g/a.mp4.jpg"), ErrNotOurs)
		assert.Nil(t, store.Remove(background, "g/gone.mp4"))
		assert.Contains(t, there(), "g/a.mp4.jpg ")
		assert.Nil(t, store.Remove(background, "g/log.wpilog"))
		assert.Contains(t, there(), "g/log.wpilog.jpg")

		// Another film in its place, and then none.
		require.Nil(t, os.WriteFile(file, []byte("smaller"), 0o644))
		_, err = store.Put(background, "g/a.mp4", file, nil)
		assert.Nil(t, err)
		assert.Equal(t, strings.Replace(others, " g/a.mp4.jpg.jpg", " g/a.mp4 g/a.mp4.jpg.jpg", 1)+
			" g/log.wpilog.jpg g/theirs.mp4 g/theirs.mp4.jpg", there())
		foreign("g/a.mp4.jpg", "theirs")
		assert.Nil(t, store.Remove(background, "g/a.mp4"))
		assert.Equal(t, others+" g/log.wpilog.jpg g/theirs.mp4 g/theirs.mp4.jpg", there())
	})
}
