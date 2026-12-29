// Putting a backup into a database. The caller gives a copy of the field's database, and puts it in place of the real
// one only if everything went in.

package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/automation"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"regexp"
	"slices"
	"strings"
)

// The parts of a backup, each of which can be restored without the others.
const (
	PartAccounts    = "accounts"
	PartDevices     = "devices"
	PartBehaviour   = "behaviour"
	PartSettings    = "settings"
	PartGames       = "games"
	PartFieldApp    = "fieldApp"
	PartBatteries   = "batteries"
	PartCodeJournal = "codeJournal"
)

// Parts lists every part.
var Parts = []string{
	PartAccounts, PartDevices, PartBehaviour, PartSettings, PartGames, PartFieldApp, PartBatteries, PartCodeJournal,
}

// Options says how a backup is restored.
type Options struct {
	Parts []string
	// The account of the person who restores it, which stays as it is, so that they are not locked out half way.
	Me string
	// The backup is the copy that Galaxia made on this same computer: what belongs to the computer comes back too.
	Whole bool
	// Whether this computer has the game with an id, apart from those in the backup.
	HasGame func(id string) bool
	// The name of the API token that Galaxia makes for its own field app, which is nobody's to check.
	OwnToken string
}

func (options *Options) has(part string) bool { return slices.Contains(options.Parts, part) }

// Outcome is what a restore did, or would do, for people to read.
type Outcome struct {
	Removed []string `json:"removed"` // What was here and is not in the backup.
	Access  []string `json:"access"`  // Who may do more or something else than before, and what opens to everybody.
	Left    []string `json:"left"`    // What is left to do by hand.
}

// NewOutcome returns one with nothing in it.
func NewOutcome() *Outcome {
	return &Outcome{Removed: []string{}, Access: []string{}, Left: []string{}}
}

func (outcome *Outcome) access(format string, args ...any) {
	outcome.Access = append(outcome.Access, fmt.Sprintf(format, args...))
}

func (outcome *Outcome) left(format string, args ...any) {
	outcome.Left = append(outcome.Left, fmt.Sprintf(format, args...))
}

func (outcome *Outcome) removed(what string, names []string) {
	if len(names) > 0 {
		outcome.Removed = append(outcome.Removed, what+": "+strings.Join(names, ", "))
	}
}

// ErrNobodyLeft refuses a restore after which nobody could sign in as an admin.
var ErrNobodyLeft = errors.New(
	"nobody could sign in as an admin afterwards. Give the file's password if it has one; otherwise make your own admin " +
		"account on Setup → Accounts first and restore the backup signed in with it, or leave the accounts out",
)

var tokenHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// CheckGames refuses game definitions that would not load.
func (contents *Contents) CheckGames() error {
	for _, game := range contents.Games {
		parsed, diagnostics := gamedef.Parse([]byte(game.Yaml))
		if parsed == nil || diagnostics.HasErrors() || parsed.ID != game.Id {
			return fmt.Errorf("the game %q in the backup has errors", game.Id)
		}
	}
	return nil
}

// Apply puts the parts of a backup that a database holds into db. secrets is nil if they are not known.
func Apply(db *model.Database, contents *Contents, secrets *Secrets, options Options) (*Outcome, error) {
	outcome := NewOutcome()
	known := secrets != nil
	if secrets == nil {
		secrets = &Secrets{}
	}
	if options.has(PartAccounts) && contents.Accounts != nil {
		if err := applyAccounts(db, contents, secrets, known, options, outcome); err != nil {
			return nil, err
		}
	}
	if options.has(PartDevices) {
		if err := applyDevices(db, contents, secrets, options, outcome); err != nil {
			return nil, err
		}
	}
	if options.has(PartBehaviour) && contents.Behaviour != nil {
		if err := applyBehaviour(db, contents.Behaviour, outcome); err != nil {
			return nil, err
		}
	}
	if options.has(PartSettings) && contents.Settings != nil {
		if err := applySettings(db, contents, secrets, known, options, outcome); err != nil {
			return nil, err
		}
	}
	return outcome, nil
}

func applyAccounts(
	db *model.Database, contents *Contents, secrets *Secrets, known bool, options Options, outcome *Outcome,
) error {
	if len(contents.Accounts.Users) == 0 {
		return nil // A backup without accounts does not open a field that has some.
	}
	settings, err := db.GetEventSettings()
	if err != nil {
		return err
	}
	adminBefore := settings.AdminPassword
	// Somebody signed in with the admin password keeps it, as somebody with an account keeps that.
	keepAdmin := settings.AdminPassword != "" && strings.EqualFold(options.Me, model.AdminUsername)
	if known && !keepAdmin {
		password := secrets.Settings[adminPasswordSetting]
		if password != "" && password != settings.AdminPassword {
			outcome.access("The admin password becomes the one in the backup.")
		} else if password == "" && settings.AdminPassword != "" {
			outcome.access("The admin password goes away: the backup has none.")
		}
		settings.AdminPassword = password
		if err = db.UpdateEventSettings(settings); err != nil {
			return err
		}
	}
	here, err := db.GetAllUsers()
	if err != nil {
		return err
	}
	allOpen := len(here) == 0 && adminBefore == "" // Nothing here needs signing in yet.
	sessions, err := db.GetAllUserSessions()
	if err != nil {
		return err
	}
	if err = db.TruncateUsers(); err != nil {
		return err
	}
	own := map[string]model.User{}
	for _, user := range here {
		own[strings.ToLower(user.Username)] = user
	}

	admin := settings.AdminPassword != ""
	var without, same, removed []string
	add := func(user model.User) error {
		user.Id = 0
		if err := db.AddUser(&user); err != nil {
			return fmt.Errorf("the account %q: %w", user.Username, err)
		}
		admin = admin || user.Role == model.RoleAdmin && user.Active() && user.PasswordHash != ""
		return nil
	}
	me, hasMe := own[strings.ToLower(options.Me)]
	if hasMe {
		if err = add(me); err != nil {
			return err
		}
	}
	inFile := map[string]bool{}
	for _, account := range contents.Accounts.Users {
		key := strings.ToLower(account.Username)
		inFile[key] = true
		if hasMe && key == strings.ToLower(me.Username) {
			continue
		}
		user := model.User{
			Username: account.Username, Name: account.Name, Role: account.Role, Team: account.Team,
			Extra:    account.Extra,
			Withheld: account.Withheld,
			Disabled: account.Disabled, Pending: account.Pending, CreatedAt: account.CreatedAt,
			EndsAt: account.EndsAt,
		}
		if hash := secrets.Accounts[account.Username]; hash != "" {
			if !model.ValidPasswordHash(hash) {
				return fmt.Errorf("the password of the account %q in the backup is damaged", account.Username)
			}
			user.PasswordHash = hash
		} else if existing, ok := own[key]; ok && existing.PasswordHash != "" {
			user.PasswordHash = existing.PasswordHash
			same = append(same, account.Username)
		} else {
			without = append(without, account.Username)
		}
		if err = add(user); err != nil {
			return err
		}
		existing, wasHere := own[key]
		sayAccess(outcome, &user, &existing, wasHere)
	}
	if !admin {
		return ErrNobodyLeft
	}
	for _, user := range here {
		if key := strings.ToLower(user.Username); !inFile[key] && !(hasMe && user.Username == me.Username) {
			removed = append(removed, user.Username)
		}
	}
	outcome.removed("Accounts that are here and not in the backup", removed)
	if len(same) > 0 {
		outcome.left("These accounts keep the password they have on this computer. Check that they are the same people: %s.",
			strings.Join(same, ", "))
	}
	if len(without) > 0 {
		outcome.left("Give these accounts a password on Setup → Accounts: %s.", strings.Join(without, ", "))
	}
	if len(contents.LeftOut.ApiTokens) > 0 && !options.Whole {
		outcome.left("Make API tokens again for the programs that use them: %s.",
			strings.Join(contents.LeftOut.ApiTokens, ", "))
	}

	tokens, err := db.GetAllApiTokens()
	if err != nil {
		return err
	}
	var staying []string
	for _, token := range tokens {
		if token.Name != options.OwnToken {
			staying = append(staying, token.Name)
		}
	}
	if len(staying) > 0 {
		outcome.left("These API tokens of this computer go on working. Delete those you do not know on Setup → Accounts: "+
			"%s.", strings.Join(staying, ", "))
	}

	for _, session := range sessions {
		if !(hasMe || keepAdmin) || !strings.EqualFold(session.Username, options.Me) {
			// One opened from another of the same account may have gone with it.
			if err = db.DeleteUserSession(session.Id); err != nil && !errors.Is(err, model.ErrRecordNotFound) {
				return err
			}
		}
	}
	info, err := db.GetFieldInfo()
	if err != nil {
		return err
	}
	if contents.Accounts.PagesOpen && !info.PagesOpen && !allOpen {
		outcome.access("The FMS's pages open to every computer on the network without signing in.")
	}
	if contents.Accounts.OpenReading && !info.OpenReading && !allOpen {
		outcome.access("What only shows the event opens to every computer on the network without signing in.")
	}
	info.PagesOpen, info.OpenReading = contents.Accounts.PagesOpen, contents.Accounts.OpenReading
	return db.UpdateFieldInfo(info)
}

// sayAccess notes an account that comes in as an admin, or that may do something else than it may here.
func sayAccess(outcome *Outcome, user, existing *model.User, wasHere bool) {
	if !user.Active() {
		return
	}
	switch {
	case !wasHere && user.Role == model.RoleAdmin:
		outcome.access("%s comes in as an admin.", user.Username)
	case wasHere && user.Role != existing.Role:
		outcome.access("%s: %s becomes %s.", user.Username, existing.Role, user.Role)
	case wasHere && !existing.Active():
		outcome.access("%s can sign in again, as %s.", user.Username, user.Role)
	}
	var more []string
	for _, permission := range user.Extra {
		if !wasHere || !existing.HasExtra(permission) {
			more = append(more, string(permission))
		}
	}
	if wasHere {
		for _, permission := range existing.Withheld {
			if slices.Contains(user.Permissions(), permission) && !slices.Contains(more, string(permission)) {
				more = append(more, string(permission))
			}
		}
	}
	if len(more) > 0 {
		outcome.access("%s may do more than the role %s: %s.", user.Username, user.Role, strings.Join(more, ", "))
	}
}

func applyDevices(
	db *model.Database, contents *Contents, secrets *Secrets, options Options, outcome *Outcome,
) error {
	devices, err := db.GetAllDevices()
	if err != nil {
		return err
	}
	here := map[string]model.Device{}
	for _, stored := range devices {
		here[stored.DeviceId] = stored
	}
	if err = db.TruncateDevices(); err != nil {
		return err
	}
	var waiting, removed []string
	inFile := map[string]bool{}
	for _, saved := range contents.Devices {
		if !device.ValidDeviceID(saved.Id) || saved.Id == device.PlcDeviceID {
			return fmt.Errorf("%q in the backup is not a device's id", saved.Id)
		}
		inFile[saved.Id] = true
		stored := model.Device{
			DeviceId: saved.Id, Name: saved.Name, State: saved.State, Required: saved.Required, Notes: saved.Notes,
			Place: saved.Place, MapX: saved.MapX, MapY: saved.MapY, CounterTotals: saved.CounterTotals,
			Checks: saved.Checks, NothingMoves: saved.NothingMoves, CreatedAt: saved.CreatedAt, TokenHash: secrets.Devices[saved.Id],
		}
		if len(saved.Manifest) > 0 {
			var manifest bytes.Buffer
			if err = json.Compact(&manifest, saved.Manifest); err != nil {
				return err
			}
			stored.Manifest = manifest.String()
		}
		existing, wasHere := here[saved.Id]
		switch saved.State {
		case model.DeviceBlocked:
		case model.DevicePending:
			if !options.Whole {
				continue
			}
		case model.DeviceApproved:
			if stored.TokenHash == "" && wasHere && existing.State == model.DeviceApproved {
				stored.TokenHash = existing.TokenHash
			}
			if stored.TokenHash == "" {
				stored.State = model.DevicePending
				waiting = append(waiting, displayName(saved))
			}
		default:
			return fmt.Errorf("the device %q in the backup is in no state Galaxia knows", saved.Id)
		}
		if stored.TokenHash != "" && !tokenHashPattern.MatchString(stored.TokenHash) {
			return fmt.Errorf("what the device %q proves itself with is damaged in the backup", saved.Id)
		}
		if err = db.CreateDevice(&stored); err != nil {
			return err
		}
	}
	for _, stored := range devices {
		if !inFile[stored.DeviceId] && stored.State != model.DevicePending {
			removed = append(removed, stored.DeviceId)
		}
	}
	outcome.removed("Devices that are here and not in the backup", removed)
	if len(waiting) > 0 {
		outcome.left("Let these devices in once more on Setup → Field electronics, when they are connected: %s.",
			strings.Join(waiting, ", "))
	}
	if len(contents.Devices) > 0 && !options.Whole {
		outcome.left("Try every sensor, stop button and light once on Setup → Field electronics before a match.")
	}
	return nil
}

func displayName(saved Device) string {
	if saved.Name != "" && saved.Name != saved.Id {
		return saved.Name + " (" + saved.Id + ")"
	}
	return saved.Id
}

func applyBehaviour(db *model.Database, behaviour *Behaviour, outcome *Outcome) error {
	if len(behaviour.Profiles) == 0 {
		return errors.New("the backup has no field profile")
	}
	before, err := db.GetAllFieldProfiles()
	if err != nil {
		return err
	}
	if err = errors.Join(
		db.TruncateFieldProfiles(), db.TruncateBindingSets(), db.TruncateAutomationSets(),
		db.TruncateLightingFixtures(), db.TruncateLightingScenes(), db.TruncateBenchSets(),
		db.TruncateDrills(),
	); err != nil {
		return err
	}
	ids := map[string]int{}
	for _, name := range behaviour.Profiles {
		profile := model.FieldProfile{Name: name}
		if err = db.CreateFieldProfile(&profile); err != nil {
			return err
		}
		ids[profile.Name] = profile.Id
	}
	var removed []string
	for _, profile := range before {
		if ids[profile.Name] == 0 {
			removed = append(removed, profile.Name)
		}
	}
	outcome.removed("Field profiles that are here and not in the backup, with their bindings, lights and automations",
		removed)

	profileId := func(name string) (int, error) {
		if ids[name] == 0 {
			return 0, fmt.Errorf("the backup has something for the field profile %q, which is not in it", name)
		}
		return ids[name], nil
	}
	for _, set := range behaviour.Bindings {
		if _, err = profileId(set.Profile); err != nil {
			return err
		}
		if _, err = device.ParseBindings([]byte(set.Yaml)); err != nil {
			outcome.left("The bindings for %q in the field profile %q were left out: %v.", set.Game, set.Profile, err)
			continue
		}
		if err = db.SaveBindingSet(set.Game, set.Profile, set.Yaml); err != nil {
			return err
		}
	}
	for _, set := range behaviour.Automations {
		id, err := profileId(set.Profile)
		if err != nil {
			return err
		}
		if _, err = automation.ParseConfig([]byte(set.Yaml)); err != nil {
			outcome.left("The automations for %q in the field profile %q were left out: %v.", set.Game, set.Profile, err)
			continue
		}
		if err = db.SaveAutomationSet(set.Game, id, set.Yaml); err != nil {
			return err
		}
	}
	for _, bench := range behaviour.Benches {
		id, err := profileId(bench.Profile)
		if err != nil {
			return err
		}
		if err = db.SaveBenchSet(&model.BenchSet{
			ProfileId: id, RobotLink: bench.RobotLink, RobotOutputs: bench.RobotOutputs, Stopwatches: bench.Stopwatches,
		}); err != nil {
			return err
		}
	}
	for _, drill := range behaviour.Drills {
		if err = db.SaveDrill(&drill); err != nil {
			return err
		}
	}
	for _, lights := range behaviour.Lighting {
		id, err := profileId(lights.Profile)
		if err != nil {
			return err
		}
		for _, fixture := range lights.Fixtures {
			fixture.Id, fixture.ProfileId = 0, id
			if err = db.CreateLightingFixture(&fixture); err != nil {
				return err
			}
		}
		for _, scenes := range lights.Scenes {
			scenes.Id, scenes.ProfileId = 0, id
			if err = db.SaveLightingScenes(&scenes); err != nil {
				return err
			}
		}
	}

	settings, err := db.GetEventSettings()
	if err != nil {
		return err
	}
	settings.FieldProfile = behaviour.ActiveProfile
	if ids[settings.FieldProfile] == 0 {
		settings.FieldProfile = behaviour.Profiles[0]
	}
	return db.UpdateEventSettings(settings)
}

func applySettings(
	db *model.Database, contents *Contents, secrets *Secrets, known bool, options Options, outcome *Outcome,
) error {
	settings, err := db.GetEventSettings()
	if err != nil {
		return err
	}
	values, err := fieldsMap(settings)
	if err != nil {
		return err
	}
	alliances, err := db.GetAllAlliances()
	if err != nil {
		return err
	}
	keep := []string{"Id", adminPasswordSetting, fieldProfileSetting}
	if !options.Whole {
		keep = append(keep, serialPortsSetting)
	}
	if len(alliances) > 0 {
		// The bracket was made for them.
		keep = append(keep, "PlayoffType", "NumPlayoffAlliances")
	}
	for name, value := range contents.Settings {
		if _, exists := values[name]; exists && !slices.Contains(keep, name) && !secretSetting.MatchString(name) {
			values[name] = value
		}
	}
	if known {
		for name := range values {
			if secretSetting.MatchString(name) && !slices.Contains(keep, name) {
				values[name] = secrets.Settings[name]
			}
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	restored := model.EventSettings{}
	if err = json.Unmarshal(data, &restored); err != nil {
		return fmt.Errorf("the settings in the backup are damaged: %w", err)
	}
	for _, port := range []int{restored.DeviceMqttPort, restored.DeviceMqttWsPort} {
		if port < 0 || port > 65535 {
			return fmt.Errorf("the settings in the backup are damaged: %d is not a port", port)
		}
	}
	if err = db.UpdateEventSettings(&restored); err != nil {
		return err
	}
	if options.HasGame != nil && !options.HasGame(restored.GameId) &&
		!(options.has(PartGames) && slices.ContainsFunc(contents.Games, func(game Game) bool {
			return game.Id == restored.GameId
		})) {
		outcome.left("The game %q is not on this computer: choose another in Settings, or copy it here.", restored.GameId)
	}

	info, err := db.GetFieldInfo()
	if err != nil {
		return err
	}
	if err = restoreRecord(info, contents.Field); err != nil {
		return err
	}
	info.Name = contents.FieldName
	if err = db.UpdateFieldInfo(info); err != nil {
		return err
	}
	if !known {
		if passwords := slices.DeleteFunc(slices.Clone(contents.LeftOut.Passwords), func(name string) bool {
			return name == settingNames[adminPasswordSetting]
		}); len(passwords) > 0 {
			outcome.left("Type these in again in Settings: %s.", strings.Join(passwords, ", "))
		}
		if len(contents.LeftOut.Webhooks) > 0 {
			outcome.left("Set up these webhooks again on Setup → Webhooks: %s.",
				strings.Join(contents.LeftOut.Webhooks, ", "))
		}
		return nil
	}
	if err = db.TruncateWebhooks(); err != nil {
		return err
	}
	for _, webhook := range secrets.Webhooks {
		webhook.Id = 0
		if err = db.CreateWebhook(&webhook); err != nil {
			return err
		}
	}
	return nil
}

// restoreRecord puts the backup's record of the field into into, which keeps what is the computer's own.
func restoreRecord(into any, record map[string]any) error {
	values, err := fieldsMap(into)
	if err != nil {
		return err
	}
	for name := range values {
		value, saved := record[name]
		if !saved || slices.Contains(notInRecord, name) {
			delete(values, name)
			continue
		}
		values[name] = value
	}
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("the field's record in the backup is damaged: %w", err)
	}
	return nil
}
