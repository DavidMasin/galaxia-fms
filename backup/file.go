// Package backup puts a whole field into one file and back: its accounts, devices, what the devices and lights do, the
// automations, the settings, its own games and the field app's setup. It is for moving a field to another computer. The
// event itself (teams, matches, results) is not in it: Settings → Save database has that.
//
// The rule for secrets: passwords travel only in a file that has a password of its own, locked with it, and with them
// what lets the devices be recognised. Tokens, sign-ins, invites and keys never travel. docs/backup.md says it to
// people.
package backup

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"time"
)

const (
	format = "galaxia-field-backup"
	// version goes up when an older Galaxia could no longer restore the file correctly.
	version = 1

	// MaxFileBytes is the largest file that is read. A field with a hundred devices is well under one megabyte.
	MaxFileBytes = 16 << 20
	// MinPasswordLength is the shortest password for a file, which can be guessed at for as long as somebody likes.
	MinPasswordLength = 10

	keyDerivation = "pbkdf2-sha256"
	maxIterations = 10_000_000
)

// iterations is the work factor of a file's password; tests lower it.
var iterations = 600_000

// The errors of opening a file that a person can do something about.
var (
	ErrNotABackup = errors.New("this is not a field backup made by Galaxia")
	ErrNewer      = errors.New("this backup was made by a newer Galaxia: update Galaxia on this computer first")
	ErrCopy       = errors.New("this is a copy Galaxia kept before a restore, with its passwords in the open: use Go " +
		"back on the computer that made it, or make a backup there")
	ErrWrongPassword = errors.New("that is not the file's password, or the file was changed after it was made")
)

// File is a field backup as it is written: JSON that a person can read, except for what is locked.
type File struct {
	Format   string          `json:"format"`
	Version  int             `json:"version"`
	Contents json.RawMessage `json:"contents"`
	Locked   *Locked         `json:"locked,omitempty"`
	// Only in the copy that Galaxia keeps on the same computer before it restores a backup.
	Secrets *Secrets `json:"secrets,omitempty"`
}

// Locked is the secrets, encrypted with AES-256-GCM under a key made from the file's password. The contents are
// authenticated with them, so a file with a password cannot be changed by somebody who does not know it.
type Locked struct {
	KeyDerivation string `json:"keyDerivation"`
	Iterations    int    `json:"iterations"`
	Salt          []byte `json:"salt"`
	Nonce         []byte `json:"nonce"`
	Data          []byte `json:"data"`
}

// Contents is what a backup holds in the open. A part that is nil is not in the file.
type Contents struct {
	MadeAt      time.Time        `json:"madeAt"`
	MadeWith    string           `json:"madeWith"` // The version of Galaxia.
	FieldName   string           `json:"fieldName"`
	Field       map[string]any   `json:"field"` // The rest of model.FieldInfo that is not the computer's own.
	Accounts    *Accounts        `json:"accounts,omitempty"`
	Devices     []Device         `json:"devices"`
	Behaviour   *Behaviour       `json:"behaviour,omitempty"`
	Settings    map[string]any   `json:"settings"` // By the names of model.EventSettings.
	Games       []Game           `json:"games"`
	FieldApp    *string          `json:"fieldApp,omitempty"`    // The field app's profile, as YAML.
	Batteries   *string          `json:"batteries,omitempty"`   // What package battery keeps, as it writes it.
	CodeJournal *string          `json:"codeJournal,omitempty"` // What package codejournal keeps, as it writes it.
	LeftOut     LeftOutOfTheFile `json:"leftOut"`
}

// LeftOutOfTheFile names what the field had that is not in the file, or only behind its password.
type LeftOutOfTheFile struct {
	Passwords []string `json:"passwords"` // Settings with a password or key.
	Webhooks  []string `json:"webhooks"`
	ApiTokens []string `json:"apiTokens"`
}

// Accounts is the field's accounts and how much of it needs signing in.
type Accounts struct {
	PagesOpen   bool      `json:"pagesOpen"`
	OpenReading bool      `json:"openReading"`
	Users       []Account `json:"users"`
}

// Account is one account, without its password.
type Account struct {
	Username  string             `json:"username"`
	Name      string             `json:"name,omitempty"`
	Role      model.Role         `json:"role"`
	Team      int                `json:"team,omitempty"`
	Extra     []model.Permission `json:"extra,omitempty"`
	Withheld  []model.Permission `json:"withheld,omitempty"`
	Disabled  bool               `json:"disabled,omitempty"`
	Pending   bool               `json:"pending,omitempty"` // Only in the copy that stays on the computer.
	CreatedAt time.Time          `json:"createdAt"`
	EndsAt    time.Time          `json:"endsAt,omitzero"`
}

// Device is one field device, without what it proves itself with.
type Device struct {
	Id            string                       `json:"id"`
	Name          string                       `json:"name,omitempty"`
	State         string                       `json:"state"`
	Manifest      json.RawMessage              `json:"manifest,omitempty"`
	Required      bool                         `json:"required,omitempty"`
	Notes         string                       `json:"notes,omitempty"`
	Place         string                       `json:"place,omitempty"`
	MapX          *float64                     `json:"mapX,omitempty"`
	MapY          *float64                     `json:"mapY,omitempty"`
	CounterTotals map[string]float64           `json:"counterTotals,omitempty"`
	Checks        map[string]model.DeviceCheck `json:"checks,omitempty"`       // Only in the copy that stays.
	NothingMoves  []string                     `json:"nothingMoves,omitempty"` // Like Checks: what is wired again is asked again.
	CreatedAt     time.Time                    `json:"createdAt"`
}

// Behaviour is what the field's devices do, for each field profile and game.
type Behaviour struct {
	Profiles      []string   `json:"profiles"`
	ActiveProfile string     `json:"activeProfile"`
	Bindings      []Set      `json:"bindings"`
	Automations   []Set      `json:"automations"`
	Lighting      []Lighting `json:"lighting"`
	Benches       []Bench    `json:"benches,omitempty"`
	// Drills belong to the whole field; they name its devices.
	Drills []model.Drill `json:"drills,omitempty"`
}

// Bench is the setup of the Programming page in one field profile.
type Bench struct {
	Profile      string                 `json:"profile"`
	RobotLink    bool                   `json:"robotLink"`
	RobotOutputs []string               `json:"robotOutputs"`
	Stopwatches  []model.BenchStopwatch `json:"stopwatches"`
}

// Set is the YAML of one page for one game in one field profile. Game is empty for what belongs to every game.
type Set struct {
	Game    string `json:"game"`
	Profile string `json:"profile"`
	Yaml    string `json:"yaml"`
}

// Lighting is the lights of one field profile.
type Lighting struct {
	Profile  string                  `json:"profile"`
	Fixtures []model.LightingFixture `json:"fixtures"`
	Scenes   []model.LightingScenes  `json:"scenes"`
}

// Game is one game definition that is not among those Galaxia comes with.
type Game struct {
	Id   string `json:"id"`
	Yaml string `json:"yaml"`
}

// Secrets is what is locked with the file's password.
type Secrets struct {
	Accounts map[string]string `json:"accounts"` // The password hash of each username.
	Devices  map[string]string `json:"devices"`  // The hash of each device's token.
	Settings map[string]string `json:"settings"`
	Webhooks []model.Webhook   `json:"webhooks"` // Whole: their addresses are often secret too.
	FieldApp map[string]string `json:"fieldApp"`
}

// ProfileBackup is the field app's part of the backup, or nil. secrets may be nil.
func (contents *Contents) ProfileBackup(secrets *Secrets) *fieldctl.ProfileBackup {
	if contents.FieldApp == nil {
		return nil
	}
	backup := &fieldctl.ProfileBackup{Profile: *contents.FieldApp}
	if secrets != nil {
		backup.Secrets = secrets.FieldApp
		if backup.Secrets == nil {
			backup.Secrets = map[string]string{}
		}
	}
	return backup
}

// Write makes a backup file. With a password the secrets are locked with it; without one they are left out.
func Write(contents *Contents, secrets *Secrets, password string) ([]byte, error) {
	file, err := newFile(contents)
	if err != nil {
		return nil, err
	}
	if password != "" {
		if len(password) < MinPasswordLength {
			return nil, fmt.Errorf("the file's password must be at least %d characters long", MinPasswordLength)
		}
		if file.Locked, err = lock(secrets, password, file.Contents); err != nil {
			return nil, err
		}
	}
	return file.bytes()
}

// WriteOpen makes a file with its secrets in the open, for the copy that stays on the field's computer, where the
// database beside it holds the same.
func WriteOpen(contents *Contents, secrets *Secrets) ([]byte, error) {
	file, err := newFile(contents)
	if err != nil {
		return nil, err
	}
	file.Secrets = secrets
	return file.bytes()
}

func newFile(contents *Contents) (*File, error) {
	data, err := json.Marshal(contents)
	return &File{Format: format, Version: version, Contents: data}, err
}

func (file *File) bytes() ([]byte, error) {
	data, err := json.MarshalIndent(file, "", "  ")
	return append(data, '\n'), err
}

// ReadCopy opens a file that WriteOpen made on this computer.
func ReadCopy(data []byte) (*Contents, *Secrets, error) {
	contents, secrets, _, err := read(data, "")
	return contents, secrets, err
}

// Read opens a backup file. Without the password of a file that has one, the secrets returned are nil and locked is
// true; a wrong password is an error. It takes as long as a login does, on purpose.
func Read(data []byte, password string) (contents *Contents, secrets *Secrets, locked bool, err error) {
	contents, secrets, locked, err = read(data, password)
	if err == nil && !locked && secrets != nil {
		// Nothing vouches for passwords that anybody could have written into the file.
		return nil, nil, false, ErrCopy
	}
	return contents, secrets, locked, err
}

func read(data []byte, password string) (contents *Contents, secrets *Secrets, locked bool, err error) {
	var file File
	if err = json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &file); err != nil ||
		file.Format != format {
		return nil, nil, false, ErrNotABackup
	}
	if file.Version > version {
		return nil, nil, false, ErrNewer
	}
	contents = new(Contents)
	if err = json.Unmarshal(file.Contents, contents); err != nil {
		return nil, nil, false, fmt.Errorf("the backup is damaged: %w", err)
	}
	if file.Locked == nil {
		return contents, file.Secrets, false, nil
	}
	if password == "" {
		return contents, nil, true, nil
	}
	var compact bytes.Buffer
	if err = json.Compact(&compact, file.Contents); err != nil {
		return nil, nil, true, ErrNotABackup
	}
	if secrets, err = file.Locked.open(password, compact.Bytes()); err != nil {
		return nil, nil, true, err
	}
	return contents, secrets, true, nil
}

func lock(secrets *Secrets, password string, contents []byte) (*Locked, error) {
	plain, err := json.Marshal(secrets)
	if err != nil {
		return nil, err
	}
	locked := &Locked{KeyDerivation: keyDerivation, Iterations: iterations, Salt: make([]byte, 16)}
	if _, err = rand.Read(locked.Salt); err != nil {
		return nil, err
	}
	sealer, err := locked.cipher(password)
	if err != nil {
		return nil, err
	}
	locked.Nonce = make([]byte, sealer.NonceSize())
	if _, err = rand.Read(locked.Nonce); err != nil {
		return nil, err
	}
	locked.Data = sealer.Seal(nil, locked.Nonce, plain, contents)
	return locked, nil
}

func (locked *Locked) open(password string, contents []byte) (*Secrets, error) {
	if locked.KeyDerivation != keyDerivation || locked.Iterations < 1 || locked.Iterations > maxIterations {
		return nil, ErrNewer
	}
	opener, err := locked.cipher(password)
	if err != nil {
		return nil, err
	}
	if len(locked.Nonce) != opener.NonceSize() {
		return nil, ErrWrongPassword
	}
	plain, err := opener.Open(nil, locked.Nonce, locked.Data, contents)
	if err != nil {
		return nil, ErrWrongPassword
	}
	secrets := new(Secrets)
	if err = json.Unmarshal(plain, secrets); err != nil {
		return nil, fmt.Errorf("the backup is damaged: %w", err)
	}
	return secrets, nil
}

func (locked *Locked) cipher(password string) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, password, locked.Salt, locked.Iterations, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
