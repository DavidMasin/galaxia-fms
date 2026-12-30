package main

import (
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

const linePiece = 4 << 10

// line is an internet connection of a certain speed. Who sends takes turns, piece by piece, as on a real one: four
// uploads get four times as much of it as one stream.
type line struct {
	bytesPerSecond float64
	turn           sync.Mutex
	free           time.Time
}

func (line *line) pass(count int) {
	line.turn.Lock()
	defer line.turn.Unlock()
	if now := time.Now(); line.free.Before(now.Add(-20 * time.Millisecond)) {
		line.free = now
	}
	line.free = line.free.Add(time.Duration(float64(count) / line.bytesPerSecond * float64(time.Second)))
	time.Sleep(time.Until(line.free))
}

// open takes connections at one address and passes them on to another one, at the line's speed.
func (line *line) open(at, to string) error {
	listener, err := net.Listen("tcp", at)
	if err != nil {
		return err
	}
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer from.Close()
				onward, err := net.Dial("tcp", to)
				if err != nil {
					return
				}
				defer onward.Close()
				// What the system itself would keep for a slow reader hides from the sender that the line is full.
				_ = from.(*net.TCPConn).SetReadBuffer(64 << 10)
				go func() { _, _ = io.Copy(from, onward); _ = from.Close() }()
				piece := make([]byte, linePiece)
				for {
					count, err := from.Read(piece)
					if count > 0 {
						line.pass(count)
						if _, err := onward.Write(piece[:count]); err != nil {
							return
						}
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	return nil
}

// sink is a server at the other end of the line that takes uploads and throws them away.
func (line *line) sink() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go func() {
		_ = http.Serve(listener, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
		}))
	}()
	const at = "127.0.0.1:19370"
	return "http://" + at + "/", line.open(at, listener.Addr().String())
}
