// The first evening on the real field: the steps in a safe order (first_try_steps.yaml), what the person answers to each,
// what the field sees by itself beside it (first_try_facts.go), and one report of it all (first_try_report.go).
//
// The page only tells. It switches, starts and stops nothing, and sends nothing anywhere.

package web

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"go.yaml.in/yaml/v3"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	firstTryPath = "/first-try"
	firstTryFile = "first-try.json"

	firstTryWorked  = "worked"
	firstTryFailed  = "failed"
	firstTrySkipped = "skipped"

	firstTryNoteLength = 2000

	robotOff    = "off"
	robotBlocks = "blocks"
	robotFloor  = "floor"
	robotAny    = "any"
)

//go:embed first_try_steps.yaml
var firstTrySource []byte

// firstTryPart is a group of steps that belong together.
type firstTryPart struct {
	Id    string         `yaml:"id"`
	Title string         `yaml:"title"`
	About string         `yaml:"about"`
	Steps []firstTryStep `yaml:"steps"`
}

// firstTryStep is one step; first_try_steps.yaml says what each field is.
type firstTryStep struct {
	Id      string   `yaml:"id"`
	Title   string   `yaml:"title"`
	Minutes int      `yaml:"minutes"`
	Where   string   `yaml:"where"`
	Robot   string   `yaml:"robot"`
	Page    string   `yaml:"page"`
	Open    string   `yaml:"open"`
	Fact    string   `yaml:"fact"`
	Careful string   `yaml:"careful"`
	Do      []string `yaml:"do"`
	See     []string `yaml:"see"`
	IfNot   []string `yaml:"if_not"`
	After   []string `yaml:"after"`
	NoGo    bool     `yaml:"no_go"`
	Number  int      `yaml:"-"`
}

var firstTryPlaces = map[string]string{
	"field": "Field computer", "driver_station": "Driver station computer", "laptop": "Laptop", "phone": "Phone",
	"robot": "At the robot",
}

var firstTryRobots = map[string]string{
	robotOff: "Robot off", robotBlocks: "Robot on blocks", robotFloor: "Robot on the floor", robotAny: "",
}

func (step *firstTryStep) Place() string      { return firstTryPlaces[step.Where] }
func (step *firstTryStep) RobotWords() string { return firstTryRobots[step.Robot] }

// allFirstTryParts are the steps as the file has them.
var allFirstTryParts = sync.OnceValues(func() ([]firstTryPart, error) {
	var file struct {
		Parts []firstTryPart `yaml:"parts"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(firstTrySource))
	decoder.KnownFields(true)
	err := decoder.Decode(&file)
	return file.Parts, err
})

// firstTryParts are the steps that this Galaxia has the pages for, numbered.
func (web *Web) firstTryParts() ([]firstTryPart, error) {
	all, err := allFirstTryParts()
	if err != nil {
		return nil, err
	}
	var parts []firstTryPart
	number := 0
	for _, part := range all {
		var steps []firstTryStep
		for _, step := range part.Steps {
			if step.Page == "" || slices.Contains(web.pages, step.Page) {
				number++
				step.Number = number
				steps = append(steps, step)
			}
		}
		if len(steps) > 0 {
			part.Steps = steps
			parts = append(parts, part)
		}
	}
	return parts, nil
}

func findFirstTryStep(parts []firstTryPart, id string) *firstTryStep {
	for _, part := range parts {
		for i := range part.Steps {
			if part.Steps[i].Id == id {
				return &part.Steps[i]
			}
		}
	}
	return nil
}

// firstTryAnswer is what a person said of a step.
type firstTryAnswer struct {
	Answer string    `json:"answer"` // worked, failed, skipped, or empty with only a note.
	Note   string    `json:"note"`
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Saw    string    `json:"saw"` // What the field saw at that moment.
	// It did not work and has not worked since. Skipping it does not end that, and for a stop taking the answer back
	// does not either.
	Open bool `json:"open"`
}

// firstTryRecord is what is kept.
type firstTryRecord struct {
	Started time.Time                 `json:"started"` // The first answer; zero before it.
	Answers map[string]firstTryAnswer `json:"answers"`
}

// firstTryStore keeps the answers in a file beside the database, where they outlive a restart and an update.
type firstTryStore struct {
	mutex sync.Mutex
}

func (store *firstTryStore) read(path string) (firstTryRecord, error) {
	record := firstTryRecord{Answers: map[string]firstTryAnswer{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &record)
	}
	if err != nil {
		return record, fmt.Errorf("the answers cannot be read from %s: %w", path, err)
	}
	if record.Answers == nil {
		record.Answers = map[string]firstTryAnswer{}
	}
	return record, nil
}

// Read returns the answers so far.
func (store *firstTryStore) Read(path string) (firstTryRecord, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.read(path)
}

// Change stores a change to the answers.
func (store *firstTryStore) Change(path string, change func(record *firstTryRecord)) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	record, err := store.read(path)
	if err != nil {
		return err
	}
	change(&record)
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return fieldctl.WriteFileAtomic(path, data, 0644)
}

// PutAway renames the file, so that the next answer starts a new evening and nothing is lost. A file that does not read
// goes the same way.
func (store *firstTryStore) PutAway(path string, now time.Time) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	old := strings.TrimSuffix(path, ".json") + "-until-" + now.Format("2006-01-02-150405") + ".json"
	if err := os.Rename(path, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (web *Web) firstTryPath() string {
	return filepath.Join(filepath.Dir(web.arena.Database.Path), firstTryFile)
}

// firstTryStepState is one step as it stands.
type firstTryStepState struct {
	Id     string        `json:"id"`
	Answer string        `json:"answer"`
	Note   string        `json:"note"`
	At     *time.Time    `json:"at"`
	By     string        `json:"by"`
	Fact   *firstTryFact `json:"fact"`
	// Why not to do it now: Stop when something before it did not work, First when it was not done yet.
	Stop  string `json:"stop"`
	First string `json:"first"`
}

// firstTryState is how the evening stands.
type firstTryState struct {
	Started *time.Time          `json:"started"`
	Steps   []firstTryStepState `json:"steps"`
	Worked  int                 `json:"worked"`
	Failed  int                 `json:"failed"`
	Skipped int                 `json:"skipped"`
	NoGo    string              `json:"noGo"` // Why the robot is not driven today, or empty.
}

// firstTryStateOf works out how the steps stand from the answers. The facts may be nil.
func firstTryStateOf(parts []firstTryPart, record firstTryRecord, facts map[string]firstTryFact) firstTryState {
	state := firstTryState{Steps: []firstTryStepState{}}
	if !record.Started.IsZero() {
		state.Started = &record.Started
	}
	titles, stops := map[string]string{}, map[string]bool{}
	noGo := ""
	for _, part := range parts {
		for _, step := range part.Steps {
			titles[step.Id] = fmt.Sprintf("%d, %s", step.Number, step.Title)
			stops[step.Id] = step.NoGo
			if step.NoGo && record.Answers[step.Id].Open && noGo == "" {
				noGo = step.Id
				state.NoGo = fmt.Sprintf(
					"Step %s, did not work. Switch the robot off. Nobody drives until that step works.", titles[noGo],
				)
			}
		}
	}
	for _, part := range parts {
		for _, step := range part.Steps {
			answer := record.Answers[step.Id]
			now := firstTryStepState{Id: step.Id, Answer: answer.Answer, Note: answer.Note, By: answer.By}
			if !answer.At.IsZero() {
				now.At = &answer.At
			}
			if fact, ok := facts[step.Id]; ok {
				now.Fact = &fact
			}
			switch answer.Answer {
			case firstTryWorked:
				state.Worked++
			case firstTryFailed:
				state.Failed++
			case firstTrySkipped:
				state.Skipped++
			}
			for _, before := range step.After {
				title, shown := titles[before]
				if !shown {
					continue
				}
				answer := record.Answers[before]
				switch {
				case answer.Answer == firstTryWorked:
				case answer.Open && now.Stop == "":
					now.Stop = fmt.Sprintf("Do not do this step. Step %s, did not work.", title)
				case answer.Open:
				case answer.Answer == firstTrySkipped && stops[before]:
					if now.Stop == "" {
						now.Stop = fmt.Sprintf("Do not do this step. Step %s, was skipped, and nothing takes its place.", title)
					}
				default:
					if now.First == "" {
						now.First = fmt.Sprintf("First do step %s.", title)
					}
				}
			}
			// A robot whose stop failed is not driven, whatever the step is. The step itself is what is tried again.
			if noGo != "" && step.Id != noGo && now.Stop == "" && (step.Robot == robotBlocks || step.Robot == robotFloor) {
				now.Stop = state.NoGo
			}
			state.Steps = append(state.Steps, now)
		}
	}
	return state
}

func (web *Web) addFirstTryRoutes(mux *routeMux) {
	mux.HandleUnlocked("GET "+firstTryPath, web.firstTryPageHandler)
	mux.HandleUnlocked("GET "+firstTryPath+"/print", web.firstTryPrintHandler)
	mux.HandleUnlocked("GET "+firstTryPath+"/state", web.firstTryStateHandler)
	mux.HandleUnlocked("GET "+firstTryPath+"/report", web.firstTryReportHandler)
	mux.HandleUnlocked("POST "+firstTryPath+"/answer", web.firstTryAnswerHandler)
	mux.HandleUnlocked("POST "+firstTryPath+"/again", web.firstTryAgainHandler)
}

// mayFirstTry lets a request through if its sender sets up the field, and otherwise answers it. The handlers here run
// without the arena's lock, because the field app is asked and a file is written.
func (web *Web) mayFirstTry(w http.ResponseWriter, r *http.Request) bool {
	return web.lockedPart(w, func(w http.ResponseWriter) bool {
		return web.userMay(w, r, model.PermSettings, model.PermDevices)
	})
}

// firstTryText shows a step's words: **bold** and `code`, and everything else as it is.
func firstTryText(text string) string {
	text = html.EscapeString(text)
	text = firstTryBold.ReplaceAllString(text, "<b>$1</b>")
	return firstTryCode.ReplaceAllString(text, "<code>$1</code>")
}

var (
	firstTryBold = regexp.MustCompile(`\*\*(.+?)\*\*`)
	firstTryCode = regexp.MustCompile("`(.+?)`")
)

type firstTryPage struct {
	*model.EventSettings
	Parts   []firstTryPart
	Minutes int
	Full    bool
	Text    func(string) string
	Version string
}

func (web *Web) renderFirstTry(w http.ResponseWriter, r *http.Request, file, base string) {
	if !web.mayFirstTry(w, r) {
		return
	}
	parts, err := web.firstTryParts()
	if err != nil {
		handleWebErr(w, err)
		return
	}
	page := firstTryPage{Parts: parts, Full: r.URL.Query().Has("full"), Text: firstTryText, Version: galaxiaVersion()}
	for _, part := range parts {
		for _, step := range part.Steps {
			page.Minutes += step.Minutes
		}
	}
	web.lockedPart(w, func(w http.ResponseWriter) bool {
		page.EventSettings = web.arena.EventSettings
		template, err := web.parseFiles(file, "templates/base.html")
		if err == nil {
			err = template.ExecuteTemplate(w, base, page)
		}
		if err != nil {
			handleWebErr(w, err)
		}
		return false
	})
}

func (web *Web) firstTryPageHandler(w http.ResponseWriter, r *http.Request) {
	web.renderFirstTry(w, r, "templates/first_try.html", "base")
}

// firstTryPrintHandler shows the steps on paper: one page with a line for each, and with ?full every step in full too.
func (web *Web) firstTryPrintHandler(w http.ResponseWriter, r *http.Request) {
	web.renderFirstTry(w, r, "templates/first_try_print.html", "first_try_print")
}

func (web *Web) firstTryStateHandler(w http.ResponseWriter, r *http.Request) {
	if web.mayFirstTry(w, r) {
		web.answerFirstTry(w, r)
	}
}

func (web *Web) answerFirstTry(w http.ResponseWriter, r *http.Request) {
	parts, err := web.firstTryParts()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	record, err := web.firstTry.Read(web.firstTryPath())
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, firstTryStateOf(parts, record, web.firstTryFactsOf(r.Context(), parts, record.Started)))
}

// firstTryAnswerHandler keeps an answer, a note, or both: {"step": "ports", "answer": "worked", "note": "..."}. What is
// left out stays. An empty answer takes it back.
func (web *Web) firstTryAnswerHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Step   string  `json:"step"`
		Answer *string `json:"answer"`
		Note   *string `json:"note"`
	}
	who := ""
	if !web.lockedPart(w, func(w http.ResponseWriter) bool {
		if !web.userMay(w, r, model.PermSettings, model.PermDevices) {
			return false
		}
		web.notAudited(r)
		if identity := web.requestIdentity(r); identity != nil {
			who = identity.Name
		}
		return true
	}) || !readApiJson(w, r, &request) {
		return
	}
	parts, err := web.firstTryParts()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	step := findFirstTryStep(parts, request.Step)
	if step == nil {
		writeJsonError(w, http.StatusBadRequest, fmt.Sprintf("there is no step %q", request.Step))
		return
	}
	if request.Answer != nil && !slices.Contains([]string{firstTryWorked, firstTryFailed, firstTrySkipped, ""}, *request.Answer) {
		writeJsonError(w, http.StatusBadRequest, "the answer is worked, failed or skipped")
		return
	}
	if request.Note != nil && len([]rune(*request.Note)) > firstTryNoteLength {
		writeJsonError(w, http.StatusBadRequest, fmt.Sprintf("a note is at most %d characters", firstTryNoteLength))
		return
	}
	record, err := web.firstTry.Read(web.firstTryPath())
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	saw := ""
	if request.Answer != nil && *request.Answer != "" {
		saw = web.firstTryFactsOf(r.Context(), parts, record.Started)[request.Step].Words
	}
	now := time.Now()
	err = web.firstTry.Change(web.firstTryPath(), func(record *firstTryRecord) {
		if record.Started.IsZero() {
			record.Started = now
		}
		answer := record.Answers[request.Step]
		if request.Answer != nil {
			answer.Answer, answer.At, answer.By, answer.Saw = *request.Answer, now, who, saw
			answer.Open = answer.Answer == firstTryFailed ||
				answer.Open && (answer.Answer == firstTrySkipped || answer.Answer == "" && step.NoGo)
		}
		if request.Note != nil {
			answer.Note = strings.TrimSpace(*request.Note)
		}
		record.Answers[request.Step] = answer
	})
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.answerFirstTry(w, r)
}

// firstTryAgainHandler puts the answers away and starts with none.
func (web *Web) firstTryAgainHandler(w http.ResponseWriter, r *http.Request) {
	var request struct{}
	if !web.mayFirstTry(w, r) || !readApiJson(w, r, &request) {
		return
	}
	err := web.firstTry.PutAway(web.firstTryPath(), time.Now())
	web.arena.Do(func() { web.audit(r, "first_try.again", "", err) })
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.answerFirstTry(w, r)
}
