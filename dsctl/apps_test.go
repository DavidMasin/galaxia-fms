package dsctl

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindDriverStationPrefersFirstDriverStation(t *testing.T) {
	programFiles, programFilesX86 := t.TempDir(), t.TempDir()
	t.Setenv("ProgramFiles", programFiles)
	t.Setenv("ProgramFiles(x86)", programFilesX86)
	if path := FindDriverStation(); path != "" {
		t.Fatalf("found %q with nothing installed", path)
	}

	old := filepath.Join(programFilesX86, "FRC Driver Station", "DriverStation.exe")
	install(t, old)
	if path := FindDriverStation(); path != old {
		t.Errorf("got %q, want the FRC Driver Station at %q", path, old)
	}

	first := filepath.Join(programFiles, "FIRST Driver Station", "FirstDriverStation.exe")
	install(t, first)
	if path := FindDriverStation(); path != first {
		t.Errorf("got %q, want the FIRST Driver Station at %q", path, first)
	}
}

func TestDriverStationNames(t *testing.T) {
	for _, test := range []struct {
		path string
		want []string
	}{
		{"", []string{"FirstDriverStation.exe", "DriverStation.exe"}},
		{filepath.Join("Program Files", "FIRST Driver Station", "FirstDriverStation.exe"),
			[]string{"FirstDriverStation.exe", "DriverStation.exe"}},
		{filepath.Join("ds", "driverstation.exe"), []string{"driverstation.exe", "FirstDriverStation.exe"}},
		{filepath.Join("ds", "MyDS.exe"), []string{"MyDS.exe", "FirstDriverStation.exe", "DriverStation.exe"}},
	} {
		if got := DriverStationNames(test.path); !reflect.DeepEqual(got, test.want) {
			t.Errorf("DriverStationNames(%q) = %v, want %v", test.path, got, test.want)
		}
	}
}

func install(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}
