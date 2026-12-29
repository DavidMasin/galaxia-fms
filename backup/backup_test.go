package backup

import (
	"bytes"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/games"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func init() {
	iterations, model.PasswordIterations = 1000, 1000
}

const filePassword = "a long file password"

// everything is what a test restores.
var everything = Options{Parts: Parts, HasGame: func(string) bool { return true }}

// makeField fills a database with something of every kind. Every secret holds the word "hush" or is a hash.
func makeField(t *testing.T) *model.Database {
	db := model.SetupTestDb(t)
	info, err := db.GetFieldInfo()
	require.Nil(t, err)
	info.Name, info.OpenReading = "Tent", true
	require.Nil(t, db.UpdateFieldInfo(info))
	hash, err := model.HashPassword("password-of-anna")
	require.Nil(t, err)
	for _, user := range []model.User{
		{Username: "anna", Name: "Anna", Role: model.RoleAdmin, PasswordHash: hash},
		{Username: "team", Role: model.RoleTeam, Team: 5987, PasswordHash: hash,
			Extra: []model.Permission{model.PermShare}, Withheld: []model.Permission{model.PermRobot}},
		{Username: "off", Role: model.RoleScorer, PasswordHash: hash, Disabled: true},
		{Username: "asks", Role: model.RoleReadOnly, PasswordHash: hash, Pending: true},
	} {
		require.Nil(t, db.AddUser(&user))
	}
	_, _, err = db.CreateApiToken("scoreboard", model.RoleReadOnly)
	require.Nil(t, err)
	_, err = db.NewUserSession(&model.UserSession{Username: "anna"})
	require.Nil(t, err)

	x := 0.25
	for _, stored := range []model.Device{
		{DeviceId: "goal", Name: "Red goal", State: model.DeviceApproved, TokenHash: device.HashToken("hush"), Place: "red",
			Manifest: `{"id":"goal","name":"Goal","channels":[{"id":"count","dir":"in","type":"counter"}]}`,
			MapX:     &x, MapY: &x, Required: true, Notes: "By the <gate>", CounterTotals: map[string]float64{"count": 7},
			Checks: map[string]model.DeviceCheck{"count": {Ok: true}}, NothingMoves: []string{"lamp"}},
		{DeviceId: "bad", State: model.DeviceBlocked, TokenHash: device.HashToken("x")},
		{DeviceId: "new", State: model.DevicePending, TokenHash: device.HashToken("y")},
	} {
		require.Nil(t, db.CreateDevice(&stored))
	}

	gym := model.FieldProfile{Name: "school gym"}
	require.Nil(t, db.CreateFieldProfile(&gym))
	require.Nil(t, db.CreateFieldProfile(&model.FieldProfile{Name: "default"}))
	require.Nil(t, db.SaveBindingSet("ball-count", "school gym", "inputs: []\n"))
	require.Nil(t, db.SaveBindingSet("ball-count", "default", "not bindings"))
	require.Nil(t, db.SaveAutomationSet("", gym.Id, "paused: true\n"))
	require.Nil(t, db.CreateLightingFixture(
		&model.LightingFixture{ProfileId: gym.Id, FixtureId: "strip", Brightness: 0.5},
	))
	require.Nil(t, db.SaveLightingScenes(&model.LightingScenes{GameId: "ball-count", ProfileId: gym.Id,
		Cells: map[string]map[string]model.LightingLook{"idle": {"strip": {P: "solid", C: []string{"#00ff00"}}}}}))

	require.Nil(t, db.SaveBenchSet(&model.BenchSet{ProfileId: gym.Id, RobotLink: true, RobotOutputs: []string{"goal/lamp"}}))
	require.Nil(t, db.SaveDrill(&model.Drill{
		DrillId: "lap", Name: "Lap", Kind: model.DrillCycles, Seconds: 60, Version: 3,
		Counter: model.DrillInput{Device: "goal", Channel: "count"},
	}))

	settings, err := db.GetEventSettings()
	require.Nil(t, err)
	settings.Name, settings.FieldProfile, settings.GameParams = "Winter", "school gym", map[string]float64{"bonus": 3}
	settings.DeviceSerialPorts, settings.ApAddress, settings.ApChannel = "COM7", "10.0.100.2", 93
	value := reflect.ValueOf(settings).Elem()
	for i := range value.NumField() {
		if name := value.Type().Field(i).Name; secretSetting.MatchString(name) {
			value.Field(i).SetString("hush-" + name)
		}
	}
	require.Nil(t, db.UpdateEventSettings(settings))
	require.Nil(t, db.CreateWebhook(&model.Webhook{Name: "chat", Url: "https://example.com/hush", Secret: "hush-hook"}))
	return db
}

func collect(t *testing.T, db *model.Database, whole bool) (*Contents, *Secrets) {
	fieldApp := &fieldctl.ProfileBackup{Profile: "field_name: Tent\n", Secrets: map[string]string{"key": "hush-key"}}
	contents, secrets, err := Collect(db, "1.2.3", []Game{}, fieldApp, whole)
	require.Nil(t, err)
	return contents, secrets
}

// carry writes a file and reads it back.
func carry(t *testing.T, contents *Contents, secrets *Secrets, password string) (*Contents, *Secrets) {
	data, err := Write(contents, secrets, password)
	require.Nil(t, err)
	for _, secret := range []string{"hush", "pbkdf2-sha256$", device.HashToken("hush"), "COM7", "sha256:"} {
		assert.NotContains(t, string(data), secret)
	}
	read, opened, locked, err := Read(data, password)
	require.Nil(t, err)
	assert.Equal(t, password != "", locked)
	return read, opened
}

func TestMoveWithPasswords(t *testing.T) {
	contents, secrets := carry2(t, filePassword)
	db := model.SetupTestDb(t)
	fresh, err := db.GetFieldInfo()
	require.Nil(t, err)
	outcome, err := Apply(db, contents, secrets, everything)
	require.Nil(t, err)

	users, _ := db.GetAllUsers()
	require.Len(t, users, 3, "somebody who only asked for an account asks again")
	anna, _ := db.GetUserByUsername("anna")
	assert.True(t, model.CheckPassword(anna.PasswordHash, "password-of-anna"))
	team, _ := db.GetUserByUsername("team")
	assert.Equal(t, 5987, team.Team)
	assert.Equal(t, []model.Permission{model.PermShare}, team.Extra)
	assert.Equal(t, []model.Permission{model.PermRobot}, team.Withheld)
	off, _ := db.GetUserByUsername("off")
	assert.True(t, off.Disabled)
	info, _ := db.GetFieldInfo()
	assert.Equal(t, "Tent", info.Name)
	assert.Equal(t, fresh.FieldId, info.FieldId, "the new computer has an identity of its own")
	assert.True(t, info.OpenReading)
	tokens, _ := db.GetAllApiTokens()
	sessions, _ := db.GetAllUserSessions()
	assert.Empty(t, tokens)
	assert.Empty(t, sessions)

	devices, _ := db.GetAllDevices()
	require.Len(t, devices, 2)
	assert.Equal(t, model.DeviceBlocked, devices[0].State)
	goal := devices[1]
	assert.Equal(t, []any{"Red goal", model.DeviceApproved, device.HashToken("hush"), true, "red", "By the <gate>"},
		[]any{goal.Name, goal.State, goal.TokenHash, goal.Required, goal.Place, goal.Notes})
	assert.Equal(t, map[string]float64{"count": 7}, goal.CounterTotals)
	assert.Equal(t, 0.25, *goal.MapX)
	assert.Empty(t, goal.Checks, "what is wired again is tried again")
	assert.Empty(t, goal.NothingMoves, "and asked about again")
	assert.JSONEq(t, `{"id":"goal","name":"Goal","channels":[{"id":"count","dir":"in","type":"counter"}]}`, goal.Manifest)

	gym, _ := db.GetFieldProfileByName("school gym")
	set, _ := db.GetBindingSet("ball-count", "school gym")
	assert.Equal(t, "inputs: []\n", set.Yaml)
	set, _ = db.GetBindingSet("ball-count", "default")
	assert.Nil(t, set, "bindings that do not read are left out")
	automations, _ := db.GetAutomationSet("", gym.Id)
	assert.Equal(t, "paused: true\n", automations.Yaml)
	bench, _ := db.GetBenchSet(gym.Id)
	assert.Equal(t, []string{"goal/lamp"}, bench.RobotOutputs)
	drills, _ := db.GetDrills()
	require.Len(t, drills, 1)
	assert.Equal(t, []any{"lap", 3, "goal"}, []any{drills[0].DrillId, drills[0].Version, drills[0].Counter.Device})
	fixtures, _ := db.GetLightingFixtures(gym.Id)
	require.Len(t, fixtures, 1)
	assert.Equal(t, 0.5, fixtures[0].Brightness)
	scenes, _ := db.GetLightingScenes("ball-count", gym.Id)
	assert.Equal(t, "solid", scenes.Cells["idle"]["strip"].P)

	settings, _ := db.GetEventSettings()
	assert.Equal(t, []any{"Winter", "school gym", "10.0.100.2", 93, "", map[string]float64{"bonus": 3}}, []any{
		settings.Name, settings.FieldProfile, settings.ApAddress, settings.ApChannel, settings.DeviceSerialPorts, settings.GameParams})
	assert.Equal(t, []string{"hush-ApPassword", "hush-AdminPassword", "hush-NexusAutoQueueKey"},
		[]string{settings.ApPassword, settings.AdminPassword, settings.NexusAutoQueueKey})
	webhooks, _ := db.GetAllWebhooks()
	require.Len(t, webhooks, 1)
	assert.Equal(t, "hush-hook", webhooks[0].Secret)
	assert.Contains(t, strings.Join(outcome.Left, "\n"), "scoreboard")
	assert.NotContains(t, strings.Join(outcome.Left, "\n"), "Type these in again")
	assert.Equal(t, map[string]string{"key": "hush-key"}, contents.ProfileBackup(secrets).Secrets)
}

func carry2(t *testing.T, password string) (*Contents, *Secrets) {
	contents, secrets := collect(t, makeField(t), false)
	return carry(t, contents, secrets, password)
}

func TestMoveWithoutPasswords(t *testing.T) {
	contents, secrets := carry2(t, "")
	assert.Nil(t, secrets)
	assert.Nil(t, contents.ProfileBackup(secrets).Secrets, "the field app then keeps its own")
	db := model.SetupTestDb(t)

	// Nobody could sign in: refused, unless the accounts stay behind or somebody here can.
	_, err := Apply(db, contents, nil, everything)
	assert.Equal(t, ErrNobodyLeft, err)

	hash, _ := model.HashPassword("password-of-dana")
	for _, user := range []model.User{
		{Username: "dana", Role: model.RoleAdmin, PasswordHash: hash},
		{Username: "Team", Role: model.RoleReadOnly, PasswordHash: hash},
		{Username: "gone", Role: model.RoleReadOnly, PasswordHash: hash},
	} {
		if existing, _ := db.GetUserByUsername(user.Username); existing != nil {
			require.Nil(t, db.DeleteUser(existing.Id))
		}
		require.Nil(t, db.AddUser(&user))
	}
	settings, _ := db.GetEventSettings()
	settings.ApPassword = "of-this-computer"
	require.Nil(t, db.UpdateEventSettings(settings))
	for _, name := range []string{"dana", "gone"} {
		_, err = db.NewUserSession(&model.UserSession{Username: name})
		require.Nil(t, err)
	}
	options := everything
	options.Me = "dana"
	outcome, err := Apply(db, contents, nil, options)
	require.Nil(t, err)
	dana, _ := db.GetUserByUsername("dana")
	require.NotNil(t, dana, "whoever restores is not locked out")
	assert.True(t, model.CheckPassword(dana.PasswordHash, "password-of-dana"))
	anna, _ := db.GetUserByUsername("anna")
	assert.False(t, model.CheckPassword(anna.PasswordHash, ""))
	team, _ := db.GetUserByUsername("team")
	assert.True(t, model.CheckPassword(team.PasswordHash, "password-of-dana"))
	assert.Equal(t, model.RoleTeam, team.Role)
	sessions, _ := db.GetAllUserSessions()
	require.Len(t, sessions, 1)
	assert.Equal(t, "dana", sessions[0].Username)

	goal, _ := db.GetDeviceByDeviceId("goal")
	assert.Equal(t, []string{model.DevicePending, ""}, []string{goal.State, goal.TokenHash})
	assert.Equal(t, "Red goal", goal.Name)
	settings, _ = db.GetEventSettings()
	assert.Equal(t, "of-this-computer", settings.ApPassword)
	assert.Equal(t, []string{"Accounts that are here and not in the backup: gone"}, outcome.Removed)
	left := strings.Join(outcome.Left, "\n")
	for _, words := range []string{
		"password they have on this computer. Check that they are the same people: team", "Setup → Accounts: anna, off",
		"Red goal (goal)", "Access point password", "chat", "scoreboard",
	} {
		assert.Contains(t, left, words)
	}
	assert.NotContains(t, left, "Admin password")
}

// The copy kept before a restore brings back everything, also what does not travel.
func TestGoingBack(t *testing.T) {
	db := makeField(t)
	contents, secrets := collect(t, db, true)
	data, err := WriteOpen(contents, secrets)
	require.Nil(t, err)
	_, _, _, err = Read(data, "")
	assert.Equal(t, ErrCopy, err, "only the computer that made it takes it")
	contents, secrets, err = ReadCopy(data)
	require.Nil(t, err)

	before, beforeSecrets := collect(t, db, true)
	other, err := db.GetEventSettings()
	require.Nil(t, err)
	other.Name, other.DeviceSerialPorts, other.ApPassword = "Other", "COM1", ""
	require.Nil(t, db.UpdateEventSettings(other))
	require.Nil(t, db.TruncateDevices())
	require.Nil(t, db.TruncateWebhooks())
	options := everything
	options.Whole = true
	_, err = Apply(db, contents, secrets, options)
	require.Nil(t, err)
	after, afterSecrets := collect(t, db, true)
	after.MadeAt = before.MadeAt
	// Except for bindings that could not be read, which did nothing.
	before.Behaviour.Bindings = before.Behaviour.Bindings[1:]
	normal := func(value any) string {
		data, err := json.Marshal(value)
		require.Nil(t, err)
		return string(data)
	}
	assert.JSONEq(t, normal(stripTimes(before)), normal(stripTimes(after)))
	assert.JSONEq(t, normal(beforeSecrets), normal(afterSecrets))
	settings, _ := db.GetEventSettings()
	assert.Equal(t, "COM7", settings.DeviceSerialPorts)
}

func stripTimes(contents *Contents) *Contents {
	for i := range contents.Behaviour.Lighting {
		for j := range contents.Behaviour.Lighting[i].Scenes {
			contents.Behaviour.Lighting[i].Scenes[j].UpdatedAt = time.Time{}
		}
	}
	return contents
}

// The batteries are not in the database: they go through the file as they are, and an older file has none.
func TestBatteriesTravel(t *testing.T) {
	contents, secrets := collect(t, makeField(t), false)
	assert.Nil(t, contents.Batteries)
	contents, _ = carry(t, contents, secrets, "")
	assert.Nil(t, contents.Batteries)
	batteries := `{"batteries":[{"id":"1","name":"<One>"}]}`
	contents.Batteries = &batteries
	contents, _ = carry(t, contents, secrets, filePassword)
	assert.Equal(t, batteries, *contents.Batteries)
}

// The journal of the robot's code is not in the database: it goes through the file as it is, and an older file has none.
func TestCodeJournalTravels(t *testing.T) {
	contents, secrets := collect(t, makeField(t), false)
	contents, _ = carry(t, contents, secrets, "")
	assert.Nil(t, contents.CodeJournal)
	journal := `{"starts":[{"note":"<fast>"}]}`
	contents.CodeJournal = &journal
	contents, _ = carry(t, contents, secrets, filePassword)
	assert.Equal(t, journal, *contents.CodeJournal)
}

func TestOnlySomeParts(t *testing.T) {
	contents, secrets := carry2(t, filePassword)
	db := model.SetupTestDb(t)
	require.Nil(t, db.CreateAlliance(&model.Alliance{Id: 1}))
	options := everything
	options.Parts = []string{PartSettings}
	_, err := Apply(db, contents, secrets, options)
	require.Nil(t, err)
	settings, _ := db.GetEventSettings()
	assert.Equal(t, "Winter", settings.Name)
	assert.Equal(t, model.DefaultFieldProfile, settings.FieldProfile, "the profile is not here")
	assert.Empty(t, settings.AdminPassword, "that is a login")
	users, _ := db.GetAllUsers()
	devices, _ := db.GetAllDevices()
	assert.Empty(t, users)
	assert.Empty(t, devices)
}

func TestAdminPasswordInUseStays(t *testing.T) {
	contents, secrets := carry2(t, filePassword)
	db := model.SetupTestDb(t)
	settings, _ := db.GetEventSettings()
	settings.AdminPassword = "in-use"
	require.Nil(t, db.UpdateEventSettings(settings))
	_, err := db.NewUserSession(&model.UserSession{Username: "admin"})
	require.Nil(t, err)
	options := everything
	options.Me = "admin"
	_, err = Apply(db, contents, secrets, options)
	require.Nil(t, err)
	settings, _ = db.GetEventSettings()
	assert.Equal(t, "in-use", settings.AdminPassword)
	sessions, _ := db.GetAllUserSessions()
	assert.Len(t, sessions, 1)
}

func TestReadRefuses(t *testing.T) {
	contents, secrets := collect(t, makeField(t), false)
	data, err := Write(contents, secrets, filePassword)
	require.Nil(t, err)
	_, err = Write(contents, secrets, "short")
	assert.NotNil(t, err)

	_, opened, locked, err := Read(data, "")
	assert.Nil(t, err)
	assert.True(t, locked)
	assert.Nil(t, opened)
	_, _, _, err = Read(data, "another password")
	assert.Equal(t, ErrWrongPassword, err)
	// Somebody who does not know the password cannot make themselves an admin in it.
	changed := bytes.Replace(data, []byte(`"role": "team"`), []byte(`"role": "admin"`), 1)
	require.NotEqual(t, data, changed)
	_, _, _, err = Read(changed, filePassword)
	assert.Equal(t, ErrWrongPassword, err)
	// Other line ends and spaces are not a change.
	windows := append([]byte("\xef\xbb\xbf"), bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))...)
	_, _, _, err = Read(windows, filePassword)
	assert.Nil(t, err)

	for _, other := range []string{"", "{}", "[]", "SQLite", `{"format":"something"}`} {
		_, _, _, err = Read([]byte(other), "")
		assert.Equal(t, ErrNotABackup, err, other)
	}
	_, _, _, err = Read(bytes.Replace(data, []byte(`"version": 1`), []byte(`"version": 2`), 1), filePassword)
	assert.Equal(t, ErrNewer, err)
}

func TestApplyRefusesDamage(t *testing.T) {
	for name, damage := range map[string]func(contents *Contents, secrets *Secrets){
		"role":         func(contents *Contents, _ *Secrets) { contents.Accounts.Users[0].Role = "king" },
		"twice":        func(contents *Contents, _ *Secrets) { contents.Accounts.Users[1].Username = "ANNA" },
		"hash":         func(_ *Contents, secrets *Secrets) { secrets.Accounts["team"] = "plain" },
		"endless hash": func(_ *Contents, s *Secrets) { s.Accounts["team"] = "pbkdf2-sha256$999999999$AAAAAAAAAAAAAAAA$AA" },
		"device id":    func(contents *Contents, _ *Secrets) { contents.Devices[0].Id = "../x" },
		"plc":          func(contents *Contents, _ *Secrets) { contents.Devices[0].Id = "plc" },
		"device state": func(contents *Contents, _ *Secrets) { contents.Devices[0].State = "boss" },
		"token":        func(_ *Contents, secrets *Secrets) { secrets.Devices["goal"] = "x" },
		"profile":      func(contents *Contents, _ *Secrets) { contents.Behaviour.Bindings[0].Profile = "none" },
		"setting":      func(contents *Contents, _ *Secrets) { contents.Settings["ApChannel"] = "x" },
		"port":         func(contents *Contents, _ *Secrets) { contents.Settings["DeviceMqttPort"] = 99999 },
		"field name":   func(contents *Contents, _ *Secrets) { contents.FieldName = "" },
	} {
		contents, secrets := collect(t, makeField(t), false)
		damage(contents, secrets)
		_, err := Apply(model.SetupTestDb(t), contents, secrets, everything)
		assert.NotNil(t, err, name)
	}
}

// A new setting that is a password has to be caught by its name, or it would travel in the open.
func TestSecretSettingsAreNamed(t *testing.T) {
	kind := reflect.TypeFor[model.EventSettings]()
	secret := []string{}
	for i := range kind.NumField() {
		if name := kind.Field(i).Name; secretSetting.MatchString(name) {
			secret = append(secret, name)
			assert.Equal(t, reflect.String, kind.Field(i).Type.Kind(), name)
			assert.NotEmpty(t, settingNames[name], "%s needs a name for people", name)
		}
	}
	assert.Len(t, secret, len(settingNames))
}

func TestOnlyOwnGamesTravel(t *testing.T) {
	registry := gamedef.NewRegistry(filepath.Join(t.TempDir(), "games"))
	require.Nil(t, registry.Seed(games.FS))
	require.Nil(t, registry.Load())
	own, err := CollectGames(registry, games.FS, false)
	require.Nil(t, err)
	assert.Empty(t, own)

	source, err := registry.Source("ball-count")
	require.Nil(t, err)
	_, err = registry.Save("ball-count", append(source, []byte("\n# ours\n")...))
	require.Nil(t, err)
	own, err = CollectGames(registry, games.FS, false)
	require.Nil(t, err)
	require.Len(t, own, 1)
	assert.Equal(t, "ball-count", own[0].Id)
	contents := &Contents{Games: own}
	assert.Nil(t, contents.CheckGames())
	contents.Games[0].Id = "other"
	assert.NotNil(t, contents.CheckGames())
	all, err := CollectGames(registry, games.FS, true)
	require.Nil(t, err)
	assert.Greater(t, len(all), 1)
}

// What is added to the field's record later travels without a change here.
func TestRecordOfTheField(t *testing.T) {
	type guide struct{ Skipped []string }
	type record struct {
		FieldId, Name string
		PagesOpen     bool
		Guide         guide
	}
	here := record{FieldId: "this computer", Name: "Here", Guide: guide{Skipped: []string{"old"}}}
	require.Nil(t, restoreRecord(&here, map[string]any{
		"FieldId": "another", "fieldid": "another", "Name": "There", "PagesOpen": true, "Unknown": 1,
		"Guide": map[string]any{"Skipped": []any{"cameras"}},
	}))
	assert.Equal(t, record{FieldId: "this computer", Name: "Here", Guide: guide{Skipped: []string{"cameras"}}}, here)
	require.Nil(t, restoreRecord(&here, nil), "a backup without it changes nothing")
	assert.Equal(t, []string{"cameras"}, here.Guide.Skipped)
	assert.ErrorContains(t, restoreRecord(&here, map[string]any{"Guide": "text"}), "damaged")

	contents, _, err := Collect(model.SetupTestDb(t), "", nil, nil, false)
	require.Nil(t, err)
	for _, name := range notInRecord {
		assert.NotContains(t, contents.Field, name)
	}
}

// Somebody who hands an admin a backup cannot make themselves an admin with it unseen.
func TestAccessIsSaid(t *testing.T) {
	db := model.SetupTestDb(t)
	hash, err := model.HashPassword("password")
	require.Nil(t, err)
	for _, user := range []model.User{
		{Username: "boss", Role: model.RoleAdmin, PasswordHash: hash},
		{Username: "dana", Role: model.RoleReadOnly, PasswordHash: hash},
		{Username: "off", Role: model.RoleScorer, PasswordHash: hash, Disabled: true},
		{Username: "same", Role: model.RoleScorer, PasswordHash: hash},
	} {
		require.Nil(t, db.AddUser(&user))
	}
	for _, name := range []string{"scoreboard", "own"} {
		_, _, err = db.CreateApiToken(name, model.RoleReadOnly)
		require.Nil(t, err)
	}
	contents := &Contents{FieldName: "Tent", Accounts: &Accounts{PagesOpen: true, OpenReading: true, Users: []Account{
		{Username: "Dana", Role: model.RoleAdmin}, {Username: "eve", Role: model.RoleAdmin},
		{Username: "off", Role: model.RoleScorer}, {Username: "gone", Role: model.RoleAdmin, Disabled: true},
		{Username: "same", Role: model.RoleScorer, Extra: []model.Permission{model.PermShare}},
	}}}
	secrets := &Secrets{Settings: map[string]string{"AdminPassword": "theirs"}}
	outcome, err := Apply(db, contents, secrets, Options{Parts: Parts, Me: "boss", OwnToken: "own"})
	require.Nil(t, err)
	assert.Equal(t, []string{
		"The admin password becomes the one in the backup.",
		"Dana: read-only becomes admin.",
		"eve comes in as an admin.",
		"off can sign in again, as scorer.",
		"same may do more than the role scorer: " + string(model.PermShare) + ".",
		"The FMS's pages open to every computer on the network without signing in.",
		"What only shows the event opens to every computer on the network without signing in.",
	}, outcome.Access)
	assert.Contains(t, strings.Join(outcome.Left, "\n"), "on Setup → Accounts: scoreboard.")

	outcome, err = Apply(db, contents, secrets, Options{Parts: Parts, Me: "boss"})
	require.Nil(t, err)
	assert.Empty(t, outcome.Access, "nothing changes the second time")

	fresh := model.SetupTestDb(t)
	secrets.Accounts = map[string]string{"eve": hash}
	outcome, err = Apply(fresh, contents, secrets, Options{Parts: Parts})
	require.Nil(t, err)
	assert.NotContains(t, strings.Join(outcome.Access, " "), "without signing in", "all was open there before")
}
