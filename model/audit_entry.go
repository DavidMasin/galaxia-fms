// The activity log: who changed what on the field, from which device.

package model

import (
	"sort"
	"time"
)

const (
	// How many entries are kept, and how many new ones may pile up before the oldest are dropped.
	auditEntriesKept  = 5000
	auditPruneEvery   = 200
	auditDetailLength = 300
)

// AuditEntry is one thing somebody did.
type AuditEntry struct {
	Id      int `db:"id"`
	At      time.Time
	Who     string
	Role    Role
	Device  string // The name of the device signed in, for a phone.
	Address string
	Action  string // Such as "match.start" or "accounts.create".
	Detail  string
	Ok      bool // False for something refused or that failed.
}

// AddAuditEntry stores an entry, and every so often drops the oldest.
func (database *Database) AddAuditEntry(entry *AuditEntry) error {
	if detail := []rune(entry.Detail); len(detail) > auditDetailLength {
		entry.Detail = string(detail[:auditDetailLength]) + "…"
	}
	if err := database.auditEntryTable.create(entry); err != nil {
		return err
	}
	if entry.Id%auditPruneEvery != 0 {
		return nil
	}
	entries, err := database.auditEntryTable.getAll()
	if err != nil {
		return err
	}
	for _, old := range entries {
		if old.Id <= entry.Id-auditEntriesKept {
			if err = database.auditEntryTable.delete(old.Id); err != nil {
				return err
			}
		}
	}
	return nil
}

// GetAuditEntries returns up to limit entries, newest first, older than the one with the id before unless that is 0.
func (database *Database) GetAuditEntries(before, limit int) ([]AuditEntry, error) {
	all, err := database.auditEntryTable.getAll()
	if err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Id > all[j].Id })
	entries := []AuditEntry{}
	for _, entry := range all {
		if (before == 0 || entry.Id < before) && len(entries) < limit {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}
