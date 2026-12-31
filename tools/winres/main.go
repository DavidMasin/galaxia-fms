// winres writes the Windows resources of the programs: the icon that Explorer, the taskbar and each app's window
// show, the name and version that Task Manager and the file's properties show, and a manifest for sharp text on
// scaled screens. Go links a .syso file in a main package's folder into the Windows build by itself, so the files it
// writes are committed and a plain "go build" gets them. tools/brand draws the icons. Run it again after changing an
// icon or VERSION:
//
//	cd tools/winres && go run .
//
// It is a module of its own so that the main module does not depend on it.

package main

import (
	"fmt"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type app struct {
	folder      string // The main package, from the repository root.
	icon        string // In icons/.
	exe         string
	description string
}

var apps = []app{
	{".", "fms.ico", "galaxia-fms.exe", "Galaxia FMS"},
	{"cmd/galaxia-field", "field.ico", "galaxia-field.exe", "Galaxia Field"},
	{"cmd/galaxia-ds", "ds.ico", "galaxia-ds.exe", "Galaxia Driver Station"},
	{"cmd/galaxia-setup", "fms.ico", "galaxia-setup.exe", "Galaxia Setup"},
	{"cmd/galaxia-camera", "camera.ico", "galaxia-camera.exe", "Galaxia Camera"},
	{"cmd/galaxia-cameras-setup", "camera.ico", "galaxia-cameras-setup.exe", "Galaxia Cameras Setup"},
	{"cmd/galaxia-stream", "stream.ico", "galaxia-stream.exe", "Galaxia Live Stream"},
}

func main() {
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		log.Fatal(err)
	}
	appVersion := strings.TrimSpace(string(data))
	for _, app := range apps {
		if err := write(root, app, appVersion); err != nil {
			log.Fatalf("%s: %v", app.exe, err)
		}
	}
}

func write(root string, app app, appVersion string) error {
	file, err := os.Open(filepath.Join("icons", app.icon))
	if err != nil {
		return err
	}
	defer file.Close()
	icon, err := winres.LoadICO(file)
	if err != nil {
		return err
	}
	resources := &winres.ResourceSet{}
	// Icon 1 is the one the app's window loads (desktop/native_windows.go) and, being first, the one Explorer shows.
	if err = resources.SetIcon(winres.ID(1), icon); err != nil {
		return err
	}
	resources.SetManifest(winres.AppManifest{
		Description: app.description, DPIAwareness: winres.DPIPerMonitorV2, UseCommonControlsV6: true,
		ExecutionLevel: winres.AsInvoker, Compatibility: winres.Win10AndAbove,
	})
	info := version.Info{}
	info.SetFileVersion(appVersion)
	info.SetProductVersion(appVersion)
	for key, value := range map[string]string{
		version.ProductName: app.description, version.FileDescription: app.description,
		version.OriginalFilename: app.exe, version.InternalName: strings.TrimSuffix(app.exe, ".exe"),
		version.CompanyName: "Galaxia", version.LegalCopyright: "Galaxia FMS contributors; based on Cheesy Arena",
	} {
		if err = info.Set(winres.LCIDDefault, key, value); err != nil {
			return err
		}
	}
	resources.SetVersionInfo(info)
	path := filepath.Join(root, app.folder, "rsrc_windows_amd64.syso")
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	if err = resources.WriteObject(out, winres.ArchAMD64); err != nil {
		return err
	}
	fmt.Println("wrote", path)
	return nil
}
