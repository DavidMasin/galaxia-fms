package main

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"go.etcd.io/bbolt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Older is a folder with settings or data of a Galaxia that was copied by hand.
type Older struct {
	Folder string    `json:"folder"`
	Holds  []string  `json:"holds"`
	Used   time.Time `json:"used"`  // When a program last wrote there.
	InUse  bool      `json:"inUse"` // A program runs from there now.
}

// telling are the files a folder is known by, for each kind of computer.
var telling = map[update.Kind][]string{
	update.FieldPc:         {"event.db", "galaxia-field.yaml"},
	update.DriverStationPc: {"galaxia-ds.yaml"},
}

// usedFiles are written each time a program runs there.
var usedFiles = map[update.Kind][]string{
	update.FieldPc:         {"galaxia-field.log", "galaxia-fms.log"},
	update.DriverStationPc: {"galaxia-ds.log"},
}

// lookFor is how long to look for older copies, and how deep.
const (
	lookFor   = 6 * time.Second
	lookDepth = 6
)

// findOlder looks for settings and data in the usual places, the newest first.
func (job *Job) findOlder() []Older {
	inUse := update.RunningFolders()
	roots := append([]string{}, inUse...)
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	for _, name := range []string{"Desktop", "Documents", "Downloads", filepath.Join("OneDrive", "Desktop"),
		filepath.Join("OneDrive", "Documents")} {
		roots = append(roots, filepath.Join(job.home, name))
	}
	roots = append(roots, `C:\Galaxia shared`, `C:\Galaxia`)
	found := map[string]Older{}
	deadline := time.Now().Add(lookFor)
	for _, root := range roots {
		depth := strings.Count(filepath.Clean(root), string(filepath.Separator))
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if time.Now().After(deadline) {
				return fs.SkipAll
			}
			if err != nil || !entry.IsDir() {
				return nil
			}
			name := strings.ToLower(entry.Name())
			if strings.Count(path, string(filepath.Separator))-depth > lookDepth || name == "node_modules" ||
				path != root && strings.HasPrefix(name, ".") || same(path, job.Root) || same(path, job.Data) {
				return fs.SkipDir
			}
			if older := look(path, job.release.Kind); older != nil {
				found[strings.ToLower(path)] = *older
			}
			return nil
		})
	}
	list := []Older{}
	for _, older := range found {
		for _, folder := range inUse {
			older.InUse = older.InUse || same(folder, older.Folder)
		}
		list = append(list, older)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].InUse != list[j].InUse {
			return list[i].InUse
		}
		return list[i].Used.After(list[j].Used)
	})
	return list
}

func same(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// look says what a folder holds, or nil when it is nothing of Galaxia's.
func look(folder string, kind update.Kind) *Older {
	older := Older{Folder: folder}
	for _, name := range telling[kind] {
		if info, err := os.Stat(filepath.Join(folder, name)); err == nil && info.Mode().IsRegular() {
			older.Holds = append(older.Holds, name)
		}
	}
	if len(older.Holds) == 0 {
		return nil
	}
	// Settings can stay the same for weeks. The logs tell which of several copies is the one that is used.
	for _, name := range append(telling[kind], usedFiles[kind]...) {
		if info, err := os.Stat(filepath.Join(folder, name)); err == nil && info.ModTime().After(older.Used) {
			older.Used = info.ModTime()
		}
	}
	return &older
}

// alongFolders are the folders beside an older Galaxia that hold what people made or chose.
var alongFolders = []string{"games", "automations", "firmware", "journal", "db"}

// setAside makes room in a data folder that has data already, of an installation from before or of one that was cut
// short: what is chosen now counts, and what was there is kept in a folder of its own beside it.
func setAside(data string) error {
	entries, err := os.ReadDir(data)
	if err != nil {
		return err
	}
	aside := filepath.Join(data, "replaced "+time.Now().Format("2006-01-02 15-04-05"))
	for _, entry := range entries {
		name := entry.Name()
		if !(entry.IsDir() && slices.Contains(append(alongFolders, "static"), name) ||
			entry.Type().IsRegular() && update.IsData(name)) {
			continue
		}
		if err = os.MkdirAll(aside, 0o755); err != nil {
			return err
		}
		if err = os.Rename(filepath.Join(data, name), filepath.Join(aside, name)); err != nil {
			return err
		}
	}
	return nil
}

// takeAlong copies settings and data. It leaves the older folder as it is, replaces nothing that the data folder has,
// and leaves the program's own files behind.
func takeAlong(from, to string, release *update.Release) error {
	if look(from, release.Kind) == nil {
		return fmt.Errorf("%s holds none of %s", from, strings.Join(telling[release.Kind], ", "))
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !update.IsData(entry.Name()) {
			continue
		}
		copyOne := copyNew
		if strings.EqualFold(filepath.Ext(entry.Name()), ".db") {
			copyOne = copyDatabase
		}
		if err = copyOne(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return fmt.Errorf("%s: %w", entry.Name(), err)
		}
	}
	for _, folder := range append(alongFolders, "static") {
		err = filepath.WalkDir(filepath.Join(from, folder), func(path string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || !entry.Type().IsRegular() {
				return err // A link is not followed: it can lead anywhere.
			}
			relative, err := filepath.Rel(from, path)
			if err != nil {
				return err
			}
			if _, ours := release.Files[filepath.ToSlash(relative)]; ours && folder == "static" {
				return nil // The program's own; what else is there are match logs, avatars, sponsors' pictures.
			}
			return copyNew(path, filepath.Join(to, relative))
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func copyNew(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeNew(to, func(out io.Writer) error {
		_, err := io.Copy(out, in)
		return err
	})
}

// copyDatabase takes a consistent copy, and refuses while the database is in use.
func copyDatabase(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return nil
	}
	database, err := bbolt.Open(from, 0o600, &bbolt.Options{ReadOnly: true, Timeout: 2 * time.Second})
	if errors.Is(err, bbolt.ErrTimeout) {
		return errors.New("it is in use: close the Galaxia FMS that has it open")
	}
	if err != nil {
		return copyNew(from, to) // Not one of Galaxia's databases, or a damaged one: as it is.
	}
	defer database.Close()
	return writeNew(to, func(out io.Writer) error {
		return database.View(func(tx *bbolt.Tx) error {
			_, err := tx.WriteTo(out)
			return err
		})
	})
}

// writeNew writes a file under another name first, so that a copy cut short is not taken for a whole one later.
func writeNew(path string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(path+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err = errors.Join(write(out), out.Sync(), out.Close()); err != nil {
		_ = os.Remove(path + ".part")
		return err
	}
	return os.Rename(path+".part", path)
}
