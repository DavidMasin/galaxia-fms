package storage

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
)

// folder is a storage that is a folder, for a NAS and for trying things. Every file is opened through os.Root, so that
// not even a link in the folder leads out of it.
type folder struct {
	path    string
	pace    func(context.Context, io.Reader) io.Reader
	limiter *Limit
}

const (
	marksArea   = ownArea + "/files"   // One note for each file that Galaxia put there.
	uploadsArea = ownArea + "/uploads" // Unfinished files
)

func newFolder(config Config) (*folder, error) {
	if config.Folder == "" {
		return nil, errors.New("the folder of the storage is missing")
	}
	path, err := filepath.Abs(config.Folder)
	if err != nil {
		return nil, err
	}
	return &folder{path, config.Pace, newLimit()}, nil
}

func (folder *folder) name() string     { return "folder " + folder.path }
func (folder *folder) identity() string { return "folder|" + folder.path }
func (folder *folder) limit() *Limit    { return folder.limiter }

// within opens the folder for one piece of work. It is never made: a drive that is not connected must not become an
// empty folder in its place.
func (folder *folder) within(ctx context.Context, work func(root *os.Root) error) error {
	root, err := os.OpenRoot(folder.path)
	if err != nil {
		return temporaryError{fmt.Errorf("the folder of the storage cannot be opened: %w", err)}
	}
	defer root.Close()
	return folderError(ctx, work(root))
}

func folderError(ctx context.Context, err error) error {
	var temporary temporaryError
	switch {
	case err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotOurs) || errors.As(err, &temporary):
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, fs.ErrNotExist):
		return ErrNotFound
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("the folder of the storage may not be used: %w", err)
	}
	// A full disk or a network drive that went away: a person or time may change it.
	return temporaryError{err}
}

// mark is what is noted of a file. A file that differs from it was put there by somebody else.
type mark struct {
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Source   string `json:"source"`
	Checksum string `json:"checksum"`
}

func markPath(path string) string { return marksArea + "/" + path + ".json" }

func loadMarks(root *os.Root, path string) []mark {
	var marks []mark
	if data, err := root.ReadFile(filepath.FromSlash(markPath(path))); err == nil {
		_ = json.Unmarshal(data, &marks)
	}
	return marks
}

func (folder *folder) stat(ctx context.Context, path string) (info Info, err error) {
	err = folder.within(ctx, func(root *os.Root) error {
		about, err := root.Stat(filepath.FromSlash(path))
		if err != nil {
			return err
		}
		if !about.Mode().IsRegular() {
			return ErrNotFound
		}
		info = Info{Path: path, Size: about.Size(), Modified: about.ModTime()}
		if mark := markOf(root, path, about); mark != nil {
			info.Ours, info.source, info.Checksum = true, mark.Source, mark.Checksum
		}
		return nil
	})
	return info, err
}

func markOf(root *os.Root, path string, about fs.FileInfo) *mark {
	for _, mark := range loadMarks(root, path) {
		if mark.Size == about.Size() && mark.Modified == about.ModTime().UnixNano() {
			return &mark
		}
	}
	return nil
}

func (folder *folder) list(ctx context.Context, inside string) ([]Info, error) {
	var found []Info
	err := folder.within(ctx, func(root *os.Root) error {
		start := inside
		if start == "" {
			start = "."
		} else if _, err := root.Stat(filepath.FromSlash(start)); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fs.WalkDir(root.FS(), start, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if path != "." && hidden(path) {
					return fs.SkipDir
				}
				return nil
			}
			about, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil // Deleted in this moment
			}
			if err == nil && about.Mode().IsRegular() {
				found = append(found, Info{Path: path, Size: about.Size(), Modified: about.ModTime()})
			}
			return err
		})
	})
	return found, err
}

func (folder *folder) open(ctx context.Context, path string, offset, length int64) (body io.ReadCloser, err error) {
	err = folder.within(ctx, func(root *os.Root) error {
		file, err := root.Open(filepath.FromSlash(path))
		if err != nil {
			return err
		}
		about, err := file.Stat()
		if err != nil || !about.Mode().IsRegular() {
			_ = file.Close()
			return errors.Join(err, ErrNotFound)
		}
		if length < 0 {
			length = about.Size() - offset
		}
		body = struct {
			io.Reader
			io.Closer
		}{folder.limiter.reader(ctx, io.NewSectionReader(file, offset, length)), file}
		return nil
	})
	return body, err
}

func (folder *folder) remove(ctx context.Context, path string) error {
	return folder.within(ctx, func(root *os.Root) error {
		if err := root.Remove(filepath.FromSlash(path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := root.Remove(filepath.FromSlash(markPath(path))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		// Folders that are empty now go too. One that holds anything refuses.
		for _, top := range []string{path, markPath(path)} {
			for dir := pathpkg.Dir(top); dir != "." && dir != marksArea; dir = pathpkg.Dir(dir) {
				if root.Remove(filepath.FromSlash(dir)) != nil {
					break
				}
			}
		}
		return nil
	})
}

// An upload's id says all that is known of it: which path it is for, a random number, and which file it comes from.
func uploadPrefix(path string) string {
	return sumOf([]byte(path)) + "."
}

func uploadFile(id string) (string, error) {
	if strings.ContainsAny(id, `/\:`) || id == "" || id[0] == '.' {
		return "", ErrNotFound
	}
	return filepath.Join(filepath.FromSlash(uploadsArea), id), nil
}

func (folder *folder) start(ctx context.Context, path, source string) (string, error) {
	random := make([]byte, 8)
	_, _ = rand.Read(random)
	id := uploadPrefix(path) + hex.EncodeToString(random) + "." + source
	return id, folder.within(ctx, func(root *os.Root) error {
		if err := root.MkdirAll(filepath.FromSlash(uploadsArea), 0o755); err != nil {
			return err
		}
		name, err := uploadFile(id)
		if err != nil {
			return err
		}
		file, err := root.Create(name)
		if err != nil {
			return err
		}
		return file.Close()
	})
}

func (folder *folder) uploads(ctx context.Context, path string) (ids []string, err error) {
	err = folder.within(ctx, func(root *os.Root) error {
		entries, err := fs.ReadDir(root.FS(), uploadsArea)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), uploadPrefix(path)) && !strings.HasSuffix(entry.Name(), ".note") {
				ids = append(ids, entry.Name())
			}
		}
		return err
	})
	return ids, err
}

func (folder *folder) part(
	ctx context.Context, path, id string, number int, offset int64, data []byte,
) (string, error) {
	name, err := uploadFile(id)
	if err != nil {
		return "", err
	}
	return sumOf(data), folder.within(ctx, func(root *os.Root) error {
		file, err := root.OpenFile(name, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		var from io.Reader = bytes.NewReader(data)
		if folder.pace != nil {
			from = folder.pace(ctx, from)
		}
		_, err = io.Copy(io.NewOffsetWriter(file, offset), folder.limiter.reader(ctx, from))
		if err == nil {
			err = file.Sync()
		}
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		return err
	})
}

// parts reads the unfinished file, so it says what is on the disk and not what was meant to be.
func (folder *folder) parts(ctx context.Context, path, id string, partSize int64) (map[int]string, error) {
	name, err := uploadFile(id)
	if err != nil {
		return nil, err
	}
	tags := map[int]string{}
	err = folder.within(ctx, func(root *os.Root) error {
		file, err := root.Open(name)
		if err != nil {
			return err
		}
		defer file.Close()
		from := folder.limiter.reader(ctx, file)
		for number := 1; ; number++ {
			hash := md5.New()
			n, err := io.Copy(hash, io.LimitReader(from, partSize))
			if err != nil {
				return err
			}
			if n > 0 {
				tags[number] = hex.EncodeToString(hash.Sum(nil))
			}
			if n < partSize {
				return nil
			}
		}
	})
	return tags, err
}

func (folder *folder) finish(ctx context.Context, path, id string, partSize int64, tags []string) error {
	there, err := folder.parts(ctx, path, id, partSize)
	if err != nil {
		return err
	}
	parts := make([]part, len(tags))
	for i, tag := range tags {
		if there[i+1] != tag || len(there) != len(tags) {
			// The notes are right and the disk is not. Without the file the upload begins anew.
			_ = folder.abort(ctx, path, id)
			return ErrNotFound
		}
		parts[i].MD5 = tag
	}
	return folder.place(ctx, path, id, wholeSum(parts))
}

// place moves an unfinished file to where it belongs.
func (folder *folder) place(ctx context.Context, path, id, checksum string) error {
	name, err := uploadFile(id)
	if err != nil {
		return err
	}
	return folder.within(ctx, func(root *os.Root) error {
		about, err := root.Stat(name)
		if err != nil {
			return err
		}
		_, source, _ := strings.Cut(strings.TrimPrefix(id, uploadPrefix(path)), ".")
		marks := []mark{{about.Size(), about.ModTime().UnixNano(), source, checksum}}
		target := filepath.FromSlash(path)
		// The note comes first, and still knows the file that is replaced: after a power cut between the two, either is
		// known to be ours.
		if old, err := root.Stat(target); err == nil {
			if before := markOf(root, path, old); before != nil {
				marks = append(marks, *before)
			} else {
				return ErrNotOurs
			}
		}
		data, err := json.Marshal(marks)
		if err != nil {
			return err
		}
		note := filepath.FromSlash(markPath(path))
		if err = root.MkdirAll(filepath.Dir(note), 0o755); err != nil {
			return err
		}
		if err = root.WriteFile(name+".note", data, 0o644); err != nil {
			return err
		}
		if err = root.Rename(name+".note", note); err != nil {
			return err
		}
		if err = root.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return root.Rename(name, target)
	})
}

func (folder *folder) put(ctx context.Context, path string, data []byte, source string) error {
	id, err := folder.start(ctx, path, source)
	if err != nil {
		return err
	}
	if _, err = folder.part(ctx, path, id, 1, 0, data); err == nil {
		err = folder.place(ctx, path, id, sumOf(data))
	}
	if err != nil {
		_ = folder.abort(context.WithoutCancel(ctx), path, id)
	}
	return err
}

func (folder *folder) abort(ctx context.Context, path, id string) error {
	name, err := uploadFile(id)
	if err != nil {
		return err
	}
	return folder.within(ctx, func(root *os.Root) error {
		_ = root.Remove(name + ".note")
		return root.Remove(name)
	})
}
