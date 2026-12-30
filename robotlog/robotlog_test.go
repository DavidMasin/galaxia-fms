package robotlog

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/DavidMasin/galaxia-fms/robotlog/pretendrobot"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// logOf builds a log as WPILib writes it.
type logOf struct {
	buffer bytes.Buffer
	out    *writer
}

func newLog() *logOf {
	log := &logOf{}
	log.out = &writer{out: bufio.NewWriter(&log.buffer)}
	log.out.bytes([]byte("WPILOG\x00\x01\x05\x00\x00\x00extra"))
	return log
}

func (log *logOf) start(id uint32, atUs int64, name, kind string) {
	text := func(b []byte, text string) []byte {
		return append(binary.LittleEndian.AppendUint32(b, uint32(len(text))), text...)
	}
	payload := binary.LittleEndian.AppendUint32([]byte{controlStart}, id)
	log.out.record(0, atUs, text(text(text(payload, name), kind), "{}"))
}

func (log *logOf) finish(id uint32, atUs int64) {
	log.out.record(0, atUs, binary.LittleEndian.AppendUint32([]byte{controlFinish}, id))
}

func number(value int64) []byte { return binary.LittleEndian.AppendUint64(nil, uint64(value)) }

func (log *logOf) data() []byte {
	_ = log.out.out.Flush()
	return log.buffer.Bytes()
}

type seen struct {
	name  string
	atUs  int64
	value string
}

func readAll(t *testing.T, data []byte) []seen {
	in, err := newReader(bytes.NewReader(data))
	require.NoError(t, err)
	names, list := map[uint32]string{}, []seen{}
	for {
		record, err := in.next()
		if err != nil {
			require.ErrorIs(t, err, io.EOF)
			return list
		}
		if record.entry != 0 {
			require.Contains(t, names, record.entry, "a value before its start")
			list = append(list, seen{names[record.entry], record.atUs, string(record.payload)})
		} else if record.payload[0] == controlStart {
			name, _, _ := startOf(record.payload)
			names[binary.LittleEndian.Uint32(record.payload[1:])] = name
		}
	}
}

func TestCut(t *testing.T) {
	log := newLog()
	log.start(1, 100, "NT:/Arm", "string")
	log.start(2, 100, "systemTime", "int64")
	log.start(3, 100, "console", "string")
	log.start(4, 100, "/.schema/struct:Pose2d", "structschema")
	log.start(5, 100, "gone", "string")
	log.start(6, 100, "late", "string")
	log.out.record(4, 150, []byte("double x"))
	log.out.record(1, 200, []byte("a"))
	log.out.record(5, 210, []byte("x"))
	log.finish(5, 220)
	log.start(5, 230, "reused", "string")
	log.out.record(5, 240, []byte("r"))
	log.out.record(2, 300, number(1_000_000))
	log.out.record(3, 900, []byte("printed long ago"))
	log.out.record(1, 1000, []byte("b"))
	log.out.record(6, 990, []byte("out of order"))
	log.out.record(3, 1200, []byte("printed now"))
	log.out.record(1, 2000, []byte("c"))
	log.out.record(1, 2001, []byte("after"))
	whole := log.data()

	var out bytes.Buffer
	watched := 0
	part, err := Cut(bytes.NewReader(whole), &out, 1000, 2000, Watch{
		Wants: func(name, _ string) bool { return name == "NT:/Arm" },
		Value: func(string, string, int64, []byte) { watched++ },
	})
	require.NoError(t, err)
	assert.Equal(t, 4, watched)
	assert.Equal(t, Part{Values: 3, Bytes: int64(out.Len()), BeginUs: 150, EndUs: 2001, WallUs: 1_000_700}, part)
	assert.Equal(t, []seen{
		{"NT:/Arm", 1000, "a"}, {"systemTime", 1000, string(number(1_000_700))}, {"/.schema/struct:Pose2d", 1000, "double x"},
		{"reused", 1000, "r"}, {"NT:/Arm", 1000, "b"}, {"late", 1000, "out of order"}, {"console", 1200, "printed now"},
		{"NT:/Arm", 2000, "c"},
	}, readAll(t, out.Bytes()))

	// Wherever a log ends or is damaged, there is a log up to there and nothing worse.
	for end := range whole {
		_, err = Cut(bytes.NewReader(whole[:end]), io.Discard, 1000, 2000, Watch{})
		assert.True(t, err == nil || errors.Is(err, ErrNotALog))
		damaged := bytes.Clone(whole)
		damaged[end] ^= 0xff
		_, _ = Cut(bytes.NewReader(damaged), io.Discard, 1000, 2000, Watch{})
	}
}

// longLog is a log that a program goes on with: each round adds to it.
func longLog(log *logOf, fromUs int64, values int) {
	for i := range values {
		log.out.record(1, fromUs+int64(i)*1000, bytes.Repeat([]byte{byte(i)}, 100))
	}
}

func always() error { return nil }

func TestFetchOnlyWhatIsNew(t *testing.T) {
	folder := t.TempDir()
	server := &pretendrobot.Server{Logs: folder, User: "systemcore", Password: "systemcore"}
	address, err := server.Listen("127.0.0.1:0")
	require.NoError(t, err)
	defer server.Close()
	log := newLog()
	log.start(1, 5000, "NT:/Value", "raw")
	longLog(log, 5000, 1000)
	name := filepath.Join(folder, "WPILIB_TBD_0123.wpilog")
	require.NoError(t, os.WriteFile(name, log.data(), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "notes.txt"), []byte("not a log"), 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(folder, "folder.wpilog"), 0o755))

	fingerprints := []string{}
	robot, err := Dial(t.Context(), address, UsualLogins(), func(key string) bool {
		fingerprints = append(fingerprints, key)
		return true
	})
	require.NoError(t, err)
	defer robot.Close()
	assert.Equal(t, "systemcore", robot.User())
	files, err := robot.Files()
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, pretendrobot.Folder, files[0].Folder)

	copies := Copies{Folder: filepath.Join(t.TempDir(), "copies")}
	limits := Limits{MostBytes: 10 << 20, Rate: math.MaxInt32, May: always}
	copied, err := copies.Fetch(t.Context(), robot, files[0], 6000, limits)
	require.NoError(t, err)
	got, _ := os.ReadFile(copied)
	assert.Equal(t, log.data(), got)

	// It grows and gets another name, as when a Driver Station connects.
	before := server.Sent()
	longLog(log, 2_000_000, 500)
	require.NoError(t, os.Remove(name))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "WPILIB_20261229_200000.wpilog"), log.data(), 0o644))
	files, err = robot.Files()
	require.NoError(t, err)
	again, err := copies.Fetch(t.Context(), robot, files[0], 6000, limits)
	require.NoError(t, err)
	assert.Equal(t, copied, again)
	got, _ = os.ReadFile(again)
	assert.Equal(t, log.data(), got)
	assert.Less(t, server.Sent()-before, int64(500*110+3*headBytes))

	_, err = copies.Fetch(t.Context(), robot, files[0], 4000, limits)
	assert.ErrorIs(t, err, ErrLater)
	require.NoError(t, os.WriteFile(copied, []byte("something else"), 0o644))
	limits.MostBytes = 1000
	_, err = copies.Fetch(t.Context(), robot, files[0], 6000, limits)
	assert.ErrorIs(t, err, ErrTooLarge)
	limits.MostBytes = 10 << 20
	_, err = copies.Fetch(t.Context(), robot, files[0], 6000, limits)
	require.NoError(t, err)
	got, _ = os.ReadFile(copied)
	assert.Equal(t, log.data(), got)

	// Nothing but listing and reading was ever asked for.
	for kind := range server.Asked() {
		assert.Contains(t, []byte{sftpInit, sftpOpen, sftpClose, sftpRead, sftpFstat, sftpOpendir, sftpReaddir}, kind)
	}
	copies.Tidy(0)
	left, _ := os.ReadDir(copies.Folder)
	assert.Empty(t, left)
}

func TestFetchStopsAtOnceAndGoesOn(t *testing.T) {
	folder := t.TempDir()
	server := &pretendrobot.Server{Logs: folder, User: "lvuser"}
	address, err := server.Listen("127.0.0.1:0")
	require.NoError(t, err)
	defer server.Close()
	log := newLog()
	log.start(1, 0, "NT:/Value", "raw")
	longLog(log, 0, 20_000)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a.wpilog"), log.data(), 0o644))
	robot, err := Dial(t.Context(), address, UsualLogins(), func(string) bool { return true })
	require.NoError(t, err)
	defer robot.Close()
	files, err := robot.Files()
	require.NoError(t, err)

	enabled := errors.New("enabled")
	asked := 0
	copies := Copies{Folder: t.TempDir()}
	limits := Limits{MostBytes: 10 << 20, Rate: math.MaxInt32, May: func() error {
		if asked++; asked > 10 {
			return enabled
		}
		return nil
	}}
	_, err = copies.Fetch(t.Context(), robot, files[0], 10, limits)
	assert.ErrorIs(t, err, enabled)
	sent := server.Sent()
	assert.Less(t, sent, int64(11*mostRead))

	// The rate holds, and what was fetched is not fetched again.
	limits.May, limits.Rate = always, 4_000_000
	started := time.Now()
	copied, err := copies.Fetch(t.Context(), robot, files[0], 10, limits)
	require.NoError(t, err)
	fetched := server.Sent() - sent
	assert.LessOrEqual(t, fetched, int64(len(log.data()))-sent+3*headBytes)
	assert.Greater(t, time.Since(started).Seconds(), float64(fetched-3*headBytes-mostRead)/4e6*0.9)
	got, _ := os.ReadFile(copied)
	assert.Equal(t, log.data(), got)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	copies.Tidy(0)
	_, err = copies.Fetch(ctx, robot, files[0], 10, limits)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestDialSendsNoPasswordToAnotherRobot(t *testing.T) {
	server := &pretendrobot.Server{Logs: t.TempDir(), User: "programmer", Password: "arm87"}
	address, err := server.Listen("127.0.0.1:0")
	require.NoError(t, err)
	defer server.Close()
	_, err = Dial(t.Context(), address, []Login{{"programmer", "arm87"}}, func(string) bool { return false })
	assert.ErrorIs(t, err, ErrOtherRobot)
	assert.Empty(t, server.Logins())
	_, err = Dial(t.Context(), address, []Login{{"programmer", "hunter2"}}, func(string) bool { return true })
	assert.ErrorIs(t, err, ErrLogin)
	assert.NotContains(t, err.Error(), "hunter2")
	robot, err := Dial(t.Context(), address, []Login{{"programmer", "arm87"}}, func(string) bool { return true })
	require.NoError(t, err)
	robot.Close()
}

// What OpenSSH's own server answers is what a SystemCore answers, as it runs the same one.
func TestWithTheServerOfOpenSsh(t *testing.T) {
	program := ""
	for _, path := range []string{"/usr/lib/openssh/sftp-server", "/usr/libexec/sftp-server"} {
		if _, err := os.Stat(path); err == nil {
			program = path
		}
	}
	if program == "" {
		t.Skip("no sftp-server on this computer")
	}
	folder := t.TempDir()
	log := newLog()
	log.start(1, 0, "NT:/Value", "raw")
	longLog(log, 0, 2000)
	path := filepath.Join(folder, "a.wpilog")
	require.NoError(t, os.WriteFile(path, log.data(), 0o644))
	command := exec.Command(program, "-R")
	in, _ := command.StdinPipe()
	out, _ := command.StdoutPipe()
	require.NoError(t, command.Start())
	defer func() {
		_ = in.Close()
		_ = command.Wait()
	}()
	client, err := newSftp(out, in)
	require.NoError(t, err)
	found, err := client.list(folder)
	require.NoError(t, err)
	assert.True(t, found["a.wpilog"].regular)
	assert.Equal(t, int64(len(log.data())), found["a.wpilog"].size)
	assert.WithinDuration(t, time.Now(), found["a.wpilog"].modified, time.Minute)
	assert.False(t, found[".."].regular)
	_, err = client.list(folder + "/no")
	assert.ErrorIs(t, err, errNoFile)
	handle, err := client.open(path)
	require.NoError(t, err)
	about, err := client.stat(handle)
	require.NoError(t, err)
	data := []byte{}
	for int64(len(data)) < about.size {
		more, err := client.read(handle, int64(len(data)), mostRead)
		require.NoError(t, err)
		data = append(data, more...)
	}
	assert.Equal(t, log.data(), data)
	_, err = client.read(handle, about.size, 10)
	assert.ErrorIs(t, err, io.EOF)
	client.close(handle)
}
