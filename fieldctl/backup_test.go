package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// secretProfile is a field with every secret set, each to a value that starts with "hush".
func secretProfile(t *testing.T) *Profile {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	profile.FieldName, profile.Adapter = "Tent", "Ethernet 6"
	profile.Key, profile.Radio.Password = "hush-key", "hush-radio"
	profile.Switch.Model = "Aruba 2530"
	profile.Switch.Password, profile.Switch.Enable, profile.Switch.Community = "hush-switch", "hush-enable", "hush-snmp"
	profile.Fms.Token, profile.Fms.Exe = "hush-token", `D:\fms\galaxia-fms.exe`
	profile.RobotRadio.WpaKey6, profile.RobotRadio.WpaKey24 = "hush6ghz", "hush24ghz"
	profile.Share = ShareSettings{On: true, Folder: `C:\Tent`, ReadPassword: "hush-read", WritePassword: "hush-write"}
	profile.Access = AccessSettings{On: true, Welcome: true, Robot: true, NoSignIn: map[string]string{"aa:bb": "Clock"}}
	profile.Network = NetworkSettings{Ports: map[int]*PortAccess{15: {Network: NetworkOff}},
		Devices: map[string]*Access{"00:11:22:33:44:55": {Name: "Tablet", Galaxia: "scorer"}}}
	profile.Modes["fms"].Radio.Firmware = "firmware/ap.enc"
	require.Nil(t, profile.Validate())
	return profile
}

func TestProfileBackupKeepsSecretsApart(t *testing.T) {
	profile := secretProfile(t)
	whole, err := profile.Backup(true)
	require.Nil(t, err)
	assert.NotContains(t, whole.Profile, "hush")
	assert.Equal(t, "hush-switch", whole.Secrets["switch/password"])
	assert.Equal(t, "hush6ghz", whole.Secrets["modes/normal/radio/team_access_point/wpa_key_6ghz"])
	assert.Equal(t, "hush-token", whole.Secrets["fms/token"])
	assert.Equal(t, "hush-write", whole.Secrets["share/write_password"])

	travels, err := profile.Backup(false)
	require.Nil(t, err)
	for _, own := range []string{"hush", "Ethernet 6", "D:", "Tent\\"} {
		assert.NotContains(t, travels.Profile, own)
	}
	assert.NotContains(t, travels.Secrets, "fms/token")
	assert.NotContains(t, travels.Secrets, "share/write_password")
	assert.Equal(t, "hush-token", profile.Fms.Token, "the profile itself is as it was")
	assert.True(t, profile.Access.On)
}

func TestProfileFromBackup(t *testing.T) {
	backup, err := secretProfile(t).Backup(false)
	require.Nil(t, err)
	other := DefaultProfile()
	other.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	other.Adapter, other.Fms.Token, other.Switch.Password = "Wi-Fi", "own-token", "own-switch"

	// With the secrets: the field's own, and this computer's adapter, token and open doors.
	restored, err := other.FromBackup(backup, false)
	require.Nil(t, err)
	assert.Equal(t, "Tent", restored.FieldName)
	assert.Equal(t, []string{"Wi-Fi", "own-token", "galaxia-fms.exe"},
		[]string{restored.Adapter, restored.Fms.Token, restored.Fms.Exe})
	assert.Equal(t, []string{"hush-switch", "hush-key", "hush6ghz"},
		[]string{restored.Switch.Password, restored.Key, restored.RobotRadio.WpaKey6})
	assert.Equal(t, NetworkOff, restored.Network.Ports[15].Network)
	assert.Equal(t, "scorer", restored.Network.Devices["00:11:22:33:44:55"].Galaxia)
	assert.Equal(t, map[string]string{"aa:bb": "Clock"}, restored.Access.NoSignIn)
	assert.False(t, restored.Access.On || restored.Access.Welcome || restored.Access.Robot || restored.Share.On)
	assert.Equal(t, other.Path(), restored.Path())
	assert.Equal(t, []string{"firmware/ap.enc"}, restored.MissingFirmware())

	// Without them, this computer's stay.
	restored, err = other.FromBackup(&ProfileBackup{Profile: backup.Profile}, false)
	require.Nil(t, err)
	assert.Equal(t, "own-switch", restored.Switch.Password)

	// A field key here is not taken away by a backup without one.
	other.Key = "own-key"
	restored, err = other.FromBackup(&ProfileBackup{Profile: backup.Profile, Secrets: map[string]string{}}, false)
	require.Nil(t, err)
	assert.Equal(t, "own-key", restored.Key)
	assert.Empty(t, restored.Switch.Password)

	for _, broken := range []string{"", "[]", "modes: {}", "field_name: {a", "switch: {driver: teleport}"} {
		_, err = other.FromBackup(&ProfileBackup{Profile: broken}, false)
		assert.NotNil(t, err, broken)
	}
}

func TestProfileBackFromItsOwnCopy(t *testing.T) {
	profile := secretProfile(t)
	copied, err := profile.Backup(true)
	require.Nil(t, err)
	changed := DefaultProfile()
	changed.SetPath(profile.Path())
	restored, err := changed.FromBackup(copied, true)
	require.Nil(t, err)
	require.Nil(t, restored.Save())
	loaded, err := LoadProfile(profile.Path())
	require.Nil(t, err)
	assert.Equal(t, profile, loaded)

	path, err := profile.SaveCopy(time.Now())
	require.Nil(t, err)
	before, _ := os.ReadFile(profile.Path())
	kept, _ := os.ReadFile(path)
	assert.Equal(t, before, kept)

	// Only the newest copies stay, and nothing else is deleted.
	other := strings.TrimSuffix(path, ".yaml") + "-mine.yaml"
	require.Nil(t, os.WriteFile(other, nil, 0o600))
	for i := range copiesKept {
		_, err = profile.SaveCopy(time.Now().Add(time.Duration(i+1) * time.Minute))
		require.Nil(t, err)
	}
	assert.NoFileExists(t, path)
	assert.FileExists(t, other)
	assert.FileExists(t, profile.Path())
	all, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*-before-restore-*"))
	assert.Len(t, all, copiesKept+1)
}

// Every field the profile hides from the browser is one that a backup locks: a new password does not slip through.
func TestEverySecretOfTheProfileIsCaught(t *testing.T) {
	seen := 0
	var walk func(kind reflect.Type)
	walk = func(kind reflect.Type) {
		switch kind.Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice:
			walk(kind.Elem())
		case reflect.Struct:
			for i := range kind.NumField() {
				field := kind.Field(i)
				if !field.IsExported() {
					continue
				}
				name, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
				if field.Tag.Get("json") == "-" || strings.Contains(field.Name, "Password") {
					seen++
					assert.Regexp(t, secretProfileName, name, field.Name)
				}
				walk(field.Type)
			}
		}
	}
	walk(reflect.TypeFor[Profile]())
	assert.Greater(t, seen, 8)
}
