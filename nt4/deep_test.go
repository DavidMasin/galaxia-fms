package nt4

import (
	"bytes"
	"github.com/stretchr/testify/assert"
	"testing"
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
