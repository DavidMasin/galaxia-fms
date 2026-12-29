package storage

import (
	"context"
	"io"
	"sync"
	"time"
)

// NoLimit is the rate at which nothing is held back.
const NoLimit int64 = -1

// Limit holds back everything a store sends and reads. It can be changed at any moment, also in the middle of a file.
type Limit struct {
	mutex   sync.Mutex
	rate    int64
	next    time.Time
	changed chan struct{}
}

func newLimit() *Limit {
	return &Limit{rate: NoLimit, changed: make(chan struct{})}
}

// Set changes the limit, in bytes a second. 0 stands still until it is changed again.
func (limit *Limit) Set(bytesPerSecond int64) {
	limit.mutex.Lock()
	defer limit.mutex.Unlock()
	if limit.rate == bytesPerSecond {
		return
	}
	limit.rate = bytesPerSecond
	limit.next = time.Time{}
	close(limit.changed)
	limit.changed = make(chan struct{})
}

// piece is how much to take at once: a fifth of a second's worth, so that a change is felt soon.
func (limit *Limit) piece() int {
	limit.mutex.Lock()
	defer limit.mutex.Unlock()
	if limit.rate < 0 {
		return 64 << 10
	}
	return int(min(max(limit.rate/5, 512), 64<<10))
}

// wait returns when so many bytes may go.
func (limit *Limit) wait(ctx context.Context, bytes int) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		limit.mutex.Lock()
		rate, changed := limit.rate, limit.changed
		now := time.Now()
		if rate < 0 {
			limit.mutex.Unlock()
			return nil
		}
		var timer <-chan time.Time
		if rate > 0 {
			if !limit.next.After(now) {
				limit.next = now.Add(time.Duration(bytes) * time.Second / time.Duration(rate))
				limit.mutex.Unlock()
				return nil
			}
			timer = time.After(limit.next.Sub(now))
		}
		limit.mutex.Unlock()
		select {
		case <-ctx.Done():
		case <-changed:
		case <-timer:
		}
	}
}

// reader holds back a reader.
func (limit *Limit) reader(ctx context.Context, from io.Reader) io.Reader {
	return &limitedReader{ctx, limit, from}
}

type limitedReader struct {
	ctx   context.Context
	limit *Limit
	from  io.Reader
}

func (reader *limitedReader) Read(into []byte) (int, error) {
	if piece := reader.limit.piece(); len(into) > piece {
		into = into[:piece]
	}
	if len(into) == 0 {
		return 0, nil
	}
	if err := reader.limit.wait(reader.ctx, len(into)); err != nil {
		return 0, err
	}
	return reader.from.Read(into)
}
