package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"path/filepath"
	"testing"
)

func TestOldProfileGetsDevicesPort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-field.yaml")
	old := DefaultProfile()
	delete(old.Switch.Ports, "devices")
	for _, mode := range old.Modes {
		delete(mode.Switch.Ports, "devices")
	}
	old.SetPath(path)
	if err := old.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The devices port joins the field network, which an old profile's ProCurve became a 1700's VLAN 1 for.
	if loaded.Switch.Ports["devices"] != 9 || loaded.Modes["fms"].Switch.Ports["devices"].Untagged != 1 {
		t.Errorf("the devices port was not added: %v", loaded.Switch.Ports)
	}
}

func TestOldProfileBecomesHP1700(t *testing.T) {
	path := filepath.Join(t.TempDir(), "galaxia-field.yaml")
	old := DefaultProfile()
	old.SetPath(path)
	if err := old.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, "hp1700", loaded.Switch.Driver)
	assert.Equal(t, "HP ProCurve 1700-24", loaded.Switch.Model)
	assert.Equal(t, "192.168.2.10", loaded.Switch.Address)
	fms := loaded.Modes["fms"].Switch.Ports
	assert.Equal(t, PortVlans{Untagged: 1, Tagged: []int{10, 20, 30, 40, 50, 60}}, fms["ap"])
	assert.Equal(t, PortVlans{Untagged: 1}, fms["fms"])
	assert.Equal(t, PortVlans{Untagged: 10}, fms["red1"])
	assert.Equal(t, PortVlans{Untagged: 1}, loaded.Modes["normal"].Switch.Ports["red1"])
	assert.Contains(t, loaded.Modes["fms"].Address.Extra, "192.168.2.5/255.255.255.0")
	assert.Nil(t, loaded.Validate())
	// Once is enough: a profile someone changed afterwards is left alone.
	again, _ := LoadProfile(path)
	assert.False(t, again.UseHP1700())
	// The FMS computer must stay in VLAN 1 to reach the switch.
	again.Modes["fms"].Switch.Ports["fms"] = PortVlans{Untagged: 100}
	assert.Contains(t, again.Validate().Error(), "must be in VLAN 1")
}
