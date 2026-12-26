// Room on the disk. This computer can be the one that a robot is driven from, and a full disk would stop the cameras'
// recordings and the Driver Station's logs too.

package stream

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/obs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const leaveFree = 5 << 30 // Old files go also before less than this is left.

// ownFile is a recording of a match or a replay that this program had OBS make. Only these are ever deleted: not what
// a person recorded, and nothing else in the folder.
type ownFile struct {
	Path string    `json:"path"`
	Made time.Time `json:"made"`
	Size int64     `json:"size"` // 0 until OBS has finished it. A file of another size is not the same one any more.
}

func (studio *Studio) ownFilesPath() string {
	return filepath.Join(filepath.Dir(studio.path), "own-files.json")
}

// own remembers a file. It needs the lock.
func (studio *Studio) own(path string) {
	if path == "" || !isLocal(studio.config.Obs.Address) {
		return
	}
	studio.ownFiles = append(slices.DeleteFunc(slices.Clone(studio.ownFiles), func(one ownFile) bool {
		return one.Path == path
	}), ownFile{Path: path, Made: studio.now()})
	studio.saveOwnFiles()
}

func (studio *Studio) saveOwnFiles() {
	data, err := json.Marshal(studio.ownFiles)
	if err == nil {
		err = keepFile(studio.ownFilesPath(), data)
	}
	if err != nil {
		log.Printf("Could not keep the list of recordings: %v", err)
	}
}

func (studio *Studio) readOwnFiles() {
	if data, err := os.ReadFile(studio.ownFilesPath()); err == nil && json.Unmarshal(data, &studio.ownFiles) != nil {
		studio.ownFiles = nil // Nothing is deleted then.
	}
}

// noteRecording remembers the recording of a match when it has ended. It needs the lock.
func (studio *Studio) noteRecording(status obs.Status) {
	if studio.recorded.RecordingMatch != "" && status.RecordingMatch != studio.recorded.RecordingMatch &&
		status.LastFile != studio.recorded.LastFile {
		studio.own(status.LastFile)
	}
	studio.recorded = status
}

// tidy looks at the disk, and deletes the oldest of this program's files when they are too much.
func (studio *Studio) tidy(ctx context.Context) {
	status := studio.director.Status()
	if !status.Connected || !isLocal(studio.Config().Obs.Address) {
		return
	}
	var folder struct {
		Path string `json:"recordDirectory"`
	}
	ask, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	if studio.director.Call(ask, "GetRecordDirectory", nil, &folder) != nil {
		return
	}
	free, err := freeSpace(folder.Path)
	if err != nil {
		return
	}
	studio.lock.Lock()
	defer studio.lock.Unlock()
	kept := keepRoom(studio.ownFiles, int64(studio.config.KeepGB)<<30, int64(leaveFree)-int64(free), studio.now())
	if !slices.Equal(kept, studio.ownFiles) {
		studio.ownFiles = kept
		studio.saveOwnFiles()
	}
	if free, err = freeSpace(folder.Path); err == nil {
		studio.diskFree, studio.diskKnown = free, true
	}
}

// keepRoom deletes the oldest files until the rest is at most the limit and at least missing bytes are free again. The
// newest one always stays.
func keepRoom(files []ownFile, limit, missing int64, now time.Time) []ownFile {
	files, total := slices.Clone(files), int64(0)
	files = slices.DeleteFunc(files, func(one ownFile) bool {
		_, err := os.Lstat(one.Path)
		return errors.Is(err, os.ErrNotExist) // Moved away, or deleted by a person.
	})
	for i := range files {
		info, err := os.Lstat(files[i].Path)
		if err != nil {
			continue
		}
		if files[i].Size == 0 && now.Sub(files[i].Made) > time.Minute {
			files[i].Size = info.Size()
		}
		total += files[i].Size
	}
	for i := 0; i < len(files)-1 && (total > limit || missing > 0); {
		one := files[i]
		info, err := os.Lstat(one.Path)
		if err != nil || one.Size == 0 || !info.Mode().IsRegular() {
			i++
			continue
		}
		if info.Size() != one.Size {
			total -= one.Size
			files = slices.Delete(files, i, i+1) // Somebody has changed it: it is theirs now.
			continue
		}
		if err := os.Remove(one.Path); err != nil {
			i++
			continue
		}
		log.Printf("Deleted the old recording %s to make room.", one.Path)
		total -= one.Size
		missing -= one.Size
		files = slices.Delete(files, i, i+1)
	}
	return files
}
