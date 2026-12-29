package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/backup"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestCodeJournalInTheBackup(t *testing.T) {
	startPretendFieldApp(t)
	field := func(notes ...string) *Web {
		web := setupTestWeb(t)
		ownGames(t, web)
		addTestUsers(t, web, true)
		starts := []string{}
		for i, note := range notes {
			starts = append(starts, fmt.Sprintf(`{"id":"20261229-18000%d","team":254,"at":"2026-12-29T16:00:0%dZ",`+
				`"connected":"2026-12-29T16:00:0%dZ","note":%q}`, i+len(note), i, i, note))
		}
		if len(starts) > 0 {
			require.NoError(t, web.codeJournal.Import(`{"starts":[`+strings.Join(starts, ",")+`]}`))
		}
		return web
	}
	notesOf := func(web *Web) []string {
		notes := []string{}
		starts, _ := web.codeJournal.Starts()
		for _, start := range starts {
			notes = append(notes, start.Note)
		}
		return notes
	}
	signIn := func(web *Web) map[string]string {
		return bearer(web.appLogin(t, personOf(model.RoleAdmin), "password-of-person"))
	}
	post := func(web *Web, path, body string) string {
		headers := signIn(web)
		headers["Content-Type"] = "application/x-www-form-urlencoded"
		recorder := web.request("POST", path, body, headers)
		require.Equal(t, 200, recorder.Code, recorder.Body.String())
		return recorder.Body.String()
	}
	const checkPath, restorePath = "/setup/backup/check", "/setup/backup/restore"
	only := []string{backup.PartCodeJournal}

	old, next := field("arm", "kP up"), field("old")
	file := post(old, "/setup/backup/file", "")
	admin := signIn(next)
	report := reportOf(t, next.sendBackup(checkPath, []byte(file), "", nil, admin))
	assert.Contains(t, report.Parts, backupPart{
		Id: backup.PartCodeJournal, Name: "Journal of the robot's code", File: "2 starts", Here: "1 start",
	})
	assert.Equal(t, []string{"old"}, notesOf(next), "it only looked")
	reportOf(t, next.sendBackup(restorePath, []byte(file), "", []string{backup.PartDevices}, admin))
	assert.Equal(t, []string{"old"}, notesOf(next), "that part was left out")
	reportOf(t, next.sendBackup(restorePath, []byte(file), "", only, admin))
	assert.Equal(t, []string{"arm", "kP up"}, notesOf(next))

	copies := next.fieldCopies()
	require.NotEmpty(t, copies)
	post(next, "/setup/backup/undo", "file="+copies[0].File)
	assert.Equal(t, []string{"old"}, notesOf(next))

	// A damaged part refuses the restore before anything changes.
	damaged := strings.Replace(file, `\"id\":\"2026`, `\"id\":\"../2026`, 1)
	require.NotEqual(t, file, damaged)
	answer := next.sendBackup(restorePath, []byte(damaged), "", backup.Parts, signIn(next))
	assert.Equal(t, 409, answer.Code, answer.Body.String())
	assert.Equal(t, []string{"old"}, notesOf(next))

	// A field without a journal does not take another's away. Going back to a computer that had none does.
	none := field()
	empty := post(none, "/setup/backup/file", "")
	assert.NotContains(t, empty, "codeJournal")
	reportOf(t, next.sendBackup(restorePath, []byte(empty), "", only, signIn(next)))
	assert.Equal(t, []string{"old"}, notesOf(next))
	reportOf(t, none.sendBackup(restorePath, []byte(file), "", only, signIn(none)))
	assert.Len(t, notesOf(none), 2)
	post(none, "/setup/backup/undo", "file="+none.fieldCopies()[0].File)
	assert.Empty(t, notesOf(none))
}
