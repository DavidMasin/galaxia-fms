package disk

import (
	"errors"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestWarning(t *testing.T) {
	left := func(bytes uint64, err error) func(string) (uint64, error) {
		return func(string) (uint64, error) { return bytes, err }
	}
	assert.Equal(t, "", warning(".", left(almostFull, nil)))
	assert.Equal(t, "", warning(".", left(0, errors.New("not known"))))
	assert.Contains(t, warning(".", left(12<<20, nil)), "almost full (12 MB left)")
	assert.Contains(t, warning(".", left(0, nil)), "(0 MB left)")

	free, err := Free(t.TempDir())
	assert.Nil(t, err)
	assert.Positive(t, free)
}
