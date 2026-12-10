package fieldctl

import (
	"os"
	"path/filepath"
	"strings"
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
	for _, name := range []string{"VH-109_Practice_1.2.9.img", "VH-109_2.0.1.img", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, "firmware", name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for modeId, want := range map[string]struct{ name, checksum string }{
		"fms":    {"VH-109_Practice_1.2.9.img", PracticeAccessPointChecksum},
		"normal": {"VH-109_2.0.1.img", RadioFirmwareChecksum},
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

func TestFirmwareOfAnotherReleaseNeedsItsChecksum(t *testing.T) {
	dir := t.TempDir()
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(dir, "galaxia-field.yaml"))
	folder := filepath.Join(dir, "firmware")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// David's file names, plus a newer release dropped in without its checksum.
	write("VH-109_2.0.1-02062026.FROM_1_2_X.img.enc", "x")
	write("VH-109_2.1.0-05012027.FROM_1_2_X.img.enc", "x")
	write("VH-109_AP_PRACTICE_1.2.9-02102025.FROM_1_2_X.img.enc", "x")
	path, checksum, err := profile.Firmware("normal")
	if err != nil || filepath.Base(path) != "VH-109_2.0.1-02062026.FROM_1_2_X.img.enc" || checksum != RadioFirmwareChecksum {
		t.Fatalf("got %s %s %v, want the 2.0.1 image with the built-in checksum", path, checksum, err)
	}
	if _, checksum, err = profile.Firmware("fms"); err != nil || checksum != PracticeAccessPointChecksum {
		t.Fatalf("fms: got %s %v", checksum, err)
	}

	// Once the newer one has its checksum, it is the one flashed.
	sum := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	write("VH-109_2.1.0-05012027.FROM_1_2_X.img.enc.sha256", sum+"  VH-109_2.1.0.img\n")
	if path, checksum, err = profile.Firmware("normal"); err != nil || checksum != sum ||
		filepath.Base(path) != "VH-109_2.1.0-05012027.FROM_1_2_X.img.enc" {
		t.Fatalf("got %s %s %v, want the 2.1.0 image with its own checksum", path, checksum, err)
	}

	// A chosen image of another release, with no checksum anywhere, is an error rather than a wrong checksum.
	write("VH-109_AP_PRACTICE_1.3.0.img.enc", "x")
	profile.Modes["fms"].Radio.Firmware = filepath.Join(folder, "VH-109_AP_PRACTICE_1.3.0.img.enc")
	if _, _, err = profile.Firmware("fms"); err == nil {
		t.Fatal("a 1.3.0 image should not be sent with 1.2.9's checksum")
	}
}

// A firmware problem says what to do about it, since it shows as is on the preflight.
func TestFirmwareProblemsSayWhatToDo(t *testing.T) {
	dir := t.TempDir()
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(dir, "galaxia-field.yaml"))
	profile.Modes["normal"].Radio.Firmware = filepath.Join(dir, "gone.img.enc")
	if _, _, err := profile.Firmware("normal"); err == nil || !strings.Contains(err.Error(), "choose another") {
		t.Errorf("a chosen file that is gone: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gone.img.enc"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	profile.Modes["normal"].Radio.Checksum = "abc"
	if _, _, err := profile.Firmware("normal"); err == nil || !strings.Contains(err.Error(), "leave it empty") {
		t.Errorf("a mistyped checksum: %v", err)
	}
}
