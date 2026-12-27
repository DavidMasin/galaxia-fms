// galaxia-ds is the driver station computer's app: it gives one chosen screen to the FRC Driver Station, Elastic
// and a stop panel, keeps them there, and shows and changes the field's mode through the field app on the FMS
// computer. It keeps its settings in galaxia-ds.yaml beside it, or in the data folder when it is installed (see
// docs/installing.md).

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/update"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if update.HandOver("ds") {
		return
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	installation, version := update.Find()
	if installation != nil {
		dir = installation.Data
	}
	settingsPath := flag.String("settings", filepath.Join(dir, "galaxia-ds.yaml"), "The app's settings")
	port := flag.Int("port", fieldctl.DriverStationPort, "The port the app's pages listen on")
	noWindow := flag.Bool("no-window", false, "Do not open the app window")
	flag.Parse()
	desktop.StartLog(filepath.Join(filepath.Dir(*settingsPath), "galaxia-ds.log"))

	url := fmt.Sprintf("http://localhost:%d/", *port)
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil && replaceStranger(installation) {
		if listener, err = listenSoon(*port, 10*time.Second); err != nil {
			// Without this app there are no stop buttons, so it must not end without a word.
			fail(fmt.Errorf("the older one still uses port %d: end galaxia-ds.exe in Task Manager, then start "+
				"Galaxia Driver Station again (%w)", *port, err))
		}
	}
	if err != nil {
		if !*noWindow && !desktop.ShowExisting(windowTitle) {
			_, _ = desktop.Open(mainWindow(url))
		}
		return
	}
	listener.Close()
	dsctl.SetDpiAware()

	settings, err := loadSettings(*settingsPath)
	if err != nil {
		fail(fmt.Errorf("its settings in %s do not read (fix or delete the file; deleting it means approving "+
			"the stop panel in Galaxia again): %v", *settingsPath, err))
	}
	app := newApp(settings, *port)
	app.loadKey()
	app.updater = app.newUpdater(installation, version)
	app.version = version
	if installation != nil {
		go installation.RefreshSetup()
	}
	ctx := context.Background()
	go app.run(ctx)

	server := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: app.routes(),
		ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Galaxia Driver Station is at %s", url)
	if !*noWindow {
		go func() {
			time.Sleep(300 * time.Millisecond)
			window, err := desktop.Open(mainWindow(url))
			if settings.ArrangeOnStart {
				time.Sleep(time.Second)
				if err := app.arrange(); err != nil {
					log.Printf("Arranging on start: %v", err)
				}
			}
			if err != nil || !window.Native() {
				// A browser window may close at any time without the app; the app runs on as before.
				return
			}
			<-window.Done()
			log.Printf("The window was closed; closing")
			app.closePanel()
			os.Exit(0)
		}()
	}
	if err = server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fail(err)
	}
}

// listenSoon waits for a port whose program has just closed: Windows can free it a moment after the program is gone.
func listenSoon(port int, most time.Duration) (net.Listener, error) {
	for deadline := time.Now().Add(most); ; time.Sleep(100 * time.Millisecond) {
		listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil || time.Now().After(deadline) {
			return listener, err
		}
	}
}

// replaceStranger is for a start of the installed app that finds a copy from another folder running, started by an old
// shortcut or by hand. It offers to close that one, and says whether to go on.
func replaceStranger(installation *update.Installation) bool {
	if installation == nil {
		return false
	}
	stranger := installation.Stranger("ds")
	if stranger == nil || !dsctl.Ask("An older Galaxia Driver Station is running", fmt.Sprintf(
		"A Galaxia Driver Station that was copied by hand runs from\n%s\n\nIt has the settings of that folder, not "+
			"the installed ones. Close it and start the installed one?\n\nDisable the robot first: the stop panel is "+
			"away for a moment.", stranger.Folder)) {
		return false
	}
	if !stranger.Close() {
		log.Print("The older Galaxia Driver Station has not closed yet")
	}
	return true
}

// fail says why the app cannot start, in the log and, since the app has no console, in a message box.
func fail(err error) {
	log.Printf("Galaxia Driver Station could not start: %v", err)
	dsctl.ShowError("Galaxia Driver Station could not start", err.Error())
	os.Exit(1)
}

const windowTitle = "Galaxia Driver Station"

// mainWindow is the app's window. Closing it closes the app and the stop panel with it, so it asks first.
func mainWindow(url string) desktop.Options {
	return desktop.Options{Title: windowTitle, URL: url, Width: 1180, Height: 820,
		CloseQuestion: func() string {
			return "Close Galaxia Driver Station?\n\nThe stop panel closes with it, and windows are no longer kept " +
				"in place."
		}}
}
