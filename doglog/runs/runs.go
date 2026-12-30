// Package runs says what a recording is called in DogLog Studio: the key and the details of its run, where its files lie in
// the team's storage, and what its cameras are called there. It also says which changes DogLog's Cloud needs when a
// recording changes; see changes.go. It sends nothing itself.
//
// Nothing that a person typed goes into any of it: no recording's name, no driver, no note. The Cloud can read run details
// and paths even when the team's storage is encrypted. A camera's name is the one exception, as Studio needs it to
// tell the films apart; Options.CameraNames gives another one. And Options.Event is what somebody typed for DogLog.
//
// DogLog's documentation says little about how Studio shows a run, so the choices here follow its own code
// (github.com/jonahsnider/doglog at 5ab1aaa, 2026-12-29: studio/src/sync/format.ts and runs.ts,
// studio/src/storage/runs-table.tsx, cloud/convex/runs.ts):
//   - The list names a run by the last word of its match, then its event: "Q18 CAPH". Without a match it is named by the time
//     it started. Runs are grouped by day, and each day's heading lists the events of its runs.
//   - A match whose first letter is P, Q or E is a practice, qualification or elimination match, whatever comes after.
//     So "Enable" as a match would be filed as an elimination match.
//   - Older runs are found by the words in their files' paths.
package runs

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// Root is the folder in the team's storage that everything of Galaxia's lies in, and KeyPrefix is what every key of
	// its runs begins with. Nothing outside of these is ours.
	Root      = "galaxia/"
	KeyPrefix = "galaxia-"

	// Studio's own files show a run at this address, by the id that Cloud gave it. It is not in DogLog's documentation, so
	// it can change, and it stands only here.
	studioRuns = "https://doglog.studio/runs/"

	// Cloud refuses longer ones.
	longestText = 200
)

// Events are what a run without a tournament is filed under, so that Studio can show only the runs of one sort.
const (
	EventEnable   = "Enable"
	EventPractice = "Practice"
	EventMatch    = "Match"
	EventHand     = "By hand"
	EventClip     = "Clip"
)

// Options is what the recording does not say itself.
type Options struct {
	// Start is the moment that the run's log and its films are counted from. The recording's own start when it is zero.
	Start time.Time
	// Event is the tournament's name or code, for matches of the FMS. A person typed it, and it is sent as it is.
	Event string
	// CameraNames are other names for the cameras, by the name they have here, in case that one says too much.
	CameraNames map[string]string
}

// Run is what a recording is in DogLog.
type Run struct {
	Key     string
	Folder  string // In the team's storage, with a slash at its end.
	Details Details
	Logs    []File
	Films   []File
}

// File is a log or a film of a run.
type File struct {
	Name   string // As the recording has it: Film.Name or LogFile.Name.
	Path   string // In the team's storage, from its root.
	Camera string // Of a film. All films of one camera have the same one: Studio shows the one that fits the moment.
	// Poster is where a picture (JPEG) can lie that Studio shows for the film in its list. Cloud is not told about it.
	Poster string
}

// For says what a recording is in DogLog. The same recording always gets the same key and paths, as long as it has the same
// cameras and CameraNames; who sent it before should keep to the ones that were sent.
func For(recording doglog.Recording, options Options) Run {
	kind := kindWord(recording.Kind)
	mark := mark(recording)
	// The day and time as the clock on the wall showed them, which is how people look for them.
	started := recording.Started
	run := Run{
		Key: KeyPrefix + started.Format("20060102-150405-") + kind + "-" + mark,
		// Studio reads the start of a run from such a path when nothing else says it.
		Folder:  Root + started.Format("2006-01-02/15-04-05-") + kind + "-" + mark + "/",
		Details: details(recording, options),
	}
	// Studio finds the run of a log that somebody opened from a disk by the log's name, so that name must be the only one of
	// its kind. The robot's own log comes first in the alphabet, and so in Studio.
	for _, file := range recording.Logs {
		word := "sent" // What the robot sent to the field.
		if file.Own {
			word = "robot"
		}
		name := started.Format("20060102-150405-") + mark + "-" + word + numberAtEnd(file.Name)
		run.Logs = append(run.Logs, File{Name: file.Name, Path: run.Folder + name + ".wpilog"})
	}
	used := map[string]bool{}
	for _, film := range recording.Films {
		camera := CameraName(film.Camera, options.CameraNames)
		base := slug(camera) + slugNumber(strings.TrimPrefix(film.Name, film.Camera))
		name := base
		for i := 2; used[name]; i++ {
			name = base + "-" + strconv.Itoa(i)
		}
		used[name] = true
		path := run.Folder + name + ".mp4"
		run.Films = append(run.Films, File{Name: film.Name, Path: path, Camera: camera, Poster: path + ".jpg"})
	}
	return run
}

// StudioLink is the address that opens a run in DogLog Studio, by the id that Cloud gave it (not our key). Empty without one.
func StudioLink(id string) string {
	if id == "" {
		return ""
	}
	return studioRuns + url.PathEscape(id)
}

// CameraName is what a camera is called in Studio. A dashboard there remembers the camera it shows by this name, so it has to
// be the same in every run.
func CameraName(name string, others map[string]string) string {
	if other := cut(others[name]); other != "" {
		return other
	}
	words := strings.Join(strings.FieldsFunc(name, func(letter rune) bool {
		return letter == '-' || letter == '_' || unicode.IsSpace(letter)
	}), " ")
	letters := []rune(cut(words))
	if len(letters) == 0 {
		return "Camera"
	}
	letters[0] = unicode.ToUpper(letters[0])
	return string(letters)
}

func details(recording doglog.Recording, options Options) Details {
	start := options.Start
	if start.IsZero() {
		start = recording.Started
	}
	// Studio adds the duration to the start. The start can be a little earlier than the recording's.
	duration := recording.Started.Sub(start).Seconds() + recording.Seconds
	result := Details{Start: StartAt(start.In(recording.Started.Location()))}
	if duration > 0 && !math.IsInf(duration, 0) {
		result.Duration = math.Round(duration*10) / 10
	}
	switch {
	case recording.Kind == "clip":
		result.Event = EventClip
	case recording.Kind == "hand":
		result.Event = EventHand
	case recording.Kind == "enable":
		// Without a match, the list shows when it was. A number would say nothing to anybody.
		result.Event = EventEnable
	case recording.Run != nil:
		result.Event = EventPractice
		if recording.Run.ID > 0 {
			result.Match = "RUN" + strconv.Itoa(recording.Run.ID) // As the FMS counts them.
		}
	case recording.Match != nil && recording.Match.ID > 0:
		result.Event = cmp.Or(cut(options.Event), EventMatch)
		result.Match = matchCode(recording.Match.Name)
	default:
		result.Event = EventPractice // By the field app's timer, which has no numbers.
	}
	for _, robot := range recording.Robots {
		if result.Team == 0 && robot.Team > 0 {
			result.Team = robot.Team
		}
		// Known is only what the robot said. Without its values nobody can say that it had no autonomous.
		if result.Auto == nil {
			result.Auto, result.Teleop = new(bool), new(bool)
		}
		for _, mode := range robot.Modes {
			*result.Auto = *result.Auto || mode.Mode == "auto"
			*result.Teleop = *result.Teleop || mode.Mode == "teleop"
		}
	}
	if match := recording.Match; result.Team == 0 && match != nil && len(match.Teams) == 1 && match.Teams[0] > 0 {
		result.Team = match.Teams[0]
	}
	return result
}

var (
	numbered = regexp.MustCompile(`^(Practice|Qualification|Match|Final|Overtime) (\d{1,4})$`)
	ofRound  = regexp.MustCompile(`^(Eighthfinal|Quarterfinal|Semifinal) (\d{1,2}-\d{1,2})$`)
	rounds   = map[string]string{"Eighthfinal": "EF", "Quarterfinal": "QF", "Semifinal": "SF"}
)

// matchCode is a match's name as Studio writes it, or nothing for a name that is not the FMS's own: a person can have typed it.
func matchCode(name string) string {
	if parts := numbered.FindStringSubmatch(name); parts != nil {
		number, _ := strconv.Atoi(parts[2])
		switch parts[1] {
		case "Practice":
			return fmt.Sprintf("P%d", number)
		case "Qualification":
			return fmt.Sprintf("Q%d", number)
		case "Final":
			// Studio shows E14 to E16 as F1 to F3, as in a double elimination bracket of eight.
			return fmt.Sprintf("E%d", 13+number)
		case "Overtime":
			return fmt.Sprintf("E%d", 16+number)
		}
		return fmt.Sprintf("E%d", number)
	}
	if parts := ofRound.FindStringSubmatch(name); parts != nil {
		return "E-" + rounds[parts[1]] + parts[2]
	}
	return ""
}

func kindWord(kind string) string {
	switch kind {
	case "match", "enable", "hand", "clip":
		return kind
	}
	return "recording"
}

var madeAt = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}-\d{2}-\d{2}`)

// mark tells two recordings apart that began in the same second. It is made of times only, as the recording's id can hold a name
// that somebody typed, and from few letters a name could be guessed again. All of them have to be final: ask only about a recording that is over.
func mark(recording doglog.Recording) string {
	made := madeAt.FindString(recording.ID)
	text := fmt.Sprintf("%s|%s|%d", recording.Kind, made, recording.Started.UnixNano())
	if recording.Kind == "clip" { // Two parts of one film can begin at the same moment.
		text += fmt.Sprintf("|%.2f", recording.Seconds)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))[:6]
}

var atEnd = regexp.MustCompile(`[-_](\d+)$`)

func numberAtEnd(name string) string {
	if parts := atEnd.FindStringSubmatch(name); parts != nil {
		return "-" + parts[1]
	}
	return ""
}

// slugNumber is what tells apart the films of one camera: "_2" of field-pc_2.
func slugNumber(rest string) string {
	if number := numberAtEnd(rest); number != "" {
		return "_" + number[1:]
	}
	return ""
}

// slug makes a name of small letters, digits and dashes, which every storage and every computer can take.
func slug(name string) string {
	result := strings.Join(strings.FieldsFunc(strings.ToLower(name), func(letter rune) bool {
		return (letter < 'a' || letter > 'z') && (letter < '0' || letter > '9')
	}), "-")
	if len(result) > 40 {
		result = strings.TrimRight(result[:40], "-")
	}
	return cmp.Or(result, "camera")
}

func cut(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if letters := []rune(text); len(letters) > longestText/2 {
		text = strings.TrimSpace(string(letters[:longestText/2]))
	}
	return text
}
