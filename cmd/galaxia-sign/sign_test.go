package main

import (
	"crypto/ed25519"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "key.json")
	public, err := makeKey(path, "a long password")
	require.NoError(t, err)
	_, err = makeKey(path, "another password")
	assert.ErrorIs(t, err, os.ErrExist, "a key is never replaced")

	key, err := readKey(path)
	require.NoError(t, err)
	_, err = key.open("a wrong password")
	assert.ErrorContains(t, err, "password is wrong")
	private, err := key.open("a long password")
	require.NoError(t, err)
	list := []byte("the list")
	assert.NoError(t, update.CheckSignature([]ed25519.PublicKey{public}, list, update.Sign(private, list)))
	data, _ := os.ReadFile(path)
	assert.NotContains(t, string(data), publicText(private.Seed()))
}

func TestFindRelease(t *testing.T) {
	sum, other := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	fieldPackage, dsPackage := update.PackageName(update.FieldPc, "1.2.0"), update.PackageName(update.DriverStationPc, "1.2.0")
	list := sum + "  " + fieldPackage + "\n" + sum + "  " + dsPackage + "\n"
	var assets []string
	commitJson := `{"sha":"0123456789abcdef","commit":{"message":"Fix\u001b[2J it\n\nMore"}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/"+update.ChecksumsFile) {
			fmt.Fprint(w, list)
			return
		}
		if r.URL.Path == "/commits/v1.2.0" {
			fmt.Fprint(w, commitJson)
			return
		}
		assert.Contains(t, []string{"/releases/latest", "/releases/tags/v1.2.0"}, r.URL.Path)
		fmt.Fprintf(w, `{"tag_name":"v1.2.0","assets":[%s]}`, strings.Join(assets, ","))
	}))
	defer server.Close()
	old := apiUrl
	apiUrl = server.URL
	defer func() { apiUrl = old }()
	asset := func(name, digest, by string) string {
		return fmt.Sprintf(`{"name":%q,"digest":"sha256:%s","browser_download_url":"%s/f/%s","uploader":{"login":%q}}`,
			name, digest, server.URL, name, by)
	}
	sums := asset(update.ChecksumsFile, other, builder)
	field, ds := asset(fieldPackage, sum, builder), asset(dsPackage, sum, builder)

	assets = []string{field, ds, sums}
	for _, tag := range []string{"", "v1.2.0"} {
		found, err := findRelease(tag)
		require.NoError(t, err)
		assert.Equal(t, list, string(found.checksums))
		assert.Equal(t, "Fix[2J it", found.made.title(), "nothing that a terminal acts on")
	}
	commitJson = "{}"
	_, err := findRelease("")
	assert.ErrorContains(t, err, "does not say what v1.2.0 was made from")
	for want, changed := range map[string][]string{
		"put into v1.2.0 by somebody":   {asset(fieldPackage, sum, "somebody"), ds, sums},
		"is not the file that the list": {asset(fieldPackage, other, builder), ds, sums},
		"has no SHA256SUMS.txt":         {field, ds},
		"has a signature already":       {field, ds, sums, asset(update.SignatureFile, other, "DavidMasin")},
	} {
		assets = changed
		_, err := findRelease("")
		assert.ErrorContains(t, err, want)
	}
	list = sum + "  " + fieldPackage + "\n"
	assets = []string{field, ds, sums}
	_, err = findRelease("")
	assert.ErrorContains(t, err, "has no "+dsPackage)
}
