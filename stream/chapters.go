// The matches of a stream as chapters for the video that is left of it.

package stream

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/obs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	chapterLead     = 5  // A chapter begins this many seconds before its match.
	shortestChapter = 10 // YouTube takes no shorter ones, and refuses the whole list with one in it.
	fewestChapters  = 3  // And no list with fewer.
)

type chapter struct {
	Second int    `json:"second"`
	Name   string `json:"name"`
}

// streamChapters are the chapters of one stream. They are kept in a file, as OBS goes on streaming when this program is
// closed or started again.
type streamChapters struct {
	Began time.Time `json:"began"`
	List  []chapter `json:"list"`
}

func (chapters streamChapters) ofStream(began time.Time) bool {
	return chapters.Began.Sub(began).Abs() < time.Minute
}

func chaptersFile(settings string) string {
	return filepath.Join(filepath.Dir(settings), "chapters.json")
}

func readChapters(settings string) (chapters streamChapters) {
	if data, err := os.ReadFile(chaptersFile(settings)); err == nil && json.Unmarshal(data, &chapters) != nil {
		return streamChapters{}
	}
	return chapters
}

func (chapters streamChapters) save(settings string) {
	data, err := json.Marshal(chapters)
	if err == nil {
		err = os.WriteFile(chaptersFile(settings), data, 0o600)
	}
	if err != nil {
		log.Printf("Could not keep the chapters: %v", err)
	}
}

// addChapter notes that a match starts at this second of the stream.
func addChapter(chapters []chapter, second int, match string) []chapter {
	if len(chapters) == 0 {
		// The first one has to be at the very beginning.
		chapters = []chapter{{0, "Before the matches"}}
	}
	name, times := obs.MatchLabel(match), 1
	for _, one := range chapters {
		if one.Name == name || strings.HasPrefix(one.Name, name+" (") {
			times++
		}
	}
	if times > 1 {
		name = fmt.Sprintf("%s (%d)", name, times)
	}
	second = max(0, second-chapterLead)
	last := &chapters[len(chapters)-1]
	if second-last.Second < shortestChapter {
		// Started again at once, or right at the beginning of the stream: this match is what the chapter is about.
		last.Name = name
		return chapters
	}
	return append(chapters, chapter{second, name})
}

// chapterText is the list as YouTube reads it in a video's description, or nothing while YouTube would refuse it.
func chapterText(chapters []chapter) string {
	if len(chapters) < fewestChapters {
		return ""
	}
	long := chapters[len(chapters)-1].Second >= 3600
	lines := []string{}
	for _, one := range chapters {
		at := fmt.Sprintf("%d:%02d", one.Second/60, one.Second%60)
		if long {
			at = fmt.Sprintf("%d:%02d:%02d", one.Second/3600, one.Second/60%60, one.Second%60)
		}
		lines = append(lines, at+" "+one.Name)
	}
	return strings.Join(lines, "\n")
}
