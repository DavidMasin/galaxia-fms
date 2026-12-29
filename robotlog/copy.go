package robotlog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"
)

const (
	// The beginning of a log tells it from every other: it holds the times at which the program started its entries. The
	// name does not, as WPILib renames a log that it is writing.
	headBytes  = 4 << 10
	partOfRest = 50 * time.Millisecond
)

var (
	// ErrTooLarge means that more than is allowed would have to be fetched.
	ErrTooLarge = errors.New("the robot's log is too large to fetch")
	// ErrLater means that a log began after the moment that is looked for.
	ErrLater = errors.New("the robot's log began later")
	// ErrEmpty means that there is not enough in a log yet to tell it from others.
	ErrEmpty = errors.New("the robot's log is still empty")
)

// Copies are the logs of robots on this computer. A robot goes on with a log from one enable to the next, so of a log
// that is here only what is new is fetched.
type Copies struct {
	Folder string
}

// Limits hold a transfer back.
type Limits struct {
	MostBytes int64 // That may be fetched of one file.
	Rate      int64 // Bytes in a second.
	// May is asked before every piece of 32 kB, and while waiting for the next. An error from it ends the transfer at once;
	// what is here by then stays, and the next transfer goes on from there.
	May      func() error
	Progress func(done, of int64)
}

// Fetch brings the copy of a log up to date and says where it is. A log that began after beforeUs of the robot's clock
// is not fetched.
func (copies *Copies) Fetch(ctx context.Context, robot *Robot, file File, beforeUs int64, limits Limits) (string, error) {
	if err := limits.May(); err != nil {
		return "", err
	}
	defer robot.idle()
	robot.alive()
	handle, err := robot.files.open(path.Join(file.Folder, file.Name))
	if err != nil {
		return "", err
	}
	defer func() {
		robot.alive()
		robot.files.close(handle)
	}()
	about, err := robot.files.stat(handle)
	if err != nil {
		return "", err
	}
	if about.size < headBytes {
		return "", ErrEmpty
	}
	head, err := robot.piece(handle, 0, headBytes)
	if err != nil {
		return "", err
	}
	if first, ok := begins(bytes.NewReader(head)); !ok {
		return "", ErrNotALog
	} else if first > beforeUs {
		return "", ErrLater
	}

	if err = os.MkdirAll(copies.Folder, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(head)
	here := filepath.Join(copies.Folder, hex.EncodeToString(sum[:12])+ending)
	copied, err := os.OpenFile(here, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return "", err
	}
	defer copied.Close()
	have, err := copied.Seek(0, io.SeekEnd)
	if err != nil {
		return "", err
	}
	if have > 0 && !robot.goesOn(handle, copied, have, about.size) {
		if have, err = 0, copied.Truncate(0); err != nil {
			return "", err
		}
	}
	missing := about.size - have
	if missing > limits.MostBytes {
		return "", fmt.Errorf("%w: %s has %d MB that are not here yet, and at most %d MB are fetched",
			ErrTooLarge, file.Name, missing>>20, limits.MostBytes>>20)
	}
	started, fetched := time.Now(), int64(0)
	for have < about.size {
		if err = limits.wait(ctx, started, fetched); err != nil {
			return "", err
		}
		robot.alive()
		data, err := robot.files.read(handle, have, int(min(about.size-have, mostRead)))
		if err != nil {
			return "", err
		}
		if _, err = copied.WriteAt(data, have); err != nil {
			return "", err
		}
		have, fetched = have+int64(len(data)), fetched+int64(len(data))
		if limits.Progress != nil {
			limits.Progress(fetched, missing)
		}
	}
	return here, copied.Close()
}

// wait holds the transfer back to its rate, and ends it when it may not go on.
func (limits Limits) wait(ctx context.Context, started time.Time, fetched int64) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := limits.May(); err != nil {
			return err
		}
		due := started.Add(time.Duration(float64(fetched) / float64(limits.Rate) * float64(time.Second)))
		rest := time.Until(due)
		if rest <= 0 {
			return nil
		}
		time.Sleep(min(rest, partOfRest))
	}
}

// piece reads exactly so much.
func (robot *Robot) piece(handle string, at int64, count int) ([]byte, error) {
	data := []byte{}
	for len(data) < count {
		robot.alive()
		more, err := robot.files.read(handle, at+int64(len(data)), count-len(data))
		if err != nil {
			return nil, err
		}
		data = append(data, more...)
	}
	return data, nil
}

// goesOn reports whether the log on the robot is the copy with more behind it, by the last bytes of the copy.
func (robot *Robot) goesOn(handle string, copied *os.File, have, size int64) bool {
	if have > size {
		return false
	}
	count := int(min(have, headBytes))
	mine := make([]byte, count)
	if _, err := copied.ReadAt(mine, have-int64(count)); err != nil {
		return false
	}
	theirs, err := robot.piece(handle, have-int64(count), count)
	return err == nil && bytes.Equal(mine, theirs)
}

// Tidy deletes all copies but the newest few.
func (copies *Copies) Tidy(keep int) {
	names, _ := filepath.Glob(filepath.Join(copies.Folder, "*"+ending))
	changed := func(name string) time.Time {
		if info, err := os.Stat(name); err == nil {
			return info.ModTime()
		}
		return time.Time{}
	}
	slices.SortFunc(names, func(a, b string) int { return changed(b).Compare(changed(a)) })
	for _, name := range names[min(keep, len(names)):] {
		_ = os.Remove(name) // One that is open elsewhere goes the next time.
	}
}
