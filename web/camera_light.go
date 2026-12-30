// The recording light of the cameras' computer (camera/watch.go), as it comes with that computer's report: what the FMS
// makes notices of, and what the workshop screen shows. When the camera program itself is gone, only the FMS can say so.

package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	"slices"
	"strings"
	"time"
)

const (
	// The kind of the notices about films. Pages and phones that do not know it show it as any other.
	noticeCamera notices.Kind = "camera"

	mostLightProblems = 40
	// Dark cameras matter to nobody while the field stands still at night. It is in use for this long after an enable or a
	// film.
	fieldInUseFor = 10 * time.Minute
	// A hand before a lens is no news.
	filmTroubleFor = 5 * time.Second
	lightAmber     = "wrong"
)

var forFilms = []model.Permission{model.PermRobot, model.PermDevices, model.PermRunMatches}

// cameraLight is the light as the camera program tells it. Its text is shown to people who are signed in only.
type cameraLight struct {
	State     string               `json:"state"`
	Recording bool                 `json:"recording"`
	Text      string               `json:"text"`
	Cameras   int                  `json:"cameras"`
	Expected  int                  `json:"expected"`
	Saved     *cameraLightSaved    `json:"saved"`
	Problems  []cameraLightProblem `json:"problems"`
}

type cameraLightSaved struct {
	Id    string `json:"id"`
	Text  string `json:"text"`
	Whole bool   `json:"whole"`
}

type cameraLightProblem struct {
	Code   string `json:"code"`
	Camera string `json:"camera,omitempty"`
	Level  string `json:"level"`
	Short  string `json:"short"`
	Text   string `json:"text"`
	Do     string `json:"do"`
}

// check cuts what is too long, and leaves out what no camera program would send.
func (light *cameraLight) check() {
	if light == nil {
		return
	}
	light.Problems = append([]cameraLightProblem{}, light.Problems[:min(len(light.Problems), mostLightProblems)]...)
	for i := range light.Problems {
		one := &light.Problems[i]
		if !validCameraName.MatchString(one.Camera) {
			one.Camera = ""
		}
		for _, text := range []*string{&one.Code, &one.Level, &one.Short, &one.Text, &one.Do} {
			shorten(text)
		}
	}
	shorten(&light.State)
	shorten(&light.Text)
	if light.Saved != nil {
		shorten(&light.Saved.Id)
		shorten(&light.Saved.Text)
	}
}

// filmNotices remembers what was so at the looks before. Only watchForNotices uses it.
type filmNotices struct {
	used  time.Time // When a robot was last enabled or a film made.
	saved string    // The last film that was told about.
}

// look raises what is wrong with the recording. Nobody is told while the field is not in use, but the light shows it.
func (films *filmNotices) look(sources *noticeSources, cameras camerasView, enabled bool, now time.Time) {
	recorders := []cameraReceiver{}
	for _, receiver := range cameras.Receivers {
		if receiver.Light != nil {
			recorders = append(recorders, receiver)
		}
	}
	if len(recorders) > 0 && enabled || slices.ContainsFunc(recorders, func(one cameraReceiver) bool {
		return one.Live && one.Light.Recording
	}) {
		films.used = now
	}
	inUse := !films.used.IsZero() && now.Sub(films.used) < fieldInUseFor

	about := func(key string, level notices.Level, title, text string) notices.Notice {
		return notices.Notice{Key: key, Kind: noticeCamera, Level: level, Title: title, Text: text, Page: "/cameras",
			For: forFilms}
	}
	var silent, silentNames, wrong, titles, texts, tells []string
	for _, receiver := range recorders {
		if !receiver.Live {
			silent, silentNames = append(silent, receiver.Address), append(silentNames, receiver.name())
			continue
		}
		for _, one := range receiver.Light.Problems {
			key := receiver.Address + " " + one.Code + " " + one.Camera
			if one.Level != "warn" {
				tells = append(tells, one.Text+" "+one.Do)
				continue
			}
			// Of "fms" only that this program may not ask about the robot can come here: else no report comes at all.
			wrong, titles = append(wrong, key), append(titles, one.Short)
			texts = append(texts, strings.TrimSpace(one.Text+" "+one.Do))
		}
		films.whole(sources, receiver.Light.Saved, about)
	}
	if !inUse {
		silent = nil
	}
	if !sources.lasting("cameras.trouble", len(wrong) > 0 && inUse, now, filmTroubleFor) {
		wrong = nil
	}
	sources.group(about("cameras.silent", notices.Problem, "The camera program is not heard from, and may record nothing",
		"Open the cameras page on "+someNames(silentNames)+": its light says what is missing, such as an API token since "+
			"there are accounts. If the page does not open, start Galaxia Cameras again there."), silent, now)
	title, text := "", ""
	if len(titles) == 1 {
		title, text = titles[0], texts[0]
	} else if len(titles) > 1 {
		title = fmt.Sprintf("%d things are wrong with the recording", len(titles))
		text = someNames(titles) + ". The cameras page on the driver station's computer says what to do."
	}
	sources.group(about("cameras.trouble", notices.Warning, title, text), wrong, now)
	if len(tells) > 0 {
		sources.feed.Raise(about("cameras.later", notices.Info, "The recordings do not get to DogLog", tells[0]))
	} else {
		sources.feed.Clear("cameras.later")
	}
}

// whole tells of a film that has not everything in it, once, until one is whole again.
func (films *filmNotices) whole(sources *noticeSources, saved *cameraLightSaved,
	about func(string, notices.Level, string, string) notices.Notice) {
	if saved == nil || saved.Id == films.saved {
		return // It is told for some seconds only, and stays as it was.
	}
	films.saved = saved.Id
	if saved.Whole {
		sources.feed.Clear("cameras.saved")
		return
	}
	sources.feed.Raise(about("cameras.saved", notices.Warning, "The last film is not whole", saved.Text+"."))
}

// workshopCameras is the light for the screen in the room: whether the cameras record, and which are in trouble. That
// screen asks nobody to sign in, so a camera has its short name there and not what somebody calls it, and what is wrong is
// said in words from here.
type workshopCameras struct {
	State    string         `json:"state"` // As the camera program has it, or "silent".
	Records  bool           `json:"records"`
	Cameras  int            `json:"cameras"`
	Expected int            `json:"expected"`
	Lines    []workshopLine `json:"lines"`
	More     int            `json:"more"`
}

var workshopCameraWords = map[string]string{
	"gone": "sends no pictures", "no_video": "sends no video", "black": "shows nothing", "dark": "is too dark",
	"frozen": "is frozen", "late": "is late", "film_stuck": "is not recorded",
}

var workshopFilmWords = map[string]string{
	"no_film": "Nothing is recorded", "disk": "The disk of the recordings needs a look",
	"no_cameras": "No camera sends pictures",
}

func (web *Web) workshopCameras() *workshopCameras {
	var shown *workshopCameras
	for _, receiver := range web.cameras.view("").Receivers {
		light := receiver.Light
		if light == nil || light.State == "none" {
			continue
		}
		if shown == nil {
			shown = &workshopCameras{Lines: []workshopLine{}, State: "ready"}
		}
		if !receiver.Live {
			shown.State = "silent"
			continue
		}
		shown.Records = shown.Records || light.Recording
		shown.Cameras, shown.Expected = shown.Cameras+max(light.Cameras, 0), shown.Expected+max(light.Expected, 0)
		// The worst of several computers.
		order := []string{"ready", "saving", "off", "recording", lightAmber, "silent"}
		if slices.Index(order, light.State) > slices.Index(order, shown.State) {
			shown.State = light.State
		}
		for _, problem := range light.Problems {
			words := workshopFilmWords[problem.Code]
			if about := workshopCameraWords[problem.Code]; about != "" && problem.Camera != "" {
				words = problem.Camera + " " + about
			}
			if words == "" || problem.Level != "warn" {
				continue
			}
			if len(shown.Lines) == workshopMostLines {
				shown.More++
				continue
			}
			shown.Lines = append(shown.Lines, workshopLine{"warn", words})
		}
	}
	return shown
}
