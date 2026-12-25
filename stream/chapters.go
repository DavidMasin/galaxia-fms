// The matches of a stream as chapters for the video that is left of it.

package stream

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/obs"
	"strings"
)

const (
	chapterLead     = 5  // A chapter begins this many seconds before its match.
	shortestChapter = 10 // YouTube takes no shorter ones, and refuses the whole list with one in it.
	fewestChapters  = 3  // And no list with fewer.
)

type chapter struct {
	second int
	name   string
}

// addChapter notes that a match starts at this second of the stream.
func addChapter(chapters []chapter, second int, match string) []chapter {
	if len(chapters) == 0 {
		// The first one has to be at the very beginning.
		chapters = []chapter{{0, "Before the matches"}}
	}
	name, times := obs.MatchLabel(match), 1
	for _, one := range chapters {
		if one.name == name || strings.HasPrefix(one.name, name+" (") {
			times++
		}
	}
	if times > 1 {
		name = fmt.Sprintf("%s (%d)", name, times)
	}
	second = max(0, second-chapterLead)
	last := &chapters[len(chapters)-1]
	if second-last.second < shortestChapter {
		// Started again at once, or right at the beginning of the stream: this match is what the chapter is about.
		last.name = name
		return chapters
	}
	return append(chapters, chapter{second, name})
}

// chapterText is the list as YouTube reads it in a video's description, or nothing while YouTube would refuse it.
func chapterText(chapters []chapter) string {
	if len(chapters) < fewestChapters {
		return ""
	}
	long := chapters[len(chapters)-1].second >= 3600
	lines := []string{}
	for _, one := range chapters {
		at := fmt.Sprintf("%d:%02d", one.second/60, one.second%60)
		if long {
			at = fmt.Sprintf("%d:%02d:%02d", one.second/3600, one.second/60%60, one.second%60)
		}
		lines = append(lines, at+" "+one.name)
	}
	return strings.Join(lines, "\n")
}
