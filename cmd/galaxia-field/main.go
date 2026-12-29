// galaxia-field is the field computer's app: it switches the whole field between FMS mode and normal mode in one
// click (radio firmware, switch VLANs, this computer's address, Galaxia FMS), sets up field automation, and answers
// the driver station app. Installed (see docs/installing.md) it keeps its settings in the installation's data folder;
// otherwise run it beside galaxia-fms.exe, and it keeps them in galaxia-field.yaml there.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/update"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if update.HandOver("field") {
		return
	}
	exe, _ := os.Executable()
	defaultDir := filepath.Dir(exe)
	installation, version := update.Find()
	if installation != nil {
		defaultDir = installation.Data
	}
	profilePath := flag.String("profile", "", "The field profile (default galaxia-field.yaml beside the app, "+
		"or in the data folder of an installed one)")
	simulate := flag.Bool("simulate", false, "Run against a pretend field, to try the app anywhere")
	port := flag.Int("port", fieldctl.FieldAppPort, "The port the app and its API listen on")
	simulateFault := flag.String("simulate-fault", "", "With -simulate, what is wrong with the pretend field, to try "+
		"the Field tab's advice: "+strings.Join(fieldctl.SimulatedFaults, ", "))
	noWindow := flag.Bool("no-window", false, "Do not open the app window")
	withFms := flag.Bool(withFmsFlag, false, "Start Galaxia FMS too, once the field is seen to be in FMS mode")
	flag.Parse()
	if *profilePath == "" {
		name := "galaxia-field.yaml"
		if *simulate {
			// The simulated field keeps its own profile, so trying the app never changes the real one.
			name = "galaxia-field-simulated.yaml"
		}
		*profilePath = filepath.Join(defaultDir, name)
	}
	// The log is named after the profile, so that the simulated field's (galaxia-field-simulated.log) stays out of
	// the real field's galaxia-field.log.
	desktop.StartLog(strings.TrimSuffix(*profilePath, filepath.Ext(*profilePath)) + ".log")

	url := fmt.Sprintf("http://localhost:%d/", *port)
	// A second start only brings up the window of the first, unless it asks for the other field (real or
	// simulated), which it offers to close first.
	if listener, err := net.Listen("tcp", fmt.Sprintf(":%d", *port)); err != nil {
		if !replaceRunning(*port, *simulate) && !replaceStranger(installation, *port) {
			if !*noWindow && !desktop.ShowExisting(windowTitle) {
				// The first was started without a window, or shows its page in a browser.
				_, _ = desktop.Open(windowOptions(url, nil))
			}
			return
		}
	} else {
		listener.Close()
	}
	if !*simulate && relaunchElevated() {
		return
	}
	if !*simulate && !mayRunFrom(*profilePath, !*noWindow) {
		return
	}

	profile, err := fieldctl.LoadProfile(*profilePath)
	if err != nil {
		fail(err)
	}
	profile.SetPrograms(programsFolder())
	recipeDir := profile.Resolve("automations")
	if err = fieldctl.InstallRecipes(recipeDir); err != nil {
		log.Printf("Could not write the automation recipes: %v", err)
	}

	var hardware fieldctl.Hardware = &fieldctl.RealHardware{Profile: profile}
	if *simulate {
		for id, mode := range profile.Modes {
			if mode.Radio.Firmware == "" && mode.RadioFrom == "" {
				mode.Radio.Firmware = "firmware/simulated-" + id + ".bin"
			}
		}
		profile.ShareRadios()
		simulated := fieldctl.NewSimulatedHardware(profile, "normal")
		simulated.Speed = 4
		if err = simulated.SetFault(*simulateFault); err != nil {
			fail(err)
		}
		hardware = simulated
	}
	controller := fieldctl.NewController(profile, hardware, *simulate)
	controller.SetVersion(version)
	controller.Access.Page = joinNamesFirst(controller, (&welcome{access: controller.Access, profile: profile}).routes())
	programs := loadJoinPrograms(filepath.Dir(exe), programsFolder())
	controller.SetJoinPrograms(programs.list())
	ctx := context.Background()
	go controller.Run(ctx)
	go fieldctl.Broadcast(ctx, func() fieldctl.Beacon {
		return fieldctl.Beacon{App: "galaxia-field", FieldName: profile.FieldName, Port: *port,
			Mode: controller.State().Mode, Simulated: *simulate}
	})

	s := &server{controller: controller, profile: profile, recipeDir: recipeDir, join: programs}
	controller.RobotLoginChanged = s.saveRobotLogin
	if !*simulate {
		s.others.Keep(profile.Resolve("galaxia-field-computers.json"))
	}
	go s.watchFms(ctx)
	s.updater = s.newUpdater(installation, version, *port)
	if installation != nil {
		go installation.RefreshSetup()
	}
	if *withFms {
		go controller.StartFmsWhenReady(ctx, 10*time.Second)
	}
	httpServer := &http.Server{Addr: fmt.Sprintf(":%d", *port), Handler: s.routes(),
		ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Galaxia Field is at %s", url)
	if !*noWindow {
		go func() {
			time.Sleep(300 * time.Millisecond)
			window, err := desktop.Open(windowOptions(url, controller))
			if err != nil || !window.Native() {
				// A browser window may close at any time without the app; the app runs on as before.
				return
			}
			<-window.Done()
			log.Printf("The window was closed; closing")
			controller.SaveHealth()
			controller.Access.Close()
			quit(0)
		}()
	}
	if err = httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fail(err)
	}
}

// replaceRunning is for a start that finds the app already running on its port. If the running one is on the other
// field (real or simulated), it offers to close it, and says whether it did and the port is free again.
func replaceRunning(port int, simulate bool) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	response, err := client.Get(base + "/api/state")
	if err != nil {
		return false
	}
	var state struct {
		Simulated bool `json:"simulated"`
	}
	err = json.NewDecoder(response.Body).Decode(&state)
	response.Body.Close()
	if err != nil || state.Simulated == simulate {
		return false
	}
	running, wanted := "the real field", "the simulated field"
	if state.Simulated {
		running, wanted = "the simulated field", "the real field"
	}
	if !askYesNo("Galaxia Field is already running", fmt.Sprintf(
		"Galaxia Field is already running for %s.\n\nClose it and start %s instead?", running, wanted)) {
		return false
	}
	return closeRunning(port)
}

// replaceStranger is for a start of the installed app that finds a copy from another folder on its port, started by an
// old shortcut or by hand: it has that folder's settings, so its window must not pass for this one's. It offers to
// close it, and says whether it did.
func replaceStranger(installation *update.Installation, port int) bool {
	if installation == nil {
		return false
	}
	stranger := installation.Stranger("field")
	if stranger == nil || !askYesNo("An older Galaxia Field is running", fmt.Sprintf(
		"A Galaxia Field that was copied by hand runs from\n%s\n\nIt has the settings of that folder, not the "+
			"installed ones. Close it and start the installed one? Not while the field is changing its mode.",
		stranger.Folder)) {
		return false
	}
	return closeRunning(port)
}

// closeRunning asks the app on the port to close, and says whether the port is free.
func closeRunning(port int) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	request, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/quit", port), nil)
	request.Host = fmt.Sprintf("localhost:%d", port)
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port)); err == nil {
			listener.Close()
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	fail(fmt.Errorf("the Galaxia Field that was running did not close; end galaxia-field.exe in Task Manager"))
	return false
}

const windowTitle = "Galaxia Field"

// windowOptions is the app's window. Closing it closes the app, so it asks first: the driver station apps and the
// phones lose the field app, and a mode change cut short leaves the field half changed.
func windowOptions(url string, controller *fieldctl.Controller) desktop.Options {
	options := desktop.Options{Title: windowTitle, URL: url, Width: 1280, Height: 860}
	if controller != nil {
		options.CloseQuestion = func() string { return closeQuestion(controller.State()) }
	}
	return options
}

func closeQuestion(state fieldctl.FieldState) string {
	if state.Change != nil && state.Change.State == "running" {
		return "A mode change is still under way. Closing Galaxia Field now stops it and leaves the field half " +
			"changed.\n\nClose anyway?"
	}
	return "Close Galaxia Field?\n\nThe driver station apps and the phones on the field lose the field app until " +
		"you start it again. The field stays in the mode it is in."
}

func fail(err error) {
	log.Printf("Galaxia Field could not start: %v", err)
	showError("Galaxia Field could not start", err.Error())
	os.Exit(1)
}
