// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package model

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestEventSettingsReadWrite(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()

	eventSettings, err := db.GetEventSettings()
	assert.Nil(t, err)
	assert.Equal(
		t,
		EventSettings{
			Id:                         1,
			Name:                       "Untitled Event",
			PlayoffType:                DoubleEliminationPlayoff,
			NumPlayoffAlliances:        8,
			SelectionRound2Order:       "L",
			SelectionRound3Order:       "",
			SelectionShowUnpickedTeams: true,
			TbaDownloadEnabled:         true,
			ApChannel:                  36,
			SCCUpCommands:              "configure terminal\ninterface range gigabitEthernet 1/2-4\nno shutdown\nexit\nexit\nexit",
			SCCDownCommands:            "configure terminal\ninterface range gigabitEthernet 1/2-4\nshutdown\nexit\nexit\nexit",
			CompanionAddress:           "",
			CompanionPort:              0,
			GameId:                     "rebuilt-style",
			GameParams:                 map[string]float64{},
			FieldProfile:               "default",
			DeviceMqttPort:             1883,
			DeviceMqttWsPort:           8083,
			NetworkSettingsSplit:       true,
			PreMatchMinBatteryVolts:    12,
			PreMatchApFirmware:         "AP_PRACTICE",
			PreMatchCheckSaved:         true,
			ObsAddress:                 DefaultObsAddress,
			ObsRecordMatches:           true,
			ObsRecordAfterSec:          DefaultObsRecordAfterSec,
			TeamBandwidthLimitMbps:     4,
			TeamBandwidthLimitSet:      true,
		},
		*eventSettings,
	)

	eventSettings.Name = "Chezy Champs"
	eventSettings.NumPlayoffAlliances = 6
	eventSettings.SelectionRound2Order = "F"
	eventSettings.SelectionRound3Order = "L"
	eventSettings.GameId = "ball-count"
	eventSettings.GameParams = map[string]float64{"bonus_threshold": 12.5}
	err = db.UpdateEventSettings(eventSettings)
	assert.Nil(t, err)
	eventSettings2, err := db.GetEventSettings()
	assert.Nil(t, err)
	assert.Equal(t, eventSettings, eventSettings2)
}

func TestEventSettingsWithoutGame(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()

	// A record written before games were selectable gets the default game rather than no game at all.
	eventSettings, err := db.GetEventSettings()
	assert.Nil(t, err)
	eventSettings.GameId = ""
	eventSettings.GameParams = nil
	assert.Nil(t, db.UpdateEventSettings(eventSettings))
	eventSettings2, err := db.GetEventSettings()
	assert.Nil(t, err)
	assert.Equal(t, DefaultGameId, eventSettings2.GameId)
	assert.Equal(t, map[string]float64{}, eventSettings2.GameParams)
}

func TestEventSettingsNetworkSplit(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()
	_, err := db.GetEventSettings()
	assert.Nil(t, err)

	// A record written while "network security" stood for the access point and the switch together, with "radio
	// only" to leave the switch out, says the same thing with the two settings apart.
	for _, record := range []struct {
		networkSecurity, radioOnly, switchManaged bool
	}{
		{true, false, true},
		{true, true, false},
		{false, false, false},
		{false, true, false},
	} {
		old, err := db.GetEventSettings()
		assert.Nil(t, err)
		old.NetworkSecurityEnabled, old.RadioOnlyNetwork = record.networkSecurity, record.radioOnly
		old.SwitchManagementEnabled, old.NetworkSettingsSplit = false, false
		assert.Nil(t, db.eventSettingsTable.update(old))

		loaded, err := db.GetEventSettings()
		assert.Nil(t, err)
		assert.Equal(t, record.networkSecurity, loaded.NetworkSecurityEnabled, "%+v", record)
		assert.Equal(t, record.switchManaged, loaded.SwitchManagementEnabled, "%+v", record)
		assert.False(t, loaded.RadioOnlyNetwork)
		assert.True(t, loaded.NetworkSettingsSplit)
	}

	// Once saved, the switch setting stands on its own: an access point configured with the switch left alone is
	// not read back as the old combination that meant both.
	settings, err := db.GetEventSettings()
	assert.Nil(t, err)
	settings.NetworkSecurityEnabled, settings.SwitchManagementEnabled = true, false
	assert.Nil(t, db.UpdateEventSettings(settings))
	loaded, err := db.GetEventSettings()
	assert.Nil(t, err)
	assert.True(t, loaded.NetworkSecurityEnabled)
	assert.False(t, loaded.SwitchManagementEnabled)
	settings.NetworkSecurityEnabled, settings.SwitchManagementEnabled = false, true
	assert.Nil(t, db.UpdateEventSettings(settings))
	loaded, err = db.GetEventSettings()
	assert.Nil(t, err)
	assert.False(t, loaded.NetworkSecurityEnabled)
	assert.True(t, loaded.SwitchManagementEnabled)
}

func TestEventSettingsTeamBandwidthLimit(t *testing.T) {
	db := setupTestDb(t)
	defer db.Close()

	// A record written before the limit existed gets the default value, with the limit off.
	old, err := db.GetEventSettings()
	assert.Nil(t, err)
	old.TeamBandwidthLimitMbps, old.TeamBandwidthLimitSet = 0, false
	assert.Nil(t, db.eventSettingsTable.update(old))
	loaded, err := db.GetEventSettings()
	assert.Nil(t, err)
	assert.Equal(t, 4.0, loaded.TeamBandwidthLimitMbps)
	assert.False(t, loaded.TeamBandwidthLimitEnabled)

	loaded.TeamBandwidthLimitEnabled, loaded.TeamBandwidthLimitMbps = true, 7
	assert.Nil(t, db.UpdateEventSettings(loaded))
	loaded, err = db.GetEventSettings()
	assert.Nil(t, err)
	assert.True(t, loaded.TeamBandwidthLimitEnabled)
	assert.Equal(t, 7.0, loaded.TeamBandwidthLimitMbps)
}
