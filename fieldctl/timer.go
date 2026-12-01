// A practice match timer for normal mode, when Galaxia is not running matches: a game's phases counted down, with its
// sounds, shared by every page that shows it (the field app, the driver station app, a phone).

package fieldctl

import (
	"errors"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/games"
	"io/fs"
	"maps"
	"slices"
	"sync"
	"time"
)

// TimerPhase is one phase of a practice match.
type TimerPhase struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	// auto, teleop or disabled: what the robots do, for the colour.
	Robots string `json:"robots"`
	// The sounds at its start and end, by Galaxia's names (static/audio/<name>.wav).
	StartSound string `json:"startSound,omitempty"`
	EndSound   string `json:"endSound,omitempty"`
}

// TimerGame is a game whose match the timer can run.
type TimerGame struct {
	Id     string       `json:"id"`
	Name   string       `json:"name"`
	Phases []TimerPhase `json:"phases"`
}

// TimerState is the shared timer. Elapsed is counted from StartedAt while running; Paused holds it while not.
type TimerState struct {
	Game      string    `json:"game"`
	Running   bool      `json:"running"`
	StartedAt time.Time `json:"startedAt"`
	Paused    float64   `json:"paused"` // Seconds elapsed when paused.
	Revision  int       `json:"revision"`
}

// Galaxia's sound names that differ from their files.
var timerSoundAliases = map[string]string{"match_start": "start", "phase_end": "end", "match_end": "end"}

// TimerGames reads the games built into Galaxia, and any in the games folder beside the profile, which win.
func (profile *Profile) TimerGames() []TimerGame {
	found := map[string]*gamedef.Game{}
	entries, _ := fs.Glob(games.FS, "*/game.yaml")
	for _, entry := range entries {
		if data, err := fs.ReadFile(games.FS, entry); err == nil {
			if game, diagnostics := gamedef.Parse(data); game != nil && !diagnostics.HasErrors() {
				found[game.ID] = game
			}
		}
	}
	if local, _, err := gamedef.LoadDir(profile.Resolve("games")); err == nil {
		maps.Copy(found, local)
	}
	var list []TimerGame
	for _, id := range slices.Sorted(maps.Keys(found)) {
		game := found[id]
		timerGame := TimerGame{Id: id, Name: game.Name}
		for _, phase := range game.Match.Phases {
			timerPhase := TimerPhase{Name: phase.Name, Duration: phase.Duration, Robots: phase.Robots}
			for _, cue := range phase.Cues {
				sound := cue.Sound
				if alias, ok := timerSoundAliases[sound]; ok {
					sound = alias
				}
				switch cue.At {
				case "start":
					timerPhase.StartSound = sound
				case "end":
					timerPhase.EndSound = sound
				}
			}
			timerGame.Phases = append(timerGame.Phases, timerPhase)
		}
		list = append(list, timerGame)
	}
	return list
}

// Timer is the shared practice timer.
type Timer struct {
	mutex sync.Mutex
	state TimerState
}

func (timer *Timer) State() TimerState {
	timer.mutex.Lock()
	defer timer.mutex.Unlock()
	return timer.state
}

// Do starts, pauses or resets the timer, or chooses its game.
func (timer *Timer) Do(action, game string, now time.Time) (TimerState, error) {
	timer.mutex.Lock()
	defer timer.mutex.Unlock()
	state := &timer.state
	switch action {
	case "start":
		if !state.Running {
			state.Running = true
			state.StartedAt = now.Add(-time.Duration(state.Paused * float64(time.Second)))
		}
	case "pause":
		if state.Running {
			state.Running = false
			state.Paused = now.Sub(state.StartedAt).Seconds()
		}
	case "reset":
		state.Running, state.Paused = false, 0
	case "game":
		if game == "" {
			return *state, errors.New("choose a game")
		}
		state.Game, state.Running, state.Paused = game, false, 0
	default:
		return *state, errors.New("the timer does start, pause, reset or game")
	}
	state.Revision++
	return *state, nil
}
