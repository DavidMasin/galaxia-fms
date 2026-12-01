package fieldctl

import (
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
	if loaded.Switch.Ports["devices"] != 9 || loaded.Modes["fms"].Switch.Ports["devices"].Untagged != 100 {
		t.Errorf("the devices port was not added: %v", loaded.Switch.Ports)
	}
}
