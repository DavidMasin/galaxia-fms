package camera

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// The page "DogLog": it sets up where recordings go, and shows afterwards whether they get there. Only this computer can
// open it. What it finds out by trying is in doglog_check.go, and docs/doglog.md is the guide.
//
//	/doglog                    the page
//	/doglog.json               the settings, and the last check
//	/doglog/storage|check|switch|details|forget    what the page asks for

//go:embed doglog_page.html
var doglogHtml string

//go:embed doglog_page.js
var doglogScript []byte

// Scripts of other parts, which draw themselves into the page when this program has them.
var doglogExtras = []string{"static/doglog_room.js", "static/doglog_repair.js"}

// DoglogStore is what the page needs of the team's storage.
type DoglogStore interface {
	List(ctx context.Context, folder string) (paths []string, err error)
	Put(ctx context.Context, path, file string) error
	Read(ctx context.Context, path string) ([]byte, error)
	Remove(ctx context.Context, path string) error
	Key(ctx context.Context) (string, error) // DogLog's key, which Studio writes into the storage.
}

// DoglogFile is a file that DogLog's Cloud knows.
type DoglogFile struct {
	Path, RunID, RunKey string
}

// DoglogCloud is what the page needs of DogLog's Cloud.
type DoglogCloud interface {
	Files(ctx context.Context) ([]DoglogFile, error)
	AddLog(ctx context.Context, path string, size int64, runKey string) error
	Remove(ctx context.Context, file DoglogFile) error // The file and its run, from Cloud only.
}

// What went wrong, as far as it decides what a person should do. The parts wrap one of these.
var (
	ErrDoglogRefused = errors.New("refused")   // The token, or DogLog's key, is not good for this.
	ErrDoglogNoKey   = errors.New("no key")    // Studio has not written DogLog's key into the storage.
	ErrDoglogLater   = errors.New("no answer") // No network, or a fault on the other side.
)

// DoglogParts are the parts of the program that do the work. Credentials are kept by the endpoint and the bucket that
// they are for, so that they are never sent anywhere else.
type DoglogParts struct {
	Store             func(settings.Storage) (DoglogStore, error)
	Cloud             func(key func(context.Context) (string, error)) (DoglogCloud, error)
	SaveCredentials   func(endpoint, bucket, accessKeyID, secretAccessKey string) error
	HasCredentials    func(endpoint, bucket string) bool
	ForgetCredentials func(endpoint, bucket string) error
	Room              http.Handler // What is under /doglog/room: how full the bucket is. Nil for none.
}

// doglogParts is nil in a program without them. The page then only shows the steps.
var doglogParts *DoglogParts

type doglogPage struct {
	parts *DoglogParts // Instead of doglogParts, in tests.

	mutex sync.Mutex // Around check.
	check doglogCheck

	changing sync.Mutex // One change of the storage at a time.
}

func (page *doglogPage) with() *DoglogParts {
	if page.parts != nil {
		return page.parts
	}
	return doglogParts
}

type doglogState struct {
	Can         bool              `json:"can"` // This program has the parts it takes.
	Settings    settings.Settings `json:"settings"`
	Credentials bool              `json:"credentials"` // A token is saved for this bucket. The token itself is never shown.
	StorageName string            `json:"storage_name"`
	Problem     string            `json:"problem,omitempty"`
	Damaged     bool              `json:"damaged,omitempty"`
	Check       doglogCheck       `json:"check"`
}

func (page *doglogPage) state(folder string) doglogState {
	chosen, err := settings.Load(folder)
	state := doglogState{Can: page.with() != nil, Settings: chosen, StorageName: storageName(chosen.Storage)}
	state.Settings.Room = nil // Its owner shows it.
	if err != nil {
		state.Problem = "The settings for DogLog could not be read, so nothing is sent: " + plainDisk(err)
		var broken *json.SyntaxError
		var wrong *json.UnmarshalTypeError
		state.Damaged = errors.As(err, &broken) || errors.As(err, &wrong)
	}
	if parts := page.with(); parts != nil && chosen.Storage.Kind == settings.S3 {
		state.Credentials = parts.HasCredentials(chosen.Storage.Endpoint, chosen.Storage.Bucket)
		if !state.Credentials && state.Problem == "" {
			state.Problem = "The token for the bucket is not on this computer any more. Type it in again in step 4."
		}
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	state.Check = page.check
	state.Check.Steps = slices.Clone(page.check.Steps)
	return state
}

func storageName(storage settings.Storage) string {
	switch {
	case storage.Kind == settings.Folder:
		return "the folder " + storage.Folder
	case storage.Kind == "":
		return ""
	case isR2(storage.Endpoint):
		return "Cloudflare R2, bucket " + storage.Bucket
	}
	return "bucket " + storage.Bucket
}

// serve answers what is under /doglog. folder is where the recordings are.
func (page *doglogPage) serve(w http.ResponseWriter, r *http.Request, folder string) {
	// Those who may look at the cameras may not look here.
	if address, err := netip.ParseAddrPort(r.RemoteAddr); err != nil || !address.Addr().Unmap().IsLoopback() {
		http.Error(w, "only on the computer that has the recordings", http.StatusForbidden)
		return
	}
	// A browser asks this server first before another site's page may send this type, and it does not agree.
	if r.Method != http.MethodGet && r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "send application/json", http.StatusUnsupportedMediaType)
		return
	}
	if parts := page.with(); parts != nil && parts.Room != nil && strings.HasPrefix(r.URL.Path, "/doglog/room") {
		parts.Room.ServeHTTP(w, r)
		return
	}
	if r.Method == http.MethodPost {
		page.command(w, r, folder)
		return
	}
	switch r.URL.Path {
	case "/doglog":
		extras := ""
		for _, name := range doglogExtras {
			if _, err := staticFiles.ReadFile(name); err == nil {
				extras += `<script type="module" src="/` + name + `"></script>` + "\n"
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// No other page may show this one inside itself and get a click on its buttons.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		_, _ = io.WriteString(w, strings.Replace(doglogHtml, "<!-- extras -->", extras, 1))
	case "/doglog/page.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(doglogScript)
	case "/doglog.json":
		answerJson(w, http.StatusOK, page.state(folder))
	default:
		http.NotFound(w, r)
	}
}

type doglogRequest struct {
	Account         string `json:"account"` // The account ID, or the bucket's whole address as Cloudflare shows it.
	Endpoint        string `json:"endpoint"`
	Bucket          string `json:"bucket"`
	Root            string `json:"root"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`

	On     *bool   `json:"on"`
	Paused *bool   `json:"paused"`
	Team   *int    `json:"team"`
	Event  *string `json:"event"`
	Notes  *bool   `json:"notes"`
	// CameraNames are what DogLog calls the cameras, by their names here. An empty one is the name here again.
	CameraNames map[string]string `json:"camera_names"`
}

func (page *doglogPage) command(w http.ResponseWriter, r *http.Request, folder string) {
	refuse := func(code int, text string) { answerJson(w, code, map[string]string{"error": text}) }
	var request doglogRequest
	// What was sent is never repeated in an answer or in the log: a token may be in it.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&request); err != nil {
		refuse(http.StatusBadRequest, "the request could not be read")
		return
	}
	if page.with() == nil {
		refuse(http.StatusConflict, "This version of the camera program cannot send to DogLog yet.")
		return
	}
	var err error
	switch strings.TrimPrefix(r.URL.Path, "/doglog/") {
	case "storage":
		err = page.saveStorage(folder, request)
	case "check":
		err = page.startCheck(folder)
	case "switch":
		err = page.turn(folder, request)
	case "details":
		err = saveDetails(folder, request)
	case "forget":
		err = page.forget(folder)
	default:
		refuse(http.StatusNotFound, "there is nothing here")
		return
	}
	if err != nil {
		refuse(http.StatusConflict, plainDisk(err))
		return
	}
	answerJson(w, http.StatusOK, page.state(folder))
}

var (
	accountID    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	bucketName   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	rootPart     = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*$`)
	regionInName = regexp.MustCompile(`^https://s3\.([a-z0-9-]+)\.(?:amazonaws|backblazeb2)\.com$`)
	doglogWords  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 -]{0,29}$`)
	r2AccessKey  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	r2Secret     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func isR2(endpoint string) bool {
	address, err := url.Parse(endpoint)
	return err == nil && strings.HasSuffix(address.Hostname(), ".r2.cloudflarestorage.com")
}

// regionOf reads the region where the address says it. Empty leaves it to doglog/storage.
func regionOf(endpoint string) string {
	if isR2(endpoint) {
		return "auto"
	}
	if found := regionInName.FindStringSubmatch(endpoint); found != nil {
		return found[1]
	}
	return ""
}

// storageOf makes the storage of what a person typed. Cloudflare shows the same thing in several shapes, and any will do.
func storageOf(request doglogRequest) (settings.Storage, error) {
	storage := settings.Storage{Kind: settings.S3, Bucket: strings.TrimSpace(request.Bucket)}
	typed := strings.TrimSpace(request.Account)
	if typed == "" {
		typed = strings.TrimSpace(request.Endpoint)
	}
	if id := strings.ToLower(typed); accountID.MatchString(id) {
		storage.Endpoint = "https://" + id + ".r2.cloudflarestorage.com"
	} else {
		address, err := url.Parse(typed)
		if err != nil || address.Host == "" {
			return storage, errors.New("The account ID is 32 digits and letters from a to f. It is on R2's overview page in " +
				"Cloudflare, under Account Details.")
		}
		// http is only for trying things out against a storage that is not there.
		if address.Scheme != "https" && (address.Scheme != "http" || os.Getenv("GALAXIA_DOGLOG_API") == "") {
			return storage, errors.New("The storage's address begins with https://")
		}
		if address.User != nil || address.RawQuery != "" || address.Fragment != "" {
			return storage, errors.New("The storage's address is too long: leave out what comes after the name of the server.")
		}
		storage.Endpoint = address.Scheme + "://" + strings.ToLower(address.Host)
		// Cloudflare's "S3 API" line has the bucket behind the address.
		if inside := strings.Trim(address.Path, "/"); inside != "" {
			if storage.Bucket == "" {
				storage.Bucket = inside
			} else if storage.Bucket != inside {
				return storage, fmt.Errorf("The address is of the bucket %q, and the name beside it is %q.", inside, storage.Bucket)
			}
		}
	}
	storage.Region = regionOf(storage.Endpoint)
	if !bucketName.MatchString(storage.Bucket) {
		return storage, errors.New("The bucket's name is 3 to 63 small letters, digits and dashes, just as it is in Cloudflare.")
	}
	if root := strings.Trim(strings.TrimSpace(request.Root), "/"); root != "" {
		for _, part := range strings.Split(root, "/") {
			if !rootPart.MatchString(part) {
				return storage, errors.New("The root folder has letters, digits, dashes and underscores. It must be the same as in " +
					"Studio, and is empty for the whole bucket.")
			}
		}
		storage.Root = path.Clean(root)
	}
	return storage, nil
}

// checkToken notices the likely slips: Cloudflare shows three long texts one above the other, and only two are needed.
func checkToken(endpoint, id, secret string) error {
	if id == "" || secret == "" {
		return errors.New("Both the Access Key ID and the Secret Access Key are needed.")
	}
	if !isR2(endpoint) {
		return nil
	}
	switch {
	case r2AccessKey.MatchString(secret) && r2Secret.MatchString(id):
		return errors.New("The two are the wrong way round: the Access Key ID is the shorter one.")
	case !r2AccessKey.MatchString(id):
		return errors.New("This is not an Access Key ID, which has 32 digits and letters from a to f. Cloudflare shows a \"Token " +
			"value\" above it: that one is not needed.")
	case !r2Secret.MatchString(secret):
		return errors.New("This is not a Secret Access Key, which has 64 digits and letters from a to f.")
	}
	return nil
}

func saveDetails(folder string, request doglogRequest) error {
	if request.Team != nil && (*request.Team < 0 || *request.Team > 99999) {
		return errors.New("The team number is a number up to 99999, or empty.")
	}
	if request.Event != nil && *request.Event != "" && !doglogWords.MatchString(*request.Event) {
		return errors.New("The event has up to 30 letters, digits, spaces and dashes, or is empty.")
	}
	for name, shown := range request.CameraNames {
		if !ValidName(name) || shown != "" && !doglogWords.MatchString(shown) {
			return errors.New("A camera's name for DogLog has up to 30 letters, digits, spaces and dashes.")
		}
	}
	_, err := settings.Change(folder, func(chosen *settings.Settings) error {
		if request.Team != nil {
			chosen.Team = *request.Team
		}
		if request.Event != nil {
			chosen.Event = *request.Event
		}
		if request.Notes != nil {
			chosen.Notes = *request.Notes
		}
		for name, shown := range request.CameraNames {
			if chosen.CameraNames == nil {
				chosen.CameraNames = map[string]string{}
			}
			if chosen.CameraNames[name] = shown; shown == "" {
				delete(chosen.CameraNames, name)
			}
		}
		return nil
	})
	return err
}

func samePlace(a, b settings.Storage) bool {
	return a.Kind == b.Kind && a.Endpoint == b.Endpoint && a.Bucket == b.Bucket && a.Root == b.Root && a.Folder == b.Folder
}

func (page *doglogPage) saveStorage(folder string, request doglogRequest) error {
	storage, err := storageOf(request)
	if err != nil {
		return err
	}
	page.changing.Lock()
	defer page.changing.Unlock()
	if page.checking() {
		return errStillChecking
	}
	parts := page.with()
	id, secret := strings.TrimSpace(request.AccessKeyID), strings.TrimSpace(request.SecretAccessKey)
	if id != "" || secret != "" {
		if err := checkToken(storage.Endpoint, id, secret); err != nil {
			return err
		}
		if err := parts.SaveCredentials(storage.Endpoint, storage.Bucket, id, secret); err != nil {
			return fmt.Errorf("the token could not be saved: %w", err)
		}
	} else if !parts.HasCredentials(storage.Endpoint, storage.Bucket) {
		return errors.New("Type the token's Access Key ID and Secret Access Key. There are none here for this bucket.")
	}
	var before settings.Storage
	_, err = settings.Change(folder, func(chosen *settings.Settings) error {
		before = chosen.Storage
		chosen.CheckedAt = time.Time{}
		if !samePlace(before, storage) {
			// Nobody has agreed to recordings going there.
			chosen.On, chosen.OnSince, chosen.Paused = false, time.Time{}, false
		}
		chosen.Storage = storage
		return nil
	})
	if err != nil {
		return err
	}
	if before.Kind == settings.S3 && (before.Endpoint != storage.Endpoint || before.Bucket != storage.Bucket) {
		if err := parts.ForgetCredentials(before.Endpoint, before.Bucket); err != nil {
			log.Printf("The token of DogLog's storage before this one could not be deleted: %v", err)
		}
	}
	page.mutex.Lock()
	page.check = doglogCheck{}
	page.mutex.Unlock()
	log.Printf("DogLog's storage is %s now", storageName(storage))
	return nil
}

func (page *doglogPage) turn(folder string, request doglogRequest) error {
	if request.On == nil && request.Paused == nil {
		return errors.New("Say on or paused.")
	}
	_, err := settings.Change(folder, func(chosen *settings.Settings) error {
		if request.On != nil && *request.On && !chosen.On {
			if chosen.Storage.Kind == "" || chosen.CheckedAt.IsZero() {
				return errors.New("Press \"Check everything\" first. Sending can be turned on once all of it works.")
			}
			chosen.On, chosen.OnSince, chosen.Paused = true, time.Now().UTC(), false
		} else if request.On != nil && !*request.On {
			chosen.On, chosen.OnSince, chosen.Paused = false, time.Time{}, false
		}
		if request.Paused != nil {
			chosen.Paused = *request.Paused && chosen.On
		}
		return nil
	})
	return err
}

func (page *doglogPage) forget(folder string) error {
	page.changing.Lock()
	defer page.changing.Unlock()
	if page.checking() {
		return errStillChecking
	}
	var before settings.Storage
	reset := func(chosen *settings.Settings) error {
		before = chosen.Storage
		chosen.On, chosen.OnSince, chosen.Paused, chosen.CheckedAt = false, time.Time{}, false, time.Time{}
		chosen.Storage = settings.Storage{}
		return nil
	}
	if _, err := settings.Change(folder, reset); err != nil {
		if !page.state(folder).Damaged {
			return err
		}
		if err := settings.SetAside(folder); err != nil {
			return err
		}
	}
	page.mutex.Lock()
	page.check = doglogCheck{}
	page.mutex.Unlock()
	if before.Kind == settings.S3 {
		if err := page.with().ForgetCredentials(before.Endpoint, before.Bucket); err != nil {
			return fmt.Errorf("the token could not be deleted: %w", err)
		}
	}
	return nil
}
