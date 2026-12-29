package camera

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

const maxBoxBytes = 8 << 20

// videoStream passes one camera's live video on to whoever watches. The video is a fragmented MP4: a start that every
// watcher needs first, and then pieces of a fraction of a second. Browsers play it as it comes, beginning at the first
// whole picture in it.
type videoStream struct {
	mutex    sync.Mutex
	start    []byte
	watchers map[chan []byte]bool
	ended    bool
	each     func(piece []byte) // Sees every piece; may be nil.
}

func newVideoStream() *videoStream {
	return &videoStream{watchers: map[chan []byte]bool{}}
}

// watch gives a channel with the start and every piece from now on. It is closed when the video ends or the watcher
// falls behind.
func (stream *videoStream) watch() chan []byte {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()
	pieces := make(chan []byte, 64)
	if stream.ended {
		close(pieces)
		return pieces
	}
	if stream.start != nil {
		pieces <- stream.start
	}
	stream.watchers[pieces] = true
	return pieces
}

func (stream *videoStream) leave(pieces chan []byte) {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()
	if stream.watchers[pieces] {
		delete(stream.watchers, pieces)
		close(pieces)
	}
}

func (stream *videoStream) send(piece []byte) {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()
	if stream.start == nil {
		stream.start = piece
	}
	for pieces := range stream.watchers {
		select {
		case pieces <- piece:
		default:
			// A gap would break the video, so this one has to begin again, at now: what still waits for it is old.
			delete(stream.watchers, pieces)
			for range len(pieces) {
				select {
				case <-pieces:
				default:
				}
			}
			close(pieces)
		}
	}
}

func (stream *videoStream) end() {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()
	stream.ended = true
	for pieces := range stream.watchers {
		delete(stream.watchers, pieces)
		close(pieces)
	}
}

func (stream *videoStream) isOver() bool {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()
	return stream.ended
}

// readFrom cuts a fragmented MP4 into its start (up to the moov box) and pieces (each up to an mdat box) and sends them
// on, until the video ends.
func (stream *videoStream) readFrom(source io.Reader) error {
	reader := bufio.NewReaderSize(source, 1<<16)
	var piece []byte
	started := false
	for {
		var header [8]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		size, kind := binary.BigEndian.Uint32(header[:4]), string(header[4:])
		if size < 8 || size > maxBoxBytes || int(size)+len(piece) > maxBoxBytes {
			return errors.New("not a live video")
		}
		at := len(piece)
		piece = append(piece, make([]byte, size)...)
		copy(piece[at:], header[:])
		if _, err := io.ReadFull(reader, piece[at+8:]); err != nil {
			return err
		}
		if kind == "moov" && !started || kind == "mdat" && started {
			started = true
			if stream.isOver() {
				return errors.New("this video is not wanted any more")
			}
			if stream.each != nil {
				stream.each(piece)
			}
			stream.send(piece)
			piece = nil
		}
	}
}
