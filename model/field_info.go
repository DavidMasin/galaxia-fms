// What identifies this field to the phones that have an account on it, and how much of the FMS needs signing in.

package model

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// DefaultFieldName is what a field is called until somebody names it.
const DefaultFieldName = "Galaxia field"

// FieldInfo is the field's own record. There is one.
type FieldInfo struct {
	Id      int    `db:"id"`
	FieldId string // Random, made once: how the app tells fields apart, whatever they are called.
	Name    string
	// The FMS's own pages stay open to every computer on the network although there are accounts. The app signs in
	// either way. An admin password in the settings closes the pages regardless.
	PagesOpen bool
	// While signing in is needed, what only shows the event is open without it.
	OpenReading bool
	OwnLaptops  OwnLaptops // How long somebody's own laptop is remembered at the robot.
	CreatedAt   time.Time
	Guide       SetupGuide
}

// SetupGuide is what the guide for a new field cannot see from the field itself.
type SetupGuide struct {
	Named     bool // Somebody confirmed the field's name, which may be the usual one.
	Rehearsed bool // A match without robots was played to its end.
	Skipped   []string
	Hidden    bool // The home page no longer offers the guide.
}

// GetFieldInfo returns the field's record, making it the first time.
func (database *Database) GetFieldInfo() (*FieldInfo, error) {
	infos, err := database.fieldInfoTable.getAll()
	if err != nil {
		return nil, err
	}
	if len(infos) > 0 {
		return &infos[0], nil
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		return nil, err
	}
	info := FieldInfo{FieldId: hex.EncodeToString(id), Name: DefaultFieldName, CreatedAt: time.Now()}
	if err = database.fieldInfoTable.create(&info); err != nil {
		return nil, err
	}
	return &info, nil
}

// UpdateFieldInfo stores the field's record.
func (database *Database) UpdateFieldInfo(info *FieldInfo) error {
	info.Name = strings.TrimSpace(info.Name)
	if info.Name == "" || len([]rune(info.Name)) > 40 {
		return fmt.Errorf("a field's name is 1 to 40 characters")
	}
	return database.fieldInfoTable.update(info)
}

// ChangeSetupGuide stores a change to what the guide for a new field remembers.
func (database *Database) ChangeSetupGuide(change func(guide *SetupGuide)) error {
	info, err := database.GetFieldInfo()
	if err != nil {
		return err
	}
	change(&info.Guide)
	return database.UpdateFieldInfo(info)
}
