// Logs in WPILib's data log format, as far as lining them up needs it: records are moved in time and put after each
// other, and their contents are passed on as they are. The format is in datalog/doc/datalog.adoc of WPILib.

package timing

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

// A record above this means that the file is damaged.
const mostRecordBytes = 64 << 20

var errNotALog = errors.New("this is not a WPILib data log")

type record struct {
	entry   uint32 // 0 is a control record.
	atUs    int64
	payload []byte // Only until the next one is read.
}

type logReader struct {
	in      *bufio.Reader
	payload []byte
}

func newLogReader(from io.Reader) (*logReader, error) {
	reader := &logReader{in: bufio.NewReaderSize(from, 1<<17)}
	var head [12]byte
	if _, err := io.ReadFull(reader.in, head[:]); err != nil || string(head[:6]) != "WPILOG" {
		return nil, errNotALog
	}
	if _, err := reader.in.Discard(int(binary.LittleEndian.Uint32(head[8:]))); err != nil {
		return nil, errNotALog
	}
	return reader, nil
}

// next gives io.EOF at the end, and also where a file breaks off in the middle of a record, as after a power cut.
func (reader *logReader) next() (record, error) {
	sizes, err := reader.in.ReadByte()
	if err != nil {
		return record{}, ended(err)
	}
	var fields [3]uint64
	for i, count := range []int{int(sizes&3) + 1, int(sizes>>2&3) + 1, int(sizes>>4&7) + 1} {
		for shift := range count {
			one, err := reader.in.ReadByte()
			if err != nil {
				return record{}, ended(err)
			}
			fields[i] |= uint64(one) << (8 * shift)
		}
	}
	if fields[1] > mostRecordBytes {
		return record{}, errors.New("the log is damaged")
	}
	if uint64(cap(reader.payload)) < fields[1] {
		reader.payload = make([]byte, fields[1])
	}
	reader.payload = reader.payload[:fields[1]]
	if _, err := io.ReadFull(reader.in, reader.payload); err != nil {
		return record{}, ended(err)
	}
	return record{uint32(fields[0]), int64(fields[2]), reader.payload}, nil
}

func ended(err error) error {
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return io.EOF
	}
	return err
}

// entry is a name in a log.
type entry struct {
	name, kind, metadata string
}

const (
	controlStart    = 0
	controlMetadata = 2
)

// started reads the control record that begins an entry.
func started(payload []byte) (id uint32, begun entry, ok bool) {
	if len(payload) < 5 || payload[0] != controlStart {
		return 0, begun, false
	}
	rest := payload[5:]
	for _, text := range []*string{&begun.name, &begun.kind, &begun.metadata} {
		if len(rest) < 4 || uint64(len(rest)-4) < uint64(binary.LittleEndian.Uint32(rest)) {
			return 0, begun, false
		}
		size := binary.LittleEndian.Uint32(rest)
		*text, rest = string(rest[4:4+size]), rest[4+size:]
	}
	return binary.LittleEndian.Uint32(payload[1:]), begun, true
}

type logWriter struct {
	to      *bufio.Writer
	entries map[[2]string]uint32 // By name and kind.
}

func newLogWriter(to io.Writer) *logWriter {
	writer := &logWriter{to: bufio.NewWriterSize(to, 1<<17), entries: map[[2]string]uint32{}}
	_, _ = writer.to.Write(appendText([]byte("WPILOG\x00\x01"), `{"program":"Galaxia FMS"}`)) // Flush tells the error.
	return writer
}

func appendText(b []byte, text string) []byte {
	return append(binary.LittleEndian.AppendUint32(b, uint32(len(text))), text...)
}

func (writer *logWriter) write(id uint32, atUs int64, payload []byte) {
	head, sizes := []byte{0}, [3]int{}
	for i, value := range []uint64{uint64(id), uint64(len(payload)), uint64(max(atUs, 0))} {
		for sizes[i] = 1; ; sizes[i]++ {
			head = append(head, byte(value))
			if value >>= 8; value == 0 {
				break
			}
		}
	}
	head[0] = byte(sizes[0] - 1 | (sizes[1]-1)<<2 | (sizes[2]-1)<<4)
	_, _ = writer.to.Write(head)
	_, _ = writer.to.Write(payload)
}

// entry gives the number of a name, and begins it when it is new.
func (writer *logWriter) entry(wanted entry, atUs int64) uint32 {
	key := [2]string{wanted.name, wanted.kind}
	id, known := writer.entries[key]
	if !known {
		id = uint32(len(writer.entries) + 1)
		writer.entries[key] = id
		payload := binary.LittleEndian.AppendUint32([]byte{controlStart}, id)
		payload = appendText(appendText(appendText(payload, wanted.name), wanted.kind), wanted.metadata)
		writer.write(0, atUs, payload)
	}
	return id
}

// Start gives the moment that DogLog Studio counts a log from, in microseconds of the log's own clock: that of the
// earliest value, wherever in the file it is. The records that begin an entry do not count.
func Start(log io.Reader) (int64, error) {
	reader, err := newLogReader(log)
	if err != nil {
		return 0, err
	}
	earliest := int64(-1)
	for {
		one, err := reader.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, err
		}
		if one.entry != 0 && one.atUs >= 0 && (earliest < 0 || one.atUs < earliest) {
			earliest = one.atUs
		}
	}
	if earliest < 0 {
		return 0, errors.New("the log holds no values")
	}
	return earliest, nil
}
