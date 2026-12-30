package camera

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/doglog/annotate"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What goes from a recording into its robot's log before that is sent to DogLog; see package annotate. No name of a
// person goes in: not who marked, drove or built, and what somebody typed only when a person allowed it.

const (
	// What the FMS calls a practice part that is a drill (drills.PartPrefix, whose package needs the FMS's database).
	drillPart = "drill:"
	// So many batteries are asked for their uses, for one film.
	batteriesAsked = 40
)

// usedBatteries says which battery was in the robot, by the FMS's pages about them.
type usedBatteries struct {
	uses    map[string]string // By the robot's recording.
	current string
	since   time.Time
}

// askBatteries asks which batteries were used since a moment. Without an answer nobody knows. Only their numbers are
// taken: their names are typed by people.
func (follower *FmsFollower) askBatteries(ctx context.Context, from time.Time) usedBatteries {
	found := usedBatteries{uses: map[string]string{}}
	var all struct {
		Current *struct {
			Battery string    `json:"battery"`
			Since   time.Time `json:"since"`
		} `json:"current"`
		Batteries []struct {
			Id       string     `json:"id"`
			LastUsed *time.Time `json:"lastUsed"`
		} `json:"batteries"`
	}
	if err := follower.request(ctx, http.MethodGet, "/api/v1/batteries", nil, &all); err != nil {
		return found
	}
	if all.Current != nil {
		found.current, found.since = all.Current.Battery, all.Current.Since
	}
	asked := 0
	for _, battery := range all.Batteries {
		if battery.LastUsed == nil || battery.LastUsed.Before(from) || asked == batteriesAsked {
			continue
		}
		asked++
		var one struct {
			Uses []struct {
				Recording string `json:"recording"`
			} `json:"uses"`
		}
		path := "/api/v1/batteries/" + url.PathEscape(battery.Id)
		if err := follower.request(ctx, http.MethodGet, path, nil, &one); err != nil {
			continue
		}
		for _, use := range one.Uses {
			found.uses[use.Recording] = battery.Id
		}
	}
	return found
}

// of is the battery during one recording of the robot, or nothing. The FMS looks at a recording some seconds after its
// end; until then the battery that is in says it.
func (batteries usedBatteries) of(robot robotRecording) string {
	if battery := batteries.uses[robot.Id]; battery != "" {
		return battery
	}
	if batteries.current != "" && !batteries.since.After(robot.Started) {
		return batteries.current
	}
	return ""
}

// LogNotes gives what goes into the logs of a recording. withTexts: a person allowed that what is typed at marks is sent.
// cameraName gives the name that a camera has in DogLog; nil leaves it as it is.
//
// StartUs is worked out from the first of the robot's recordings. Who knows it better, as package timing does, sets it.
// It is an os.ErrNotExist when there is no such recording, or no log of the robot that anything could go into.
func (recorder *Recorder) LogNotes(id string, withTexts bool, cameraName func(string) string) (annotate.Notes, error) {
	recorder.mutex.Lock()
	found := recorder.find(id)
	if found == nil || found.GoingOn || !found.RobotData {
		recorder.mutex.Unlock()
		return annotate.Notes{}, os.ErrNotExist
	}
	recording := found.clone()
	recorder.mutex.Unlock()

	recorder.values.Lock()
	data, err := os.ReadFile(filepath.Join(recorder.folder, id, robotValuesFile))
	recorder.values.Unlock()
	if err != nil {
		return annotate.Notes{}, err
	}
	var kept struct {
		Recordings []struct {
			StartsAt float64 `json:"starts_at"`
			Battery  string  `json:"battery"`
			About    struct {
				StartUs int64 `json:"startUs"`
				Modes   []struct {
					Mode string  `json:"mode"`
					At   float64 `json:"at"`
				} `json:"modes"`
				Marks []struct {
					At   float64 `json:"at"`
					Text string  `json:"text"`
				} `json:"marks"`
				Limits []struct {
					Topic string  `json:"topic"`
					At    float64 `json:"at"`
				} `json:"limits"`
				Code *struct {
					Version string `json:"version"`
					Branch  string `json:"branch"`
					Changed bool   `json:"changed"`
				} `json:"code"`
			} `json:"about"`
		} `json:"recordings"`
	}
	if err := json.Unmarshal(data, &kept); err != nil {
		return annotate.Notes{}, err
	}
	if len(kept.Recordings) == 0 {
		return annotate.Notes{}, os.ErrNotExist
	}

	first := kept.Recordings[0]
	notes := annotate.Notes{
		StartUs: first.About.StartUs - int64(math.Round(first.StartsAt*1e6)), Seconds: recording.Seconds,
	}
	mark := func(at float64, note string) {
		if !withTexts {
			note = ""
		}
		notes.Marks = append(notes.Marks, annotate.Text{At: at, Text: note})
	}
	for _, one := range recording.Marks {
		switch {
		case one.Kind != marked:
			if recording.Kind == KindMatch {
				notes.Match = append(notes.Match, annotate.Text{At: one.At, Text: one.Text})
			}
		case one.Text == markText(one.Note): // Made here.
			mark(one.At+one.Late, one.Note)
		default: // The referee's. Its text says who.
			mark(one.At+markedLate.Seconds(), "")
		}
	}
	if run := recording.Run; run != nil {
		part := "Practice"
		if strings.HasPrefix(run.PartId, drillPart) {
			part = "Drill" // Its name was typed by somebody.
		} else if run.PartId != "" && run.Part != "" {
			part = run.Part
		}
		notes.Practice = append(notes.Practice, annotate.Text{At: run.StartsAt, Text: part})
		for _, at := range run.Marks {
			mark(run.StartsAt+at, "")
		}
	}
	for _, robot := range kept.Recordings {
		starts, about := robot.StartsAt, robot.About
		for _, one := range about.Modes {
			word := modeNames[one.Mode]
			if word == "" && one.Mode != "" {
				word = strings.ToUpper(one.Mode[:1]) + one.Mode[1:]
			}
			notes.Modes = append(notes.Modes, annotate.Text{At: starts + one.At, Text: word})
		}
		for _, one := range about.Marks {
			mark(starts+one.At, one.Text)
		}
		for _, one := range about.Limits {
			notes.Limits = append(notes.Limits, annotate.Text{At: starts + one.At, Text: one.Topic})
		}
		if code := about.Code; code != nil {
			notes.Codes = append(notes.Codes, annotate.Code{
				At: starts, Commit: code.Version, Branch: code.Branch, Changed: code.Changed,
			})
		}
		if robot.Battery != "" {
			notes.Batteries = append(notes.Batteries, annotate.Text{At: starts, Text: "Battery " + robot.Battery})
		}
	}
	for _, camera := range recording.Cameras {
		name := camera.Name
		if cameraName != nil {
			name = cameraName(name)
		}
		i := slices.IndexFunc(notes.Cameras, func(known annotate.Camera) bool { return known.Name == name })
		if i < 0 {
			i = len(notes.Cameras)
			notes.Cameras = append(notes.Cameras, annotate.Camera{Name: name})
		}
		if camera.File != "" {
			notes.Cameras[i].Films = append(notes.Cameras[i].Films,
				annotate.Span{From: camera.StartsAt, To: camera.StartsAt + camera.Seconds})
		}
	}
	return notes, nil
}
