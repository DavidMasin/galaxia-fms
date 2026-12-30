package room

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Sent is a recording whose films lie in the storage.
type Sent struct {
	ID          string
	Started     time.Time
	Kept        bool
	Bytes       int64   // Of its films, which is what comes free when they are taken out.
	FilmSeconds float64 // The length of its films in there, all cameras together.
	OnPC        bool    // Its films are still on this computer.
	Films       []SentFilm
}

// SentFilm is a film in the storage.
type SentFilm struct {
	Camera string
	Blur   string // The version of the blur that is in it, from Made.
}

// Object is a file in the storage.
type Object struct {
	Path  string
	Bytes int64
}

// ours is where Galaxia puts everything in the storage, as doglog/runs has it.
const ours = "galaxia/"

// Budget holds the storage to its limit. Only films leave, and only those that Sent names, which Galaxia put there. The logs
// stay: they are small, and a run that lost its last file would be another one when something of it came back.
type Budget struct {
	Limit int64
	List  func(ctx context.Context) ([]Object, error) // Everything in the storage, whoever put it there.
	// Sent names a recording until all of it is gone, so that nothing else leaves in its place meanwhile.
	Sent func() []Sent
	// TakeOut takes a recording's films out of the storage and of DogLog. Those on this computer stay.
	TakeOut func(id, why string) error
}

// Full means that a recording's films have to stay on this computer.
type Full struct {
	Limit, Used, Need int64
	Kept              int64 // Of what is in there, the films that somebody marked Keep.
	Logs              int64 // What else is Galaxia's: the logs.
	Other             int64 // And what Galaxia did not put there.
}

func (full *Full) Error() string {
	text := fmt.Sprintf("There is no room for its films in the cloud: they need %s, and %s of %s are used.",
		inWords(full.Need), inWords(full.Used), inWords(full.Limit))
	var held []string
	for _, part := range []struct {
		bytes int64
		what  string
	}{{full.Kept, "marked Keep"}, {full.Logs, "logs"}, {full.Other, "not from Galaxia"}} {
		if part.bytes > 0 {
			held = append(held, inWords(part.bytes)+" "+part.what)
		}
	}
	if len(held) > 0 {
		text += " This never leaves by itself: " + strings.Join(held, ", ") + "."
	}
	return text + " Take Keep off some recordings, or choose more room on the DogLog page."
}

const madeRoom = "Its films left DogLog to make room for newer ones. Its log is still there."

// state is what is in the storage.
type state struct {
	used  int64
	other int64  // Of that, what Galaxia did not put there.
	sent  []Sent // The oldest first.
}

func (budget Budget) look(ctx context.Context) (now state, err error) {
	objects, err := budget.List(ctx)
	if err != nil {
		return now, err
	}
	for _, object := range objects {
		now.used += object.Bytes
		if !strings.HasPrefix(object.Path, ours) {
			now.other += object.Bytes
		}
	}
	now.sent = slices.Clone(budget.Sent())
	slices.SortStableFunc(now.sent, func(a, b Sent) int {
		return cmp.Or(a.Started.Compare(b.Started), cmp.Compare(a.ID, b.ID))
	})
	return now, nil
}

func (now state) kept() (bytes int64) {
	for _, sent := range now.sent {
		if sent.Kept {
			bytes += sent.Bytes
		}
	}
	return bytes
}

// logs is what of Galaxia is there beside the films.
func (now state) logs() int64 {
	bytes := now.used - now.other
	for _, sent := range now.sent {
		bytes -= sent.Bytes
	}
	return max(0, bytes)
}

// Left is how many bytes can still be sent without anything leaving.
func (budget Budget) Left(ctx context.Context) (int64, error) {
	now, err := budget.look(ctx)
	return max(0, budget.Limit-now.used), err
}

// MakeRoom takes out the films of the oldest recordings until there is room for so many more bytes of this one. Only older ones go, so
// that sending old recordings does not push out newer ones; for one that somebody marked, any that is not marked. When it
// would not be enough, none goes, and the error is a *Full.
func (budget Budget) MakeRoom(ctx context.Context, recording Sent, need int64) error {
	may := func(sent Sent) bool {
		return sent.ID != recording.ID && (recording.Kept || sent.Started.Before(recording.Started))
	}
	_, err := budget.free(ctx, need, may)
	return err
}

// Trim takes out the films of the oldest recordings until what is there is within the limit, after somebody chose a lower one. It says
// how many left.
func (budget Budget) Trim(ctx context.Context) (int, error) {
	left, err := budget.free(ctx, 0, func(Sent) bool { return true })
	if full := (*Full)(nil); errors.As(err, &full) {
		err = nil // What is left is marked or not ours. The page says so.
	}
	return left, err
}

func (budget Budget) free(ctx context.Context, need int64, may func(Sent) bool) (left int, err error) {
	now, err := budget.look(ctx)
	if err != nil {
		return 0, err
	}
	over := now.used + need - budget.Limit
	if over <= 0 {
		return 0, nil
	}
	leaving, freed := []Sent{}, int64(0)
	for _, sent := range now.sent {
		if freed < over && !sent.Kept && sent.Bytes > 0 && may(sent) {
			leaving = append(leaving, sent)
			freed += sent.Bytes
		}
	}
	full := &Full{Limit: budget.Limit, Used: now.used, Need: need, Kept: now.kept(), Logs: now.logs(),
		Other: now.other}
	// For a new recording nothing leaves in vain. To come under a lower limit, everything helps.
	if freed < over && need > 0 {
		return 0, full
	}
	for _, sent := range leaving {
		if err := ctx.Err(); err != nil {
			return left, err
		}
		if budget.isKept(sent.ID) { // Somebody marked it just now.
			continue
		}
		if err := budget.TakeOut(sent.ID, madeRoom); err != nil {
			return left, err
		}
		left++
	}
	if freed < over {
		return left, full
	}
	// Taking out can go on for a while after it was asked for, and what is said of a size can be wrong. The storage knows.
	if now, err = budget.look(ctx); err != nil {
		return left, err
	}
	if now.used+need > budget.Limit {
		return left, ErrLeaving
	}
	return left, nil
}

func (budget Budget) isKept(id string) bool {
	return slices.ContainsFunc(budget.Sent(), func(sent Sent) bool { return sent.ID == id && sent.Kept })
}

// ErrLeaving means that older films are still being taken out: ask again later.
var ErrLeaving = errors.New("older films are still leaving the cloud")

func inWords(bytes int64) string {
	switch {
	case bytes >= 10*GB:
		return fmt.Sprintf("%.0f GB", float64(bytes)/GB)
	case bytes >= GB/10:
		return fmt.Sprintf("%.1f GB", float64(bytes)/GB)
	}
	return fmt.Sprintf("%d MB", (bytes+999_999)/1_000_000)
}
