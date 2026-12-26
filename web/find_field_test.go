package web

import (
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

func TestDescribeField(t *testing.T) {
	web := setupTestWeb(t)
	assert.Nil(t, web.setUpAccess(strings.Repeat("ש", 40), true))
	name, texts := web.describeField()
	id := web.fieldInfo().FieldId
	assert.Equal(t, strings.Repeat("ש", 25)+" ("+id[:4]+")", name)
	assert.LessOrEqual(t, len(name), 63)
	assert.Contains(t, texts, "id="+id)
	assert.Contains(t, texts, "api=1")
	assert.NotContains(t, strings.Join(texts, " "), web.setupCode)
}
