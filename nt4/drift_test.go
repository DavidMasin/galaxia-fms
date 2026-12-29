package nt4

import (
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestAComparisonOfTheClocksGetsOld(t *testing.T) {
	client := &Client{bestRttUs: 2000, comparedAt: time.Now()}
	assert.InDelta(t, time.Millisecond, client.ClockWithin(), float64(100*time.Microsecond))
	client.comparedAt = time.Now().Add(-time.Hour)
	assert.InDelta(t, 361*time.Millisecond, client.ClockWithin(), float64(time.Millisecond))
}
