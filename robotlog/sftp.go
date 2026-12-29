package robotlog

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// The part of SFTP (version 3, draft-ietf-secsh-filexfer-02) that lists folders and reads files. A library would bring
// the calls that write, rename and delete along; here they do not exist, so no mistake elsewhere can use them.
const (
	sftpInit     = 1
	sftpVersion  = 2
	sftpOpen     = 3
	sftpClose    = 4
	sftpRead     = 5
	sftpFstat    = 8
	sftpOpendir  = 11
	sftpReaddir  = 12
	sftpStatus   = 101
	sftpHandle   = 102
	sftpData     = 103
	sftpName     = 104
	sftpAttrs    = 105
	openToRead   = 1
	statusEnd    = 1
	statusNoFile = 2
	statusDenied = 3

	hasSize        = 1
	hasOwner       = 2
	hasPermissions = 4
	hasTimes       = 8
	hasExtended    = 1 << 31
	kindOfFile     = 0o170000
	regularFile    = 0o100000

	// Every server gives this much at once.
	mostRead       = 32 << 10
	mostPacket     = 1 << 20
	mostFilesAsked = 5000
)

var (
	errNoFile = errors.New("it is not there")
	errDenied = errors.New("the login may not read it")
)

type sftpClient struct {
	in   io.Reader
	out  io.Writer
	next uint32
}

type attributes struct {
	size     int64
	regular  bool
	modified time.Time
}

func newSftp(in io.Reader, out io.Writer) (*sftpClient, error) {
	client := &sftpClient{in: in, out: out}
	if err := client.send(sftpInit, binary.BigEndian.AppendUint32(nil, 3)); err != nil {
		return nil, err
	}
	kind, _, err := client.receive()
	if err == nil && kind != sftpVersion {
		err = errors.New("the robot's file server gives an answer that is not understood")
	}
	return client, err
}

func (client *sftpClient) send(kind byte, body []byte) error {
	packet := append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+1)), kind)
	_, err := client.out.Write(append(packet, body...))
	return err
}

func (client *sftpClient) receive() (byte, []byte, error) {
	head := make([]byte, 5)
	if _, err := io.ReadFull(client.in, head); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(head)
	if size < 1 || size > mostPacket {
		return 0, nil, errors.New("the robot's file server gives an answer that is not understood")
	}
	body := make([]byte, size-1)
	_, err := io.ReadFull(client.in, body)
	return head[4], body, err
}

// ask sends one request and waits for its answer. A refusal comes back as an error, the end of a file as io.EOF.
func (client *sftpClient) ask(kind, wanted byte, body []byte) (*fields, error) {
	client.next++
	if err := client.send(kind, append(binary.BigEndian.AppendUint32(nil, client.next), body...)); err != nil {
		return nil, err
	}
	got, data, err := client.receive()
	if err != nil {
		return nil, err
	}
	answer := &fields{rest: data}
	if answer.number() != client.next || answer.short || got != wanted && got != sftpStatus {
		return nil, errors.New("the robot's file server gives an answer that is not understood")
	}
	if got != sftpStatus {
		return answer, nil
	}
	switch code := answer.number(); code {
	case 0:
		return answer, nil
	case statusEnd:
		return nil, io.EOF
	case statusNoFile:
		return nil, errNoFile
	case statusDenied:
		return nil, errDenied
	default:
		return nil, fmt.Errorf("the robot's file server refuses (%d)", code)
	}
}

func appendText(b []byte, text string) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(text))), text...)
}

func (client *sftpClient) open(path string) (string, error) {
	body := binary.BigEndian.AppendUint32(appendText(nil, path), openToRead)
	answer, err := client.ask(sftpOpen, sftpHandle, binary.BigEndian.AppendUint32(body, 0))
	if err != nil {
		return "", err
	}
	return answer.text(), nil
}

func (client *sftpClient) close(handle string) {
	_, _ = client.ask(sftpClose, sftpStatus, appendText(nil, handle)) // Nothing was written, so nothing can be lost.
}

func (client *sftpClient) stat(handle string) (attributes, error) {
	answer, err := client.ask(sftpFstat, sftpAttrs, appendText(nil, handle))
	if err != nil {
		return attributes{}, err
	}
	return answer.attributes(), nil
}

func (client *sftpClient) read(handle string, at int64, most int) ([]byte, error) {
	body := binary.BigEndian.AppendUint64(appendText(nil, handle), uint64(at))
	answer, err := client.ask(sftpRead, sftpData, binary.BigEndian.AppendUint32(body, uint32(min(most, mostRead))))
	if err != nil {
		return nil, err
	}
	data := answer.text()
	if len(data) == 0 || len(data) > most {
		return nil, errors.New("the robot's file server gives an answer that is not understood")
	}
	return []byte(data), nil
}

// list gives what is in a folder, by name.
func (client *sftpClient) list(folder string) (map[string]attributes, error) {
	answer, err := client.ask(sftpOpendir, sftpHandle, appendText(nil, folder))
	if err != nil {
		return nil, err
	}
	handle := answer.text()
	defer client.close(handle)
	found := map[string]attributes{}
	for len(found) < mostFilesAsked {
		answer, err = client.ask(sftpReaddir, sftpName, appendText(nil, handle))
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return nil, err
		}
		for range answer.number() {
			name := answer.text()
			_ = answer.text() // The line that ls would print.
			about := answer.attributes()
			if answer.short {
				return nil, errors.New("the robot's file server gives an answer that is not understood")
			}
			found[name] = about
		}
	}
	return found, nil
}

// fields takes an answer apart. Once something is missing, everything after it is empty.
type fields struct {
	rest  []byte
	short bool
}

func (fields *fields) take(count uint64) []byte {
	if uint64(len(fields.rest)) < count {
		fields.short, fields.rest = true, nil
		return make([]byte, min(count, 8))
	}
	taken := fields.rest[:count]
	fields.rest = fields.rest[count:]
	return taken
}

func (fields *fields) number() uint32 { return binary.BigEndian.Uint32(fields.take(4)) }

func (fields *fields) text() string {
	length := uint64(fields.number())
	if text := fields.take(length); !fields.short {
		return string(text)
	}
	return ""
}

func (fields *fields) attributes() attributes {
	found := attributes{}
	flags := fields.number()
	if flags&hasSize != 0 {
		found.size = int64(binary.BigEndian.Uint64(fields.take(8)))
	}
	if flags&hasOwner != 0 {
		fields.take(8)
	}
	if flags&hasPermissions != 0 {
		found.regular = fields.number()&kindOfFile == regularFile
	}
	if flags&hasTimes != 0 {
		fields.take(4)
		found.modified = time.Unix(int64(fields.number()), 0)
	}
	if flags&hasExtended != 0 {
		for count := fields.number(); count > 0 && !fields.short; count-- {
			fields.text()
			fields.text()
		}
	}
	return found
}
