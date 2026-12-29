package nt4

import (
	"bytes"
	"github.com/stretchr/testify/assert"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A value of lists within lists, a byte for each, must be refused and not followed to the end: Go ends the whole program
// when a goroutine's stack is full, and that program is the FMS.
func TestAValueOfListsWithinListsIsRefused(t *testing.T) {
	for _, code := range []byte{0x91, 0x81} {
		_, _, err := decodeValue(bytes.Repeat([]byte{code}, 20_000_000))
		assert.Error(t, err)
	}
	// What robots really send is not deep.
	value, rest, err := decodeValue([]byte{0x94, 0x01, 0x02, 0x11, 0x92, 0x91, 0x01, 0x90})
	assert.NoError(t, err)
	assert.Empty(t, rest)
	assert.Equal(t, []any{int64(1), int64(2), int64(17), []any{[]any{int64(1)}, []any{}}}, value)
}

// FuzzDecodeValue gives the reader whatever a server could send. It must answer, never panic, and never hold more than
// the message is long.
func FuzzDecodeValue(f *testing.F) {
	f.Add([]byte{0x94, 0x01, 0x02, 0x11, 0x92, 0x91, 0x01, 0x90})
	f.Add([]byte{0xdd, 0xff, 0xff, 0xff, 0xff, 0x01})
	f.Add([]byte{0xdf, 0xff, 0xff, 0xff, 0xff, 0xa1, 0x61, 0xc0})
	f.Add([]byte{0xc6, 0xff, 0xff, 0xff, 0xff})
	f.Add([]byte{0xdb, 0x80, 0x00, 0x00, 0x00, 0x61})
	f.Fuzz(func(t *testing.T, data []byte) {
		for len(data) > 0 {
			var err error
			if _, data, err = decodeValue(data); err != nil {
				return
			}
		}
	})
}

// A robot tells a client that subscribes what each topic was last set to. The test server does too, or a test whose
// write comes a moment before the subscription waits for a value that never comes.
func TestTheTestServerTellsWhatWasSetBefore(t *testing.T) {
	server := NewTestServer(t)
	writer, err := Dial(t.Context(), server.Address(), "writer")
	assert.NoError(t, err)
	defer writer.Close()
	publisher, err := writer.Publish("/Ask/lamp", "boolean")
	assert.NoError(t, err)
	assert.NoError(t, publisher.Set(true))
	assert.Eventually(t, func() bool { return server.Value("/Ask/lamp") == true }, 5*time.Second, 5*time.Millisecond)

	reader, err := Dial(t.Context(), server.Address(), "reader")
	assert.NoError(t, err)
	defer reader.Close()
	got := make(chan Value, 4)
	assert.NoError(t, reader.Subscribe([]string{"/Ask/"}, true, func(value Value) { got <- value }))
	select {
	case value := <-got:
		assert.Equal(t, "/Ask/lamp", value.Topic)
		assert.Equal(t, true, value.Value)
	case <-time.After(5 * time.Second):
		t.Fatal("the value that was set before is not told")
	}
}

// Windows sets the clock of a computer anew when it finds the time, by hours on one whose battery is flat. From then on
// the robot's times must again be told in this computer's time: the Robot page calls old what seems to be an hour old.
func TestTheClockOfThisComputerIsSetAnew(t *testing.T) {
	robot := NewServer()
	served := httptest.NewServer(robot)
	defer served.Close()
	client, err := Dial(t.Context(), strings.TrimPrefix(served.URL, "http://"), "reader")
	assert.NoError(t, err)
	defer client.Close()
	behind := func() time.Duration {
		return time.UnixMicro(nowUs()).Sub(client.LocalTime(robot.timeUs())).Abs()
	}
	assert.Less(t, behind(), 200*time.Millisecond)

	t.Cleanup(func() { clockShiftUs.Store(0) })
	for _, jump := range []time.Duration{time.Hour, -3 * time.Hour} {
		clockShiftUs.Add(jump.Microseconds())
		assert.Eventually(t, func() bool { return behind() < 200*time.Millisecond }, 3*syncInterval, 20*time.Millisecond,
			"after a jump of %v the robot's times stay off", jump)
	}
}
