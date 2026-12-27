package guard

import (
	"context"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestProbeTriesOnlyPrivateAddresses(t *testing.T) {
	begun := time.Now()
	assert.Empty(t, Probe(context.Background(), []string{"8.8.8.8", "127.0.0.1", "fe80::1", "a name", "0.0.0.0"}))
	assert.Less(t, time.Since(begun), time.Second)
}
