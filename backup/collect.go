// Reading a field into a backup.

package backup

import (
	"bytes"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"time"
)

// secretSetting matches the settings that are a password or a key. A test checks that every one is caught.
var secretSetting = regexp.MustCompile(`Password|Secret|Key`)

// settingNames is what people call the secret settings; one that is not here goes by its own name.
var settingNames = map[string]string{
	"AdminPassword": "Admin password", "ApPassword": "Access point password", "SwitchPassword": "Switch password",
	"SCCPassword": "SCC password", "ObsPassword": "OBS password", "TbaSecretId": "The Blue Alliance secret ID",
	"TbaSecret": "The Blue Alliance secret", "NexusAutoQueueKey": "Nexus auto-queue key",
}

// The settings that belong elsewhere than to the settings part of a backup.
const (
	adminPasswordSetting = "AdminPassword"     // One of the logins, so it goes with the accounts.
	fieldProfileSetting  = "FieldProfile"      // Goes with the profiles themselves.
	serialPortsSetting   = "DeviceSerialPorts" // What is plugged into this computer.
)

// notInRecord is what a backup's record of the field leaves out: the first three belong to the computer, and the others
// have a place of their own in the file. Anything new in model.FieldInfo travels by itself.
var notInRecord = []string{"Id", "FieldId", "CreatedAt", "Name", "PagesOpen", "OpenReading"}

// Collect reads what a backup holds from the database. whole is for the copy that Galaxia keeps on the same computer
// before it restores a backup: it has what does not travel, too. fieldApp is the field app's part, or nil.
func Collect(
	db *model.Database, madeWith string, games []Game, fieldApp *fieldctl.ProfileBackup, whole bool,
) (*Contents, *Secrets, error) {
	info, err := db.GetFieldInfo()
	if err != nil {
		return nil, nil, err
	}
	contents := &Contents{
		MadeAt: time.Now().UTC(), MadeWith: madeWith, FieldName: info.Name, Devices: []Device{}, Games: games,
		LeftOut: LeftOutOfTheFile{Passwords: []string{}, Webhooks: []string{}, ApiTokens: []string{}},
	}
	secrets := &Secrets{Accounts: map[string]string{}, Devices: map[string]string{}, Settings: map[string]string{}}
	if contents.Field, err = fieldsMap(info); err != nil {
		return nil, nil, err
	}
	for _, name := range notInRecord {
		delete(contents.Field, name)
	}
	if fieldApp != nil {
		contents.FieldApp, secrets.FieldApp = &fieldApp.Profile, fieldApp.Secrets
	}

	users, err := db.GetAllUsers()
	if err != nil {
		return nil, nil, err
	}
	contents.Accounts = &Accounts{PagesOpen: info.PagesOpen, OpenReading: info.OpenReading, Users: []Account{}}
	for _, user := range users {
		if user.Pending && !whole {
			continue // They can ask again.
		}
		contents.Accounts.Users = append(contents.Accounts.Users, Account{
			Username: user.Username, Name: user.Name, Role: user.Role, Team: user.Team, Extra: user.Extra,
			Withheld: user.Withheld,
			Disabled: user.Disabled, Pending: user.Pending, CreatedAt: user.CreatedAt,
			EndsAt: user.EndsAt,
		})
		if user.PasswordHash != "" {
			secrets.Accounts[user.Username] = user.PasswordHash
		}
	}
	tokens, err := db.GetAllApiTokens()
	if err != nil {
		return nil, nil, err
	}
	for _, token := range tokens {
		contents.LeftOut.ApiTokens = append(contents.LeftOut.ApiTokens, token.Name)
	}

	if err = collectDevices(db, contents, secrets, whole); err != nil {
		return nil, nil, err
	}
	settings, err := db.GetEventSettings()
	if err != nil {
		return nil, nil, err
	}
	if contents.Settings, err = fieldsMap(settings); err != nil {
		return nil, nil, err
	}
	delete(contents.Settings, "Id")
	delete(contents.Settings, fieldProfileSetting)
	if !whole {
		delete(contents.Settings, serialPortsSetting)
	}
	for name, value := range contents.Settings {
		if !secretSetting.MatchString(name) {
			continue
		}
		delete(contents.Settings, name)
		if text, _ := value.(string); text != "" {
			secrets.Settings[name] = text
			title := settingNames[name]
			if title == "" {
				title = name
			}
			contents.LeftOut.Passwords = append(contents.LeftOut.Passwords, title)
		}
	}
	sort.Strings(contents.LeftOut.Passwords)

	if secrets.Webhooks, err = db.GetAllWebhooks(); err != nil {
		return nil, nil, err
	}
	for i := range secrets.Webhooks {
		secrets.Webhooks[i].Id = 0
		contents.LeftOut.Webhooks = append(contents.LeftOut.Webhooks, secrets.Webhooks[i].Name)
	}
	contents.Behaviour, err = collectBehaviour(db, settings.FieldProfile)
	return contents, secrets, err
}

func collectDevices(db *model.Database, contents *Contents, secrets *Secrets, whole bool) error {
	devices, err := db.GetAllDevices()
	if err != nil {
		return err
	}
	for _, stored := range devices {
		if stored.State == model.DevicePending && !whole {
			continue // Nobody has let it in; it shows up at the new computer by itself.
		}
		device := Device{
			Id: stored.DeviceId, Name: stored.Name, State: stored.State, Required: stored.Required, Notes: stored.Notes,
			Place: stored.Place, MapX: stored.MapX, MapY: stored.MapY, CounterTotals: stored.CounterTotals,
			CreatedAt: stored.CreatedAt,
		}
		if json.Valid([]byte(stored.Manifest)) {
			device.Manifest = json.RawMessage(stored.Manifest)
		}
		if whole {
			device.Checks, device.NothingMoves = stored.Checks, stored.NothingMoves
		}
		if stored.TokenHash != "" {
			secrets.Devices[stored.DeviceId] = stored.TokenHash
		}
		contents.Devices = append(contents.Devices, device)
	}
	return nil
}

func collectBehaviour(db *model.Database, active string) (*Behaviour, error) {
	behaviour := &Behaviour{ActiveProfile: active, Bindings: []Set{}, Automations: []Set{}, Lighting: []Lighting{}}
	profiles, err := db.GetAllFieldProfiles()
	if err != nil {
		return nil, err
	}
	names := map[int]string{}
	for _, profile := range profiles {
		names[profile.Id] = profile.Name
		behaviour.Profiles = append(behaviour.Profiles, profile.Name)
		fixtures, err := db.GetLightingFixtures(profile.Id)
		if err != nil {
			return nil, err
		}
		scenes, err := db.GetAllLightingScenes(profile.Id)
		if err != nil {
			return nil, err
		}
		for i := range fixtures {
			fixtures[i].Id, fixtures[i].ProfileId = 0, 0
		}
		for i := range scenes {
			scenes[i].Id, scenes[i].ProfileId = 0, 0
		}
		if len(fixtures) > 0 || len(scenes) > 0 {
			behaviour.Lighting = append(
				behaviour.Lighting, Lighting{Profile: profile.Name, Fixtures: fixtures, Scenes: scenes},
			)
		}
	}
	bindings, err := db.GetAllBindingSets()
	if err != nil {
		return nil, err
	}
	for _, set := range bindings {
		if slices.Contains(behaviour.Profiles, set.Profile) {
			behaviour.Bindings = append(
				behaviour.Bindings, Set{Game: set.GameId, Profile: set.Profile, Yaml: set.Yaml},
			)
		}
	}
	automations, err := db.GetAllAutomationSets()
	if err != nil {
		return nil, err
	}
	for _, set := range automations {
		if name, ok := names[set.ProfileId]; ok {
			behaviour.Automations = append(behaviour.Automations, Set{Game: set.GameId, Profile: name, Yaml: set.Yaml})
		}
	}
	benches, err := db.GetAllBenchSets()
	if err != nil {
		return nil, err
	}
	for _, set := range benches {
		if name, ok := names[set.ProfileId]; ok {
			behaviour.Benches = append(behaviour.Benches, Bench{
				Profile: name, RobotLink: set.RobotLink, RobotOutputs: set.RobotOutputs, Stopwatches: set.Stopwatches,
			})
		}
	}
	if behaviour.Drills, err = db.GetDrills(); err != nil {
		return nil, err
	}
	return behaviour, nil
}

// CollectGames returns the game definitions of the registry that differ from the ones Galaxia comes with, or all of
// them.
func CollectGames(registry *gamedef.Registry, builtIn fs.FS, all bool) ([]Game, error) {
	games := []Game{}
	for _, summary := range registry.List() {
		if !summary.Valid {
			continue // It could not be saved at the other end, and nothing can be played with it here.
		}
		source, err := registry.Source(summary.ID)
		if err != nil {
			return nil, err
		}
		// A checkout on Windows may have changed the line ends of the ones Galaxia comes with.
		source = bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
		original, err := fs.ReadFile(builtIn, summary.ID+"/"+gamedef.GameFile)
		if !all && err == nil && bytes.Equal(bytes.ReplaceAll(original, []byte("\r\n"), []byte("\n")), source) {
			continue
		}
		games = append(games, Game{Id: summary.ID, Yaml: string(source)})
	}
	return games, nil
}

// fieldsMap returns the fields of a record of the database by their names.
func fieldsMap(record any) (map[string]any, error) {
	data, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	return values, json.Unmarshal(data, &values)
}
