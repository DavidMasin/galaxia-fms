package fieldctl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFirmwareFoundByName(t *testing.T) {
	dir := t.TempDir()
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(dir, "galaxia-field.yaml"))
	if _, _, err := profile.Firmware("fms"); err == nil {
		t.Fatal("no firmware in the folder should be an error")
	}
	if err := os.MkdirAll(filepath.Join(dir, "firmware"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"VH-109_Practice_1.2.9.img", "VH-109_1.2.9.img", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, "firmware", name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for modeId, want := range map[string]struct{ name, checksum string }{
		"fms":    {"VH-109_Practice_1.2.9.img", PracticeAccessPointChecksum},
		"normal": {"VH-109_1.2.9.img", RadioFirmwareChecksum},
	} {
		path, checksum, err := profile.Firmware(modeId)
		if err != nil {
			t.Fatalf("%s: %v", modeId, err)
		}
		if filepath.Base(path) != want.name || checksum != want.checksum {
			t.Errorf("%s: got %s %s, want %s %s", modeId, filepath.Base(path), checksum, want.name, want.checksum)
		}
	}

	profile.Modes["normal"].Radio.Checksum = "not a checksum"
	if _, _, err := profile.Firmware("normal"); err == nil {
		t.Error("a mistyped checksum should be an error, not replaced by the built-in one")
	}
}
