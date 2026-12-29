package main

import (
	"encoding/xml"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func write(t *testing.T, folder, name, content string) {
	path := filepath.Join(folder, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func read(folder, name string) string {
	data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
	if err != nil {
		return "none"
	}
	return string(data)
}

func TestTakeAlong(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	release := &update.Release{Kind: update.FieldPc, Files: map[string]string{"static/js/a.js": "x"}}
	assert.Error(t, takeAlong(from, to, release), "nothing of Galaxia's is there")
	for _, name := range []string{"galaxia-field.yaml", "galaxia-field.state", "field-certificate.pem", "static/js/a.js",
		"static/img/avatars/5987.png", "games/mine/game.yaml", "firmware/radio.img.enc", "db/backups/one.db", "photo.jpg",
		"galaxia-fms.exe", "holiday/photo.yaml"} {
		write(t, from, name, name)
	}
	database, err := model.OpenDatabase(filepath.Join(from, "event.db"))
	require.NoError(t, err)
	assert.ErrorContains(t, takeAlong(from, t.TempDir(), release), "in use")
	require.NoError(t, database.CreateTeam(&model.Team{Id: 5987}))
	require.NoError(t, database.Close())

	require.NoError(t, takeAlong(from, to, release))
	for _, name := range []string{"galaxia-field.yaml", "galaxia-field.state", "field-certificate.pem",
		"static/img/avatars/5987.png", "games/mine/game.yaml", "firmware/radio.img.enc", "db/backups/one.db"} {
		assert.Equal(t, name, read(to, name))
	}
	for _, name := range []string{"static/js/a.js", "photo.jpg", "galaxia-fms.exe", "holiday/photo.yaml"} {
		assert.Equal(t, "none", read(to, name))
	}
	database, err = model.OpenDatabase(filepath.Join(to, "event.db"))
	require.NoError(t, err)
	team, err := database.GetTeamById(5987)
	assert.NoError(t, err)
	assert.NotNil(t, team)
	require.NoError(t, database.Close())

	// Data from before is put aside, not mixed and not lost. What is not Galaxia's to move stays.
	write(t, to, "private/token", "token")
	require.NoError(t, setAside(to))
	assert.Equal(t, "none", read(to, "galaxia-field.yaml"))
	assert.Equal(t, "token", read(to, "private/token"))
	aside, _ := filepath.Glob(filepath.Join(to, "replaced *", "games", "mine", "game.yaml"))
	assert.Len(t, aside, 1)
}

func TestFindOlder(t *testing.T) {
	home := t.TempDir()
	write(t, home, "Documents/David/fms/galaxia-field.yaml", "")
	write(t, home, "Documents/David/fms/event.db", "")
	write(t, home, "Desktop/ds/galaxia-ds.yaml", "")
	write(t, home, "Documents/installed/data/event.db", "")
	job := &Job{home: home, Data: filepath.Join(home, "Documents", "installed", "data"),
		release: &update.Release{Kind: update.FieldPc}}
	older := job.findOlder()
	require.Len(t, older, 1)
	assert.Equal(t, filepath.Join(home, "Documents", "David", "fms"), older[0].Folder)
	assert.Equal(t, []string{"event.db", "galaxia-field.yaml"}, older[0].Holds)
}

func TestSignInTask(t *testing.T) {
	task := signInTask("S-1-5-21-1", `C:\Program Files\A & B\galaxia-setup.exe`, "start field", `C:\Program Files\A & B`)
	require.Equal(t, []byte{0xFF, 0xFE}, task[:2])
	var units []uint16
	for i := 2; i < len(task); i += 2 {
		units = append(units, uint16(task[i])|uint16(task[i+1])<<8)
	}
	text := strings.Replace(string(utf16.Decode(units)), `encoding="UTF-16"`, "", 1)
	var parsed struct {
		User     string `xml:"Principals>Principal>UserId"`
		Command  string `xml:"Actions>Exec>Command"`
		Priority string `xml:"Settings>Priority"`
	}
	require.NoError(t, xml.Unmarshal([]byte(text), &parsed))
	assert.Equal(t, `C:\Program Files\A & B\galaxia-setup.exe`, parsed.Command)
	assert.Equal(t, "S-1-5-21-1", parsed.User)
	assert.Equal(t, "5", parsed.Priority)
}

func TestThePageIsForThisWindowOnly(t *testing.T) {
	job := &Job{release: &update.Release{Kind: update.DriverStationPc, Version: "1.0.0"}, Root: t.TempDir(), Data: t.TempDir()}
	handler := (&window{job: job}).routes("/secret", "127.0.0.1:1234", make(chan struct{}, 1))
	ask := func(host, path, site string) int {
		request := httptest.NewRequest("GET", path, nil)
		request.Host = host
		request.Header.Set("Sec-Fetch-Site", site)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	assert.Equal(t, http.StatusOK, ask("127.0.0.1:1234", "/secret/", "none"))
	assert.Equal(t, http.StatusOK, ask("127.0.0.1:1234", "/secret/state", "same-origin"))
	assert.Equal(t, http.StatusNotFound, ask("127.0.0.1:1234", "/state", "none"))
	assert.Equal(t, http.StatusForbidden, ask("evil.example", "/secret/state", "none"))
	assert.Equal(t, http.StatusForbidden, ask("127.0.0.1:1234", "/secret/state", "cross-site"))
}

func TestStrangeRules(t *testing.T) {
	rules := "Rule Name:  Galaxia (installed programs)\r\n" +
		"Program:    C:\\Program Files\\Galaxia\\versions\\1.0.0\\galaxia-fms.exe\r\n" +
		"Programm:   c:\\program files\\Galaxia\\versions\\1.1.0\\galaxia-fms.exe\r\n" +
		"Program:    C:\\Other\\galaxia-fms.exe\r\n"
	assert.Equal(t, []string{`C:\Program Files\Galaxia\versions\1.0.0\galaxia-fms.exe`}, strangeRules(rules, `C:\Program Files\Galaxia`,
		[]string{`C:\Program Files\Galaxia\versions\1.1.0\galaxia-fms.exe`}))
}
