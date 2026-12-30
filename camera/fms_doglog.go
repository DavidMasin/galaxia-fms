// What the FMS is told of DogLog: whether it is connected, how many recordings wait, and where each recording stands, so
// that the FMS's pages can lead to a run there. Names, states and sentences only: no key, no credential and no path.

package camera

// DoglogSummary is how it goes with DogLog as a whole.
type DoglogSummary struct {
	Connected bool   `json:"connected"`
	Storage   string `json:"storage,omitempty"` // What the team calls its storage.
	Waiting   int    `json:"waiting"`           // Recordings that are not there yet.
	Problem   string `json:"problem,omitempty"` // For people: what is wrong, and what to do.
}

// DoglogState is how it goes with one recording.
type DoglogState struct {
	State   string `json:"state"`             // off, waiting, copying, registered or problem.
	Run     string `json:"run,omitempty"`     // The run's name in DogLog.
	Link    string `json:"link,omitempty"`    // Opens the run in DogLog Studio; empty until that is known.
	Problem string `json:"problem,omitempty"` // For people.
}

// addDoglog puts into a report what this computer knows of DogLog. Without DogLog the report stays as it always was.
func (follower *FmsFollower) addDoglog(report *cameraReport) {
	if follower.DoglogStates == nil {
		return
	}
	summary, states := follower.DoglogStates()
	report.Doglog = &summary
	for i := range report.Recordings {
		if state, known := states[report.Recordings[i].Id]; known && state.State != "" {
			report.Recordings[i].Doglog = &state
		}
	}
}
