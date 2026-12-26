package web

import (
	"bytes"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/backup"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/games"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testFilePassword = "a long file password"

// pretendFieldApp answers as the field app does, and keeps what it was given.
type pretendFieldApp struct {
	setup    fieldctl.ProfileBackup
	restored []string
	refuse   string
}

func (app *pretendFieldApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/backup" {
		writeJson(w, http.StatusOK, app.setup)
		return
	}
	var given fieldctl.ProfileBackup
	_ = json.NewDecoder(r.Body).Decode(&given)
	if app.refuse != "" {
		writeJsonError(w, http.StatusConflict, app.refuse)
		return
	}
	if r.URL.Query().Get("check") != "true" {
		app.setup = given
		app.restored = append(app.restored, r.URL.Query().Get("whole"))
	}
	writeJson(w, http.StatusOK, map[string]any{"missingFirmware": []string{"firmware/ap.enc"}})
}

func startPretendFieldApp(t *testing.T) *pretendFieldApp {
	app := &pretendFieldApp{
		setup: fieldctl.ProfileBackup{Profile: "field_name: Tent\n", Secrets: map[string]string{"key": "hush"}},
	}
	server := httptest.NewServer(app)
	previous := fieldAppUrl
	fieldAppUrl = server.URL
	t.Cleanup(func() {
		fieldAppUrl = previous
		server.Close()
	})
	return app
}

// ownGames gives the arena a games folder of its own, so that a restore does not write to the repository's.
func ownGames(t *testing.T, web *Web) {
	web.arena.Games = gamedef.NewRegistry(filepath.Join(t.TempDir(), "games"))
	require.Nil(t, web.arena.Games.Seed(games.FS))
	require.Nil(t, web.arena.Games.Load())
}

func (web *Web) sendBackup(
	path string, file []byte, password string, parts []string, headers map[string]string,
) *httptest.ResponseRecorder {
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("password", password)
	for _, part := range parts {
		_ = writer.WriteField("part", part)
	}
	part, _ := writer.CreateFormFile("file", "field.json")
	_, _ = part.Write(file)
	writer.Close()
	request, _ := http.NewRequest("POST", path, body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	web.newHandler().ServeHTTP(recorder, request)
	return recorder
}

func reportOf(t *testing.T, recorder *httptest.ResponseRecorder) backupReport {
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	report := backupReport{}
	require.Nil(t, json.Unmarshal(recorder.Body.Bytes(), &report))
	return report
}

func TestMoveAField(t *testing.T) {
	app := startPretendFieldApp(t)
	old := setupTestWeb(t)
	ownGames(t, old)
	addTestUsers(t, old, false)
	_, err := old.arena.Devices.CreateDevice("goal", "Red goal")
	require.Nil(t, err)
	source, _ := old.arena.Games.Source("ball-count")
	_, err = old.arena.Games.Save("ball-count", append(source, []byte("\n# ours\n")...))
	require.Nil(t, err)
	old.arena.EventSettings.Name, old.arena.EventSettings.ApPassword = "Winter", "hush-ap"
	old.arena.EventSettings.GameId = "ball-count"
	require.Nil(t, old.arena.Database.UpdateEventSettings(old.arena.EventSettings))

	admin := loginAs(t, old, personOf(model.RoleAdmin), "password-of-person")
	recorder := old.request("POST", "/setup/backup/file", "password="+url.QueryEscape(testFilePassword), admin)
	require.Equal(t, 200, recorder.Code, recorder.Body.String())
	assert.Regexp(t, `filename="Workshop-\d{4}-\d\d-\d\d\.galaxia-field\.json"`,
		recorder.Header().Get("Content-Disposition"))
	file := recorder.Body.Bytes()
	assert.NotContains(t, string(file), "hush")
	assert.NotContains(t, string(file), "pbkdf2-sha256$")
	assert.NotContains(t, string(file), fieldAppTokenName, "that one is made by itself")

	// The other computer, with an event of its own that stays.
	other := setupTestWeb(t)
	ownGames(t, other)
	hash, _ := model.HashPassword("password-of-dana")
	require.Nil(t, other.arena.Database.AddUser(&model.User{Username: "dana", Role: model.RoleAdmin, PasswordHash: hash}))
	require.Nil(t, other.setUpAccess("Spare", false))
	require.Nil(t, other.arena.Database.CreateTeam(&model.Team{Id: 254}))
	_, err = other.arena.Devices.CreateDevice("spare", "Spare")
	require.Nil(t, err)
	app.setup.Profile = "field_name: Spare\n"
	dana := loginAs(t, other, "dana", "password-of-dana")
	ownId := other.fieldInfo().FieldId

	report := reportOf(t, other.sendBackup("/setup/backup/check", file, testFilePassword, nil, dana))
	assert.True(t, report.Locked && report.Opened)
	assert.False(t, report.Done)
	assert.Empty(t, report.Problem)
	require.Len(t, report.Parts, 6)
	assert.Equal(t, backupPart{Id: "devices", Name: "Devices", File: "1 device", Here: "1 device"}, report.Parts[1])
	assert.Contains(t, report.Removed, "Devices that are here and not in the backup: spare")
	assert.Equal(t, "Spare", other.fieldInfo().Name, "looking changes nothing")
	assert.Empty(t, app.restored)
	assert.Empty(t, other.fieldCopies())

	report = reportOf(t, other.sendBackup("/setup/backup/restore", file, testFilePassword, backup.Parts, dana))
	assert.True(t, report.Done)
	assert.False(t, report.SignIn, "whoever restores stays signed in")
	assert.Contains(t, strings.Join(report.Left, "\n"), "firmware/ap.enc")
	assert.Equal(t, "Workshop", other.fieldInfo().Name)
	assert.Equal(t, ownId, other.fieldInfo().FieldId)
	assert.Equal(t, []string{"Winter", "hush-ap", "ball-count"}, []string{other.arena.EventSettings.Name,
		other.arena.EventSettings.ApPassword, other.arena.EventSettings.GameId})
	assert.Equal(t, "ball-count", other.arena.Game.ID)
	assert.True(t, strings.HasSuffix(string(other.arena.Game.Source), "# ours\n"))
	assert.NotNil(t, other.arena.Devices.MotionLock(), "nothing moves until a person allows it")
	assert.Equal(t, "field_name: Tent\n", app.setup.Profile)
	assert.Equal(t, "hush", app.setup.Secrets["key"])
	team, _ := other.arena.Database.GetTeamById(254)
	assert.NotNil(t, team, "the event stays")
	devices, _ := other.arena.Database.GetAllDevices()
	require.Len(t, devices, 1)
	assert.Equal(t, "goal", devices[0].DeviceId)
	assert.Equal(t, 200, other.request("GET", "/setup/backup", "", dana).Code)
	loginAs(t, other, personOf(model.RoleScorer), "password-of-person")
	entries, _ := other.arena.Database.GetAuditEntries(0, 10)
	actions := []string{}
	for _, entry := range entries {
		actions = append(actions, entry.Action)
	}
	assert.Contains(t, actions, "field.restore")

	// And back again. Dana is still an admin, and what was there is there.
	copies := other.fieldCopies()
	require.Len(t, copies, 1)
	recorder = other.request("POST", "/setup/backup/undo", "file="+url.QueryEscape(copies[0].File), dana)
	report = reportOf(t, recorder)
	assert.True(t, report.Done)
	assert.Equal(t, "Spare", other.fieldInfo().Name)
	users, _ := other.arena.Database.GetAllUsers()
	assert.Len(t, users, 1)
	devices, _ = other.arena.Database.GetAllDevices()
	require.Len(t, devices, 1)
	assert.Equal(t, "spare", devices[0].DeviceId)
	assert.Equal(t, "field_name: Spare\n", app.setup.Profile)
	assert.Equal(t, []string{"false", "true"}, app.restored)
	restored, _ := other.arena.Games.Source("ball-count")
	assert.NotContains(t, string(restored), "# ours")
	assert.Len(t, other.fieldCopies(), 2, "going back can be undone too")

	// A copy holds its passwords in the open, so it is taken from this computer's own folder only.
	data, err := os.ReadFile(filepath.Join(other.fieldCopiesDir(), copies[0].File))
	require.Nil(t, err)
	assert.Equal(t, 422, other.sendBackup("/setup/backup/restore", data, "", backup.Parts, dana).Code)
	for range fieldCopiesKept {
		require.Nil(t, other.keepFieldCopy(nil))
		time.Sleep(2 * time.Millisecond)
	}
	assert.Len(t, other.fieldCopies(), fieldCopiesKept, "the oldest are deleted")
	assert.NoFileExists(t, filepath.Join(other.fieldCopiesDir(), copies[0].File))

	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(other.arena.Database.Path), "restoring-db-*"))
	assert.Empty(t, leftovers)
}

func TestRestoreRefusals(t *testing.T) {
	app := startPretendFieldApp(t)
	web := setupTestWeb(t)
	ownGames(t, web)
	addTestUsers(t, web, false)
	admin := loginAs(t, web, personOf(model.RoleAdmin), "password-of-person")
	file := web.request("POST", "/setup/backup/file", "password="+url.QueryEscape(testFilePassword), admin).Body.Bytes()
	restore := func(password string, parts []string, headers map[string]string) *httptest.ResponseRecorder {
		return web.sendBackup("/setup/backup/restore", file, password, parts, headers)
	}

	// Only who may manage accounts, and not from another site's page.
	for _, role := range model.Roles[1:] {
		headers := loginAs(t, web, personOf(role), "password-of-person")
		assert.Equal(t, 403, web.request("GET", "/setup/backup", "", headers).Code, role)
		assert.Equal(t, 403, web.request("POST", "/setup/backup/file", "", headers).Code, role)
		assert.Equal(t, 403, restore(testFilePassword, backup.Parts, headers).Code, role)
		assert.Equal(t, 403, web.request("POST", "/setup/backup/undo", "file=x", headers).Code, role)
	}
	foreign := map[string]string{"Cookie": admin["Cookie"], "Origin": "http://evil.example"}
	assert.Equal(t, 403, restore(testFilePassword, backup.Parts, foreign).Code)
	assert.Equal(t, 403, web.request("POST", "/setup/backup/file", "", foreign).Code)

	assert.Equal(t, 422, restore("not the password", backup.Parts, admin).Code)
	assert.Equal(t, 422, web.sendBackup("/setup/backup/restore", []byte("{}"), "", backup.Parts, admin).Code)
	assert.Equal(t, 400, web.request("POST", "/setup/backup/restore", "", admin).Code)
	assert.Equal(t, 400, web.request("POST", "/setup/backup/file", "password=short", admin).Code)
	for _, name := range []string{"", "../../event.db", "20260102-030405.678_before_restore.galaxia-field.json"} {
		assert.Equal(t, 404, web.request("POST", "/setup/backup/undo", "file="+url.QueryEscape(name), admin).Code, name)
	}

	// Not while a match is on.
	web.arena.Do(func() { web.arena.MatchState = field.PostMatch })
	recorder := restore(testFilePassword, []string{backup.PartSettings}, admin)
	assert.Equal(t, 409, recorder.Code)
	assert.Contains(t, recorder.Body.String(), matchOnMessage)
	web.arena.Do(func() { web.arena.MatchState = field.PreMatch })

	// The field app refuses: nothing changes, unless its part is left out.
	app.refuse = "a mode change is under way"
	report := reportOf(t, web.sendBackup("/setup/backup/check", file, testFilePassword, nil, admin))
	assert.Equal(t, app.refuse, report.Parts[len(report.Parts)-1].Problem)
	assert.Equal(t, 409, restore(testFilePassword, backup.Parts, admin).Code)
	assert.Empty(t, web.fieldCopies())
	reportOf(t, restore(testFilePassword, []string{backup.PartSettings}, admin))
	assert.Empty(t, app.restored)
	assert.Len(t, web.fieldCopies(), 1)

	// Without the field app a backup says so before it is made without its setup.
	fieldAppUrl = "http://127.0.0.1:1"
	recorder = web.request("POST", "/setup/backup/file", "", admin)
	assert.Equal(t, 409, recorder.Code)
	assert.Equal(t, true, decodeJson(t, recorder)["fieldApp"])
	recorder = web.request("POST", "/setup/backup/file", "withoutFieldApp=true", admin)
	assert.Equal(t, 200, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), `"fieldApp"`)

	// A look at a file whose accounts nobody could use says why, and leaving them out solves it.
	file = recorder.Body.Bytes()
	fresh := setupTestWeb(t)
	ownGames(t, fresh)
	settings := fresh.arena.EventSettings
	_, token, err := fresh.arena.Database.CreateApiToken("test", model.RoleAdmin)
	require.Nil(t, err)
	require.Equal(t, settings, fresh.arena.EventSettings)
	report = reportOf(t, fresh.sendBackup("/setup/backup/check", file, "", nil, bearer(token)))
	assert.Equal(t, backup.ErrNobodyLeft.Error(), report.Problem)
	report = reportOf(t, fresh.sendBackup("/setup/backup/check", file, "", []string{backup.PartSettings}, bearer(token)))
	assert.Empty(t, report.Problem)
}

// A database that cannot be put in place leaves the one there was in use.
func TestSwapDatabaseFailure(t *testing.T) {
	web := setupTestWeb(t)
	require.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 254}))
	web.arena.Lock()
	defer web.arena.Unlock()
	broken := filepath.Join(t.TempDir(), "broken")
	require.Nil(t, os.WriteFile(broken, bytes.Repeat([]byte("x"), 1<<16), 0o600))
	for _, path := range []string{filepath.Join(t.TempDir(), "missing"), broken} {
		swapped, err := web.swapDatabase(path)
		assert.False(t, swapped)
		assert.NotNil(t, err)
		team, err := web.arena.Database.GetTeamById(254)
		assert.Nil(t, err)
		assert.NotNil(t, team)
	}
}
