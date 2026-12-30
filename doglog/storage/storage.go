// Package storage puts logs and films into the storage that a team has connected to DogLog Studio, and looks after what
// it put there. DogLog's Cloud keeps records only: the files have to lie in the team's own storage already.
//
// A store never leaves its root, and never replaces or deletes a file that Galaxia did not put there. It marks its own.
// There is one exception: the picture that Studio makes of a film, "<film>.jpg" beside it, goes when our film goes or
// is replaced.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The kinds of storage.
const (
	KindS3     = "s3"     // Cloudflare R2, or any server with an S3 API.
	KindFolder = "folder" // A folder of this computer, or one on the network that it has open.
)

const (
	keyPath    = ".doglog/api-key" // Studio writes the team's key here, at the root.
	studioArea = ".doglog"
	ownArea    = ".galaxia" // Where the folder kind keeps its marks and unfinished files.
	maxPath    = 500
	maxSegment = 100
)

var (
	ErrNotFound = errors.New("there is no such file in the storage")
	ErrNotOurs  = errors.New("another program put this file into the storage, so Galaxia leaves it alone")
	ErrNoKey    = errors.New("DogLog's key is not in the storage: connect the storage in DogLog Studio with write access")
	ErrRefused  = errors.New("the storage refused: check its key, and that the key may read and write this bucket")
	ErrBadPath  = errors.New("this path cannot be used in the storage")
	ErrChanged  = errors.New("the file changed or went away while it was being uploaded")
)

// Config says which storage. All but the credentials can be kept in a settings file.
type Config struct {
	Kind     string
	Endpoint string // s3: such as https://<account>.r2.cloudflarestorage.com
	Region   string // s3: empty means "auto", as Cloudflare calls it.
	Bucket   string // s3
	// Root is the folder in the bucket, empty for all of it. DogLog counts its paths from the root that is connected in
	// Studio, so this has to be the same one.
	Root   string
	Folder string // folder: its path
	// State is a folder of this computer that remembers unfinished uploads, to go on after a restart. It holds no secret.
	State string
	// Credentials are read from the user's private folder when they are empty.
	Credentials Credentials `json:"-"`
	// AllowHTTP takes an address without encryption on another computer, for a rehearsal. This computer needs no leave.
	AllowHTTP bool `json:"-"`
	// Pace, when given, is put around everything that is sent, and may hold it back for as long as it wants.
	Pace func(ctx context.Context, body io.Reader) io.Reader `json:"-"`
}

// Info is what the storage says of a file.
type Info struct {
	Path     string
	Size     int64
	Modified time.Time
	Checksum string // The storage's own, its "ETag"
	Ours     bool   // Galaxia put it there. Only Stat and Put know; List does not.
	source   string
}

// Store is a team's storage. Paths are relative to its root, with forward slashes.
type Store interface {
	// Put uploads a file of this computer, checks it, and returns what lies there now. Called again after a restart or an
	// error with the same path and file, it goes on where it was. A file that is there already is not sent again.
	Put(ctx context.Context, path, file string, progress func(done, total int64)) (Info, error)
	Stat(ctx context.Context, path string) (Info, error)
	// List returns every file in a folder and the folders in it; "" is all. Studio's own files are left out.
	List(ctx context.Context, folder string) ([]Info, error)
	Open(ctx context.Context, path string) (io.ReadCloser, error)
	// Remove deletes a file that Galaxia put there, with the picture Studio made of it when it is a film, and ends an
	// unfinished upload to it. Not there is no error.
	Remove(ctx context.Context, path string) error
	// Key reads DogLog's key. It can be another one a minute later, so ask each time, and keep it nowhere.
	Key(ctx context.Context) (string, error)
	// Tidy ends the unfinished uploads that wanted says no to and that nothing went on with for some time. What an
	// unfinished upload has sent costs money and is in no list.
	Tidy(ctx context.Context, untouched time.Duration, wanted func(path string) bool) error
	Limit() *Limit
	Name() string // For a page. It holds nothing secret.
}

// New opens a storage. It asks the storage nothing yet: Check does.
func New(config Config) (Store, error) {
	switch config.Kind {
	case KindS3:
		target, err := newS3(config)
		if err != nil {
			return nil, err
		}
		return newStore(target, config.State), nil
	case KindFolder:
		target, err := newFolder(config)
		if err != nil {
			return nil, err
		}
		return newStore(target, config.State), nil
	}
	return nil, fmt.Errorf("there is no kind of storage called %q", config.Kind)
}

// temporaryError is one that may be gone by itself later.
type temporaryError struct{ error }

func (err temporaryError) Unwrap() error { return err.error }

// Temporary says whether to try again later, with nothing for a person to do.
func Temporary(err error) bool {
	var temporary temporaryError
	return errors.As(err, &temporary)
}

var (
	segmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._ -]*$`)
	windowsNames   = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$`)
)

// CheckPath says whether Galaxia may put a file at a path. It allows only what every storage and every computer that
// may hold a copy can take.
func CheckPath(path string) error {
	if len(path) > maxPath {
		return fmt.Errorf("%w: it is longer than %d characters", ErrBadPath, maxPath)
	}
	for _, segment := range strings.Split(path, "/") {
		if len(segment) > maxSegment || !segmentPattern.MatchString(segment) || windowsNames.MatchString(segment) ||
			strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") {
			return fmt.Errorf("%w: %q", ErrBadPath, path)
		}
	}
	return nil
}

// checkForeignPath is for looking at files that others put there, whose names can be anything that stays in the root.
func checkForeignPath(path string) error {
	if path == "" || len(path) > 1024 || !utf8.ValidString(path) || strings.Contains(path, `\`) ||
		strings.ContainsFunc(path, unicode.IsControl) || hidden(path) {
		return fmt.Errorf("%w: %q", ErrBadPath, path)
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("%w: %q", ErrBadPath, path)
		}
	}
	return nil
}

func hidden(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.EqualFold(first, studioArea) || strings.EqualFold(first, ownArea)
}

// isFilm goes by the names that Studio takes for films, and makes pictures of.
func isFilm(path string) bool {
	for _, ending := range []string{".mp4", ".mov", ".m4v", ".webm", ".mkv"} {
		if strings.HasSuffix(strings.ToLower(path), ending) {
			return true
		}
	}
	return false
}

// contentType lets a browser play a film straight from the bucket.
func contentType(path string) string {
	switch {
	case strings.HasSuffix(path, ".mp4"):
		return "video/mp4"
	case strings.HasSuffix(path, ".json"):
		return "application/json"
	}
	return "application/octet-stream"
}
