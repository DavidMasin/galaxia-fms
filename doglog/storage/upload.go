package storage

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// These are variables for the tests.
var (
	// partSize is small, so that a part that is cut off by a stream or a bad line loses little. S3 wants 5 MB or more.
	partSize  int64 = 8 << 20
	retryWait       = time.Second
)

const (
	maxParts = 10000 // S3's own limit
	attempts = 5
	// heldBack is how long a request has to have stood still for its failure to be the wait's and not the line's.
	heldBack = 10 * time.Second
	// oldState is after how long the notes about a storage that is no longer used are thrown away.
	oldState = 30 * 24 * time.Hour
)

// target is one kind of storage, as the uploads see it. Every method tries once.
type target interface {
	name() string
	identity() string // Differs for every storage; the notes of unfinished uploads go by it.
	stat(ctx context.Context, path string) (Info, error)
	list(ctx context.Context, folder string) ([]Info, error)
	open(ctx context.Context, path string, offset, length int64) (io.ReadCloser, error) // length -1: to the end
	remove(ctx context.Context, path string) error

	put(ctx context.Context, path string, data []byte, source string) error
	// An upload in parts. A file is not in the storage before finish. uploads names the unfinished ones to a path.
	start(ctx context.Context, path, source string) (string, error)
	uploads(ctx context.Context, path string) ([]string, error)
	part(ctx context.Context, path, id string, number int, offset int64, data []byte) (string, error)
	parts(ctx context.Context, path, id string, partSize int64) (map[int]string, error)
	finish(ctx context.Context, path, id string, partSize int64, tags []string) error
	abort(ctx context.Context, path, id string) error
	limit() *Limit
}

type store struct {
	target
	state string
	mutex sync.Mutex
	busy  map[string]chan struct{}
}

func newStore(target target, state string) *store {
	return &store{target: target, state: state, busy: map[string]chan struct{}{}}
}

func (store *store) Name() string  { return store.target.name() }
func (store *store) Limit() *Limit { return store.target.limit() }

// lock lets one upload or removal at a time have a path.
func (store *store) lock(ctx context.Context, path string) (func(), error) {
	for {
		if unlock := store.tryLock(path); unlock != nil {
			return unlock, nil
		}
		store.mutex.Lock()
		wait := store.busy[path]
		store.mutex.Unlock()
		if wait == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-wait:
		}
	}
}

func (store *store) tryLock(path string) func() {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if store.busy[path] != nil {
		return nil
	}
	done := make(chan struct{})
	store.busy[path] = done
	return func() {
		store.mutex.Lock()
		delete(store.busy, path)
		store.mutex.Unlock()
		close(done)
	}
}

// retry tries again what failed for a reason that passes. A failure after a long wait that was asked for does not count:
// a server gives up on a request that stands still, and an upload during a livestream may stand still for minutes.
func retry(ctx context.Context, try func(ctx context.Context) error) error {
	for failed := 0; ; {
		held := &waiting{}
		err := try(context.WithValue(ctx, waitingKey{}, held))
		if err == nil || !Temporary(err) || ctx.Err() != nil {
			if ctx.Err() != nil && err != nil {
				return ctx.Err()
			}
			return err
		}
		if held.longest() < heldBack {
			failed++
		}
		if failed >= attempts {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryWait << max(failed-1, 0)):
		}
	}
}

type waitingKey struct{}

// waiting is how long a request was held back at most.
type waiting struct {
	mutex sync.Mutex
	most  time.Duration
}

func (waiting *waiting) add(wait time.Duration) {
	waiting.mutex.Lock()
	defer waiting.mutex.Unlock()
	waiting.most = max(waiting.most, wait)
}

func (waiting *waiting) longest() time.Duration {
	waiting.mutex.Lock()
	defer waiting.mutex.Unlock()
	return waiting.most
}

// unfinished is what is remembered of an upload, in a file of its own. It is written before the storage is asked for
// anything, so that a power cut never leaves parts behind that nobody knows of.
type unfinished struct {
	Store    string   `json:"store"`
	Path     string   `json:"path"`
	Source   string   `json:"source"` // Which file it is, see sourceOf.
	Size     int64    `json:"size"`
	PartSize int64    `json:"part_size"`
	ID       string   `json:"id"`     // Empty: it may have been started, and the answer was lost.
	Others   []string `json:"others"` // Unfinished uploads to this path that were there before and are not ours.
	Parts    []part   `json:"parts"`
}

type part struct {
	Tag string `json:"tag"` // The storage's name for it
	MD5 string `json:"md5"`
}

func (store *store) statePath(path string) string {
	hash := fnv.New128a()
	_, _ = hash.Write([]byte(store.identity() + "\n" + path))
	return filepath.Join(store.state, hex.EncodeToString(hash.Sum(nil))+".json")
}

func (store *store) loadState(path string) *unfinished {
	data, err := os.ReadFile(store.statePath(path))
	var state unfinished
	if err != nil || json.Unmarshal(data, &state) != nil || state.Path != path || state.Store != store.identity() {
		return nil
	}
	return &state
}

func (store *store) saveState(state *unfinished) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(store.state, 0o755); err != nil {
		return err
	}
	// Renamed into its place, so that a power cut leaves the old one or the new one. The number keeps a second program,
	// such as a command run by hand, from writing into the same new one.
	path := store.statePath(state.Path)
	next := path + "." + strconv.Itoa(os.Getpid()) + ".new"
	file, err := os.Create(next)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(next, path)
	}
	if err != nil {
		_ = os.Remove(next)
	}
	return err
}

func (store *store) forgetState(path string) error {
	err := os.Remove(store.statePath(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// sourceOf tells one file from another, and from itself after a change, without reading it.
func sourceOf(info os.FileInfo) string {
	return fmt.Sprintf("%d-%d", info.Size(), info.ModTime().UnixNano())
}

func (store *store) Put(
	ctx context.Context, path, file string, progress func(done, total int64),
) (Info, error) {
	if err := CheckPath(path); err != nil {
		return Info{}, err
	}
	if store.state == "" {
		return Info{}, errors.New("no folder was given to remember unfinished uploads in")
	}
	unlock, err := store.lock(ctx, path)
	if err != nil {
		return Info{}, err
	}
	defer unlock()
	state := store.loadState(path)
	from, err := openShared(file)
	if err != nil {
		if state != nil && errors.Is(err, os.ErrNotExist) {
			err = store.endAfter(ctx, state, err)
		}
		return Info{}, err
	}
	defer from.Close()
	about, err := from.Stat()
	if err != nil {
		return Info{}, err
	}
	if !about.Mode().IsRegular() {
		return Info{}, fmt.Errorf("%s is not a file", file)
	}
	if progress == nil {
		progress = func(int64, int64) {}
	}
	source, size := sourceOf(about), about.Size()
	unchanged := func() error {
		if now, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			return ErrChanged
		} else if err != nil {
			return err
		} else if sourceOf(now) != source {
			return ErrChanged
		}
		return nil
	}

	there, err := store.find(ctx, path)
	if err != nil {
		return Info{}, err
	}
	if there != nil && !there.Ours {
		return Info{}, ErrNotOurs
	}
	if there != nil && state == nil && there.source == source && there.Size == size {
		progress(size, size)
		return *there, nil
	}
	if state != nil && (state.Source != source || state.Size != size || state.ID == "" || size <= partSize) {
		if err = store.end(ctx, state); err != nil {
			return Info{}, err
		}
		state = nil
	}

	if there != nil && there.source != source {
		// Another film takes the place of ours.
		if err = store.removePicture(ctx, path); err != nil {
			return Info{}, err
		}
	}

	if size <= partSize {
		data := make([]byte, size)
		if _, err = io.ReadFull(from, data); err != nil {
			return Info{}, changedIfShort(err)
		}
		if err = unchanged(); err != nil {
			return Info{}, err
		}
		if err = retry(ctx, func(ctx context.Context) error { return store.put(ctx, path, data, source) }); err != nil {
			return Info{}, err
		}
		sums := []part{{MD5: sumOf(data)}}
		info, err := store.verify(ctx, path, source, size, max(size, 1), sums, sums[0].MD5)
		if err == nil {
			progress(size, size)
		}
		return info, err
	}

	sent := map[int]string{}
	if state != nil {
		err = retry(ctx, func(ctx context.Context) (err error) {
			sent, err = store.parts(ctx, path, state.ID, state.PartSize)
			return err
		})
		if errors.Is(err, ErrNotFound) {
			// Either the storage threw it away, or it was finished and the answer was lost.
			if there != nil && there.source == source && len(state.Parts) == countParts(size, state.PartSize) {
				if info, err := store.verifyState(ctx, state); err == nil {
					progress(size, size)
					return info, store.forgetState(path)
				} else if ctx.Err() != nil || Temporary(err) {
					return Info{}, err
				}
			}
			if err = store.forgetState(path); err != nil {
				return Info{}, err
			}
			state = nil
		} else if err != nil {
			return Info{}, err
		}
	}
	if state == nil {
		if state, err = store.begin(ctx, path, source, size); err != nil {
			return Info{}, err
		}
	}

	// Parts go up in order, so the first one that the storage does not have as it was sent is where to go on.
	for i, part := range state.Parts {
		if sent[i+1] != part.Tag {
			state.Parts = state.Parts[:i]
			break
		}
	}
	count := countParts(size, state.PartSize)
	buffer := make([]byte, state.PartSize)
	for number := len(state.Parts) + 1; number <= count; number++ {
		offset := int64(number-1) * state.PartSize
		progress(offset, size)
		data := buffer[:min(state.PartSize, size-offset)]
		if n, err := from.ReadAt(data, offset); n < len(data) {
			if err = changedIfShort(err); errors.Is(err, ErrChanged) {
				err = store.endAfter(ctx, state, err)
			}
			return Info{}, err
		}
		if err = unchanged(); err != nil {
			return Info{}, store.endAfter(ctx, state, err)
		}
		sum := sumOf(data)
		var tag string
		err = retry(ctx, func(ctx context.Context) (err error) {
			tag, err = store.part(ctx, path, state.ID, number, offset, data)
			return err
		})
		if errors.Is(err, ErrNotFound) {
			// The storage ended the upload meanwhile. The next try starts it anew.
			return Info{}, temporaryError{errors.New("the storage gave up an unfinished upload; it starts again")}
		}
		if err != nil {
			return Info{}, err
		}
		state.Parts = append(state.Parts, part{tag, sum})
		if err = store.saveState(state); err != nil {
			return Info{}, err
		}
	}
	if err = unchanged(); err != nil {
		return Info{}, store.endAfter(ctx, state, err)
	}

	tags := make([]string, count)
	for i, part := range state.Parts {
		tags[i] = part.Tag
	}
	err = retry(ctx, func(ctx context.Context) error {
		err := store.finish(ctx, path, state.ID, state.PartSize, tags)
		if errors.Is(err, ErrNotFound) {
			// An earlier try may have finished it without our hearing of it. If not, the file is not there.
			if info, statErr := store.stat(ctx, path); statErr == nil && info.source == source {
				return nil
			} else if statErr != nil && !errors.Is(statErr, ErrNotFound) {
				return statErr
			}
			return temporaryError{errors.New("the storage gave up an unfinished upload; it starts again")}
		}
		return err
	})
	if err != nil {
		return Info{}, err
	}
	info, err := store.verifyState(ctx, state)
	if err != nil {
		if errors.Is(err, errDamaged) {
			_ = store.forgetState(path)
		}
		return Info{}, err
	}
	progress(size, size)
	return info, store.forgetState(path)
}

// openShared opens a file to read, and lets others delete it meanwhile. After os.Open Windows would refuse a person's
// Delete for as long as the upload takes; a file opened through a root is shared for that too.
func openShared(file string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(filepath.Base(file))
}

func changedIfShort(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrChanged
	}
	return err
}

func countParts(size, partSize int64) int {
	return int((size + partSize - 1) / partSize)
}

// find is stat, with nil for a file that is not there.
func (store *store) find(ctx context.Context, path string) (*Info, error) {
	var info Info
	err := retry(ctx, func(ctx context.Context) (err error) {
		info, err = store.stat(ctx, path)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &info, nil
}

// begin starts an upload in parts, with a note of it on this computer first.
func (store *store) begin(ctx context.Context, path, source string, size int64) (*unfinished, error) {
	state := &unfinished{Store: store.identity(), Path: path, Source: source, Size: size, PartSize: partSize}
	for countParts(size, state.PartSize) > maxParts {
		state.PartSize *= 2
	}
	err := retry(ctx, func(ctx context.Context) (err error) {
		state.Others, err = store.uploads(ctx, path)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err = store.saveState(state); err != nil {
		return nil, err
	}
	// Tried once: a second try could leave a first one behind. The next Put or Tidy ends it.
	if state.ID, err = store.start(ctx, path, source); err != nil {
		return nil, err
	}
	return state, store.saveState(state)
}

// end gives up an unfinished upload, in the storage and in the notes.
func (store *store) end(ctx context.Context, state *unfinished) error {
	ids := []string{state.ID}
	if state.ID == "" {
		ids = nil
		others := map[string]bool{}
		for _, id := range state.Others {
			others[id] = true
		}
		var there []string
		err := retry(ctx, func(ctx context.Context) (err error) {
			there, err = store.uploads(ctx, state.Path)
			return err
		})
		if err != nil {
			return err
		}
		for _, id := range there {
			if !others[id] {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		err := retry(ctx, func(ctx context.Context) error { return store.abort(ctx, state.Path, id) })
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return store.forgetState(state.Path)
}

func (store *store) endAfter(ctx context.Context, state *unfinished, why error) error {
	// If this fails too, the note stays, and the next Put or Tidy does it.
	_ = store.end(ctx, state)
	return why
}

func sumOf(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

// wholeSum is the checksum that S3 gives a file that came in parts: the sum of the parts' sums, and how many.
func wholeSum(parts []part) string {
	var sums []byte
	for _, part := range parts {
		sum, _ := hex.DecodeString(part.MD5)
		sums = append(sums, sum...)
	}
	return sumOf(sums) + "-" + strconv.Itoa(len(parts))
}

// errDamaged is temporary: the damaged file is gone again, and the next try sends a whole one.
var errDamaged = errors.New("the file did not arrive whole in the storage")

func (store *store) verifyState(ctx context.Context, state *unfinished) (Info, error) {
	return store.verify(ctx, state.Path, state.Source, state.Size, state.PartSize, state.Parts, wholeSum(state.Parts))
}

// verify compares a file in the storage with what was sent, and removes it when it is not that.
func (store *store) verify(
	ctx context.Context, path, source string, size, partSize int64, parts []part, checksum string,
) (Info, error) {
	info, err := store.find(ctx, path)
	if err != nil {
		return Info{}, err
	}
	if info == nil {
		return Info{}, temporaryError{errDamaged}
	}
	if !info.Ours || info.source != source {
		// Somebody else wrote there in this moment. It is not ours to judge or to remove.
		return Info{}, ErrNotOurs
	}
	whole := info.Size == size
	if whole && info.Checksum != checksum {
		// Not every server's checksum is made the way Amazon's and Cloudflare's are, so the file itself decides.
		if whole, err = store.same(ctx, path, size, partSize, parts); err != nil {
			return Info{}, err
		}
	}
	if !whole {
		if err = retry(ctx, func(ctx context.Context) error { return store.remove(ctx, path) }); err != nil {
			return Info{}, err
		}
		return Info{}, temporaryError{errDamaged}
	}
	return *info, nil
}

// same reads a file back and compares it part by part.
func (store *store) same(ctx context.Context, path string, size, partSize int64, parts []part) (bool, error) {
	for i, part := range parts {
		offset := int64(i) * partSize
		length := min(partSize, size-offset)
		if length <= 0 {
			break
		}
		hash := md5.New()
		err := retry(ctx, func(ctx context.Context) error {
			hash.Reset()
			body, err := store.open(ctx, path, offset, length)
			if err != nil {
				return err
			}
			defer body.Close()
			if _, err = io.Copy(hash, body); err != nil {
				return temporaryError{err}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
		if hex.EncodeToString(hash.Sum(nil)) != part.MD5 {
			return false, nil
		}
	}
	return true, nil
}

func (store *store) Stat(ctx context.Context, path string) (Info, error) {
	if err := checkForeignPath(path); err != nil {
		return Info{}, err
	}
	info, err := store.find(ctx, path)
	if err != nil {
		return Info{}, err
	}
	if info == nil {
		return Info{}, ErrNotFound
	}
	return *info, nil
}

func (store *store) List(ctx context.Context, folder string) ([]Info, error) {
	folder = strings.Trim(folder, "/")
	if folder != "" {
		if err := checkForeignPath(folder); err != nil {
			return nil, err
		}
	}
	all, err := store.list(ctx, folder)
	if err != nil {
		return nil, err
	}
	found := []Info{}
	for _, info := range all {
		if checkForeignPath(info.Path) == nil {
			found = append(found, info)
		}
	}
	return found, nil
}

func (store *store) Open(ctx context.Context, path string) (io.ReadCloser, error) {
	if err := checkForeignPath(path); err != nil {
		return nil, err
	}
	return store.openRetried(ctx, path, -1)
}

func (store *store) openRetried(ctx context.Context, path string, length int64) (io.ReadCloser, error) {
	var body io.ReadCloser
	err := retry(ctx, func(try context.Context) (err error) {
		body, err = store.open(ctx, path, 0, length)
		return err
	})
	return body, err
}

func (store *store) Remove(ctx context.Context, path string) error {
	if err := CheckPath(path); err != nil {
		return err
	}
	unlock, err := store.lock(ctx, path)
	if err != nil {
		return err
	}
	defer unlock()
	if store.state != "" {
		if state := store.loadState(path); state != nil {
			if err = store.end(ctx, state); err != nil {
				return err
			}
		}
	}
	info, err := store.find(ctx, path)
	if err != nil || info == nil {
		return err
	}
	if !info.Ours {
		return ErrNotOurs
	}
	// The picture goes first: once the film is gone, nothing says that the picture may go.
	if err = store.removePicture(ctx, path); err != nil {
		return err
	}
	return store.removeRetried(ctx, path)
}

func (store *store) removeRetried(ctx context.Context, path string) error {
	err := retry(ctx, func(ctx context.Context) error { return store.remove(ctx, path) })
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// removePicture deletes the picture that Studio may have made of a film of ours. It is the one file that goes without
// our mark, because a picture of people must not outlive its film. The caller has seen that the film is ours.
func (store *store) removePicture(ctx context.Context, film string) error {
	if !isFilm(film) {
		return nil
	}
	picture := film + ".jpg"
	there, err := store.find(ctx, picture)
	if err != nil || there == nil {
		return err
	}
	return store.removeRetried(ctx, picture)
}

func (store *store) Key(ctx context.Context) (string, error) {
	body, err := store.openRetried(ctx, keyPath, -1)
	if errors.Is(err, ErrNotFound) {
		return "", ErrNoKey
	}
	if err != nil {
		return "", err
	}
	defer body.Close()
	const most = 4096
	data, err := io.ReadAll(io.LimitReader(body, most+1))
	if err != nil {
		return "", temporaryError{errors.New("DogLog's key could not be read from the storage")}
	}
	key := strings.TrimSpace(string(bytes.TrimPrefix(data, []byte("\ufeff"))))
	if key == "" {
		return "", ErrNoKey
	}
	// It goes into a header, so it must be one word. The error does not say what it is instead.
	if len(data) > most || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", errors.New("the file with DogLog's key in the storage does not look like a key")
	}
	return key, nil
}

func (store *store) Tidy(ctx context.Context, untouched time.Duration, wanted func(path string) bool) error {
	if store.state == "" {
		return nil
	}
	entries, err := os.ReadDir(store.state)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var problems []error
	for _, entry := range entries {
		about, err := entry.Info()
		if err != nil || !about.Mode().IsRegular() || !stateName.MatchString(entry.Name()) {
			continue
		}
		file := filepath.Join(store.state, entry.Name())
		age := time.Since(about.ModTime())
		if strings.HasSuffix(file, ".new") {
			// A note that a power cut kept from its place. The one before it is still there and says enough.
			if age >= untouched {
				_ = os.Remove(file)
			}
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var state unfinished
		if json.Unmarshal(data, &state) != nil || state.Store != store.identity() {
			if age > oldState {
				_ = os.Remove(file)
			}
			continue
		}
		if age < untouched || wanted(state.Path) {
			continue
		}
		if unlock := store.tryLock(state.Path); unlock != nil {
			err = store.end(ctx, &state)
			unlock()
			if err != nil {
				problems = append(problems, err)
			}
		}
	}
	return errors.Join(problems...)
}

var stateName = regexp.MustCompile(`^[0-9a-f]{32}\.json(\.[0-9]+\.new)?$`)

// Check tries everything that Galaxia needs of a storage with one small file, which it removes again. The error is for
// the person who has just entered the storage. folder is where Galaxia puts its files.
func Check(ctx context.Context, store Store, folder string) error {
	if _, err := store.List(ctx, folder); err != nil {
		return fmt.Errorf("the storage cannot be read: %w", err)
	}
	file, err := os.CreateTemp("", "galaxia-check-*.txt")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	text := "Galaxia tried this storage at " + time.Now().UTC().Format(time.RFC3339Nano) + "\n"
	_, err = file.WriteString(text)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	path := "galaxia-check.txt"
	if folder = strings.Trim(folder, "/"); folder != "" {
		path = folder + "/" + path
	}
	if _, err = store.Put(ctx, path, file.Name(), nil); err != nil {
		return fmt.Errorf("the storage can be read, but not written to: %w", err)
	}
	body, err := store.Open(ctx, path)
	if err != nil {
		return fmt.Errorf("a file that was just written cannot be read: %w", err)
	}
	back, err := io.ReadAll(io.LimitReader(body, 1000))
	_ = body.Close()
	if err != nil || string(back) != text {
		return errors.New("a file that was just written came back as another one")
	}
	if err = store.Remove(ctx, path); err != nil {
		return fmt.Errorf("the storage can be written to, but nothing can be deleted: %w", err)
	}
	_, err = store.Key(ctx)
	return err
}
