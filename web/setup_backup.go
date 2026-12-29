// Setup → Back up and move: the whole field in one file, and back. The backup package reads and writes the file; this
// takes the field's part from the database, the games and the field app on the same computer, keeps a copy of what was
// there before a restore, and puts everything in place.

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/backup"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/games"
	"github.com/DavidMasin/galaxia-fms/model"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	fieldCopyTime   = "20060102-150405.000"
	fieldCopyEnding = "_before_restore.galaxia-field.json"
	fieldCopiesKept = 5
	matchOnMessage  = "a match is in progress or not committed yet: restore the backup after it"
)

var fieldCopyPattern = regexp.MustCompile(`^\d{8}-\d{6}\.\d{3}` + regexp.QuoteMeta(fieldCopyEnding) + `$`)

// errFieldAppOff is why the field app's setup could not be read or written.
var errFieldAppOff = errors.New("the field app is not running on this computer")

// addBackupRoutes registers the page. What changes or sends the field runs without the arena's lock, which it takes
// itself: a file's password takes a while to check, and the field app is asked things.
func (web *Web) addBackupRoutes(mux *routeMux) {
	mux.HandleFunc("GET /setup/backup", web.backupGetHandler)
	mux.HandleUnlocked("POST /setup/backup/file", web.backupFileHandler)
	mux.HandleUnlocked("POST /setup/backup/check", web.backupRestoreHandler(true))
	mux.HandleUnlocked("POST /setup/backup/restore", web.backupRestoreHandler(false))
	mux.HandleUnlocked("POST /setup/backup/undo", web.backupUndoHandler)
}

// fieldCopy is a copy made before a restore, as the page lists it.
type fieldCopy struct {
	File   string
	MadeAt time.Time
}

func (web *Web) backupGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	template, err := web.parseFiles("templates/setup_backup.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	data := struct {
		*model.EventSettings
		Field             *model.FieldInfo
		Copies            []fieldCopy
		MinPasswordLength int
		HasLogin          bool
	}{web.arena.EventSettings, web.fieldInfo(), web.fieldCopies(), backup.MinPasswordLength, web.hasLogin()}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}

// fieldCopiesDir is where the copies made before each restore are kept: with the database's own backups. The arena's
// lock is held.
func (web *Web) fieldCopiesDir() string {
	return filepath.Join(filepath.Dir(web.arena.Database.Path), "db", "backups")
}

// fieldCopies lists the copies made before a restore, newest first.
func (web *Web) fieldCopies() []fieldCopy {
	entries, _ := os.ReadDir(web.fieldCopiesDir())
	var copies []fieldCopy
	for _, entry := range slices.Backward(entries) {
		if !fieldCopyPattern.MatchString(entry.Name()) {
			continue
		}
		madeAt, err := time.ParseInLocation(fieldCopyTime, entry.Name()[:len(fieldCopyTime)], time.Local)
		if err == nil {
			copies = append(copies, fieldCopy{File: entry.Name(), MadeAt: madeAt})
		}
	}
	return copies
}

// mayBackUp lets a request through that may take or replace the whole field, and otherwise answers it. The arena's
// lock is held. The accounts are in it, so it takes who may manage those.
func (web *Web) mayBackUp(w http.ResponseWriter, r *http.Request) bool {
	if !isSameOrigin(r) {
		writeJsonError(w, http.StatusForbidden, "requests from other pages are refused")
		return false
	}
	return web.userMayManageAccounts(w, r)
}

// backupFileHandler sends the field as a file, locked with the password given or without the field's passwords.
func (web *Web) backupFileHandler(w http.ResponseWriter, r *http.Request) {
	if !web.lockedPart(w, func(w http.ResponseWriter) bool { return web.mayBackUp(w, r) }) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	password := r.PostFormValue("password")
	fieldApp, fieldAppErr := readFieldApp(r.Context(), false)
	if fieldAppErr != nil && r.PostFormValue("withoutFieldApp") != "true" {
		// Said before there is a file, which would otherwise look whole.
		writeJson(w, http.StatusConflict, map[string]any{"error": fieldAppErr.Error(), "fieldApp": true})
		return
	}
	var data []byte
	var name string
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		if !web.mayBackUp(w, r) {
			return false
		}
		contents, secrets, err := web.collectField(fieldApp, false)
		if err == nil {
			// Locking takes a moment on purpose, and the arena is let go for it.
			if !web.withPasswordCheck(func() { data, err = backup.Write(contents, secrets, password) }) {
				err = errPasswordBusy
			}
		}
		detail := "without passwords"
		if password != "" {
			detail = "with passwords, locked"
		}
		web.audit(r, "field.backup", detail, err)
		if err != nil {
			writeAccountError(w, err)
			return false
		}
		name = fieldFileName(contents.FieldName)
		return true
	}) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	_, _ = w.Write(data)
}

var notInFileName = regexp.MustCompile(`[^A-Za-z0-9]+`)

func fieldFileName(fieldName string) string {
	name := strings.Trim(notInFileName.ReplaceAllString(fieldName, "-"), "-")
	if name == "" {
		name = "field"
	}
	return name + "-" + time.Now().Format("2006-01-02") + ".galaxia-field.json"
}

// collectField reads the field for a backup. The arena's lock is held.
func (web *Web) collectField(
	fieldApp *fieldctl.ProfileBackup, whole bool,
) (*backup.Contents, *backup.Secrets, error) {
	own, err := backup.CollectGames(web.arena.Games, games.FS, whole)
	if err != nil {
		return nil, nil, err
	}
	contents, secrets, err := backup.Collect(web.arena.Database, galaxiaVersion(), own, fieldApp, whole)
	if err != nil {
		return nil, nil, err
	}
	if err = web.collectBatteries(contents, whole); err != nil {
		return nil, nil, err
	}
	if err = web.collectCodeJournal(contents, whole); err != nil {
		return nil, nil, err
	}
	// The field app's own token is made anew by itself.
	contents.LeftOut.ApiTokens = slices.DeleteFunc(
		contents.LeftOut.ApiTokens, func(name string) bool { return name == fieldAppTokenName },
	)
	return contents, secrets, nil
}

// backupPart is one part of a backup beside what is on this computer.
type backupPart struct {
	Id   string `json:"id"`
	Name string `json:"name"`
	File string `json:"file"`
	Here string `json:"here"`
	// Why it cannot be restored now, if it cannot.
	Problem string `json:"problem,omitempty"`
}

// backupReport is what the page shows before and after a restore.
type backupReport struct {
	*backup.Outcome
	FieldName string       `json:"fieldName"`
	MadeAt    time.Time    `json:"madeAt"`
	MadeWith  string       `json:"madeWith"`
	Locked    bool         `json:"locked"` // The file has a password.
	Opened    bool         `json:"opened"` // The passwords in it can be restored.
	Parts     []backupPart `json:"parts"`
	Problem   string       `json:"problem,omitempty"` // Why it cannot be restored as chosen.
	Done      bool         `json:"done"`
	// The computer's own sign-in, or accounts, are now others: the page has to be opened again.
	SignIn bool `json:"signIn"`
}

// backupRestoreHandler restores an uploaded backup, or with check only says what that would do.
func (web *Web) backupRestoreHandler(check bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !web.lockedPart(w, func(w http.ResponseWriter) bool { return web.mayBackUp(w, r) }) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, backup.MaxFileBytes)
		file, _, err := r.FormFile("file")
		if err != nil {
			writeJsonError(w, http.StatusBadRequest, "choose a backup file of at most 16 MB")
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil {
			writeJsonError(w, http.StatusBadRequest, "the file did not arrive")
			return
		}
		restore := &fieldRestore{web: web, check: check, options: backup.Options{Parts: r.PostForm["part"]}}
		if check && len(restore.options.Parts) == 0 {
			restore.options.Parts = backup.Parts
		}
		if restore.open(w, r, data, r.PostFormValue("password")) {
			restore.run(w, r)
		}
	}
}

// backupUndoHandler puts back the copy that was made before a restore.
func (web *Web) backupUndoHandler(w http.ResponseWriter, r *http.Request) {
	var dir string
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		dir = web.fieldCopiesDir()
		return web.mayBackUp(w, r)
	}) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	name := r.PostFormValue("file")
	if !fieldCopyPattern.MatchString(name) {
		writeJsonError(w, http.StatusNotFound, "there is no such copy")
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		writeJsonError(w, http.StatusNotFound, "that copy is no longer there")
		return
	}
	restore := &fieldRestore{web: web, options: backup.Options{Parts: backup.Parts, Whole: true}}
	if restore.open(w, r, data, "") {
		restore.run(w, r)
	}
}

// fieldRestore is one restore, or a look at what it would do. Its methods are called without the arena's lock.
type fieldRestore struct {
	web      *Web
	check    bool
	options  backup.Options
	contents *backup.Contents
	secrets  *backup.Secrets
	report   backupReport
}

func (restore *fieldRestore) has(part string) bool {
	return slices.Contains(restore.options.Parts, part)
}

// open reads the file, and answers the request if it cannot.
func (restore *fieldRestore) open(w http.ResponseWriter, r *http.Request, data []byte, password string) bool {
	var locked bool
	var err error
	restore.web.arena.Lock()
	enough := restore.web.withPasswordCheck(func() {
		if restore.options.Whole {
			restore.contents, restore.secrets, err = backup.ReadCopy(data)
		} else {
			restore.contents, restore.secrets, locked, err = backup.Read(data, password)
		}
	})
	restore.web.arena.Unlock()
	if !enough {
		err = errPasswordBusy
	}
	if err == nil {
		err = restore.contents.CheckGames()
	}
	if err != nil {
		var busy *accountError
		status := http.StatusUnprocessableEntity
		if errors.As(err, &busy) {
			status = busy.status
		}
		writeJsonError(w, status, err.Error())
		return false
	}
	restore.report = backupReport{
		FieldName: restore.contents.FieldName, MadeAt: restore.contents.MadeAt, MadeWith: restore.contents.MadeWith,
		Locked: locked, Opened: restore.secrets != nil,
	}
	return true
}

func (restore *fieldRestore) run(w http.ResponseWriter, r *http.Request) {
	web := restore.web
	whole := restore.options.Whole
	// The field app's setup as it is now, for the copy, and a look at whether it would take the one in the backup.
	fieldAppNow, fieldAppErr := readFieldApp(r.Context(), true)
	fieldApp := restore.contents.ProfileBackup(restore.secrets)
	var missingFirmware []string
	if fieldApp != nil && fieldAppErr == nil {
		missingFirmware, fieldAppErr = sendFieldApp(r.Context(), fieldApp, whole, true)
	}
	restoreFieldApp := restore.has(backup.PartFieldApp) && fieldApp != nil
	if restoreFieldApp && fieldAppErr != nil && !restore.check && !whole {
		// Nothing has been changed yet: half a field is not restored without being asked for.
		writeJsonError(w, http.StatusConflict, "the field app's setup cannot be restored: "+fieldAppErr.Error()+
			". Nothing was changed. Leave that part out, or put it right and try again")
		return
	}

	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		if !web.mayBackUp(w, r) {
			return false
		}
		restore.describe(fieldAppNow, fieldAppErr)
		if err := restore.apply(r, fieldAppNow); err != nil {
			if restore.check && !isFailure(err) {
				// Shown beside the parts, so that leaving one out can solve it.
				restore.report.Problem = err.Error()
				if restore.report.Outcome == nil {
					restore.report.Outcome = backup.NewOutcome()
				}
				writeJson(w, http.StatusOK, restore.report)
				return false
			}
			web.audit(r, "field.restore", restore.contents.FieldName, err)
			status := http.StatusConflict
			if isFailure(err) {
				status = http.StatusInternalServerError
				log.Printf("Failed to restore a field backup: %v", err)
			}
			writeJsonError(w, status, err.Error())
			return false
		}
		return true
	}) {
		return
	}

	report := &restore.report
	if restoreFieldApp && !restore.check {
		if _, err := sendFieldApp(r.Context(), fieldApp, whole, false); err != nil {
			report.Left = append(report.Left, "The field app's setup was not restored: "+err.Error()+
				". Restore only that part again.")
			missingFirmware = nil
		}
	}
	if restoreFieldApp && len(missingFirmware) > 0 {
		report.Left = append(report.Left, "Copy these radio firmware files to the field app's folder: "+
			strings.Join(missingFirmware, ", ")+".")
	}
	if restoreFieldApp && !whole {
		report.Left = append(report.Left, "In the field app: choose the network adapter on Setup, and switch on the sign-in "+
			"page and the shared folder if the field had them. Then choose the mode once, which sets the switch and the radio.")
		if restore.secrets == nil {
			report.Left = append(report.Left, "In the field app's Setup and Radio tabs: type in the passwords and Wi-Fi keys.")
		}
	}
	if !whole {
		report.Left = append(report.Left, "Everybody signs in again, and phones scan the code on Setup → Accounts: this "+
			"computer has an identity of its own.")
	}
	report.Done = !restore.check
	writeJson(w, http.StatusOK, report)
}

// restoreFailure is an error of this computer rather than of the backup.
type restoreFailure struct{ error }

func (failure restoreFailure) Unwrap() error { return failure.error }

func isFailure(err error) bool {
	var failure restoreFailure
	return errors.As(err, &failure)
}

// apply puts the backup into a copy of the database and, unless this is only a look, that copy in place of the
// database. What there was is written to a file first. The arena's lock is held throughout, so that nothing is stored
// in between that the copy does not have.
func (restore *fieldRestore) apply(r *http.Request, fieldAppNow *fieldctl.ProfileBackup) error {
	web := restore.web
	if !settingsSaveAllowed(web.arena.MatchState) {
		return errors.New(matchOnMessage)
	}
	who := web.requestIdentity(r)
	if who != nil && who.session != nil {
		restore.options.Me = who.Name
	}
	restore.options.OwnToken = fieldAppTokenName
	restore.options.HasGame = func(id string) bool { return web.arena.Games.Get(id) != nil }

	path, err := copyDatabase(web.arena.Database)
	if err != nil {
		return restoreFailure{err}
	}
	defer func() {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("Failed to remove the temporary database %s: %v", path, err)
		}
	}()
	restored, err := model.OpenDatabase(path)
	if err != nil {
		return restoreFailure{err}
	}
	outcome, err := backup.Apply(restored, restore.contents, restore.secrets, restore.options)
	if closeErr := restored.Close(); err == nil && closeErr != nil {
		err = restoreFailure{closeErr}
	}
	if err != nil {
		return err
	}
	restore.report.Outcome = outcome
	if err = restore.checkBatteries(); err != nil {
		return err
	}
	if err = restore.checkCodeJournal(); err != nil {
		return err
	}
	if restore.check {
		return nil
	}

	if err = web.keepFieldCopy(fieldAppNow); err != nil {
		return restoreFailure{fmt.Errorf("nothing was changed, as what is here could not be copied first: %w", err)}
	}
	if restore.has(backup.PartGames) {
		for _, game := range restore.contents.Games {
			if _, err = web.arena.Games.Save(game.Id, []byte(game.Yaml)); err != nil {
				return restoreFailure{err}
			}
		}
	}
	swapped, err := web.swapDatabase(path)
	if !swapped {
		return restoreFailure{err}
	}
	restore.applyBatteries()
	restore.applyCodeJournal()
	// Other devices and other limits than the parts were allowed to move with.
	web.arena.Devices.StopMotion("a backup of the field was restored")
	if err != nil {
		outcome.Left = append(outcome.Left, "Something in the backup cannot be used here: "+err.Error()+".")
	}
	if web.authEnabled() {
		web.giveFieldAppToken()
	}
	web.auditFrom(r, who, "field.restore", restore.contents.FieldName+": "+strings.Join(restore.options.Parts, ", "), nil)
	restore.report.SignIn = web.authEnabled() && web.requestIdentity(r) == nil
	web.recheckConnections()
	return nil
}

// copyDatabase writes a copy of the database beside it and returns its path.
func copyDatabase(database *model.Database) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(database.Path), "restoring-db-")
	if err != nil {
		return "", err
	}
	err = database.WriteBackup(file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return file.Name(), err
}

// keepFieldCopy writes the field as it is now, whole, to a file that can be put back. Only the newest are kept, as they
// hold passwords.
func (web *Web) keepFieldCopy(fieldApp *fieldctl.ProfileBackup) error {
	contents, secrets, err := web.collectField(fieldApp, true)
	if err != nil {
		return err
	}
	data, err := backup.WriteOpen(contents, secrets)
	if err != nil {
		return err
	}
	dir := web.fieldCopiesDir()
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// It has the field's passwords in it, as the database does.
	if err = fieldctl.WriteFileAtomic(
		filepath.Join(dir, time.Now().Format(fieldCopyTime)+fieldCopyEnding), data, 0o600,
	); err != nil {
		return err
	}
	for i, old := range web.fieldCopies() {
		if i >= fieldCopiesKept {
			if err := os.Remove(filepath.Join(dir, old.File)); err != nil {
				log.Printf("Failed to delete an old copy of the field: %v", err)
			}
		}
	}
	return nil
}

// describe fills in the parts of the backup beside what is here. The arena's lock is held.
func (restore *fieldRestore) describe(fieldAppNow *fieldctl.ProfileBackup, fieldAppErr error) {
	here, _, err := restore.web.collectField(fieldAppNow, false)
	if err != nil {
		log.Printf("Failed to read the field to compare it with a backup: %v", err)
		return
	}
	file := restore.contents
	add := func(id, name string, words func(contents *backup.Contents) string) {
		restore.report.Parts = append(
			restore.report.Parts, backupPart{Id: id, Name: name, File: words(file), Here: words(here)},
		)
	}
	add(backup.PartAccounts, "Accounts", func(contents *backup.Contents) string {
		if contents.Accounts == nil {
			return "none"
		}
		return count(len(contents.Accounts.Users), "account")
	})
	add(backup.PartDevices, "Devices", func(contents *backup.Contents) string {
		return count(len(contents.Devices), "device")
	})
	add(backup.PartBehaviour, "Bindings, lights and automations", func(contents *backup.Contents) string {
		if contents.Behaviour == nil {
			return "none"
		}
		return count(len(contents.Behaviour.Profiles), "field profile") + ": " +
			strings.Join(contents.Behaviour.Profiles, ", ")
	})
	add(backup.PartSettings, "Settings and webhooks", func(contents *backup.Contents) string {
		return contents.FieldName
	})
	if len(file.Games) > 0 {
		add(backup.PartGames, "Your own games", func(contents *backup.Contents) string {
			ids := []string{}
			for _, game := range contents.Games {
				ids = append(ids, game.Id)
			}
			if len(ids) == 0 {
				return "none"
			}
			return strings.Join(ids, ", ")
		})
	}
	if file.Batteries != nil {
		add(backup.PartBatteries, "The robot's batteries", describeBatteries)
	}
	if file.CodeJournal != nil {
		add(backup.PartCodeJournal, "Journal of the robot's code", describeCodeJournal)
	}
	if file.FieldApp != nil {
		add(backup.PartFieldApp, "Field app: switch, radio, modes and network", func(contents *backup.Contents) string {
			if contents.FieldApp == nil {
				return "not running"
			}
			return "its setup"
		})
		if fieldAppErr != nil {
			restore.report.Parts[len(restore.report.Parts)-1].Problem = fieldAppErr.Error()
		}
	}
}

// count says how many there are of something.
func count(number int, what string) string {
	switch number {
	case 0:
		return "none"
	case 1:
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", number, what)
}

// readFieldApp asks the field app on this computer for its part of a backup.
func readFieldApp(ctx context.Context, whole bool) (*fieldctl.ProfileBackup, error) {
	profile := &fieldctl.ProfileBackup{}
	if err := askFieldApp(ctx, "GET", fmt.Sprintf("/api/backup?whole=%t", whole), nil, profile); err != nil {
		return nil, err
	}
	return profile, nil
}

// sendFieldApp gives the field app its part of a backup, or only asks whether it would take it, and returns the
// firmware files that are not on this computer.
func sendFieldApp(ctx context.Context, profile *fieldctl.ProfileBackup, whole, check bool) ([]string, error) {
	var answer struct {
		MissingFirmware []string `json:"missingFirmware"`
	}
	err := askFieldApp(ctx, "POST", fmt.Sprintf("/api/restore?whole=%t&check=%t", whole, check), profile, &answer)
	return answer.MissingFirmware, err
}

// fieldAppClient never goes through a proxy set for the internet: the field app is on this computer.
var fieldAppClient = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}

func askFieldApp(ctx context.Context, method, path string, body, answer any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, fieldAppUrl+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	client := *fieldAppClient
	if _, limited := ctx.Deadline(); limited {
		client.Timeout = 0 // Whoever asks says how long it may take.
	}
	response, err := client.Do(request)
	if err != nil {
		return errFieldAppOff
	}
	defer response.Body.Close()
	reader := io.LimitReader(response.Body, backup.MaxFileBytes)
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusMethodNotAllowed {
		return errors.New("the field app on this computer is an older one: update it with Galaxia")
	}
	if response.StatusCode != http.StatusOK {
		var problem struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(reader).Decode(&problem) != nil || problem.Error == "" {
			problem.Error = "the field app answered " + response.Status
		}
		return errors.New(problem.Error)
	}
	if err = json.NewDecoder(reader).Decode(answer); err != nil {
		return fmt.Errorf("the field app's answer does not read: %w", err)
	}
	return nil
}
