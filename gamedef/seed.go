package gamedef

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// seededFile notes which files SeedUpdates wrote and what was in them, by path with forward slashes.
const seededFile = ".seeded.json"

// SeedUpdates is Seed for a games folder that outlives the program: it also brings the built-in games of a newer
// program, and newer versions of the ones that nobody has changed. A game that was changed, added or deleted here
// stays as it is.
func (r *Registry) SeedUpdates(fsys fs.FS) error {
	if err := os.MkdirAll(r.dir, 0755); err != nil {
		return err
	}
	seeded := map[string]string{}
	notePath := filepath.Join(r.dir, seededFile)
	if data, err := os.ReadFile(notePath); err == nil {
		// A note that does not read leaves every file as it is.
		_ = json.Unmarshal(data, &seeded)
	}
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) == ".go" {
			return err
		}
		content, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		target := filepath.Join(r.dir, filepath.FromSlash(path))
		existing, err := os.ReadFile(target)
		switch {
		case err == nil && hashOf(existing) == hashOf(content):
			seeded[path] = hashOf(content)
			return nil
		case err == nil && seeded[path] != hashOf(existing):
			return nil // Changed here.
		case errors.Is(err, fs.ErrNotExist) && seeded[path] != "":
			return nil // Deleted here.
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return err
		}
		if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		// In place at once, so that a computer switched off here never has half a game.
		if err = os.WriteFile(target+".new", content, 0644); err != nil {
			return err
		}
		if err = os.Rename(target+".new", target); err != nil {
			return err
		}
		seeded[path] = hashOf(content)
		return nil
	})
	if err != nil {
		return err
	}
	data, _ := json.MarshalIndent(seeded, "", "  ")
	return os.WriteFile(notePath, data, 0644)
}

func hashOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
