package room

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The film itself is never what goes up, whatever goes wrong with the smaller copy.
func TestBlurredCopyIsWhatLeaves(t *testing.T) {
	ffmpeg, film := makeFilm(t, "2")
	blurred := filepath.Join(filepath.Dir(film.File), "field pc.blurred.mp4")
	// All black, and made to take as much room as a film.
	require.NoError(t, exec.Command(ffmpeg, "-loglevel", "error", "-i", film.File, "-vf",
		"drawbox=color=black:t=fill,noise=c0s=8:allf=t", "-fps_mode", "passthrough", "-bf", "0", "-b:v", "4M", "-minrate", "4M",
		"-maxrate", "4M", "-bufsize", "2M", "-x264-params", "nal-hrd=cbr", blurred).Run())
	share := func(id string, asked doglog.Film) (string, string, error) {
		assert.Equal(t, "one", id)
		assert.Equal(t, film.File, asked.File)
		return blurred, "3", nil
	}
	black := func(path string) bool {
		pixels, err := exec.Command(ffmpeg, "-loglevel", "error", "-i", path, "-frames:v", "1", "-vf",
			"scale=1:1:flags=area,format=gray", "-f", "rawvideo", "-").Output()
		require.NoError(t, err)
		return pixels[0] < 24
	}
	require.False(t, black(film.File))
	for _, ffmpeg := range []string{ffmpeg, "", filepath.Join(t.TempDir(), "none")} {
		room := &Room{FFmpeg: ffmpeg, Folder: t.TempDir(), Share: share}
		for _, size := range []string{SizeSmaller, SizeSmallest, SizeWhole} {
			made, err := room.make(context.Background(), "one", film, size)
			require.NoError(t, err)
			assert.Equal(t, "3", made.Blur)
			assert.True(t, black(made.File), "%s with %q", size, ffmpeg)
			assert.NoError(t, sameTimes(film.File, made.File))
			made.Done()
			assert.FileExists(t, blurred)
		}
	}

	room := &Room{FFmpeg: ffmpeg, Folder: t.TempDir(), Share: share}
	one, err := room.make(context.Background(), "one", film, SizeSmaller)
	require.NoError(t, err)
	// Another version is another copy.
	room.Share = func(string, doglog.Film) (string, string, error) { return blurred, "4", nil }
	other, err := room.make(context.Background(), "one", film, SizeSmaller)
	require.NoError(t, err)
	assert.NotEqual(t, one.File, other.File)
	room.Forget("two")
	assert.Len(t, files(t, room.Folder), 2)
	room.Forget("one")
	assert.Empty(t, files(t, room.Folder))
}

func TestFilmWaitsForItsBlur(t *testing.T) {
	ffmpeg, film := makeFilm(t, "2")
	waits := errors.New("waiting for blur")
	for _, size := range []string{SizeSmaller, SizeWhole} {
		room := &Room{FFmpeg: ffmpeg, Folder: t.TempDir()}
		room.Share = func(string, doglog.Film) (string, string, error) { return "", "", waits }
		made, err := room.make(context.Background(), "one", film, size)
		assert.ErrorIs(t, err, waits)
		assert.Empty(t, made.File)
		room.Share = func(string, doglog.Film) (string, string, error) { return "", "", nil }
		made, err = room.make(context.Background(), "one", film, size)
		assert.Error(t, err)
		assert.Empty(t, made.File)
	}

	// Chosen while the smaller copy is made, and while making it fails.
	for _, ffmpeg := range []string{ffmpeg, "/no/such/program"} {
		calls := 0
		room := &Room{FFmpeg: ffmpeg, Folder: t.TempDir()}
		room.Share = func(string, doglog.Film) (string, string, error) {
			if calls++; calls > 1 {
				return "", "", waits
			}
			return film.File, "", nil
		}
		made, err := room.make(context.Background(), "one", film, SizeSmaller)
		assert.ErrorIs(t, err, waits)
		assert.Empty(t, made.File)
		assert.Empty(t, files(t, room.Folder))
	}
}

func TestPageOffersToBlurAgain(t *testing.T) {
	bucket := &bucket{sent: days(4)}
	for i := range bucket.sent { // The days 4, 3, 2 and 1.
		bucket.sent[i].Films = []SentFilm{{"door", []string{"", "1", "2", "1"}[i]}, {"roof", ""}}
	}
	bucket.sent[3].OnPC = false
	page := testPage(bucket)
	page.Blur = func(camera string) string { return map[string]string{"door": "2"}[camera] }
	again := []string{}
	page.Again = func(id string) error {
		again = append(again, id)
		return nil
	}
	_, told := ask(t, page, "GET", "", nil)
	assert.EqualValues(t, 3, told["old_blur"])
	assert.EqualValues(t, 1, told["old_blur_lost"])
	code, answer := ask(t, page, "POST", "{}", func(r *http.Request) { r.URL.Path = "/doglog/room/blur" })
	assert.Equal(t, http.StatusOK, code)
	assert.EqualValues(t, 2, answer["again"])
	assert.Equal(t, "4 3", strings.Join(again, " "))
}
