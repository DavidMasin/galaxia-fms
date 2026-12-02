// galaxia-field is the field computer's app: it switches the whole field between FMS mode and normal mode in one
// click (radio firmware, switch VLANs, this computer's address, Galaxia FMS), sets up field automation, and answers
// the driver station app. Run it beside galaxia-fms.exe; it keeps its settings in galaxia-field.yaml there.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	exe, _ := os.Executable()
	defaultDir := filepath.Dir(exe)
	profilePath := flag.String("profile", "", "The field profile (default galaxia-field.yaml beside the app)")
	simulate := flag.Bool("simulate", false, "Run against a pretend field, to try the app anywhere")
	port := flag.Int("port", fieldctl.FieldAppPort, "The port the app and its API listen on")
	noWindow := flag.Bool("no-window", false, "Do not open the app window")
	flag.Parse()
	if *profilePath == "" {
		name := "galaxia-field.yaml"
		if *simulate {
			// The simulated field keeps its own profile, so trying the app never changes the real one.
			name = "galaxia-field-simulated.yaml"
		}
		*profilePath = filepath.Join(defaultDir, name)
	}
	startLog(filepath.Join(filepath.Dir(*profilePath), "galaxia-field.log"))

	url := fmt.Sprintf("http://localhost:%d/", *port)
	// A second start only brings up the window of the first, unless it asks for the other field (real or
	// simulated): the first keeps running after its window closes, so it would otherwise be reopened in the wrong one.
	if listener, err := net.Listen("tcp", fmt.Sprintf(":%d", *port)); err != nil {
		if !replaceRunning(*port, *simulate) {
			if !*noWindow {
				_, _ = fieldctl.OpenAppWindow(url, windowPlacement(*profilePath))
			}
			return
		}
	} else {
		listener.Close()
	}
	if !*simulate && relaunchElevated() {
		return
	}

	profile, err := fieldctl.LoadProfile(*profilePath)
	if err != nil {
		fail(err)
	}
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
		hardware = simulated
	}
	controller := fieldctl.NewController(profile, hardware, *simulate)
	ctx := context.Background()
	go controller.Run(ctx)
	go fieldctl.Broadcast(ctx, func() fieldctl.Beacon {
		return fieldctl.Beacon{App: "galaxia-field", FieldName: profile.FieldName, Port: *port,
			Mode: controller.State().Mode}
	})

	s := &server{controller: controller, profile: profile, recipeDir: recipeDir}
	httpServer := &http.Server{Addr: fmt.Sprintf(":%d", *port), Handler: s.routes(),
		ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Galaxia Field is at %s", url)
	if !*noWindow {
		go func() {
			time.Sleep(300 * time.Millisecond)
			_, _ = fieldctl.OpenAppWindow(url, windowPlacement(*profilePath))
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
	request, _ := http.NewRequest("POST", base+"/api/quit", nil)
	request.Host = fmt.Sprintf("localhost:%d", port)
	if response, err = client.Do(request); err != nil {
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

func windowPlacement(profilePath string) fieldctl.WindowPlacement {
	return fieldctl.WindowPlacement{Width: 1280, Height: 860, X: 80, Y: 60,
		ProfileDir: filepath.Join(os.TempDir(), "galaxia-field-window")}
}

// startLog writes the log to a file as well, since the Windows app has no console.
func startLog(path string) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, file))
}

func fail(err error) {
	log.Printf("Galaxia Field could not start: %v", err)
	showError("Galaxia Field could not start", err.Error())
	os.Exit(1)
}
