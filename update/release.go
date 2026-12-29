package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// releaseFile lists what is in a version's folder, in the folder itself.
const releaseFile = "release.json"

// The most that a package may unpack to. A version is some 60 MB.
const (
	maxUnpacked = 1 << 30
	maxFiles    = 20000
)

// Release is what a version consists of.
type Release struct {
	Version string `json:"version"`
	Kind    Kind   `json:"kind"`
	// Files are the SHA-256 checksums of the version's files, by path with forward slashes.
	Files map[string]string `json:"files"`
}

func readRelease(reader io.Reader) (*Release, error) {
	release := &Release{}
	if err := json.NewDecoder(io.LimitReader(reader, 16<<20)).Decode(release); err != nil {
		return nil, fmt.Errorf("%s does not read: %w", releaseFile, err)
	}
	if !ValidVersion(release.Version) {
		return nil, fmt.Errorf("%s has no version", releaseFile)
	}
	for name := range release.Files {
		if !safePath(name) {
			return nil, fmt.Errorf("%s names a file outside its folder: %q", releaseFile, name)
		}
	}
	return release, nil
}

// safePath says whether a path in a package stays in the folder it is unpacked to, on Windows as well.
func safePath(name string) bool {
	if name == "" || path.Clean(name) != name || path.IsAbs(name) || strings.ContainsAny(name, "\\:*?\"<>|\x00") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return filepath.IsLocal(filepath.FromSlash(name))
}

// MakePackage writes a version's package: every file of a folder, and the list of them.
func MakePackage(folder string, kind Kind, version string, out io.Writer) error {
	if !ValidVersion(version) {
		return fmt.Errorf("%q is not a version", version)
	}
	release := Release{Version: version, Kind: kind, Files: map[string]string{}}
	archive := zip.NewWriter(out)
	err := filepath.WalkDir(folder, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(folder, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		if name == releaseFile {
			return nil
		}
		if !safePath(name) {
			return fmt.Errorf("%q cannot be in a package", name)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		release.Files[name] = hex.EncodeToString(sum[:])
		writer, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		_, err = writer.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	writer, err := archive.Create(releaseFile)
	if err != nil {
		return err
	}
	data, _ := json.MarshalIndent(release, "", "  ")
	if _, err = writer.Write(data); err != nil {
		return err
	}
	return archive.Close()
}

// ReadPackage reads what a package says it holds.
func ReadPackage(archive *zip.Reader) (*Release, error) {
	file, err := archive.Open(releaseFile)
	if err != nil {
		return nil, errors.New("this is not a Galaxia package")
	}
	defer file.Close()
	return readRelease(file)
}

// Stage unpacks a package beside the versions that are there and returns its version. Nothing starts to use it. Every
// file is checked against the package's own list on the way, and only a complete version gets its name.
func (installation *Installation) Stage(ctx context.Context, archive *zip.Reader) (string, error) {
	release, err := ReadPackage(archive)
	if err != nil {
		return "", err
	}
	if release.Kind != installation.Kind {
		return "", fmt.Errorf("this package is for the %s, and this is the %s", release.Kind.Title(),
			installation.Kind.Title())
	}
	target := installation.VersionFolder(release.Version)
	if _, err = os.Stat(target); err == nil {
		if installation.Verify(release.Version) == nil {
			return release.Version, nil
		}
		if release.Version == installation.Current {
			return "", fmt.Errorf("version %s is in use here, and files of it are damaged: run the "+
				"setup program of this version, which repairs it", release.Version)
		}
		if err = os.RemoveAll(target); err != nil {
			return "", err
		}
	}
	if err = os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	// Not MkdirTemp, whose folder is for one user only.
	folder := filepath.Join(filepath.Dir(target), fmt.Sprintf(".new-%s-%d", release.Version, time.Now().UnixNano()))
	if err = os.Mkdir(folder, 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(folder)
	if err = unpack(ctx, archive, release, folder); err != nil {
		return "", err
	}
	return release.Version, rename(folder, target)
}

// Repair replaces the files of the version in use, whose programs must be closed, by those of its package. Until the last
// moment the damaged version stays where it is.
func (installation *Installation) Repair(ctx context.Context, archive *zip.Reader) error {
	release, err := ReadPackage(archive)
	if err != nil {
		return err
	}
	if release.Kind != installation.Kind || release.Version != installation.Current {
		return fmt.Errorf("version %s can only be repaired by its own setup program", installation.Current)
	}
	target := installation.VersionFolder(release.Version)
	folder := filepath.Join(filepath.Dir(target), fmt.Sprintf(".new-%s-%d", release.Version, time.Now().UnixNano()))
	if err = os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	if err = unpack(ctx, archive, release, folder); err != nil {
		return err
	}
	damaged := folder + "-damaged"
	if err = rename(target, damaged); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the damaged files are in use: close Galaxia, and try again (%w)", err)
	}
	if err = rename(folder, target); err != nil {
		return errors.Join(err, rename(damaged, target))
	}
	_ = os.RemoveAll(damaged) // What stays goes with the next update.
	return nil
}

func unpack(ctx context.Context, archive *zip.Reader, release *Release, folder string) error {
	if len(archive.File) > maxFiles {
		return errors.New("the package holds too many files")
	}
	left := int64(maxUnpacked)
	seen := map[string]bool{}
	for _, file := range archive.File {
		if err := ctx.Err(); err != nil {
			return context.Cause(ctx)
		}
		if file.FileInfo().IsDir() {
			continue
		}
		want := release.Files[file.Name]
		if file.Name != releaseFile && want == "" || seen[file.Name] || !file.Mode().IsRegular() ||
			!safePath(file.Name) {
			return fmt.Errorf("the package holds %q, which is not in its list", file.Name)
		}
		seen[file.Name] = true
		target := filepath.Join(folder, filepath.FromSlash(file.Name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		size, sum, err := unpackFile(file, target, left)
		if err != nil {
			return fmt.Errorf("unpacking %s: %w", file.Name, err)
		}
		if left -= size; left <= 0 {
			return errors.New("the package is too large")
		}
		if file.Name != releaseFile && !strings.EqualFold(sum, want) {
			return fmt.Errorf("%s is damaged: its checksum is not the one in the package's list", file.Name)
		}
	}
	for name := range release.Files {
		if !seen[name] {
			return fmt.Errorf("the package lacks %s", name)
		}
	}
	return nil
}

func unpackFile(file *zip.File, target string, most int64) (int64, string, error) {
	in, err := file.Open()
	if err != nil {
		return 0, "", err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return 0, "", err
	}
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(in, most))
	if err == nil {
		// The version may be started right after this, and the computer switched off right after that.
		err = out.Sync()
	}
	return size, hex.EncodeToString(hash.Sum(nil)), errors.Join(err, out.Close())
}

// Verify checks that a version is there, complete and unchanged.
func (installation *Installation) Verify(version string) error {
	folder := installation.VersionFolder(version)
	list, err := os.Open(filepath.Join(folder, releaseFile))
	if err != nil {
		return fmt.Errorf("version %s is not on this computer", version)
	}
	defer list.Close()
	release, err := readRelease(list)
	if err != nil {
		return err
	}
	if release.Version != version || release.Kind != installation.Kind {
		return fmt.Errorf("the folder of version %s holds something else", version)
	}
	for name, want := range release.Files {
		sum, err := hashFile(filepath.Join(folder, filepath.FromSlash(name)))
		if err != nil {
			return fmt.Errorf("version %s lacks %s", version, name)
		}
		if !strings.EqualFold(sum, want) {
			return fmt.Errorf("version %s is damaged: %s has changed", version, name)
		}
	}
	return nil
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// prune removes every version but the one in use and the one before it.
func (installation *Installation) prune() {
	folder := filepath.Join(installation.root, versionsFolder)
	entries, _ := os.ReadDir(folder)
	for _, entry := range entries {
		if name := entry.Name(); name != installation.Current && name != installation.Previous {
			_ = os.RemoveAll(filepath.Join(folder, name)) // One that is still open goes the next time.
		}
	}
}
