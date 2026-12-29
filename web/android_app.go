// The page that gives the Android app to the team's phones. No store has the app, so the field's computer hands out the
// file itself, without internet: docs/app-android.md says how the file gets here.

package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/DavidMasin/galaxia-fms/model"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// androidAppFile lies beside the database, where an update of Galaxia leaves it alone.
	androidAppFile = "galaxia-android.apk"
	androidAppPath = "/android/galaxia.apk"
)

// androidApp is what is known of the file, as long as the file stays the same.
type androidApp struct {
	Megabytes int64
	Time      time.Time
	Hash      string // SHA-256, for whoever wants to compare it with the one of the build.
	// AnyoneCanSign is true for a file signed with the key that comes with Android's tools, for trying things.
	AnyoneCanSign bool
	size          int64
}

func (web *Web) addAndroidAppRoutes(mux *routeMux) {
	// Neither needs a login: whoever has no app yet has no account either, and the file is the same for everybody.
	// Reading the file and sending it to a slow phone must not hold the arena up.
	mux.HandleUnlocked("GET /android", web.androidAppHandler)
	mux.HandleUnlocked("GET "+androidAppPath, web.androidAppFileHandler)
}

var (
	androidAppMutex sync.Mutex
	androidAppKnown = map[string]*androidApp{}
)

func androidAppPlace() string {
	return filepath.Join(model.DataDir, androidAppFile)
}

// findAndroidApp returns nil when there is no app to give.
func findAndroidApp(path string) *androidApp {
	androidAppMutex.Lock()
	defer androidAppMutex.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("The Android app cannot be read: %v", err)
		}
		return nil
	}
	if known := androidAppKnown[path]; known != nil && known.size == info.Size() && known.Time.Equal(info.ModTime()) {
		return known
	}
	hash, anyoneCanSign, err := checkAndroidApp(path)
	if err != nil {
		// Perhaps it is still being copied here. A phone would only say that there was a problem with the package.
		log.Printf("%s is not an Android app that can be given out: %v", path, err)
		return nil
	}
	app := &androidApp{Megabytes: (info.Size() + 500_000) / 1_000_000, Time: info.ModTime(), Hash: hash,
		AnyoneCanSign: anyoneCanSign, size: info.Size()}
	androidAppKnown[path] = app
	return app
}

// checkAndroidApp returns the hash of the file if it is a whole Android app, and whether anybody can sign one like it.
func checkAndroidApp(path string) (string, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", false, err
	}
	parts, err := zip.NewReader(file, info.Size())
	if err != nil {
		return "", false, err
	}
	manifest, err := parts.Open("AndroidManifest.xml")
	if err != nil {
		return "", false, err
	}
	manifest.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, io.NewSectionReader(file, 0, info.Size())); err != nil {
		return "", false, err
	}
	anyoneCanSign, err := signedWithDebugKey(file, info.Size())
	if err != nil {
		return "", false, err
	}
	return hex.EncodeToString(hash.Sum(nil)), anyoneCanSign, nil
}

// signedWithDebugKey looks into the block of signatures, which lies right before the zip file's list of contents
// (https://source.android.com/docs/security/features/apksigning/v2). The key of Android's tools names itself there.
func signedWithDebugKey(file io.ReaderAt, size int64) (bool, error) {
	const endSize, footSize, largest = 22, 24, 1 << 20
	end := make([]byte, min(size, endSize+1<<16))
	if _, err := file.ReadAt(end, size-int64(len(end))); err != nil && err != io.EOF {
		return false, err
	}
	at := bytes.LastIndex(end, []byte("PK\x05\x06"))
	if at < 0 || at+endSize > len(end) {
		return false, errors.New("it has no end")
	}
	contents := int64(binary.LittleEndian.Uint32(end[at+16:]))
	foot := make([]byte, footSize)
	if contents < footSize {
		return false, nil
	}
	if _, err := file.ReadAt(foot, contents-footSize); err != nil {
		return false, err
	}
	length := binary.LittleEndian.Uint64(foot)
	if string(foot[8:]) != "APK Sig Block 42" || length > largest || int64(length) > contents {
		return false, nil
	}
	block := make([]byte, length)
	if _, err := file.ReadAt(block, contents-int64(length)); err != nil {
		return false, err
	}
	return bytes.Contains(block, []byte("Android Debug")), nil
}

func (web *Web) androidAppHandler(w http.ResponseWriter, r *http.Request) {
	template, err := web.parseFiles("templates/android_app.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	place, err := filepath.Abs(androidAppPlace())
	if err != nil {
		handleWebErr(w, err)
		return
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err != nil || !isLoopback(host) {
		place = androidAppFile // Where Galaxia lies on its computer is for whoever sits there.
	}
	// A computer that opens the page by a name of its own, such as localhost, has to show phones another address.
	link := fieldAddress(r.Host, localIpv4Addresses()) + "/android"
	var settings model.EventSettings
	web.arena.Do(func() { settings = *web.arena.EventSettings })
	data := struct {
		*model.EventSettings
		App   *androidApp
		File  string
		Link  string
		Place string
	}{&settings, findAndroidApp(androidAppPlace()), androidAppPath, link, place}
	w.Header().Set("Cache-Control", "no-store")
	if err = template.ExecuteTemplate(w, "android_app.html", data); err != nil {
		handleWebErr(w, err)
	}
}

func (web *Web) androidAppFileHandler(w http.ResponseWriter, r *http.Request) {
	path := androidAppPlace()
	if findAndroidApp(path) == nil {
		http.Error(w, "The Android app is not on this computer.", http.StatusNotFound)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		handleWebErr(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="galaxia.apk"`)
	w.Header().Set("Cache-Control", "no-cache")
	// The server's own limit is for pages. A slow phone may take longer for this.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	http.ServeContent(w, r, "", info.ModTime(), file)
}
