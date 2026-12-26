// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Functions for manipulating the per-event Bolt datastore.

package model

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"go.etcd.io/bbolt"
	"io"
	"os"
	"path/filepath"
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
	awardTable           *table[Award]
	bindingSetTable      *table[BindingSet]
	deviceTable          *table[Device]
	eventSettingsTable   *table[EventSettings]
	fieldProfileTable    *table[FieldProfile]
	gameSnapshotTable    *table[GameSnapshot]
	judgingSlotTable     *table[JudgingSlot]
	lightingFixtureTable *table[LightingFixture]
	lightingScenesTable  *table[LightingScenes]
	lowerThirdTable      *table[LowerThird]
	matchTable           *table[Match]
	matchResultTable     *table[MatchResult]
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
}

// Opens the Bolt database at the given path, creating it if it doesn't exist.
func OpenDatabase(filename string) (*Database, error) {
	database := Database{Path: filename, snapshotGames: make(map[string]*gamedef.Game)}
	var err error
	database.bolt, err = bbolt.Open(database.Path, 0644, &bbolt.Options{NoSync: true, Timeout: time.Second})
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
	if database.awardTable, err = newTable[Award](&database); err != nil {
		return nil, err
	}
	if database.bindingSetTable, err = newTable[BindingSet](&database); err != nil {
		return nil, err
	}
	if database.deviceTable, err = newTable[Device](&database); err != nil {
		return nil, err
	}
	if database.eventSettingsTable, err = newTable[EventSettings](&database); err != nil {
		return nil, err
	}
	if database.fieldProfileTable, err = newTable[FieldProfile](&database); err != nil {
		return nil, err
	}
	if database.gameSnapshotTable, err = newTable[GameSnapshot](&database); err != nil {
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

func (database *Database) Close() error {
	return database.bolt.Close()
}

// Creates a copy of the current database and saves it to the backups directory.
func (database *Database) Backup(eventName, reason string) error {
	backupsPath := DataPath(backupsDir)
	err := os.MkdirAll(backupsPath, 0755)
	if err != nil {
		return err
	}
	filename := fmt.Sprintf(
		"%s/%s_%s_%s.db",
		backupsPath,
		strings.Replace(eventName, " ", "_", -1),
		time.Now().Format("20060102150405"),
		reason,
	)

	dest, err := os.Create(filename)
	if err != nil {
		return err
	}

	err = database.WriteBackup(dest)
	closeErr := dest.Close()
	if err != nil {
		return err
	}
	return closeErr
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
