package main

import (
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestCloseQuestion(t *testing.T) {
	assert.NotContains(t, closeQuestion(field.PreMatch), "match is running")
	assert.Contains(t, closeQuestion(field.InMatch), "A match is running")
	assert.Contains(t, closeQuestion(field.Countdown), "A match is running")
	assert.True(t, len(closeQuestion(field.PostMatch)) > 0)
}
