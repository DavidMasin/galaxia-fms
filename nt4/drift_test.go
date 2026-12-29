package nt4

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAComparisonOfTheClocksGetsOld(t *testing.T) {
	client := &Client{bestRttUs: 2000, comparedAt: time.Now()}
	assert.InDelta(t, time.Millisecond, client.ClockWithin(), float64(100*time.Microsecond))
	client.comparedAt = time.Now().Add(-time.Hour)
	assert.InDelta(t, 361*time.Millisecond, client.ClockWithin(), float64(time.Millisecond))
}
