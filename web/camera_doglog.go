// What the cameras' computer reports of DogLog, where the logs and films of the recordings can go. The FMS only shows it.

package web

import (
	"regexp"
	"slices"
)

var doglogStates = []string{"off", "waiting", "copying", "registered", "problem"}

// reportedDoglog is how it goes with DogLog as a whole. An older camera program does not tell of it.
type reportedDoglog struct {
	Connected bool   `json:"connected"`
	Storage   string `json:"storage,omitempty"`
	Waiting   int    `json:"waiting"`
	Problem   string `json:"problem,omitempty"`
}

// reportedRun is one recording's run in DogLog.
type reportedRun struct {
	State   string `json:"state"`
	Run     string `json:"run,omitempty"`
	Link    string `json:"link,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// checkDoglog cuts long texts, and leaves out what the pages could not show. A newer camera program may know more
// states: its report is still good for everything else.
func (report *cameraReport) checkDoglog() {
	if doglog := report.Doglog; doglog != nil {
		shorten(&doglog.Storage)
		shorten(&doglog.Problem)
		doglog.Waiting = max(doglog.Waiting, 0)
	}
	for i := range report.Recordings {
		run := report.Recordings[i].Doglog
		if run == nil {
			continue
		}
		if !slices.Contains(doglogStates, run.State) {
			report.Recordings[i].Doglog = nil
			continue
		}
		shorten(&run.Run)
		shorten(&run.Problem)
		if !opensStudio(run.Link) {
			run.Link = ""
		}
	}
}

// studioRun is the address of a run in DogLog Studio, as runs.StudioLink makes it.
var studioRun = regexp.MustCompile(`^https://doglog\.studio/runs/[0-9a-z]{20,64}$`)

// opensStudio says whether a link opens a run in DogLog Studio. Any reader's token may send a report, and people press
// the link, so it must not lead anywhere else, nor to Studio's invitations and imports.
func opensStudio(link string) bool {
	return studioRun.MatchString(link)
}
