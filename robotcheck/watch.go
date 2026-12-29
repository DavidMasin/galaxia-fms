package robotcheck

import (
	"time"
)

// holds is how long a line has to stay the way it is before it is news. Much comes and goes in a moment.
const holds = 5 * time.Second

// Change is a line that is not as it was.
type Change struct {
	Line
	Was State
}

type watched struct {
	told  State // What the others know.
	now   State
	since time.Time
}

// Watcher tells what is news from one check to the next.
type Watcher struct {
	team  int
	lines map[string]*watched
}

// Look takes a check and gives the lines that changed for good since the last one that was told. What is well from the
// start is no news, and neither is a robot that is not there.
func (watcher *Watcher) Look(result Result) []Change {
	if watcher.lines == nil || watcher.team != result.Team {
		watcher.team, watcher.lines = result.Team, map[string]*watched{}
	}
	changes := []Change{}
	for _, line := range result.Lines {
		known := watcher.lines[line.Id]
		if known == nil {
			known = &watched{now: line.State, since: result.At}
			if watcher.lines[line.Id] = known; line.State == Ok || line.Id == "robot" || line.Id == "radio" {
				known.told = line.State
			}
		}
		if known.now != line.State {
			known.now, known.since = line.State, result.At
		}
		if known.now != known.told && result.At.Sub(known.since) >= holds {
			changes = append(changes, Change{line, known.told})
			known.told = known.now
		}
	}
	return changes
}
