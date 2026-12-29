package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompareWithDogLog(t *testing.T) {
	body := doglog.OpenAPI
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	var out strings.Builder
	same, err := compareWithDogLog(server.URL, false, &out)
	require.NoError(t, err)
	assert.True(t, same)

	body = strings.Replace(body, `"maxItems": 500`, `"maxItems": 100`, 1)
	same, err = compareWithDogLog(server.URL, false, &out)
	require.NoError(t, err)
	assert.False(t, same)
	assert.Contains(t, out.String(), "500 is now 100")

	body = "<html>"
	_, err = compareWithDogLog(server.URL, false, &out)
	assert.Error(t, err)
}
