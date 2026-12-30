// Package pretendrobot is the file server of a robot controller that is not there, for tests and for trying the fetching
// of the robot's own logs: SSH with SFTP, and in it one folder of this computer under the name that it has on a robot.
// It is for this computer only and gives files out without ever taking any.
package pretendrobot

import (
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"
)

// Folder is where a SystemCore without a USB stick has its logs.
const Folder = "/home/systemcore/logs"

// Server is a pretended robot controller.
type Server struct {
	Logs     string // The folder of this computer whose files it gives out.
	User     string
	Password string
	// Key says which controller it is; each has its own. A new one is made when it is nil.
	Key ed25519.PrivateKey

	mutex    sync.Mutex
	asked    map[byte]int
	logins   []string
	sent     int64
	listener net.Listener
}

// Listen starts to serve at an address such as "127.0.0.1:2022" and returns the one it got.
func (server *Server) Listen(address string) (string, error) {
	if server.Key == nil {
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			return "", err
		}
		server.Key = key
	}
	signer, err := ssh.NewSignerFromKey(server.Key)
	if err != nil {
		return "", err
	}
	config := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		server.mutex.Lock()
		server.logins = append(server.logins, meta.User())
		server.mutex.Unlock()
		if meta.User() != server.User || string(password) != server.Password {
			return nil, errors.New("no such login")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return "", err
	}
	server.listener, server.asked = listener, map[byte]int{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(conn, config)
		}
	}()
	return listener.Addr().String(), nil
}

// Close stops taking new connections.
func (server *Server) Close() { _ = server.listener.Close() }

// Asked is how often each kind of SFTP request came, by its number in the protocol.
func (server *Server) Asked() map[byte]int {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	asked := map[byte]int{}
	for kind, count := range server.asked {
		asked[kind] = count
	}
	return asked
}

// Logins are the users that somebody tried to be with a password.
func (server *Server) Logins() []string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return slices.Clone(server.logins)
}

// Sent is how many bytes of files went out.
func (server *Server) Sent() int64 {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return server.sent
}

func (server *Server) serve(conn net.Conn, config *ssh.ServerConfig) {
	defer conn.Close()
	_, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() != "session" {
			_ = incoming.Reject(ssh.UnknownChannelType, "files only")
			continue
		}
		channel, asks, err := incoming.Accept()
		if err != nil {
			return
		}
		go func() {
			for ask := range asks {
				files := ask.Type == "subsystem" && len(ask.Payload) > 4 && string(ask.Payload[4:]) == "sftp"
				_ = ask.Reply(files, nil)
				if files {
					go func() {
						server.files(channel)
						_ = channel.Close()
					}()
				}
			}
		}()
	}
}

func text(b []byte, value string) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(value))), value...)
}

func cut(b []byte) (string, []byte) {
	if len(b) < 4 || uint64(len(b)-4) < uint64(binary.BigEndian.Uint32(b)) {
		return "", nil
	}
	end := 4 + binary.BigEndian.Uint32(b)
	return string(b[4:end]), b[end:]
}

func about(info os.FileInfo) []byte {
	mode := uint32(0o100644)
	if info.IsDir() {
		mode = 0o040755
	}
	b := binary.BigEndian.AppendUint32(nil, 1|4|8)
	b = binary.BigEndian.AppendUint64(b, uint64(info.Size()))
	b = binary.BigEndian.AppendUint32(b, mode)
	at := uint32(info.ModTime().Unix())
	return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(b, at), at)
}

// files answers SFTP requests one after the other.
func (server *Server) files(channel io.ReadWriter) {
	open := map[string]*os.File{}
	listed := map[string]bool{}
	defer func() {
		for _, file := range open {
			_ = file.Close()
		}
	}()
	next := 0
	for {
		head := make([]byte, 5)
		if _, err := io.ReadFull(channel, head); err != nil {
			return
		}
		size := binary.BigEndian.Uint32(head)
		if size < 5 || size > 1<<20 {
			return
		}
		body := make([]byte, size-1)
		if _, err := io.ReadFull(channel, body); err != nil {
			return
		}
		kind, id, rest := head[4], body[:4], body[4:]
		server.mutex.Lock()
		server.asked[kind]++
		server.mutex.Unlock()
		reply := func(kind byte, body []byte) {
			packet := append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+5)), kind)
			_, _ = channel.Write(append(append(packet, id...), body...))
		}
		status := func(code uint32) { reply(101, text(text(binary.BigEndian.AppendUint32(nil, code), ""), "")) }
		first, rest := cut(rest)
		switch kind {
		case 1: // What version; this one has no number of its own.
			_, _ = channel.Write([]byte{0, 0, 0, 5, 2, 0, 0, 0, 3})
		case 3: // Open.
			if len(rest) < 4 || binary.BigEndian.Uint32(rest) != 1 {
				status(3) // For more than reading.
				continue
			}
			file, err := os.Open(filepath.Join(server.Logs, path.Base(first)))
			if err != nil || path.Dir(first) != Folder {
				status(2)
				continue
			}
			next++
			handle := fmt.Sprint("file", next)
			open[handle] = file
			reply(102, text(nil, handle))
		case 4: // Close.
			if file := open[first]; file != nil {
				_ = file.Close()
				delete(open, first)
			}
			status(0)
		case 5: // Read.
			file := open[first]
			if file == nil || len(rest) < 12 {
				status(4)
				continue
			}
			data := make([]byte, min(binary.BigEndian.Uint32(rest[8:]), 32<<10))
			count, _ := file.ReadAt(data, int64(binary.BigEndian.Uint64(rest)))
			if count == 0 {
				status(1)
				continue
			}
			server.mutex.Lock()
			server.sent += int64(count)
			server.mutex.Unlock()
			reply(103, text(nil, string(data[:count])))
		case 8: // What size.
			if file := open[first]; file != nil {
				if info, err := file.Stat(); err == nil {
					reply(105, about(info))
					continue
				}
			}
			status(4)
		case 11: // Open a folder.
			if first != Folder {
				status(2)
				continue
			}
			next++
			reply(102, text(nil, fmt.Sprint("folder", next)))
		case 12: // List it, all at once.
			entries, err := os.ReadDir(server.Logs)
			if listed[first] || err != nil {
				status(1)
				continue
			}
			listed[first] = true
			count, names := uint32(0), []byte{}
			for _, entry := range entries {
				if info, err := entry.Info(); err == nil {
					names = append(text(text(names, entry.Name()), ""), about(info)...)
					count++
				}
			}
			reply(104, append(binary.BigEndian.AppendUint32(nil, count), names...))
		default: // Writing, renaming, deleting and the like.
			status(8)
		}
	}
}
