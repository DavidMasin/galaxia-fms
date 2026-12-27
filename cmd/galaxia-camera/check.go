package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// report collects what check finds, a line for each thing it looked at.
type report struct {
	lines    []string
	problems int
}

func (report *report) good(format string, values ...any) {
	report.lines = append(report.lines, "ok       "+fmt.Sprintf(format, values...))
}

func (report *report) bad(format string, values ...any) {
	report.lines = append(report.lines, "PROBLEM  "+fmt.Sprintf(format, values...))
	report.problems++
}

type checkedCamera struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Problem string `json:"problem"`
	Check   string `json:"check"`
	Video   bool   `json:"video"`
	On      bool   `json:"on"`
}

func (report *report) camera(one checkedCamera) {
	switch {
	case one.State == camera.StateLive || one.State == camera.StateOff:
		report.good("%s: %s", one.Name, one.State)
	case one.Problem != "":
		report.bad("%s: %s", one.Name, one.Problem)
	default:
		report.bad("%s: %s", one.Name, one.State)
	}
	if one.Check != "" {
		report.bad("%s: %s Look whether it still sees the right part of the field.", one.Name, one.Check)
	}
}

// check says what works on this computer and what does not, and what to do about it. It changes nothing.
func check(ctx context.Context) error {
	report := &report{}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		report.bad("%v", err)
	} else {
		report.good("ffmpeg is at %s", ffmpeg)
	}
	receives := report.program("http://localhost:"+strconv.Itoa(camera.AgentPort), ffmpeg)
	if receives || answersJSON("http://localhost:"+strconv.Itoa(camera.DefaultPort)+"/status.json", &struct{}{}) == nil {
		report.receiver("http://localhost:" + strconv.Itoa(camera.DefaultPort))
	}
	if offField := camera.OffField(); offField != "" {
		report.bad("%s", offField)
	} else {
		report.good("This computer is on the field's network")
	}
	found := camera.Find(ctx)
	for _, one := range found {
		report.good("The driver station PC, %s, answers at %s", one.Computer, one.Address)
	}
	if len(found) == 0 {
		report.bad("The camera program on the driver station PC does not answer. Is it on, on this network, and past its firewall?")
	}
	for _, line := range report.lines {
		fmt.Println(line)
	}
	if report.problems > 0 {
		return fmt.Errorf("found %d problem(s)", report.problems)
	}
	return nil
}

// program looks at the program that runs in the background here, and says whether it should collect the pictures.
func (report *report) program(page, ffmpeg string) (receives bool) {
	var state struct {
		Program      bool            `json:"galaxia_camera"`
		SetUp        bool            `json:"set_up"`
		Receive      bool            `json:"receive"`
		Reached      bool            `json:"reached"`
		Waiting      bool            `json:"waiting"`
		Code         string          `json:"code"`
		Autostart    bool            `json:"autostart"`
		CanAutostart bool            `json:"can_autostart"`
		Cameras      []checkedCamera `json:"cameras"`
		Health       camera.Health   `json:"health"`
	}
	if err := answersJSON(page+"/state.json", &state); err != nil || !state.Program {
		report.bad("The camera program does not run. %s", howToStart())
		if ffmpeg != "" {
			for _, device := range camera.Devices(ffmpeg) {
				report.good("This computer has the camera %s", device.Name)
			}
		}
		return false
	}
	report.good("The camera program runs; its page is %s", page)
	if !state.SetUp {
		report.bad("No cameras were chosen yet. Do that on its page.")
	}
	if state.CanAutostart && !state.Autostart {
		report.bad("It does not start by itself when somebody signs in. Tick that on its page.")
	}
	if state.Health.Problem != "" {
		report.bad("%s", state.Health.Problem)
	}
	sending := false
	for _, one := range state.Cameras {
		if one.On {
			sending = true
			if !state.Waiting { // Each would only say the same.
				report.camera(one)
			}
		}
	}
	if state.Waiting {
		report.bad("The driver station PC has not let this computer in. Open the cameras page there, compare the code "+
			"%s, and press Let it in.", state.Code)
	} else if sending && !state.Reached {
		report.bad("The pictures do not reach the driver station PC.")
	}
	return state.Receive
}

// receiver looks at the program that collects the pictures on this computer.
func (report *report) receiver(page string) {
	var status struct {
		Cameras []checkedCamera `json:"cameras"`
	}
	if err := answersJSON(page+"/status.json", &status); err != nil {
		report.bad("This is the driver station PC, but it gets no pictures: %v", err)
		return
	}
	report.good("This computer gets the pictures of %d camera(s); see them at %s", len(status.Cameras), page)
	for _, one := range status.Cameras {
		report.camera(one)
		if one.State == camera.StateLive && !one.Video {
			report.bad("%s: only a picture a second comes, no live video.", one.Name)
		}
	}
}

func answersJSON(address string, into any) error {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	response, err := client.Get(address)
	if err != nil {
		return errors.New("nothing answers at " + strings.TrimPrefix(address, "http://"))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into)
}

func howToStart() string {
	if runtime.GOOS == "windows" {
		return "Double-click galaxia-camera."
	}
	return "Start it with: sudo systemctl restart galaxia-camera"
}
