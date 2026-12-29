// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Functions for manipulating the per-event Bolt datastore.

package model

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"go.etcd.io/bbolt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const backupsDir = "db/backups"

var BaseDir = "." // Mutable for testing

// DataDir is where files are written that must outlive an update of the program: games, match logs, avatars and
// backups. It is empty where the program and its data share one folder (BaseDir), as when Galaxia runs from its zip.
var DataDir = ""

// DataPath is a path below the data folder.
func DataPath(elements ...string) string {
	base := DataDir
	if base == "" {
		base = BaseDir
	}
	return filepath.Join(append([]string{base}, elements...)...)
}

type Database struct {
	Path                 string
	bolt                 *bbolt.DB
	allianceTable        *table[Alliance]
	apiTokenTable        *table[ApiToken]
	auditEntryTable      *table[AuditEntry]
	automationSetTable   *table[AutomationSet]
	awardTable           *table[Award]
	benchResultTable     *table[BenchResult]
	benchSetTable        *table[BenchSet]
	bindingSetTable      *table[BindingSet]
	deviceTable          *table[Device]
	drillTable           *table[Drill]
	eventSettingsTable   *table[EventSettings]
	fieldInfoTable       *table[FieldInfo]
	fieldProfileTable    *table[FieldProfile]
	gameSnapshotTable    *table[GameSnapshot]
	inviteTable          *table[Invite]
	judgingSlotTable     *table[JudgingSlot]
	lightingFixtureTable *table[LightingFixture]
	lightingScenesTable  *table[LightingScenes]
	lowerThirdTable      *table[LowerThird]
	matchTable           *table[Match]
	matchResultTable     *table[MatchResult]
	practiceRunTable     *table[PracticeRun]
	queueEntryTable      *table[QueueEntry]
	rankingTable         *table[Ranking]
	scheduleBlockTable   *table[ScheduleBlock]
	scheduledBreakTable  *table[ScheduledBreak]
	sponsorSlideTable    *table[SponsorSlide]
	teamTable            *table[Team]
	userSessionTable     *table[UserSession]
	userTable            *table[User]
	webhookTable         *table[Webhook]
	webhookDeliveryTable *table[WebhookDelivery]
	snapshotMutex        sync.Mutex
	snapshotGames        map[string]*gamedef.Game // Parsed game snapshots by hash.
	latestResultsMutex   sync.Mutex
	latestResults        map[int]latestResult // The last result of each match by match id, nil until read.
}

// ErrDamagedDatabase is what errors.Is finds in the error of opening a file that is no database, or no longer one.
var ErrDamagedDatabase = errors.New("the database is damaged")

// OpenDatabase opens the Bolt database at the given path, creating it if it doesn't exist.
func OpenDatabase(filename string) (*Database, error) {
	database := Database{Path: filename, snapshotGames: make(map[string]*gamedef.Game)}
	err := openWholeFile(filename, func(options *bbolt.Options) (err error) {
		options.NoSync = true
		database.bolt, err = bbolt.Open(filename, 0644, options)
		return err
	})
	if err != nil {
		return nil, err
	}

	// Register tables.
	if database.allianceTable, err = newTable[Alliance](&database); err != nil {
		return nil, err
	}
	if database.apiTokenTable, err = newTable[ApiToken](&database); err != nil {
		return nil, err
	}
	if database.auditEntryTable, err = newTable[AuditEntry](&database); err != nil {
		return nil, err
	}
	if database.automationSetTable, err = newTable[AutomationSet](&database); err != nil {
		return nil, err
	}
	if database.awardTable, err = newTable[Award](&database); err != nil {
		return nil, err
	}
	if database.benchResultTable, err = newTable[BenchResult](&database); err != nil {
		return nil, err
	}
	if database.benchSetTable, err = newTable[BenchSet](&database); err != nil {
		return nil, err
	}
	if database.bindingSetTable, err = newTable[BindingSet](&database); err != nil {
		return nil, err
	}
	if database.deviceTable, err = newTable[Device](&database); err != nil {
		return nil, err
	}
	if database.drillTable, err = newTable[Drill](&database); err != nil {
		return nil, err
	}
	if database.eventSettingsTable, err = newTable[EventSettings](&database); err != nil {
		return nil, err
	}
	if database.fieldInfoTable, err = newTable[FieldInfo](&database); err != nil {
		return nil, err
	}
	if database.fieldProfileTable, err = newTable[FieldProfile](&database); err != nil {
		return nil, err
	}
	if database.gameSnapshotTable, err = newTable[GameSnapshot](&database); err != nil {
		return nil, err
	}
	if database.inviteTable, err = newTable[Invite](&database); err != nil {
		return nil, err
	}
	if database.judgingSlotTable, err = newTable[JudgingSlot](&database); err != nil {
		return nil, err
	}
	if database.lightingFixtureTable, err = newTable[LightingFixture](&database); err != nil {
		return nil, err
	}
	if database.lightingScenesTable, err = newTable[LightingScenes](&database); err != nil {
		return nil, err
	}
	if database.lowerThirdTable, err = newTable[LowerThird](&database); err != nil {
		return nil, err
	}
	if database.matchTable, err = newTable[Match](&database); err != nil {
		return nil, err
	}
	if database.matchResultTable, err = newTable[MatchResult](&database); err != nil {
		return nil, err
	}
	if database.practiceRunTable, err = newTable[PracticeRun](&database); err != nil {
		return nil, err
	}
	if database.queueEntryTable, err = newTable[QueueEntry](&database); err != nil {
		return nil, err
	}
	if database.rankingTable, err = newTable[Ranking](&database); err != nil {
		return nil, err
	}
	if database.scheduleBlockTable, err = newTable[ScheduleBlock](&database); err != nil {
		return nil, err
	}
	if database.scheduledBreakTable, err = newTable[ScheduledBreak](&database); err != nil {
		return nil, err
	}
	if database.sponsorSlideTable, err = newTable[SponsorSlide](&database); err != nil {
		return nil, err
	}
	if database.teamTable, err = newTable[Team](&database); err != nil {
		return nil, err
	}
	if database.userSessionTable, err = newTable[UserSession](&database); err != nil {
		return nil, err
	}
	if database.userTable, err = newTable[User](&database); err != nil {
		return nil, err
	}
	if database.webhookTable, err = newTable[Webhook](&database); err != nil {
		return nil, err
	}
	if database.webhookDeliveryTable, err = newTable[WebhookDelivery](&database); err != nil {
		return nil, err
	}

	return &database, nil
}

// openWholeFile calls open for a database file after reading through it, and turns what Bolt does on a file whose pages
// make no sense, which is to panic, into an error. A power cut can leave such a file. It is read before it is opened for
// writing because it can then be closed again, and so be replaced, whatever is found in it.
func openWholeFile(filename string, open func(options *bbolt.Options) error) (err error) {
	defer func(previous bool) {
		debug.SetPanicOnFault(previous)
		if damage := recover(); damage != nil {
			err = fmt.Errorf("%w: %s: %v", ErrDamagedDatabase, filename, damage)
		} else if errors.Is(err, bbolt.ErrInvalid) || errors.Is(err, bbolt.ErrChecksum) ||
			errors.Is(err, bbolt.ErrVersionMismatch) {
			err = fmt.Errorf("%w: %s: %v", ErrDamagedDatabase, filename, err)
		}
	}(debug.SetPanicOnFault(true)) // Reading past the end of a file that was cut short is a fault.

	if info, statErr := os.Stat(filename); statErr == nil && info.Size() > 0 {
		if err = readThrough(filename); err != nil {
			return err
		}
	}
	return open(&bbolt.Options{Timeout: time.Second})
}

// readThrough visits every record of a database file.
func readThrough(filename string) error {
	bolt, err := bbolt.Open(filename, 0644, &bbolt.Options{ReadOnly: true, Timeout: time.Second})
	if err != nil {
		return err
	}
	defer bolt.Close()
	return bolt.View(func(tx *bbolt.Tx) error {
		return tx.ForEach(func(_ []byte, bucket *bbolt.Bucket) error {
			return bucket.ForEach(func(_, _ []byte) error { return nil })
		})
	})
}

func (database *Database) Close() error {
	return database.bolt.Close()
}

// Creates a copy of the current database and saves it to the backups directory.
func (database *Database) Backup(eventName, reason string) (string, error) {
	backupsPath := DataPath(backupsDir)
	err := os.MkdirAll(backupsPath, 0755)
	if err != nil {
		return "", err
	}
	filename := fmt.Sprintf(
		"%s/%s_%s_%s.db",
		backupsPath,
		strings.Map(fileNameRune, eventName),
		time.Now().Format("20060102150405"),
		reason,
	)

	dest, err := os.Create(filename)
	if err != nil {
		return "", err
	}

	// The database itself is written without waiting for the disk, so the copy is what is left after a power cut.
	err = database.WriteBackup(dest)
	if err == nil {
		err = dest.Sync()
	}
	err = errors.Join(err, dest.Close())
	if err != nil {
		// Half a copy, as a full disk leaves, looks like a whole one in the folder.
		return "", errors.Join(err, os.Remove(filename))
	}
	return filename, nil
}

// NewestBackup returns the path of the copy that Backup made last, or "" if there is none.
func NewestBackup() string {
	paths, err := filepath.Glob(DataPath(backupsDir, "*.db"))
	if err != nil {
		return ""
	}
	newest, newestTime := "", time.Time{}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.ModTime().After(newestTime) {
			newest, newestTime = path, info.ModTime()
		}
	}
	return newest
}

// fileNameRune replaces what cannot be in the name of a file, here or on Windows. An event may be called "Finals 27/12".
func fileNameRune(r rune) rune {
	if r == ' ' || r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
		return '_'
	}
	return r
}

// Takes a snapshot of Bolt database and writes it to the given writer.
func (database *Database) WriteBackup(writer io.Writer) error {
	return database.bolt.View(
		func(tx *bbolt.Tx) error {
			_, err := tx.WriteTo(writer)
			return err
		},
	)
}

// CarryAccountsTo copies what belongs to the field rather than to the event into another database, one that is about
// to be restored: the field's id and name and its activity log always, and its accounts, sign-ins, invites and API
// tokens if it has any accounts. A field without accounts takes those of the restored database.
func (database *Database) CarryAccountsTo(other *Database) error {
	if _, err := database.GetFieldInfo(); err != nil {
		return err
	}
	users, err := database.GetAllUsers()
	if err != nil {
		return err
	}
	buckets := [][]byte{database.fieldInfoTable.bucketKey, database.auditEntryTable.bucketKey}
	if len(users) > 0 {
		buckets = append(buckets, database.userTable.bucketKey, database.userSessionTable.bucketKey,
			database.inviteTable.bucketKey, database.apiTokenTable.bucketKey)
	}
	return database.bolt.View(func(from *bbolt.Tx) error {
		return other.bolt.Update(func(to *bbolt.Tx) error {
			for _, name := range buckets {
				if err := to.DeleteBucket(name); err != nil {
					return err
				}
				bucket, err := to.CreateBucket(name)
				if err != nil {
					return err
				}
				source := from.Bucket(name)
				if err = bucket.SetSequence(source.Sequence()); err != nil {
					return err
				}
				if err = source.ForEach(bucket.Put); err != nil {
					return err
				}
			}
			return nil
		})
	})
}
