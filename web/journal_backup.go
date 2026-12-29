// The journal of the robot's code as a part of the field's backup (setup_backup.go).

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/backup"
	"github.com/DavidMasin/galaxia-fms/codejournal"
)

// collectCodeJournal puts the journal into a backup. A field without one says nothing of it, so that restoring it does not
// take another's away; only the whole copy, which going back restores, says that there was none.
func (web *Web) collectCodeJournal(contents *backup.Contents, whole bool) error {
	data, starts, err := web.codeJournal.Export()
	if err == nil && (starts > 0 || whole) {
		contents.CodeJournal = &data
	}
	return err
}

func (restore *fieldRestore) hasCodeJournal() bool {
	return restore.has(backup.PartCodeJournal) && restore.contents.CodeJournal != nil
}

// checkCodeJournal refuses a journal that cannot be used, before anything is changed, and says what here goes away.
func (restore *fieldRestore) checkCodeJournal() error {
	if !restore.hasCodeJournal() {
		return nil
	}
	coming, err := codejournal.Exported(*restore.contents.CodeJournal)
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, start := range coming {
		kept[start.Id] = true
	}
	here, _ := restore.web.codeJournal.Starts()
	gone, notes := 0, 0
	for _, start := range here {
		if !kept[start.Id] {
			gone++
			if start.Note != "" {
				notes++
			}
		}
	}
	if gone > 0 {
		restore.report.Removed = append(restore.report.Removed, fmt.Sprintf(
			"Starts in the journal of the robot's code that are here and not in the backup: %d, %d with a note", gone, notes,
		))
	}
	return nil
}

// applyCodeJournal puts the journal in place, once the rest of the field is.
func (restore *fieldRestore) applyCodeJournal() {
	if !restore.hasCodeJournal() {
		return
	}
	if err := restore.web.codeJournal.Import(*restore.contents.CodeJournal); err != nil {
		restore.report.Left = append(restore.report.Left,
			"The journal of the robot's code was not restored: "+err.Error()+". Restore only that part again.")
	}
}

func describeCodeJournal(contents *backup.Contents) string {
	if contents.CodeJournal == nil {
		return "none"
	}
	starts, err := codejournal.Exported(*contents.CodeJournal)
	if err != nil {
		return "damaged"
	}
	return count(len(starts), "start")
}
