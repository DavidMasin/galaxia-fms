package load

import (
	"context"
	"io"
	"sync"
	"time"
)

const (
	// What is taken at once. At the slowest rate it is half a second's worth, so a change of the rate is felt soon.
	uploadPiece = 16 << 10
	// How far an upload may catch up after it was woken late.
	catchUp = 100 * time.Millisecond
)

// line is the turn that all uploads of this program take on the connection.
type line struct {
	sync.Mutex
	free time.Time // When the next piece may go.
}

var internet line

type uploading struct {
	ctx  context.Context
	body io.Reader
}

// Upload gives a body that is read no faster than uploads may be now, together with all others of this program. It
// stands still while they have to wait. That can be longer than a server's patience: send that part again then.
func Upload(ctx context.Context, body io.Reader) io.Reader { return &uploading{ctx, body} }

func (upload *uploading) Read(into []byte) (int, error) {
	// Before reading, as what was read is as good as sent. The turn is for what was read last time then.
	if err := internet.wait(upload.ctx); err != nil {
		return 0, err
	}
	count, err := upload.body.Read(into[:min(len(into), uploadPiece)])
	internet.took(count)
	return count, err
}

func (line *line) wait(ctx context.Context) error {
	for {
		if Now().BytesPerSecond <= 0 {
			if err := sleep(ctx, askEvery/4); err != nil {
				return err
			}
			continue
		}
		line.Lock()
		left := time.Until(line.free)
		line.Unlock()
		if left <= 0 {
			return ctx.Err()
		}
		if err := sleep(ctx, min(left, askEvery/4)); err != nil {
			return err
		}
	}
}

func (line *line) took(count int) {
	rate := Now().BytesPerSecond
	if rate <= 0 {
		return
	}
	line.Lock()
	defer line.Unlock()
	if earliest := time.Now().Add(-catchUp); line.free.Before(earliest) {
		line.free = earliest
	}
	line.free = line.free.Add(time.Duration(float64(count) / float64(rate) * float64(time.Second)))
}
