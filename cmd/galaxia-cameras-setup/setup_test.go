package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func packed(t *testing.T, files map[string]string) *zip.Reader {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, text := range files {
		file, err := writer.Create(name)
		assert.Nil(t, err)
		_, _ = file.Write([]byte(text))
	}
	assert.Nil(t, writer.Close())
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	assert.Nil(t, err)
	return archive
}

func TestUnpack(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "programs")
	assert.Nil(t, os.MkdirAll(filepath.Join(folder, "positions"), 0o755))
	measured := filepath.Join(folder, "positions", "positions.json")
	assert.Nil(t, os.WriteFile(measured, []byte("measured"), 0o644))
	assert.Nil(t, os.WriteFile(filepath.Join(folder, "check.bat"), []byte("old"), 0o644))
	assert.Nil(t, unpack(packed(t, map[string]string{"galaxia-cameras/": "", "galaxia-cameras/check.bat": "new",
		"galaxia-cameras/pi/install.sh": "pi"}), folder))
	for path, want := range map[string]string{"check.bat": "new", "pi/install.sh": "pi", "positions/positions.json": "measured"} {
		data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(path)))
		assert.Nil(t, err)
		assert.Equal(t, want, string(data))
	}
	for _, name := range []string{"galaxia-cameras/../../out.txt", "elsewhere/a.txt"} {
		assert.NotNil(t, unpack(packed(t, map[string]string{name: "x"}), folder), name)
	}
}

func TestSetToken(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	for before, want := range map[string][]string{
		`{"id": "a"}`: {"-fms-token", "new"},
		`{"id": "a", "receive_options": ["-keep-gb", "50", "-fms-token", "old"]}`:     {"-keep-gb", "50", "-fms-token", "new"},
		`{"id": "a", "receive_options": ["--fms-token=old", "-viewers", "10.0.0.1"]}`: {"-viewers", "10.0.0.1", "-fms-token", "new"},
	} {
		assert.Nil(t, os.WriteFile(file, []byte(before), 0o600))
		assert.Nil(t, setToken(file, "new"))
		var settings struct {
			ID      string   `json:"id"`
			Options []string `json:"receive_options"`
		}
		data, _ := os.ReadFile(file)
		assert.Nil(t, json.Unmarshal(data, &settings))
		assert.Equal(t, "a", settings.ID)
		assert.Equal(t, want, settings.Options)
	}
}

func TestChoices(t *testing.T) {
	assert.NotNil(t, choices{}.check())
	assert.NotNil(t, choices{Computer: "pi"}.check())
	assert.NotNil(t, choices{Computer: driverStation, Token: "a b"}.check())
	assert.NotNil(t, choices{Computer: fieldComputer, Token: "a"}.check())
	assert.Nil(t, choices{Computer: driverStation, Token: "abc"}.check())
	// The same as the .bat files that the folder has for these two computers.
	for file, computer := range map[string]string{"start-receiver.bat": driverStation, "start-camera.bat": fieldComputer} {
		text, err := os.ReadFile(filepath.Join("..", "..", "field-devices", "camera", file))
		assert.Nil(t, err)
		want := strings.Replace(string(text), "%NAME%", "field-pc", 1)
		arguments := strings.Join(choices{Computer: computer}.arguments(), " ")
		assert.Contains(t, want, `galaxia-camera.exe" `+strings.Replace(arguments, "start -hidden", "start", 1))
	}
}

func TestWhichComputer(t *testing.T) {
	addresses := func(list ...string) (found []net.Addr) {
		for _, one := range list {
			found = append(found, &net.IPNet{IP: net.ParseIP(one), Mask: net.CIDRMask(24, 32)})
		}
		return found
	}
	assert.Equal(t, driverStation, byAddress(addresses("127.0.0.1", "10.0.100.20", "10.59.87.20")))
	assert.Equal(t, fieldComputer, byAddress(addresses("10.0.100.5")))
	assert.Equal(t, "", byAddress(addresses("10.0.100.7")))
	assert.Equal(t, "", byAddress(addresses("10.0.100.5", "10.0.100.20")), "one computer plays both")

	job := &Job{settings: t.TempDir()}
	assert.Equal(t, "", job.before())
	for settings, want := range map[string]string{`{"receive": true, "set_up": true, "name": "field-pc"}`: driverStation,
		`{"set_up": true, "name": "field-pc"}`: fieldComputer, `{"set_up": true, "name": "laptop"}`: otherComputer, `{}`: ""} {
		assert.Nil(t, os.WriteFile(filepath.Join(job.settings, "settings.json"), []byte(settings), 0o600))
		assert.Equal(t, want, job.before())
	}
}

func TestPageIsForThisComputerOnly(t *testing.T) {
	win := &window{job: &Job{settings: t.TempDir()}}
	routes := win.routes("/secret", "127.0.0.1:1234", make(chan struct{}, 1))
	get := func(host, path, site string) int {
		request := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		request.Header.Set("Sec-Fetch-Site", site)
		answer := httptest.NewRecorder()
		routes.ServeHTTP(answer, request)
		return answer.Code
	}
	assert.Equal(t, http.StatusOK, get("127.0.0.1:1234", "/secret/state", "same-origin"))
	assert.Equal(t, http.StatusNotFound, get("127.0.0.1:1234", "/state", "same-origin"))
	assert.Equal(t, http.StatusForbidden, get("elsewhere.example", "/secret/state", "same-origin"))
	assert.Equal(t, http.StatusForbidden, get("127.0.0.1:1234", "/secret/state", "cross-site"))
}
