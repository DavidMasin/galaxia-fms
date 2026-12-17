package fieldctl

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateShare(t *testing.T) {
	for _, test := range []struct {
		folder, name string
		ok           bool
	}{
		{"", "", true},
		{`D:\Field files`, "Field-files_2", true},
		{`C:\Users\Field\Documents\Shared`, "Galaxia", true},
		{`C:\`, "Galaxia", false},
		{`C:\Windows\Temp`, "Galaxia", false},
		{`C:\Program Files (x86)\Galaxia`, "Galaxia", false},
		{`C:\Users`, "Galaxia", false},
		{`relative\folder`, "Galaxia", false},
		{`C:\Galaxia shared`, "ADMIN", false},
		{`C:\Galaxia shared`, "C$", false},
		{`C:\Galaxia shared`, `a\b`, false},
	} {
		problems := validateShare(ShareSettings{Folder: test.folder, Name: test.name})
		assert.Equal(t, test.ok, len(problems) == 0, "%q %q: %v", test.folder, test.name, problems)
	}
}

func TestSharePasswordsTakeAnyPolicy(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		password, err := newSharePassword()
		assert.Nil(t, err)
		assert.Len(t, password, 16)
		assert.True(t, strings.ContainsAny(password, "ABCDEFGHJKLMNPQRSTUVWXYZ"))
		assert.True(t, strings.ContainsAny(password, "abcdefghijkmnopqrstuvwxyz"))
		assert.True(t, strings.ContainsAny(password, "23456789"))
		assert.False(t, strings.ContainsAny(password, "0O1lI"))
		assert.False(t, seen[password])
		seen[password] = true
	}
}

// A port lets everything behind it read; one device on it is kept out, and a computer on another port may write.
// The firewall gets exactly the addresses let in, and follows the rules as they change.
func TestSharedFolderFollowsTheNetworkRules(t *testing.T) {
	controller, hardware := simulatedController(t, "fms")
	profile := controller.Profile
	assert.Nil(t, controller.SetShare(t.Context(), ShareSettings{On: true}, false))
	setup, _ := hardware.Share()
	if assert.NotNil(t, setup) {
		assert.Equal(t, DefaultShareFolder, setup.Folder)
		assert.Equal(t, DefaultShareName, setup.Name)
		assert.Len(t, setup.ReadPassword, 16)
		assert.NotEqual(t, setup.ReadPassword, setup.WritePassword)
	}
	readPassword := profile.ShareSettings().ReadPassword

	// Nobody is let in until a rule says so.
	networkMap := controller.RefreshNetwork(t.Context())
	assert.Equal(t, `\\10.0.100.5\Galaxia`, networkMap.Share.Path)
	assert.Empty(t, networkMap.Share.Readers)
	_, firewall := hardware.Share()
	assert.Empty(t, firewall)

	assert.Nil(t, profile.SetPortAccess(9, &PortAccess{Access: Access{Share: "read"}}))
	assert.Nil(t, profile.SetDeviceAccess("7a:11:22:33:44:55", &Access{Share: "none"}))
	assert.Nil(t, profile.SetDeviceAccess("b8:af:67:00:00:12", &Access{Share: "write"}))
	assert.NotNil(t, profile.SetDeviceAccess("b8:af:67:00:00:12", &Access{Share: "admin"}))
	networkMap = controller.RefreshNetwork(t.Context())
	ips := func(members []ShareMember) []string {
		var list []string
		for _, member := range members {
			list = append(list, member.Ip)
		}
		return list
	}
	assert.Equal(t, []string{"10.0.100.20"}, ips(networkMap.Share.Writers))
	assert.Contains(t, ips(networkMap.Share.Readers), "10.0.100.41")
	assert.NotContains(t, ips(networkMap.Share.Readers), "10.0.100.60")
	_, firewall = hardware.Share()
	assert.Equal(t, shareAddresses(networkMap.Share.Readers, networkMap.Share.Writers), firewall)
	assert.Contains(t, firewall, "10.0.100.20")
	assert.NotContains(t, firewall, "10.0.100.60")

	// Saving again keeps the passwords unless new ones are asked for.
	assert.Nil(t, controller.SetShare(t.Context(), ShareSettings{On: true, Name: "Field"}, false))
	assert.Equal(t, readPassword, profile.ShareSettings().ReadPassword)
	assert.Nil(t, controller.SetShare(t.Context(), ShareSettings{On: true, Name: "Field"}, true))
	assert.NotEqual(t, readPassword, profile.ShareSettings().ReadPassword)
	assert.NotNil(t, controller.SetShare(t.Context(), ShareSettings{On: true, Folder: `C:\Windows`}, false))
	assert.Equal(t, "Field", profile.ShareSettings().Name)

	// Stopping takes the share and the firewall rule away.
	assert.Nil(t, controller.SetShare(t.Context(), ShareSettings{On: false, Name: "Field"}, false))
	setup, firewall = hardware.Share()
	assert.Nil(t, setup)
	assert.Empty(t, firewall)
	networkMap = controller.RefreshNetwork(t.Context())
	assert.False(t, networkMap.Share.On)
	_, firewall = hardware.Share()
	assert.Empty(t, firewall)
}

// The script gets its values from the environment, never pasted in, and takes down only the app's own shares.
func TestShareScriptsReadTheirValuesFromTheEnvironment(t *testing.T) {
	for _, variable := range []string{"GALAXIA_SHARE_FOLDER", "GALAXIA_SHARE_NAME", "GALAXIA_SHARE_READ",
		"GALAXIA_SHARE_WRITE"} {
		assert.Contains(t, shareSetupScript, "$env:"+variable)
	}
	assert.Contains(t, shareSetupScript, "-Description $description")
	assert.Contains(t, shareRemoveScript, "$_.Description -eq $description")
}
